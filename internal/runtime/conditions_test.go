package runtime_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/runtime"
	"github.com/russ-p/paseka/internal/taskledger"
	"gopkg.in/yaml.v3"
)

const conditionScriptPath = ".paseka/conditions/check.sh"

func writeConditionColony(t *testing.T, root string, bees map[string]string, scripts map[string]string) {
	t.Helper()
	for _, dir := range []string{".paseka/bees", ".paseka/prompts", ".paseka/conditions"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".paseka/colony.yaml"), []byte("defaults:\n  prompt_template: default.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".paseka/prompts/default.md"), []byte("{{.Task}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".paseka/runs/\n.paseka/worktrees/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for role, body := range bees {
		if err := os.WriteFile(filepath.Join(root, ".paseka/bees", role+".yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := initTestGitRepo(root); err != nil {
		t.Fatal(err)
	}
}

func conditionBeeYAML(extra string) string {
	return fmt.Sprintf(`role: presenter
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: triage.tick
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/%s"]
%s`, conditionScriptPath, extra)
}

func conditionReactor(t *testing.T, root string, bees map[string]colony.Bee, adapters map[string]*recordingAdapter) (*runtime.Reactor, *taskledger.MemoryLedger) {
	t.Helper()
	d := runtime.NewDispatcher()
	reg := runtime.NewBeeRegistryFromBees(bees)
	d.SetBeeRegistry(reg)
	for name, adapter := range adapters {
		d.RegisterAdapter(name, adapter)
	}
	pub := &workPublisher{}
	d.SetPublisher(pub, false)
	ledger := taskledger.NewMemoryLedger()
	return runtime.NewTestReactor(runtime.TestReactorOptions{
		ColonyRoot: root,
		Dispatcher: d,
		Registry:   reg,
		Ledger:     ledger,
		Publisher:  pub,
	}), ledger
}

func conditionEvent(t *testing.T, traceID, suffix string) protocol.Event {
	t.Helper()
	ev, err := protocol.NewEvent(traceID, "agent-source", 0, protocol.EventSignal, map[string]any{
		"kind": "triage.tick",
		"body": "condition fixture " + suffix,
	})
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func isolatedProposalEvent(t *testing.T, traceID, suffix string) protocol.Event {
	t.Helper()
	ev, err := protocol.NewEvent(traceID, "agent-source", 0, protocol.EventMutation, protocol.MutationPayload{
		Kind:    protocol.MutationCodeProposalIsolated,
		TaskID:  "task-condition-" + suffix,
		Summary: "condition fixture " + suffix,
	})
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func conditionDecision(t *testing.T, root, traceID string) runs.ConditionDecision {
	t.Helper()
	decisions, err := runs.ListConditionDecisions(root, traceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 1 {
		t.Fatalf("condition decisions = %d, want 1 (%+v)", len(decisions), decisions)
	}
	full, ok, err := runs.ReadConditionDecision(root, traceID, decisions[0].EvaluationID)
	if err != nil || !ok {
		t.Fatalf("read full decision: ok=%v err=%v", ok, err)
	}
	return full
}

func hasRunForBee(root, traceID, bee string) bool {
	entries, err := os.ReadDir(filepath.Join(root, ".paseka", "runs", traceID))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		switch entry.Name() {
		case "config", "conditions", "analysis", "artifacts":
			continue
		}
		request, err := (runs.Dir{ColonyRoot: root, TraceID: traceID, AgentID: entry.Name()}).ReadRequest()
		if err == nil && request.Bee == bee {
			return true
		}
	}
	return false
}

func TestConditionExitZeroDispatches(t *testing.T) {
	root := t.TempDir()
	script := `#!/bin/sh
echo "stdout: kind=$PASEKA_EVENT_KIND pwd=$PWD"
echo "stderr explanation" >&2
exit 0
`
	writeConditionColony(t, root, map[string]string{"presenter": conditionBeeYAML("      on_error: run\n")}, map[string]string{conditionScriptPath: script})
	bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
		EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
		Dispatch:  colony.DispatchDirect,
		Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
	}}}}
	adapter := &recordingAdapter{}
	traceID := "trace-condition-run"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})

	if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, "run")); err != nil {
		t.Fatal(err)
	}
	if adapter.calls != 1 {
		t.Fatalf("dispatches = %d, want 1", adapter.calls)
	}
	decision := conditionDecision(t, root, traceID)
	if decision.Verdict != "run" || decision.ExitCode != 0 {
		t.Fatalf("decision = %+v", decision)
	}
	if !strings.Contains(decision.StdoutTail, "kind=triage.tick") {
		t.Fatalf("stdout tail = %q", decision.StdoutTail)
	}
	if !strings.Contains(decision.StderrTail, "stderr explanation") {
		t.Fatalf("stderr tail = %q", decision.StderrTail)
	}
	if decision.CommandHash == "" || decision.ConfigRef == "" || decision.Workspace != root {
		t.Fatalf("decision is missing identity fields: %+v", decision)
	}
}

