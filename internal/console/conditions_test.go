package console_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/console"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/sessions"
)

// writeConditionDecision seeds one durable admission decision so the endpoint
// reads the same store `paseka inspect conditions` projects.
func writeConditionDecision(t *testing.T, repo, traceID string) {
	t.Helper()
	decision := runs.ConditionDecision{
		SchemaVersion:  runs.ConditionSchemaVersion,
		EvaluationID:   "cond-skip-console",
		EvaluatedAt:    time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
		TraceID:        traceID,
		EventID:        "evt-proposal",
		EventType:      "MUTATION",
		EventKind:      "code.proposal.isolated",
		EventAgentID:   "agent-producer",
		Bee:            "presenter",
		RuleIndex:      2,
		Command:        []string{"sh", ".paseka/conditions/diff-large.sh"},
		CommandHash:    "sha256:abc123",
		ConfigRef:      "sha256:config",
		ConfigRevision: 4,
		Workspace:      "trace",
		TimeoutMs:      10000,
		ExitCode:       1,
		Verdict:        "skip",
		DurationMs:     42,
		StdoutTail:     "checked the diff",
		StderrTail:     "diff is 120 lines, below the threshold",
		OnError:        "run",
	}
	if _, err := runs.WriteConditionDecision(repo, decision, []byte("checked the diff\n"), []byte("diff is 120 lines, below the threshold\n")); err != nil {
		t.Fatal(err)
	}
}

func TestTraceConditionsAPIReadsTheInspectProjection(t *testing.T) {
	repo := initConsoleRepo(t)
	ctx := setupConsoleHome(t, repo)
	traceID := "trace-conditions-console"
	writeConditionDecision(t, repo, traceID)

	srv := console.NewServer(console.Options{
		Addr:     "127.0.0.1:0",
		Colony:   ctx,
		Sessions: sessions.NewManager(),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/traces/"+traceID+"/conditions", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("content type = %q", got)
	}

	var projection runs.ConditionDecisions
	if err := json.Unmarshal(rec.Body.Bytes(), &projection); err != nil {
		t.Fatalf("JSON: %v\n%s", err, rec.Body.String())
	}
	if projection.SchemaVersion != runs.ConditionProjectionSchemaVersion ||
		projection.TraceID != traceID ||
		projection.Coverage != runs.CoverageComplete ||
		projection.Summary.Total != 1 ||
		projection.Summary.Skip != 1 {
		t.Fatalf("projection = %+v", projection)
	}
	if len(projection.Decisions) != 1 {
		t.Fatalf("decisions = %d", len(projection.Decisions))
	}
	decision := projection.Decisions[0]
	if decision.Bee != "presenter" || decision.RuleIndex != 2 ||
		decision.Verdict != "skip" || decision.ExitCode != 1 ||
		decision.DurationMs != 42 || decision.EventKind != "code.proposal.isolated" ||
		decision.StderrTail != "diff is 120 lines, below the threshold" {
		t.Fatalf("decision lost documented fields: %+v", decision)
	}
}

func TestTraceConditionsAPIAbsentStoreIsEmptyAndReadsWithoutNATS(t *testing.T) {
	repo := initConsoleRepo(t)
	ctx := setupConsoleHome(t, repo)
	srv := console.NewServer(console.Options{
		Addr:     "127.0.0.1:0",
		Colony:   ctx,
		Sessions: sessions.NewManager(),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/traces/trace-no-conditions/conditions", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var projection runs.ConditionDecisions
	if err := json.Unmarshal(rec.Body.Bytes(), &projection); err != nil {
		t.Fatalf("JSON: %v\n%s", err, rec.Body.String())
	}
	if projection.Coverage != runs.CoverageAbsent || len(projection.Decisions) != 0 {
		t.Fatalf("projection = %+v", projection)
	}
}

func TestTraceConditionsAPIRejectsNonReads(t *testing.T) {
	repo := initConsoleRepo(t)
	ctx := setupConsoleHome(t, repo)
	srv := console.NewServer(console.Options{
		Addr:     "127.0.0.1:0",
		Colony:   ctx,
		Sessions: sessions.NewManager(),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/traces/trace-conditions/conditions", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}
