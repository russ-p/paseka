package taskledger_test

import (
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/taskledger"
)

func TestActivePendingDispatchesUseCreationOrder(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		PendingDispatches: []taskledger.PendingDispatch{
			{ID: "later", Status: taskledger.PendingDispatchPending, CreatedAt: time.Unix(2, 0)},
			{ID: "consumed", Status: taskledger.PendingDispatchConsumed, CreatedAt: time.Unix(0, 0)},
			{ID: "first", Status: taskledger.PendingDispatchPending, CreatedAt: time.Unix(1, 0)},
			{ID: "first-tie", Status: taskledger.PendingDispatchPending, CreatedAt: time.Unix(1, 0)},
		},
	}
	got := taskledger.ActivePendingDispatches(trace)
	want := []string{"first", "first-tie", "later"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("pending[%d] = %q, want %q", i, got[i].ID, want[i])
		}
	}
}

func TestDeferPendingDispatchDedupesActiveEntry(t *testing.T) {
	trace := taskledger.TraceSnapshot{}
	trace, added := taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{ID: "same"})
	if !added {
		t.Fatal("expected first deferral to add")
	}
	trace, added = taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{ID: "same"})
	if added {
		t.Fatal("expected active duplicate to be ignored")
	}
	trace, changed := taskledger.ResolvePendingDispatch(trace, "same", taskledger.PendingDispatchConsumed)
	if !changed {
		t.Fatal("expected resolve to change status")
	}
	_, added = taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{ID: "same"})
	if !added {
		t.Fatal("expected a new deferral after the prior entry was consumed")
	}
}

// A reaction can be deferred again after an earlier entry was consumed, so two
// entries can share the dispatch key. The active one is the one to close: a
// stale replay must not resolve the consumed entry and leave runnable work.
func TestResolvePendingDispatchTargetsActiveDuplicate(t *testing.T) {
	trace := taskledger.TraceSnapshot{}
	trace, _ = taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{ID: "same"})
	trace, _ = taskledger.ResolvePendingDispatch(trace, "same", taskledger.PendingDispatchConsumed)
	trace, added := taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{ID: "same"})
	if !added {
		t.Fatal("expected the second deferral to append")
	}

	trace, changed := taskledger.ResolvePendingDispatch(trace, "same", taskledger.PendingDispatchConsumed)
	if !changed {
		t.Fatal("expected resolve to close the active duplicate")
	}
	for i, item := range trace.PendingDispatches {
		if item.Status != taskledger.PendingDispatchConsumed {
			t.Fatalf("entry[%d] status = %q, want consumed", i, item.Status)
		}
	}
	if active := taskledger.ActivePendingDispatches(trace); len(active) != 0 {
		t.Fatalf("active pending = %+v, want none", active)
	}
}

// A closed entry is final evidence. A late missing-source diagnostic must not
// overwrite a consumed or abandoned outcome.
func TestMarkPendingDispatchUnresolvedLeavesClosedEntries(t *testing.T) {
	trace := taskledger.TraceSnapshot{}
	trace, _ = taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{ID: "closed"})
	trace, _ = taskledger.ResolvePendingDispatch(trace, "closed", taskledger.PendingDispatchConsumed)

	trace, changed := taskledger.MarkPendingDispatchUnresolved(trace, "closed", "source event missing")
	if changed {
		t.Fatal("a late diagnostic must not reopen or rewrite a closed entry")
	}
	if got := trace.PendingDispatches[0].Status; got != taskledger.PendingDispatchConsumed {
		t.Fatalf("status = %q, want consumed", got)
	}
	if trace.PendingDispatches[0].Diagnostic != "" {
		t.Fatalf("diagnostic = %q, want none on a consumed entry", trace.PendingDispatches[0].Diagnostic)
	}

	// The active duplicate is still the entry the diagnostic belongs to.
	trace, _ = taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{ID: "closed"})
	trace, changed = taskledger.MarkPendingDispatchUnresolved(trace, "closed", "source event missing")
	if !changed {
		t.Fatal("expected the active duplicate to become unresolved")
	}
	if got := trace.PendingDispatches[0].Status; got != taskledger.PendingDispatchConsumed {
		t.Fatalf("closed entry status = %q, want consumed", got)
	}
	if got := trace.PendingDispatches[1].Status; got != taskledger.PendingDispatchUnresolved {
		t.Fatalf("active entry status = %q, want unresolved", got)
	}
}