func TestConditionExitOneSkipsWithoutWork(t *testing.T) {
	root := t.TempDir()
	writeConditionColony(t, root, map[string]string{
		"presenter": conditionBeeYAML("      on_error: run\n"),
	}, map[string]string{conditionScriptPath: "#!/bin/sh\nexit 1\n"})
	bees := map[string]colony.Bee{
		"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
			EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
			Dispatch:  colony.DispatchDirect,
			Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
		}}},
	}
	presenter := &recordingAdapter{}
	traceID := "trace-condition-skip"
	reactor, ledger := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": presenter})
	before, err := ledger.Snapshot(traceID)
	if err != nil {
		t.Fatal(err)
	}

	if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, "skip")); err != nil {
		t.Fatal(err)
	}
	if presenter.calls != 0 {
		t.Fatalf("conditional bee ran %d time(s)", presenter.calls)
	}
	if hasRunForBee(root, traceID, "presenter") {
		t.Fatal("a skipped condition created a run directory for its bee")
	}
	after, err := ledger.Snapshot(traceID)
	if err != nil {
		t.Fatal(err)
	}
	if before.EnergyRemaining != after.EnergyRemaining || before.EnergyAdded != after.EnergyAdded {
		t.Fatalf("honey changed on skip: before=%+v after=%+v", before, after)
	}
	decision := conditionDecision(t, root, traceID)
	if decision.Verdict != "skip" || decision.ExitCode != 1 {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestConditionSkipDoesNotStopOtherSubscribers(t *testing.T) {
	root := t.TempDir()
	writeConditionColony(t, root, map[string]string{
		"presenter": conditionBeeYAML("      on_error: run\n"),
		"observer": `role: observer
adapter: claude
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: triage.tick
    dispatch: direct
`,
	}, map[string]string{conditionScriptPath: "#!/bin/sh\nexit 1\n"})
	bees := map[string]colony.Bee{
		"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
			EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
			Dispatch:  colony.DispatchDirect,
			Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
		}}},
		"observer": {Role: "observer", Adapter: "claude", Subscribes: []colony.SubscriptionRule{{
			EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
			Dispatch:  colony.DispatchDirect,
		}}},
	}
	presenter := &recordingAdapter{}
	observer := &recordingAdapter{}
	traceID := "trace-condition-other-subscriber"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": presenter, "claude": observer})
	if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, "other")); err != nil {
		t.Fatal(err)
	}
	if presenter.calls != 0 {
		t.Fatalf("conditional bee ran %d time(s)", presenter.calls)
	}
	if observer.calls != 1 {
		t.Fatalf("other subscriber ran %d time(s), want 1", observer.calls)
	}
}

