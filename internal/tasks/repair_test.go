package tasks_test

import (
	"testing"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/tasks"
)

func TestRepairDependenciesRepairsTheLedger(t *testing.T) {
	root := t.TempDir()
	ledger := taskledger.NewMemoryLedger()
	applyPlan(t, ledger, "trace-1", protocol.TaskSpec{TaskID: "task-1", Title: "Done"})
	applyStatus(t, ledger, "trace-1", "task-1", protocol.TaskStatusCompleted)
	applyPlan(t, ledger, "trace-1", protocol.TaskSpec{
		TaskID:    "task-2",
		Title:     "Locked",
		DependsOn: []string{"", "missing", "task-2"},
	})

	session := &tasks.LedgerSession{
		Colony: colony.Context{ColonyRoot: root},
		Ledger: ledger,
	}
	result, err := tasks.RepairDependencies(session, "trace-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dropped) != 3 {
		t.Fatalf("dropped = %+v, want three unsatisfiable edges", result.Dropped)
	}
	if _, err := taskledger.CanStart(result.Trace, "task-2"); err != nil {
		t.Fatalf("repaired task is not eligible: %v", err)
	}
	stored, err := ledger.Snapshot("trace-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := stored.Tasks["task-2"].DependsOn; len(got) != 0 {
		t.Fatalf("stored dependsOn = %#v, want none", got)
	}
}

func TestRepairDependenciesRepairsTheFilesystemProjection(t *testing.T) {
	root := t.TempDir()
	if err := runs.WriteTaskSnapshot(root, "trace-fs", taskledger.TaskSnapshot{
		TaskID:    "task-1",
		Title:     "Locked",
		Status:    protocol.TaskStatusPlanned,
		DependsOn: []string{""},
	}); err != nil {
		t.Fatal(err)
	}

	session := &tasks.LedgerSession{Colony: colony.Context{ColonyRoot: root}}
	result, err := tasks.RepairDependencies(session, "trace-fs")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dropped) != 1 {
		t.Fatalf("dropped = %+v, want one edge", result.Dropped)
	}
	reloaded, err := runs.LoadTraceTasksFromFS(root, "trace-fs")
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Tasks["task-1"].DependsOn; len(got) != 0 {
		t.Fatalf("projected dependsOn = %#v, want none", got)
	}
	if _, err := taskledger.CanStart(reloaded, "task-1"); err != nil {
		t.Fatalf("repaired task is not eligible: %v", err)
	}
}

func TestRepairDependenciesRequiresATrace(t *testing.T) {
	if _, err := tasks.RepairDependencies(&tasks.LedgerSession{}, ""); err == nil {
		t.Fatal("expected an error for an empty trace id")
	}
}

func applyPlan(t *testing.T, ledger taskledger.Ledger, traceID string, specs ...protocol.TaskSpec) {
	t.Helper()
	ev, err := protocol.NewEvent(traceID, "test", 0, protocol.EventInsight, protocol.TaskPlanPayload{
		Kind:  protocol.TaskEventPlan,
		Tasks: specs,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Apply(ev); err != nil {
		t.Fatal(err)
	}
}

func applyStatus(t *testing.T, ledger taskledger.Ledger, traceID, taskID string, status protocol.TaskStatus) {
	t.Helper()
	ev, err := protocol.NewEvent(traceID, "test", 0, protocol.EventSignal, protocol.TaskStatusPayload{
		Kind:   protocol.TaskEventStatus,
		TaskID: taskID,
		Status: status,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Apply(ev); err != nil {
		t.Fatal(err)
	}
}
