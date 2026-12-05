package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/runs"
)

func writeConditionDecisionFixture(t *testing.T, root, traceID, evaluationID, verdict string, exitCode int, duration time.Duration, at time.Time) {
	t.Helper()
	stdout := "stdout " + evaluationID
	stderr := "stderr " + evaluationID
	decision := runs.ConditionDecision{
		SchemaVersion:  runs.ConditionSchemaVersion,
		EvaluationID:   evaluationID,
		EvaluatedAt:    at,
		TraceID:        traceID,
		EventID:        "evt-" + evaluationID,
		EventType:      "MUTATION",
		EventKind:      "code.proposal.isolated",
		EventAgentID:   "agent-producer",
		Bee:            "presenter",
		RuleIndex:      2,
		Command:        []string{"sh", "-c", "exit 0"},
		CommandHash:    "hash-" + evaluationID,
		ConfigRef:      "snap-1",
		ConfigRevision: 4,
		Workspace:      "trace",
		TimeoutMs:      10000,
		ExitCode:       exitCode,
		Verdict:        verdict,
		DurationMs:     duration.Milliseconds(),
		StdoutTail:     stdout,
		StderrTail:     stderr,
		OnError:        "run",
	}
	if _, err := runs.WriteConditionDecision(root, decision, []byte(stdout+"\n"), []byte(stderr+"\n")); err != nil {
		t.Fatal(err)
	}
}

func TestInspectConditionsCLI(t *testing.T) {
	repo := initInspectFixtureRepo(t)
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-run", "run", 0, 12*time.Millisecond, base)
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-skip", "skip", 1, 4*time.Millisecond, base.Add(time.Second))
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-error", "error", 2, 7*time.Millisecond, base.Add(2*time.Second))

	out := runInspectConditions(t, repo, "--trace", "trace-cli")
	for _, want := range []string{
		"Trace: trace-cli\n",
		"  decisions: 3 (run 1, skip 1, error 1)\n",
		"  duration: total 23ms, average 7.7ms, max 12ms\n",
		"  coverage: complete\n",
		"  decision: cond-run\n",
		"    verdict: run (exit 0, duration 12ms, timeout 10000ms)\n",
		"    event: MUTATION code.proposal.isolated id=evt-cond-run agent=agent-producer\n",
		"    bee: presenter rule: 2\n",
		"    command: sh -c exit 0 (hash hash-cond-run)\n",
		"    config: snap-1 revision 4\n",
		"    workspace: trace\n",
		"    onError: run\n",
		"    stdout:\n      stdout cond-run\n",
		"    stderr:\n      stderr cond-run\n",
		"  decision: cond-skip\n",
		"    verdict: skip (exit 1, duration 4ms, timeout 10000ms)\n",
		"  decision: cond-error\n",
		"    verdict: error (exit 2, duration 7ms, timeout 10000ms)\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestInspectConditionsJSONCarriesProjection(t *testing.T) {
	repo := initInspectFixtureRepo(t)
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-run", "run", 0, 12*time.Millisecond, base)
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-skip", "skip", 1, 4*time.Millisecond, base.Add(time.Second))
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-error", "error", 2, 7*time.Millisecond, base.Add(2*time.Second))

	out := runInspectConditions(t, repo, "--trace", "trace-cli", "--json")
	var projection runs.ConditionDecisions
	if err := json.Unmarshal([]byte(out), &projection); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if projection.SchemaVersion != runs.ConditionProjectionSchemaVersion ||
		projection.Summary.Total != 3 || projection.Summary.Run != 1 ||
		projection.Summary.Skip != 1 || projection.Summary.Error != 1 ||
		projection.Coverage != runs.CoverageComplete {
		t.Fatalf("projection = %+v", projection)
	}
	var skip runs.ConditionDecision
	for _, decision := range projection.Decisions {
		if decision.EvaluationID == "cond-skip" {
			skip = decision
		}
	}
	if skip.Verdict != "skip" || skip.ExitCode != 1 || skip.OnError != "run" ||
		skip.CommandHash != "hash-cond-skip" || skip.ConfigRevision != 4 ||
		skip.Workspace != "trace" || skip.StderrTail != "stderr cond-skip" {
		t.Fatalf("JSON decision lost documented fields: %+v", skip)
	}
}

func TestInspectConditionsToleratesDamagedRecords(t *testing.T) {
	repo := initInspectFixtureRepo(t)
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-good", "run", 0, 9*time.Millisecond, base)
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-fallback", "skip", 1, 3*time.Millisecond, base.Add(time.Second))

	decisionPath := filepath.Join(runs.ConditionEvaluationDir(repo, "trace-cli", "cond-fallback"), runs.ConditionDecisionFileName)
	if err := os.Remove(decisionPath); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(runs.ConditionsRoot(repo, "trace-cli"), runs.ConditionIndexFileName)
	index, err := os.OpenFile(indexPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := index.WriteString("{broken\n"); err != nil {
		t.Fatal(err)
	}
	if err := index.Close(); err != nil {
		t.Fatal(err)
	}

	out := runInspectConditions(t, repo, "--trace", "trace-cli")
	for _, want := range []string{
		"  decisions: 2 (run 1, skip 1, error 0)\n",
		"  coverage: partial\n",
		"  decision: cond-good\n",
		"  decision: cond-fallback\n",
		"    verdict: skip (exit 1, duration 3ms, timeout 10000ms)\n",
		"  warnings:\n",
		"[conditions/missing]",
		"[conditions/unreadable]",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}

	jsonOut := runInspectConditions(t, repo, "--trace", "trace-cli", "--json")
	var projection runs.ConditionDecisions
	if err := json.Unmarshal([]byte(jsonOut), &projection); err != nil {
		t.Fatalf("JSON: %v\n%s", err, jsonOut)
	}
	if projection.Coverage != runs.CoveragePartial || len(projection.Warnings) == 0 {
		t.Fatalf("JSON projection = %+v", projection)
	}
}

func TestInspectConditionsAbsentStoreIsEmpty(t *testing.T) {
	repo := initInspectFixtureRepo(t)
	out := runInspectConditions(t, repo, "--trace", "trace-no-conditions")
	for _, want := range []string{
		"Trace: trace-no-conditions\n",
		"  decisions: 0 (run 0, skip 0, error 0)\n",
		"  coverage: absent\n",
		"  (no condition decisions recorded)\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func runInspectConditions(t *testing.T, repo string, args ...string) string {
	t.Helper()
	root := newRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"inspect", "conditions", "-C", repo}, args...))
	if err := root.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, out.String())
	}
	return out.String()
}