func TestConditionRunsAfterDuplicateSuppression(t *testing.T) {
	root := t.TempDir()
	counter := filepath.Join(root, "condition-count")
	script := fmt.Sprintf("#!/bin/sh\ncount=0\n[ -f %q ] && count=$(cat %q)\ncount=$((count + 1))\nprintf '%%s' \"$count\" > %q\nexit 0\n", counter, counter, counter)
	bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
		EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
		Dispatch:  colony.DispatchDirect,
		Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
	}}}}
	writeConditionColony(t, root, map[string]string{"presenter": conditionBeeYAML("      on_error: run\n")}, map[string]string{conditionScriptPath: script})
	adapter := &recordingAdapter{}
	traceID := "trace-condition-dedupe"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
	ev := conditionEvent(t, traceID, "dedupe")
	if err := reactor.ProcessEvent(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if err := reactor.ProcessEvent(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	count, err := os.ReadFile(counter)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(count)) != "1" {
		t.Fatalf("condition ran %s time(s), want 1", count)
	}
	decisions, err := runs.ListConditionDecisions(root, traceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 1 {
		t.Fatalf("decisions = %d, want 1", len(decisions))
	}
}

func TestConditionErrorAppliesOnErrorPolicy(t *testing.T) {
	for _, tc := range []struct {
		name        string
		onError     string
		script      string
		commandYAML string
		wantRun     bool
	}{
		{name: "run", onError: colony.ConditionOnErrorRun, script: "#!/bin/sh\nexit 2\n", commandYAML: `["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]`, wantRun: true},
		{name: "skip", onError: colony.ConditionOnErrorSkip, script: "#!/bin/sh\nexit 2\n", commandYAML: `["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]`, wantRun: false},
		{name: "missing binary", onError: colony.ConditionOnErrorSkip, script: "#!/bin/sh\nexit 0\n", commandYAML: `["/nonexistent/paseka-condition"]`, wantRun: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			command := conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath)
			if tc.name == "missing binary" {
				command = conditionCommand(t, "/nonexistent/paseka-condition")
			}
			bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
				EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
				Dispatch:  colony.DispatchDirect,
				Condition: &colony.Condition{Command: command, OnError: tc.onError},
			}}}}
			writeConditionColony(t, root, map[string]string{"presenter": `role: presenter
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: triage.tick
    dispatch: direct
    condition:
      command: ` + tc.commandYAML + `
      on_error: ` + tc.onError + `
`}, map[string]string{conditionScriptPath: tc.script})
			adapter := &recordingAdapter{}
			traceID := "trace-condition-error-" + tc.name
			reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
			if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, tc.name)); err != nil {
				t.Fatal(err)
			}
			wantCalls := 0
			if tc.wantRun {
				wantCalls = 1
			}
			if adapter.calls != wantCalls {
				t.Fatalf("dispatches = %d, want %d", adapter.calls, wantCalls)
			}
			decision := conditionDecision(t, root, traceID)
			if decision.Verdict != "error" || decision.OnError != tc.onError {
				t.Fatalf("decision = %+v", decision)
			}
			if tc.name == "missing binary" && !strings.Contains(decision.Error, "could not start") {
				t.Fatalf("error = %q", decision.Error)
			}
		})
	}
}

func TestConditionTimeoutAndSignalAreClassified(t *testing.T) {
	for _, tc := range []struct {
		name         string
		script       string
		timeout      string
		wantTimedOut bool
		wantSignaled bool
	}{
		{name: "timeout", script: "#!/bin/sh\nsleep 2\n", timeout: "100ms", wantTimedOut: true},
		{name: "signal", script: "#!/bin/sh\nkill -TERM $$\n", timeout: "10s", wantSignaled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
				EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
				Dispatch:  colony.DispatchDirect,
				Condition: &colony.Condition{
					Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath),
					Timeout: stringPtr(tc.timeout),
					OnError: colony.ConditionOnErrorSkip,
				},
			}}}}
			writeConditionColony(t, root, map[string]string{"presenter": `role: presenter
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: triage.tick
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]
      timeout: ` + tc.timeout + `
      on_error: skip
`}, map[string]string{conditionScriptPath: tc.script})
			adapter := &recordingAdapter{}
			traceID := "trace-condition-" + tc.name
			reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
			if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, tc.name)); err != nil {
				t.Fatal(err)
			}
			if adapter.calls != 0 {
				t.Fatalf("dispatches = %d, want 0", adapter.calls)
			}
			decision := conditionDecision(t, root, traceID)
			if decision.Verdict != "error" {
				t.Fatalf("verdict = %q", decision.Verdict)
			}
			if decision.TimedOut != tc.wantTimedOut || decision.Signaled != tc.wantSignaled {
				t.Fatalf("decision flags = %+v", decision)
			}
		})
	}
}

