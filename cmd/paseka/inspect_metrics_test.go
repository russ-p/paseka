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

func TestInspectMetricsCLI(t *testing.T) {
	repo := initInspectFixtureRepo(t)

	out := runInspectMetrics(t, repo, "--trace", "trace-cli")
	for _, want := range []string{
		"Trace: trace-cli\n",
		"  observedAt: ",
		"  class: ",
		"  cue: ",
		"  forkOf: ",
		"  configuration: ",
		"  work: ",
		"stage work",
		"  honey: ",
		"  tokens: ",
		"  runs: 1",
		"  by purpose ",
		"    work: ",
		"  active: ",
		"  wall: ",
		"  verification failed: ",
		"  gate rejections: ",
		"  review notes: ",
		"  human feedback: ",
		"  coverage: ",
		"  warnings:",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestInspectMetricsJSONAndWriteAgree(t *testing.T) {
	repo := initInspectFixtureRepo(t)

	out := runInspectMetrics(t, repo, "--trace", "trace-cli", "--json", "--write")
	var printed runs.TrailMetrics
	if err := json.Unmarshal([]byte(out), &printed); err != nil {
		t.Fatalf("printed JSON: %v\n%s", err, out)
	}
	data, err := os.ReadFile(runs.TrailMetricsPath(repo, "trace-cli"))
	if err != nil {
		t.Fatalf("--write did not persist metrics.json: %v", err)
	}
	var persisted runs.TrailMetrics
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("persisted JSON: %v\n%s", err, data)
	}
	if !persisted.ObservedAt.Equal(printed.ObservedAt) || persisted.TraceID != printed.TraceID ||
		persisted.Runs.Retained != printed.Runs.Retained {
		t.Fatalf("printed and persisted projections disagree:\nprinted   %+v\npersisted %+v", printed, persisted)
	}

	if err := os.Remove(runs.TrailMetricsPath(repo, "trace-cli")); err != nil {
		t.Fatal(err)
	}
	runInspectMetrics(t, repo, "--trace", "trace-cli", "--json")
	if _, err := os.Stat(runs.TrailMetricsPath(repo, "trace-cli")); !os.IsNotExist(err) {
		t.Fatalf("a default read changed the trail: metrics.json exists (err = %v)", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".paseka", "runs", "trace-cli", "trail-events.ndjson")); !os.IsNotExist(err) {
		t.Fatalf("a default read published a trail event (err = %v)", err)
	}
}

func TestInspectMetricsMissingTrailIsError(t *testing.T) {
	repo := initInspectFixtureRepo(t)

	root := newRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"inspect", "metrics", "-C", repo, "--trace", "trace-absent"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "trail not found") {
		t.Fatalf("err = %v, want a missing-trail error\n%s", err, out.String())
	}
}

func TestInspectMetricsCountsConditionDecisions(t *testing.T) {
	repo := initInspectFixtureRepo(t)
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-run-1", "run", 0, 10*time.Millisecond, base)
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-run-2", "run", 0, 20*time.Millisecond, base.Add(time.Second))
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-skip", "skip", 1, 5*time.Millisecond, base.Add(2*time.Second))
	writeConditionDecisionFixture(t, repo, "trace-cli", "cond-error", "error", 2, 5*time.Millisecond, base.Add(3*time.Second))

	out := runInspectMetrics(t, repo, "--trace", "trace-cli", "--json")
	var printed runs.TrailMetrics
	if err := json.Unmarshal([]byte(out), &printed); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	projection, err := runs.BuildConditionDecisions(repo, "trace-cli", base)
	if err != nil {
		t.Fatal(err)
	}
	if printed.Conditions != projection.Summary {
		t.Fatalf("metrics summary = %+v, projection summary = %+v",
			printed.Conditions, projection.Summary)
	}
	if printed.Conditions.Total != 4 || printed.Conditions.Run != 2 ||
		printed.Conditions.Skip != 1 || printed.Conditions.Error != 1 {
		t.Fatalf("condition counts = %+v", printed.Conditions)
	}
	if printed.Conditions.DurationMs != 40 || printed.Conditions.AverageDurationMs != 10 ||
		printed.Conditions.MinDurationMs != 5 || printed.Conditions.MaxDurationMs != 20 {
		t.Fatalf("condition durations = %+v", printed.Conditions)
	}
	if printed.Coverage.Conditions != runs.CoverageComplete {
		t.Fatalf("conditions coverage = %q", printed.Coverage.Conditions)
	}

	plain := runInspectMetrics(t, repo, "--trace", "trace-cli")
	for _, want := range []string{
		"  conditions: evaluations 4 (run 2, skip 1, error 1), duration total 40ms, average 10.0ms, max 20ms (coverage complete)\n",
		"conditions complete",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("output missing %q:\n%s", want, plain)
		}
	}
}

func TestInspectMetricsMakesConstantConditionPatternVisible(t *testing.T) {
	for _, test := range []struct {
		name    string
		verdict string
		exit    int
		pattern string
		note    string
	}{
		{name: "all skip", verdict: "skip", exit: 1, pattern: runs.ConditionPatternAllSkip,
			note: "pattern all-skip — every evaluation skipped; the rule currently admits nothing"},
		{name: "all error", verdict: "error", exit: 2, pattern: runs.ConditionPatternAllError,
			note: "pattern all-error — every evaluation errored; the predicate is broken"},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := initInspectFixtureRepo(t)
			base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
			writeConditionDecisionFixture(t, repo, "trace-cli", "cond-1", test.verdict, test.exit, 5*time.Millisecond, base)
			writeConditionDecisionFixture(t, repo, "trace-cli", "cond-2", test.verdict, test.exit, 7*time.Millisecond, base.Add(time.Second))

			out := runInspectMetrics(t, repo, "--trace", "trace-cli", "--json")
			var printed runs.TrailMetrics
			if err := json.Unmarshal([]byte(out), &printed); err != nil {
				t.Fatalf("JSON: %v\n%s", err, out)
			}
			if printed.Conditions.Pattern != test.pattern {
				t.Fatalf("pattern = %q, want %q", printed.Conditions.Pattern, test.pattern)
			}

			plain := runInspectMetrics(t, repo, "--trace", "trace-cli")
			if !strings.Contains(plain, test.note) {
				t.Fatalf("output missing %q:\n%s", test.note, plain)
			}
		})
	}
}

func runInspectMetrics(t *testing.T, repo string, args ...string) string {
	t.Helper()
	root := newRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"inspect", "metrics", "-C", repo}, args...))
	if err := root.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, out.String())
	}
	return out.String()
}
