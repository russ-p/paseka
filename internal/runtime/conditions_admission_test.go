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
)

// waitForConditionStart blocks until the predicate has actually begun, so a
// kill cannot race the subprocess start.
func waitForConditionStart(t *testing.T, marker string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			return
		} else if !os.IsNotExist(err) {
			t.Fatalf("stat condition marker: %v", err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition did not start before deadline: %s", marker)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestConditionTraceKillCancelsPredicateAndNeverDispatches covers the kill that
// lands while the predicate is running: the in-flight context cancels the
// script and the reaction is dropped even when on_error would admit it.
func TestConditionTraceKillCancelsPredicateAndNeverDispatches(t *testing.T) {
	for _, onError := range []string{colony.ConditionOnErrorRun, colony.ConditionOnErrorSkip} {
		t.Run(onError, func(t *testing.T) {
			root := t.TempDir()
			marker := filepath.Join(root, "condition-started")
			script := fmt.Sprintf("#!/bin/sh\ntouch %q\nsleep 30\n", marker)
			writeConditionColony(t, root, map[string]string{
				"presenter": conditionBeeYAML("      on_error: " + onError + "\n"),
			}, map[string]string{conditionScriptPath: script})
			bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
				EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
				Dispatch:  colony.DispatchDirect,
				Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: onError},
			}}}}
			adapter := &recordingAdapter{}
			traceID := "trace-condition-kill-" + onError
			reactor, ledger := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})
			ev := conditionEvent(t, traceID, onError)

			done := make(chan error, 1)
			go func() { done <- reactor.ProcessEvent(context.Background(), ev) }()
			waitForConditionStart(t, marker)

			kill, err := protocol.NewEvent(traceID, "cli", 0, protocol.EventSignal, protocol.SystemKillPayload{
				Kind:   protocol.SignalSystemKill,
				Reason: "kill during condition",
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := reactor.ProcessEvent(context.Background(), kill); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("condition dispatch did not return after the trace kill")
			}

			if adapter.calls != 0 {
				t.Fatalf("dispatches = %d, want 0 after a trace kill regardless of on_error=%s", adapter.calls, onError)
			}
			snap, err := ledger.Snapshot(traceID)
			if err != nil {
				t.Fatal(err)
			}
			if !snap.Killed {
				t.Fatal("trace was not marked killed")
			}
			decision := conditionDecision(t, root, traceID)
			if decision.Verdict != "error" || !strings.Contains(decision.Error, "canceled") {
				t.Fatalf("decision = %+v, want a canceled error verdict", decision)
			}
		})
	}
}

// TestConditionDecisionWriteFailureAppliesOnError covers the record that cannot
// land: the predicate's verdict must not become a silent skip, so the declared
// on_error decides admission in both directions.
func TestConditionDecisionWriteFailureAppliesOnError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		onError   string
		script    string
		wantCalls int
	}{
		{name: "skip verdict flips to run", onError: colony.ConditionOnErrorRun, script: "#!/bin/sh\nexit 1\n", wantCalls: 1},
		{name: "run verdict flips to skip", onError: colony.ConditionOnErrorSkip, script: "#!/bin/sh\nexit 0\n", wantCalls: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeConditionColony(t, root, map[string]string{
				"presenter": conditionBeeYAML("      on_error: " + tc.onError + "\n"),
			}, map[string]string{conditionScriptPath: tc.script})
			bees := map[string]colony.Bee{"presenter": {Role: "presenter", Adapter: "cursor", Subscribes: []colony.SubscriptionRule{{
				EventRule: colony.EventRule{Type: "SIGNAL", Kind: "triage.tick"},
				Dispatch:  colony.DispatchDirect,
				Condition: &colony.Condition{Command: conditionCommand(t, "sh", "$CONFIG_ROOT/"+conditionScriptPath), OnError: tc.onError},
			}}}}
			adapter := &recordingAdapter{}
			traceID := "trace-condition-write-" + tc.onError
			reactor, _ := conditionReactor(t, root, bees, map[string]*recordingAdapter{"cursor": adapter})

			// A directory cannot be opened for append, so the predicate runs and
			// its verdict is known, but the durable decision record cannot land.
			conditions := runs.ConditionsRoot(root, traceID)
			if err := os.MkdirAll(conditions, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(conditions, runs.ConditionIndexFileName), 0o755); err != nil {
				t.Fatal(err)
			}

			if err := reactor.ProcessEvent(context.Background(), conditionEvent(t, traceID, tc.onError)); err != nil {
				t.Fatal(err)
			}
			if adapter.calls != tc.wantCalls {
				t.Fatalf("dispatches = %d, want %d when the decision record write fails and on_error=%s", adapter.calls, tc.wantCalls, tc.onError)
			}
		})
	}
}