func TestConditionEnvironmentContractAndInheritance(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CONDITION_HOST_VALUE", "from-host")
	t.Setenv("BEE_ONLY_VALUE", "bee-token")
	t.Setenv("PASEKA_AGENT_ID", "must-not-leak")
	script := `#!/bin/sh
printf 'trace=%s\n' "$PASEKA_TRACE_ID"
printf 'kind=%s\n' "$PASEKA_EVENT_KIND"
printf 'literal=%s\n' "$CONDITION_LITERAL"
printf 'host=%s\n' "$CONDITION_HOST"
printf 'event_file=%s\n' "$(test -f "$PASEKA_EVENT_FILE" && echo yes || echo no)"
printf 'payload_file=%s\n' "$(test -f "$PASEKA_EVENT_PAYLOAD_FILE" && echo yes || echo no)"
printf 'agent_id=%s\n' "${PASEKA_AGENT_ID:-absent}"
printf 'run_dir=%s\n' "${PASEKA_RUN_DIR:-absent}"
printf 'bee_env=%s\n' "${BEE_DECLARED:-absent}"
exit 0
`
	bees := map[string]colony.Bee{"presenter": {
		Role:    "presenter",
		Adapter: "cursor",
		Params:  map[string]any{"env": map[string]any{"BEE_DECLARED": "$BEE_ONLY_VALUE"}},
		Subscribes: []colony.SubscriptionRule{{
			EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
			Dispatch:  colony.DispatchDirect,
			Condition: &colony.Condition{
				Command:    conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath),
				OnError:    colony.ConditionOnErrorRun,
				InheritEnv: colony.ConditionInheritEnvBee,
				Env: map[string]string{
					"CONDITION_LITERAL": "literal-value",
					"CONDITION_HOST":    "$CONDITION_HOST_VALUE",
				},
			},
		}},
	}}
	writeConditionColony(t, root, map[string]string{"presenter": `role: presenter
adapter: cursor
prompt_template: default.md
params:
  env:
    BEE_DECLARED: $BEE_ONLY_VALUE
subscribes:
  - type: SIGNAL
    kind: triage.tick
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]
      on_error: run
      inherit_env: bee
      env:
        CONDITION_LITERAL: literal-value
        CONDITION_HOST: $CONDITION_HOST_VALUE
`}, map[string]string{conditionScriptPath: script})
	adapter := &recordingAdapter{}
	traceID := "trace-condition-env"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
	if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, "env")); err != nil {
		t.Fatal(err)
	}
	decision := conditionDecision(t, root, traceID)
	for _, want := range []string{
		"kind=triage.tick",
		"literal=literal-value",
		"host=from-host",
		"event_file=yes",
		"payload_file=yes",
		"agent_id=absent",
		"run_dir=absent",
		"bee_env=bee-token",
	} {
		if !strings.Contains(decision.StdoutTail, want) {
			t.Fatalf("stdout missing %q:\n%s", want, decision.StdoutTail)
		}
	}
}

func TestConditionWithoutInheritEnvHidesBeeEnvironment(t *testing.T) {
	root := t.TempDir()
	t.Setenv("BEE_ONLY_VALUE", "bee-token")
	script := `#!/bin/sh
printf 'bee_env=%s\n' "${BEE_DECLARED:-absent}"
exit 0
`
	bees := map[string]colony.Bee{"presenter": {
		Role:    "presenter",
		Adapter: "cursor",
		Params:  map[string]any{"env": map[string]any{"BEE_DECLARED": "$BEE_ONLY_VALUE"}},
		Subscribes: []colony.SubscriptionRule{{
			EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
			Dispatch:  colony.DispatchDirect,
			Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
		}},
	}}
	writeConditionColony(t, root, map[string]string{"presenter": `role: presenter
adapter: cursor
prompt_template: default.md
params:
  env:
    BEE_DECLARED: $BEE_ONLY_VALUE
subscribes:
  - type: SIGNAL
    kind: triage.tick
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]
      on_error: run
`}, map[string]string{conditionScriptPath: script})
	adapter := &recordingAdapter{}
	traceID := "trace-condition-no-inherit"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
	if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, "no-inherit")); err != nil {
		t.Fatal(err)
	}
	decision := conditionDecision(t, root, traceID)
	if !strings.Contains(decision.StdoutTail, "bee_env=absent") {
		t.Fatalf("bee environment leaked:\n%s", decision.StdoutTail)
	}
}

func TestConditionOutputIsCappedAndTruncated(t *testing.T) {
	root := t.TempDir()
	script := `#!/bin/sh
head -c 70000 /dev/zero | tr '\0' 'o'
head -c 70000 /dev/zero | tr '\0' 'e' >&2
exit 0
`
	bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
		EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
		Dispatch:  colony.DispatchDirect,
		Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
	}}}}
	writeConditionColony(t, root, map[string]string{"presenter": conditionBeeYAML("      on_error: run\n")}, map[string]string{conditionScriptPath: script})
	adapter := &recordingAdapter{}
	traceID := "trace-condition-output"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
	if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, "output")); err != nil {
		t.Fatal(err)
	}
	decision := conditionDecision(t, root, traceID)
	if !decision.Truncated {
		t.Fatal("decision did not record truncation")
	}
	stdout, stderr, err := runs.ReadConditionOutput(root, traceID, decision.EvaluationID)
	if err != nil {
		t.Fatal(err)
	}
	for name, output := range map[string][]byte{"stdout": stdout, "stderr": stderr} {
		if len(output) > 70<<10 {
			t.Fatalf("%s retained %d bytes, want it capped near 64 KiB", name, len(output))
		}
	}
}