// Task entries dedupe on task:<taskId>:<bee> while active. Re-deferring the
// same task reaction must keep the first source event identity: it is the
// attempt dispatch marker a later resume uses, and the newer kick is not a new
// attempt.
func TestDeferTaskPendingDispatchKeepsFirstSourceEventIdentity(t *testing.T) {
	trace := taskledger.TraceSnapshot{}
	first := taskledger.PendingDispatch{
		ID:            "task:task-1:builder",
		Kind:          taskledger.PendingDispatchTask,
		TaskID:        "task-1",
		Bee:           "builder",
		SourceEventID: "event-first",
		Status:        taskledger.PendingDispatchPending,
	}
	trace, added := taskledger.DeferPendingDispatch(trace, first)
	if !added {
		t.Fatal("expected the first task deferral to add")
	}
	second := first
	second.SourceEventID = "event-second"
	trace, added = taskledger.DeferPendingDispatch(trace, second)
	if added {
		t.Fatal("expected an active task duplicate to be ignored")
	}
	if len(trace.PendingDispatches) != 1 {
		t.Fatalf("pending entries = %d, want one", len(trace.PendingDispatches))
	}
	if got := trace.PendingDispatches[0].SourceEventID; got != "event-first" {
		t.Fatalf("source event = %q, want the first kick", got)
	}
}

// A skipped pending dispatch is terminal evidence, not active work: the drain
// and every pending count ignore it.
func TestSkippedPendingDispatchIsTerminal(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		PendingDispatches: []taskledger.PendingDispatch{
			{ID: "skipped", Kind: taskledger.PendingDispatchDirect, Status: taskledger.PendingDispatchSkipped},
			{ID: "pending", Kind: taskledger.PendingDispatchDirect, Status: taskledger.PendingDispatchPending},
		},
	}
	if got := taskledger.ActivePendingCount(trace); got != 1 {
		t.Fatalf("active pending count = %d, want 1", got)
	}
	active := taskledger.ActivePendingDispatches(trace)
	if len(active) != 1 || active[0].ID != "pending" {
		t.Fatalf("active pending = %+v, want only the pending entry", active)
	}

	updated, changed := taskledger.ResolvePendingDispatch(trace, "pending", taskledger.PendingDispatchSkipped)
	if !changed {
		t.Fatal("expected the active entry to become skipped")
	}
	if got := taskledger.ActivePendingCount(updated); got != 0 {
		t.Fatalf("active pending count after skip = %d, want 0", got)
	}
}

// A re-deferral moves an active entry to the reason that now owns it without
// appending a duplicate or changing its source event.
func TestDeferPendingDispatchRefreshesActiveOwnership(t *testing.T) {
	trace := taskledger.TraceSnapshot{}
	trace, added := taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{
		ID:            "direct",
		Kind:          taskledger.PendingDispatchDirect,
		Bee:           "guard",
		SourceEventID: "event-first",
		Reason:        "configuration change pending",
	})
	if !added {
		t.Fatal("expected the first deferral to add")
	}
	trace, added = taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{
		ID:            "direct",
		Kind:          taskledger.PendingDispatchDirect,
		Bee:           "guard",
		SourceEventID: "event-second",
		Reason:        "honey reserve exhausted",
		Condition:     &taskledger.PendingCondition{Verdict: "run", RuleIndex: 0},
	})
	if added {
		t.Fatal("expected the active duplicate to stay one entry")
	}
	if len(trace.PendingDispatches) != 1 {
		t.Fatalf("pending entries = %d, want 1", len(trace.PendingDispatches))
	}
	entry := trace.PendingDispatches[0]
	if entry.Reason != "honey reserve exhausted" {
		t.Fatalf("reason = %q, want the new owner", entry.Reason)
	}
	if entry.SourceEventID != "event-first" {
		t.Fatalf("source event = %q, want the first kick", entry.SourceEventID)
	}
	if entry.Condition == nil || entry.Condition.Verdict != "run" {
		t.Fatalf("condition = %+v, want the stored verdict", entry.Condition)
	}
}

