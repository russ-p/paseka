package taskledger_test

import (
	"strings"
	"testing"

	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/taskledger"
)

func TestRepairPlannedDependenciesDropsUnsatisfiableEdges(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"done":   {TaskID: "done", Status: protocol.TaskStatusCompleted},
			"locked": plannedTask("locked", "", "missing", "locked", "done"),
		},
	}

	repaired, dropped := taskledger.RepairPlannedDependencies(trace)
	if len(dropped) != 3 {
		t.Fatalf("dropped = %+v, want empty, unknown, and self edges", dropped)
	}
	got := repaired.Tasks["locked"].DependsOn
	if len(got) != 1 || got[0] != "done" {
		t.Fatalf("dependsOn = %#v, want only the completed dependency", got)
	}
	if _, err := taskledger.CanStart(repaired, "locked"); err != nil {
		t.Fatalf("repaired task is not eligible: %v", err)
	}
}

func TestRepairPlannedDependenciesBreaksACycle(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"done": {TaskID: "done", Status: protocol.TaskStatusCompleted},
			"a":    plannedTask("a", "b"),
			"b":    plannedTask("b", "a", "done"),
		},
	}

	repaired, dropped := taskledger.RepairPlannedDependencies(trace)
	if len(dropped) != 1 || dropped[0].Reason != "cycle" {
		t.Fatalf("dropped = %+v, want one cycle edge", dropped)
	}
	if err := taskledger.ValidateDependencies(repaired); err != nil {
		t.Fatalf("repaired graph is still invalid: %v", err)
	}
	if _, err := taskledger.CanStart(repaired, "a"); err != nil {
		t.Fatalf("repaired task is not eligible: %v", err)
	}
}

func TestRepairPlannedDependenciesLeavesFinishedTasksAlone(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"finished": {TaskID: "finished", Status: protocol.TaskStatusCompleted, DependsOn: []string{"gone"}},
			"planned":  plannedTask("planned", "gone"),
		},
	}

	repaired, dropped := taskledger.RepairPlannedDependencies(trace)
	if len(dropped) != 1 || dropped[0].TaskID != "planned" {
		t.Fatalf("dropped = %+v, want only the planned edge", dropped)
	}
	if got := repaired.Tasks["finished"].DependsOn; len(got) != 1 || got[0] != "gone" {
		t.Fatalf("finished edges changed: %#v", got)
	}
}

func TestRepairPlannedDependenciesIsIdempotent(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"locked": plannedTask("locked", ""),
		},
	}
	repaired, dropped := taskledger.RepairPlannedDependencies(trace)
	if len(dropped) != 1 {
		t.Fatalf("first repair dropped = %+v", dropped)
	}
	_, again := taskledger.RepairPlannedDependencies(repaired)
	if len(again) != 0 {
		t.Fatalf("second repair dropped = %+v, want none", again)
	}
}

func TestRepairPlannedDependenciesDropsTerminalDependency(t *testing.T) {
	for _, status := range []protocol.TaskStatus{
		protocol.TaskStatusCancelled,
		protocol.TaskStatusSkipped,
		protocol.TaskStatusBlocked,
	} {
		trace := taskledger.TraceSnapshot{
			TraceID: "trace-1",
			Tasks: map[string]taskledger.TaskSnapshot{
				"terminal": {TaskID: "terminal", Status: status},
				"planned":  plannedTask("planned", "terminal"),
			},
		}
		repaired, dropped := taskledger.RepairPlannedDependencies(trace)
		if len(dropped) != 1 || !strings.Contains(dropped[0].Reason, string(status)) {
			t.Fatalf("%s dropped = %+v", status, dropped)
		}
		if len(repaired.Tasks["planned"].DependsOn) != 0 {
			t.Fatalf("%s dependency survived repair", status)
		}
	}
}

func TestApplyEventKeepsAnEmptyDependencyTolerant(t *testing.T) {
	ev, err := protocol.NewEvent("trace-1", "agent-1", 0, protocol.EventInsight, protocol.TaskPlanPayload{
		Kind: protocol.TaskEventPlan,
		Tasks: []protocol.TaskSpec{{
			TaskID:    "task-1",
			Title:     "Locked history",
			DependsOn: []string{""},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := taskledger.ApplyEvent(taskledger.TraceSnapshot{TraceID: "trace-1"}, ev)
	if err != nil {
		t.Fatalf("replaying a recorded empty edge must not fail: %v", err)
	}
	got := result.Trace.Tasks["task-1"].DependsOn
	if len(got) != 1 || got[0] != "" {
		t.Fatalf("replayed dependsOn = %#v, want the recorded empty edge", got)
	}
}

func TestRepairPlannedDependenciesKeepsAnEnergyBlockedDependency(t *testing.T) {
	trace := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"blocked": {
				TaskID:  "blocked",
				Status:  protocol.TaskStatusBlocked,
				Summary: protocol.HoneyReserveExhaustedSummary,
			},
			"planned": plannedTask("planned", "blocked"),
		},
	}

	repaired, dropped := taskledger.RepairPlannedDependencies(trace)
	if len(dropped) != 0 {
		t.Fatalf("dropped = %+v, want the energy-blocked edge kept", dropped)
	}
	if got := repaired.Tasks["planned"].DependsOn; len(got) != 1 || got[0] != "blocked" {
		t.Fatalf("dependsOn = %#v, want the energy-blocked dependency", got)
	}
}
