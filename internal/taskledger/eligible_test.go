package taskledger_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/taskledger"
)

func TestFirstEligiblePlanned(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-c": {TaskID: "task-c", Status: protocol.TaskStatusPlanned},
			"task-a": {TaskID: "task-a", Status: protocol.TaskStatusPlanned},
			"task-b": {TaskID: "task-b", Status: protocol.TaskStatusPlanned},
		},
	}
	first, ok := taskledger.FirstEligiblePlanned(trace)
	if !ok || first.TaskID != "task-a" {
		t.Fatalf("first = %+v, ok = %v", first, ok)
	}
}

func TestEligiblePlannedIsFIFOByCreatedAt(t *testing.T) {
	base := time.Date(2026, 7, 7, 6, 0, 0, 0, time.UTC)
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-a": {TaskID: "task-a", Status: protocol.TaskStatusPlanned, CreatedAt: base.Add(2 * time.Minute)},
			"task-b": {TaskID: "task-b", Status: protocol.TaskStatusPlanned, CreatedAt: base},
			"task-c": {TaskID: "task-c", Status: protocol.TaskStatusPlanned, CreatedAt: base.Add(time.Minute)},
		},
	}
	eligible := taskledger.EligiblePlanned(trace)
	if len(eligible) != 3 {
		t.Fatalf("eligible = %+v", eligible)
	}
	want := []string{"task-b", "task-c", "task-a"}
	for i, id := range want {
		if eligible[i].TaskID != id {
			t.Fatalf("order = %v, want %v", ids(eligible), want)
		}
	}
}

func TestEligiblePlannedPutsUnstampedTasksLast(t *testing.T) {
	base := time.Date(2026, 7, 7, 6, 0, 0, 0, time.UTC)
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			// Unstamped, and lexicographically first: it must still go last.
			"task-a": {TaskID: "task-a", Status: protocol.TaskStatusPlanned},
			"task-b": {TaskID: "task-b", Status: protocol.TaskStatusPlanned, CreatedAt: base.Add(time.Minute)},
			"task-c": {TaskID: "task-c", Status: protocol.TaskStatusPlanned, CreatedAt: base},
		},
	}
	eligible := taskledger.EligiblePlanned(trace)
	if len(eligible) != 3 {
		t.Fatalf("eligible = %+v", eligible)
	}
	want := []string{"task-c", "task-b", "task-a"}
	for i, id := range want {
		if eligible[i].TaskID != id {
			t.Fatalf("order = %v, want %v", ids(eligible), want)
		}
	}
}

func TestEligiblePlannedTiesOnSameCreatedAtFallBackToTaskID(t *testing.T) {
	at := time.Date(2026, 7, 7, 6, 0, 0, 0, time.UTC)
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-b": {TaskID: "task-b", Status: protocol.TaskStatusPlanned, CreatedAt: at},
			"task-a": {TaskID: "task-a", Status: protocol.TaskStatusPlanned, CreatedAt: at},
		},
	}
	first, ok := taskledger.FirstEligiblePlanned(trace)
	if !ok || first.TaskID != "task-a" {
		t.Fatalf("first = %+v, ok = %v", first, ok)
	}
}

func ids(tasks []taskledger.TaskSnapshot) []string {
	out := make([]string, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, task.TaskID)
	}
	return out
}

func TestPromoteFirstEligibleSkipsWhenReadyExists(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-a": {TaskID: "task-a", Status: protocol.TaskStatusReady},
			"task-b": {TaskID: "task-b", Status: protocol.TaskStatusPlanned},
		},
	}
	_, _, ok := taskledger.PromoteFirstEligible(trace, trace.Tasks["task-a"].UpdatedAt)
	if ok {
		t.Fatal("expected no promotion when a task is already ready")
	}
}

func TestEligiblePlanned(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-1": {TaskID: "task-1", Status: protocol.TaskStatusCompleted},
			"task-2": {TaskID: "task-2", Status: protocol.TaskStatusPlanned, DependsOn: []string{"task-1"}},
			"task-3": {TaskID: "task-3", Status: protocol.TaskStatusPlanned, DependsOn: []string{"task-2"}},
		},
	}
	eligible := taskledger.EligiblePlanned(trace)
	if len(eligible) != 1 || eligible[0].TaskID != "task-2" {
		t.Fatalf("eligible = %+v", eligible)
	}
}