func TestConditionWorkspaceTraceAndMissingWorktree(t *testing.T) {
	t.Run("sees trace worktree", func(t *testing.T) {
		root := t.TempDir()
		traceID := "trace-condition-trace-workspace"
		traceWorktree := filepath.Join(root, ".paseka", "worktrees", traceID)
		if err := os.MkdirAll(traceWorktree, 0o755); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\nprintf 'pwd=%s\\n' \"$PWD\"\nexit 1\n"
		bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
			EventRule: colony.EventRule{Type: "MUTATION", Kind: "code.proposal.isolated"},
			Dispatch:  colony.DispatchDirect,
			Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun, Workspace: colony.ConditionWorkspaceTrace},
		}}}}
		writeConditionColony(t, root, map[string]string{"presenter": `role: presenter
adapter: cursor
prompt_template: default.md
worktree: true
subscribes:
  - type: MUTATION
    kind: code.proposal.isolated
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]
      on_error: run
      workspace: trace
`}, map[string]string{conditionScriptPath: script})
		adapter := &recordingAdapter{}
		reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
		if err := reactor.ProcessEvent(context.Background(), isolatedProposalEvent(t, traceID, "trace-workspace")); err != nil {
			t.Fatal(err)
		}
		decision := conditionDecision(t, root, traceID)
		if !strings.Contains(decision.StdoutTail, "pwd="+traceWorktree) {
			t.Fatalf("condition did not see trace worktree: %q", decision.StdoutTail)
		}
	})
	t.Run("missing worktree is an error", func(t *testing.T) {
		root := t.TempDir()
		traceID := "trace-condition-missing-worktree"
		bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
			EventRule: colony.EventRule{Type: "MUTATION", Kind: "code.proposal.isolated"},
			Dispatch:  colony.DispatchDirect,
			Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorSkip, Workspace: colony.ConditionWorkspaceTrace},
		}}}}
		writeConditionColony(t, root, map[string]string{"presenter": `role: presenter
adapter: cursor
prompt_template: default.md
worktree: true
subscribes:
  - type: MUTATION
    kind: code.proposal.isolated
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]
      on_error: skip
      workspace: trace
`}, map[string]string{conditionScriptPath: "#!/bin/sh\nexit 0\n"})
		adapter := &recordingAdapter{}
		reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
		if err := reactor.ProcessEvent(context.Background(), isolatedProposalEvent(t, traceID, "missing")); err != nil {
			t.Fatal(err)
		}
		if adapter.calls != 0 {
			t.Fatalf("dispatches = %d, want 0", adapter.calls)
		}
		if _, err := os.Stat(filepath.Join(root, ".paseka", "worktrees", traceID)); !os.IsNotExist(err) {
			t.Fatal("condition created the missing trace worktree")
		}
		decision := conditionDecision(t, root, traceID)
		if decision.Verdict != "error" || !strings.Contains(decision.Error, "does not exist") {
			t.Fatalf("decision = %+v", decision)
		}
	})
}

func TestBoundTrailConditionIgnoresLiveEdit(t *testing.T) {
	root := t.TempDir()
	bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
		EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
		Dispatch:  colony.DispatchDirect,
		Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
	}}}}
	writeConditionColony(t, root, map[string]string{"presenter": conditionBeeYAML("      on_error: run\n")}, map[string]string{conditionScriptPath: "#!/bin/sh\nexit 0\n"})
	adapter := &recordingAdapter{}
	traceID := "trace-condition-pinned"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
	if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, "first")); err != nil {
		t.Fatal(err)
	}
	if adapter.calls != 1 {
		t.Fatalf("first dispatch = %d", adapter.calls)
	}
	// The live script now rejects everything; the bound trail keeps its snapshot.
	if err := os.WriteFile(filepath.Join(root, conditionScriptPath), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, "second")); err != nil {
		t.Fatal(err)
	}
	if adapter.calls != 2 {
		t.Fatalf("bound trail reran the live script (dispatches = %d, want 2)", adapter.calls)
	}
	decisions, err := runs.ListConditionDecisions(root, traceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 2 {
		t.Fatalf("decisions = %d, want 2", len(decisions))
	}
}