// Kill is the hard stop. A deferral racing the kill must not leave runnable
// task work behind, even if the caller reached the ledger after the kill.
func TestKilledTraceRecordsNoNewPendingTaskWork(t *testing.T) {
	trace := taskledger.TraceSnapshot{TraceID: "trace-1", Killed: true}
	trace, added := taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{
		ID:     "task:task-1:builder",
		Kind:   taskledger.PendingDispatchTask,
		TaskID: "task-1",
		Bee:    "builder",
	})
	if added {
		t.Fatal("a killed trail must not record new pending work")
	}
	if len(trace.PendingDispatches) != 0 {
		t.Fatalf("pending entries = %d, want none", len(trace.PendingDispatches))
	}
}

// Task and direct entries share one queue. Insertion order is not the drain
// order: the oldest entry goes first and the id breaks ties stably.
func TestActivePendingDispatchesOrdersTaskAndDirectTogether(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		PendingDispatches: []taskledger.PendingDispatch{
			{ID: "direct-later", Kind: taskledger.PendingDispatchDirect, Status: taskledger.PendingDispatchPending, CreatedAt: time.Unix(3, 0)},
			{ID: "task-second", Kind: taskledger.PendingDispatchTask, Status: taskledger.PendingDispatchPending, CreatedAt: time.Unix(2, 0)},
			{ID: "task-first", Kind: taskledger.PendingDispatchTask, Status: taskledger.PendingDispatchPending, CreatedAt: time.Unix(1, 0)},
			{ID: "direct-tie-b", Kind: taskledger.PendingDispatchDirect, Status: taskledger.PendingDispatchPending, CreatedAt: time.Unix(2, 0)},
			{ID: "direct-tie-a", Kind: taskledger.PendingDispatchDirect, Status: taskledger.PendingDispatchPending, CreatedAt: time.Unix(2, 0)},
		},
	}
	got := taskledger.ActivePendingDispatches(trace)
	want := []string{"task-first", "direct-tie-a", "direct-tie-b", "task-second", "direct-later"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("pending[%d] = %q, want %q", i, got[i].ID, want[i])
		}
	}
}

func TestPendingDispatchStatusVocabulary(t *testing.T) {
	if got := string(taskledger.PendingDispatchUnresolved); got != "unresolved" {
		t.Fatalf("unresolved status = %q, want unresolved", got)
	}
	if got := string(taskledger.PendingDispatchAbandoned); got != "abandoned" {
		t.Fatalf("abandoned status = %q, want abandoned", got)
	}
	if !taskledger.PendingDispatchPending.Active() {
		t.Fatal("pending status must be active")
	}
	for _, status := range []taskledger.PendingDispatchStatus{
		taskledger.PendingDispatchConsumed,
		taskledger.PendingDispatchAbandoned,
		taskledger.PendingDispatchUnresolved,
	} {
		if status.Active() {
			t.Fatalf("%q must not be active", status)
		}
	}
}

func TestMarkPendingDispatchUnresolvedStaysVisible(t *testing.T) {
	trace := taskledger.TraceSnapshot{}
	trace, added := taskledger.DeferPendingDispatch(trace, taskledger.PendingDispatch{
		ID:            "direct-key",
		Kind:          taskledger.PendingDispatchDirect,
		SourceEventID: "event-missing",
	})
	if !added {
		t.Fatal("expected deferral to add")
	}

	trace, changed := taskledger.MarkPendingDispatchUnresolved(trace, "direct-key", "source event missing")
	if !changed {
		t.Fatal("expected unresolved transition to change the snapshot")
	}
	if got := trace.PendingDispatches[0].Status; got != taskledger.PendingDispatchUnresolved {
		t.Fatalf("status = %q, want unresolved", got)
	}
	if trace.PendingDispatches[0].Diagnostic != "source event missing" {
		t.Fatalf("diagnostic = %q", trace.PendingDispatches[0].Diagnostic)
	}
	if got := taskledger.ActivePendingDispatches(trace); len(got) != 0 {
		t.Fatalf("unresolved entry must not be active, got %d", len(got))
	}
	if len(trace.PendingDispatches) != 1 {
		t.Fatalf("unresolved entry must stay in the ledger, got %d entries", len(trace.PendingDispatches))
	}
}