func TestEligiblePlannedClosingWaitsForWork(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-1":    {TaskID: "task-1", Status: protocol.TaskStatusPlanned},
			"closing-1": {TaskID: "closing-1", Phase: protocol.TaskPhaseClosing, Status: protocol.TaskStatusPlanned},
		},
	}
	if got := taskledger.EligiblePlanned(trace); len(got) != 1 || got[0].TaskID != "task-1" {
		t.Fatalf("eligible = %v, want only unfinished work", ids(got))
	}

	trace.Tasks["task-1"] = taskledger.TaskSnapshot{TaskID: "task-1", Status: protocol.TaskStatusCompleted}
	if got := taskledger.EligiblePlanned(trace); len(got) != 1 || got[0].TaskID != "closing-1" {
		t.Fatalf("eligible = %v, want the closing round", ids(got))
	}
}

func TestEligiblePlannedClosingWaitsForFollowUpWork(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-1":    {TaskID: "task-1", Status: protocol.TaskStatusCompleted},
			"closing-1": {TaskID: "closing-1", Phase: protocol.TaskPhaseClosing, Status: protocol.TaskStatusCompleted},
			"fix-1":     {TaskID: "fix-1", Status: protocol.TaskStatusPlanned, DependsOn: []string{"closing-1"}},
			"closing-2": {TaskID: "closing-2", Phase: protocol.TaskPhaseClosing, Status: protocol.TaskStatusPlanned},
		},
	}
	// The first closing round filed follow-up work: no second round may start
	// underneath it.
	if got := taskledger.EligiblePlanned(trace); len(got) != 1 || got[0].TaskID != "fix-1" {
		t.Fatalf("eligible = %v, want only the follow-up work", ids(got))
	}

	trace.Tasks["fix-1"] = taskledger.TaskSnapshot{TaskID: "fix-1", Status: protocol.TaskStatusCompleted, DependsOn: []string{"closing-1"}}
	if got := taskledger.EligiblePlanned(trace); len(got) != 1 || got[0].TaskID != "closing-2" {
		t.Fatalf("eligible = %v, want the second closing round", ids(got))
	}
}

func TestCanStart(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-1": {TaskID: "task-1", Status: protocol.TaskStatusCompleted},
			"task-2": {TaskID: "task-2", Status: protocol.TaskStatusPlanned, DependsOn: []string{"task-1"}},
			"task-3": {TaskID: "task-3", Status: protocol.TaskStatusPlanned, DependsOn: []string{"task-2"}},
		},
	}
	if _, err := taskledger.CanStart(trace, "task-2"); err != nil {
		t.Fatalf("task-2 should be startable: %v", err)
	}
	if _, err := taskledger.CanStart(trace, "task-3"); err != taskledger.ErrDependenciesIncomplete {
		t.Fatalf("task-3 err = %v", err)
	}
}

// Close is for work that has not started. Every other status has its own
// outcome, and the guard names the status it refused so an operator is not left
// guessing which lifecycle word blocked the verb.
func TestCanClose(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"planned":        {TaskID: "planned", Status: protocol.TaskStatusPlanned},
			"ready":          {TaskID: "ready", Status: protocol.TaskStatusReady},
			"running":        {TaskID: "running", Status: protocol.TaskStatusRunning},
			"waiting_review": {TaskID: "waiting_review", Status: protocol.TaskStatusWaitingReview},
			"completed":      {TaskID: "completed", Status: protocol.TaskStatusCompleted},
			"failed":         {TaskID: "failed", Status: protocol.TaskStatusFailed},
			"blocked":        {TaskID: "blocked", Status: protocol.TaskStatusBlocked},
			"cancelled":      {TaskID: "cancelled", Status: protocol.TaskStatusCancelled},
			"skipped":        {TaskID: "skipped", Status: protocol.TaskStatusSkipped},
		},
	}
	for _, id := range []string{"planned", "ready"} {
		if _, err := taskledger.CanClose(trace, id); err != nil {
			t.Errorf("CanClose(%q) = %v, want closeable", id, err)
		}
	}
	for _, id := range []string{"running", "waiting_review", "completed", "failed", "blocked", "cancelled", "skipped"} {
		task, err := taskledger.CanClose(trace, id)
		if err == nil || !errors.Is(err, taskledger.ErrTaskNotClosable) {
			t.Errorf("CanClose(%q) err = %v, want ErrTaskNotClosable", id, err)
			continue
		}
		if !strings.Contains(err.Error(), string(task.Status)) {
			t.Errorf("CanClose(%q) error %q does not name status %q", id, err, task.Status)
		}
	}
	if _, err := taskledger.CanClose(trace, "missing"); !errors.Is(err, taskledger.ErrTaskNotFound) {
		t.Fatalf("missing task err = %v, want ErrTaskNotFound", err)
	}
}