func TestFalseAnalysisConditionDoesNotConsumeAdmission(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, "condition-ran")
	script := fmt.Sprintf(`#!/bin/sh
if [ -f %q ]; then
  exit 0
fi
touch %q
exit 1
`, marker, marker)
	bees := map[string]colony.Bee{"analyst": {Role: "analyst", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
		EventRule: colony.EventRule{Type: "SIGNAL", Kind: protocol.SignalTrailWorkCompleted},
		Dispatch:  colony.DispatchDirect,
		Purpose:   protocol.PurposeAnalysis,
		Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
	}}}}
	writeConditionColony(t, root, map[string]string{"analyst": `role: analyst
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: trail.work.completed
    dispatch: direct
    purpose: analysis
    condition:
      command: ["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]
      on_error: run
`}, map[string]string{conditionScriptPath: script})
	adapter := &recordingAdapter{}
	traceID := "trace-analysis-condition"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})

	first := milestoneEvent(t, traceID, "completion-condition")
	if err := reactor.ProcessEvent(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	admissionID := runs.AnalysisAdmissionID(traceID, "completion-condition", "analyst")
	if _, ok, err := runs.ReadAnalysisAdmission(root, traceID, admissionID); err != nil || ok {
		t.Fatalf("false condition consumed analysis admission: ok=%v err=%v", ok, err)
	}
	if adapter.calls != 0 {
		t.Fatalf("analysis ran on a false condition (%d call(s))", adapter.calls)
	}

	second := milestoneEvent(t, traceID, "completion-condition")
	second.CreatedAt = first.CreatedAt.Add(time.Second)
	second.Seq = 1
	if err := reactor.ProcessEvent(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	if adapter.calls != 1 {
		t.Fatalf("later analysis dispatches = %d, want 1", adapter.calls)
	}
	admission, ok, err := runs.ReadAnalysisAdmission(root, traceID, admissionID)
	if err != nil || !ok {
		t.Fatalf("true condition did not write admission: ok=%v err=%v", ok, err)
	}
	if admission.Status != runs.AnalysisAdmissionCompleted {
		t.Fatalf("admission = %+v", admission)
	}
}

func TestAnalysisConditionWinsWithoutFallback(t *testing.T) {
	root := t.TempDir()
	bees := map[string]colony.Bee{"analyst": {Role: "analyst", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{
		{
			EventRule: colony.EventRule{Type: "SIGNAL", Kind: protocol.SignalTrailWorkCompleted},
			Dispatch:  colony.DispatchDirect,
			Purpose:   protocol.PurposeAnalysis,
			Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: colony.ConditionOnErrorRun},
		},
		{
			EventRule: colony.EventRule{Type: "SIGNAL", Kind: protocol.SignalTrailWorkCompleted},
			Dispatch:  colony.DispatchDirect,
		},
	}}}
	writeConditionColony(t, root, map[string]string{"analyst": `role: analyst
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: trail.work.completed
    dispatch: direct
    purpose: analysis
    condition:
      command: ["sh", "$CONFIG_ROOT/` + conditionScriptPath + `"]
      on_error: run
  - type: SIGNAL
    kind: trail.work.completed
    dispatch: direct
`}, map[string]string{conditionScriptPath: "#!/bin/sh\nexit 1\n"})
	adapter := &recordingAdapter{}
	traceID := "trace-analysis-condition-fallback"
	reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
	if err := reactor.ProcessEvent(context.Background(), milestoneEvent(t, traceID, "completion-no-fallback")); err != nil {
		t.Fatal(err)
	}
	if adapter.calls != 0 {
		t.Fatalf("false analysis condition fell back to ordinary work (%d call(s))", adapter.calls)
	}
}

func conditionCommand(t *testing.T, argv ...string) colony.Command {
	t.Helper()
	var command colony.Command
	data := "[" + strings.Join(quoteAll(argv), ", ") + "]"
	if err := yaml.Unmarshal([]byte(data), &command); err != nil {
		t.Fatal(err)
	}
	return command
}

func quoteAll(values []string) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = fmt.Sprintf("%q", value)
	}
	return out
}

func stringPtr(value string) *string { return &value }
