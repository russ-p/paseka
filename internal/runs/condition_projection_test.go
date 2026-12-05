package runs_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/runs"
)

var conditionProjectionBase = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func writeProjectionDecision(t *testing.T, root, traceID, evaluationID, verdict string, exitCode int, durationMs int64, at time.Time) {
	t.Helper()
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
		Command:        []string{"sh", "-c", "exit " + strconv.Itoa(exitCode)},
		CommandHash:    "hash-" + evaluationID,
		ConfigRef:      "snap-1",
		ConfigRevision: 4,
		Workspace:      "trace",
		TimeoutMs:      10000,
		ExitCode:       exitCode,
		Verdict:        verdict,
		DurationMs:     durationMs,
		StdoutTail:     "stdout " + evaluationID,
		StderrTail:     "stderr " + evaluationID,
		OnError:        "run",
	}
	if _, err := runs.WriteConditionDecision(root, decision,
		[]byte(decision.StdoutTail+"\n"), []byte(decision.StderrTail+"\n")); err != nil {
		t.Fatal(err)
	}
}

func TestBuildConditionDecisionsProjectsEveryVerdict(t *testing.T) {
	root := t.TempDir()
	traceID := "trace-conditions"
	writeProjectionDecision(t, root, traceID, "cond-run", "run", 0, 12, conditionProjectionBase)
	writeProjectionDecision(t, root, traceID, "cond-skip", "skip", 1, 4, conditionProjectionBase.Add(time.Second))
	writeProjectionDecision(t, root, traceID, "cond-error", "error", 2, 7, conditionProjectionBase.Add(2*time.Second))

	p, err := runs.BuildConditionDecisions(root, traceID, conditionProjectionBase.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if p.SchemaVersion != runs.ConditionProjectionSchemaVersion || p.TraceID != traceID {
		t.Fatalf("projection identity = %+v", p)
	}
	if p.Coverage != runs.CoverageComplete || len(p.Warnings) != 0 {
		t.Fatalf("coverage/warnings = %s/%v", p.Coverage, p.Warnings)
	}
	if len(p.Decisions) != 3 {
		t.Fatalf("decisions = %d, want 3", len(p.Decisions))
	}
	summary := p.Summary
	if summary.Total != 3 || summary.Run != 1 || summary.Skip != 1 || summary.Error != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.DurationMs != 23 || summary.MinDurationMs != 4 || summary.MaxDurationMs != 12 ||
		summary.AverageDurationMs != 23.0/3.0 {
		t.Fatalf("duration summary = %+v", summary)
	}
	if summary.Pattern != "" {
		t.Fatalf("mixed verdicts produced pattern %q", summary.Pattern)
	}

	skip := findProjectionDecision(t, p, "cond-skip")
	if skip.Verdict != "skip" || skip.ExitCode != 1 || skip.OnError != "run" ||
		skip.EventID != "evt-cond-skip" || skip.EventType != "MUTATION" ||
		skip.EventKind != "code.proposal.isolated" || skip.Bee != "presenter" ||
		skip.RuleIndex != 2 || skip.CommandHash != "hash-cond-skip" ||
		skip.ConfigRef != "snap-1" || skip.ConfigRevision != 4 ||
		skip.Workspace != "trace" || skip.TimeoutMs != 10000 ||
		skip.DurationMs != 4 || skip.StderrTail != "stderr cond-skip" {
		t.Fatalf("skip decision lost fields: %+v", skip)
	}
}

func TestBuildConditionDecisionsNamesConstantPatterns(t *testing.T) {
	for _, test := range []struct {
		name    string
		verdict string
		want    string
	}{
		{name: "all skip", verdict: "skip", want: runs.ConditionPatternAllSkip},
		{name: "all error", verdict: "error", want: runs.ConditionPatternAllError},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			traceID := "trace-" + strings.ReplaceAll(test.name, " ", "-")
			writeProjectionDecision(t, root, traceID, "cond-1", test.verdict, 1, 5, conditionProjectionBase)
			writeProjectionDecision(t, root, traceID, "cond-2", test.verdict, 1, 7, conditionProjectionBase.Add(time.Second))

			p, err := runs.BuildConditionDecisions(root, traceID, conditionProjectionBase.Add(time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			if p.Summary.Pattern != test.want {
				t.Fatalf("pattern = %q, want %q", p.Summary.Pattern, test.want)
			}
		})
	}
}

func TestBuildConditionDecisionsToleratesMissingAndCorruptRecords(t *testing.T) {
	root := t.TempDir()
	traceID := "trace-damaged"
	writeProjectionDecision(t, root, traceID, "cond-run", "run", 0, 9, conditionProjectionBase)
	writeProjectionDecision(t, root, traceID, "cond-skip", "skip", 1, 3, conditionProjectionBase.Add(time.Second))
	writeProjectionDecision(t, root, traceID, "cond-error", "error", 2, 6, conditionProjectionBase.Add(2*time.Second))

	if err := os.Remove(filepath.Join(runs.ConditionEvaluationDir(root, traceID, "cond-skip"), runs.ConditionDecisionFileName)); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(runs.ConditionsRoot(root, traceID), runs.ConditionIndexFileName)
	index, err := os.OpenFile(indexPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := index.WriteString("{not json\n"); err != nil {
		t.Fatal(err)
	}
	if err := index.Close(); err != nil {
		t.Fatal(err)
	}

	p, err := runs.BuildConditionDecisions(root, traceID, conditionProjectionBase.Add(time.Hour))
	if err != nil {
		t.Fatalf("a damaged store must not fail the read: %v", err)
	}
	if len(p.Decisions) != 3 || p.Summary.Total != 3 || p.Summary.Skip != 1 {
		t.Fatalf("valid decisions were hidden: %+v", p.Summary)
	}
	if p.Coverage != runs.CoveragePartial {
		t.Fatalf("coverage = %q, want partial", p.Coverage)
	}
	if !hasProjectionWarning(p.Warnings, runs.WarningMissing) ||
		!hasProjectionWarning(p.Warnings, runs.WarningUnreadable) {
		t.Fatalf("warnings = %+v, want missing and unreadable", p.Warnings)
	}
	fallback := findProjectionDecision(t, p, "cond-skip")
	if fallback.Verdict != "skip" || fallback.ExitCode != 1 {
		t.Fatalf("index fallback lost the verdict: %+v", fallback)
	}
	run := findProjectionDecision(t, p, "cond-run")
	if run.StdoutTail != "stdout cond-run" {
		t.Fatalf("valid decision lost its record: %+v", run)
	}
}

func TestBuildConditionDecisionsToleratesCorruptDecisionRecord(t *testing.T) {
	root := t.TempDir()
	traceID := "trace-corrupt-record"
	writeProjectionDecision(t, root, traceID, "cond-broken", "error", 2, 6, conditionProjectionBase)
	writeProjectionDecision(t, root, traceID, "cond-good", "run", 0, 9, conditionProjectionBase.Add(time.Second))

	decisionPath := filepath.Join(runs.ConditionEvaluationDir(root, traceID, "cond-broken"), runs.ConditionDecisionFileName)
	if err := os.WriteFile(decisionPath, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := runs.BuildConditionDecisions(root, traceID, conditionProjectionBase.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Decisions) != 2 || p.Summary.Error != 1 || p.Summary.Run != 1 {
		t.Fatalf("valid decisions were hidden: %+v", p.Summary)
	}
	if !hasProjectionWarning(p.Warnings, runs.WarningUnreadable) {
		t.Fatalf("warnings = %+v, want unreadable", p.Warnings)
	}
	broken := findProjectionDecision(t, p, "cond-broken")
	if broken.Verdict != "error" || broken.ExitCode != 2 {
		t.Fatalf("index fallback lost the verdict: %+v", broken)
	}
}

func TestBuildConditionDecisionsReadsRecordsWithoutIndex(t *testing.T) {
	root := t.TempDir()
	traceID := "trace-no-index"
	writeProjectionDecision(t, root, traceID, "cond-1", "run", 0, 9, conditionProjectionBase)
	writeProjectionDecision(t, root, traceID, "cond-2", "skip", 1, 3, conditionProjectionBase.Add(time.Second))
	if err := os.Remove(filepath.Join(runs.ConditionsRoot(root, traceID), runs.ConditionIndexFileName)); err != nil {
		t.Fatal(err)
	}

	p, err := runs.BuildConditionDecisions(root, traceID, conditionProjectionBase.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Decisions) != 2 || p.Summary.Total != 2 {
		t.Fatalf("evaluation records were not read: %+v", p.Summary)
	}
	if p.Coverage != runs.CoveragePartial || !hasProjectionWarning(p.Warnings, runs.WarningMissing) {
		t.Fatalf("coverage/warnings = %s/%v", p.Coverage, p.Warnings)
	}
}

func TestBuildConditionDecisionsAbsentStoreIsOrdinary(t *testing.T) {
	root := t.TempDir()
	p, err := runs.BuildConditionDecisions(root, "trace-no-conditions", conditionProjectionBase)
	if err != nil {
		t.Fatal(err)
	}
	if p.Coverage != runs.CoverageAbsent || len(p.Decisions) != 0 || len(p.Warnings) != 0 {
		t.Fatalf("absent store projection = %+v", p)
	}
	if p.Decisions == nil || p.Warnings == nil {
		t.Fatal("absent projection must carry empty arrays, not null")
	}
}

func TestBuildTrailMetricsReusesConditionProjection(t *testing.T) {
	root := t.TempDir()
	traceID := "trace-metrics-conditions"
	writeProjectionDecision(t, root, traceID, "cond-1", "skip", 1, 3, conditionProjectionBase)
	writeProjectionDecision(t, root, traceID, "cond-2", "skip", 1, 5, conditionProjectionBase.Add(time.Second))

	projection, err := runs.BuildConditionDecisions(root, traceID, conditionProjectionBase.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	metrics, err := runs.BuildTrailMetrics(root, traceID, conditionProjectionBase.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if metrics.Conditions != projection.Summary {
		t.Fatalf("metrics summary = %+v, projection summary = %+v", metrics.Conditions, projection.Summary)
	}
	if metrics.Coverage.Conditions != projection.Coverage {
		t.Fatalf("metrics coverage = %q, projection coverage = %q",
			metrics.Coverage.Conditions, projection.Coverage)
	}
	if metrics.Conditions.Pattern != runs.ConditionPatternAllSkip {
		t.Fatalf("metrics pattern = %q", metrics.Conditions.Pattern)
	}
}

func findProjectionDecision(t *testing.T, p runs.ConditionDecisions, evaluationID string) runs.ConditionDecision {
	t.Helper()
	for _, decision := range p.Decisions {
		if decision.EvaluationID == evaluationID {
			return decision
		}
	}
	t.Fatalf("decision %s not found in %+v", evaluationID, p.Decisions)
	return runs.ConditionDecision{}
}

func hasProjectionWarning(warnings []runs.MetricsWarning, kind string) bool {
	for _, warning := range warnings {
		if warning.Group == runs.ConditionWarningGroup && warning.Kind == kind {
			return true
		}
	}
	return false
}
