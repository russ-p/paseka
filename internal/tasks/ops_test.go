package tasks_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/tasks"
)

func TestDeriveTitle(t *testing.T) {
	if got := tasks.DeriveTitle("Explicit", "ignored body"); got != "Explicit" {
		t.Fatalf("title = %q", got)
	}
	if got := tasks.DeriveTitle("", "  \nFirst line\nsecond"); got != "First line" {
		t.Fatalf("derived = %q", got)
	}
}

func TestTasksToStart(t *testing.T) {
	snap := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"a": {TaskID: "a", Status: protocol.TaskStatusPlanned, Bee: "builder"},
			"b": {TaskID: "b", Status: protocol.TaskStatusReady, Bee: "builder"},
		},
	}

	_, err := tasks.TasksToStart(snap, "b")
	if err == nil {
		t.Fatal("expected already ready error")
	}

	started, err := tasks.TasksToStart(snap, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(started) != 1 || started[0].TaskID != "a" {
		t.Fatalf("started = %+v", started)
	}

	started, err = tasks.TasksToStart(snap, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(started) != 1 || started[0].TaskID != "a" {
		t.Fatalf("default start = %+v", started)
	}
}

func TestReadyEventUsesColonyDefaultBee(t *testing.T) {
	ev, err := tasks.ReadyEvent("trace-1", "cli", taskledger.TaskSnapshot{
		TaskID: "task-1",
		Title:  "Write docs",
	}, colony.Defaults{DefaultBee: "scribe"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ev.Payload), `"bee":"scribe"`) {
		t.Fatalf("payload = %s", ev.Payload)
	}
}

func TestCanStartTask(t *testing.T) {
	snap := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"blocked": {
				TaskID:    "blocked",
				Status:    protocol.TaskStatusPlanned,
				DependsOn: []string{"missing"},
			},
			"planned": {TaskID: "planned", Status: protocol.TaskStatusPlanned},
		},
	}
	if tasks.CanStartTask(snap, "blocked") {
		t.Fatal("blocked task should not be startable")
	}
	if !tasks.CanStartTask(snap, "planned") {
		t.Fatal("planned task should be startable")
	}
}

func TestCanRetryTask(t *testing.T) {
	snap := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"failed":  {TaskID: "failed", Status: protocol.TaskStatusFailed},
			"running": {TaskID: "running", Status: protocol.TaskStatusRunning},
			"planned": {TaskID: "planned", Status: protocol.TaskStatusPlanned},
		},
	}
	if !tasks.CanRetryTask(snap, "failed") {
		t.Fatal("failed task should be retryable")
	}
	if !tasks.CanRetryTask(snap, "running") {
		t.Fatal("running task should be retryable")
	}
	if tasks.CanRetryTask(snap, "planned") {
		t.Fatal("planned task should not be retryable")
	}
}

// Close publishes exactly one task.status, carries the operator's reason as the
// summary, and touches only the named task — a dependent's edge stays in place
// so doctor and task repair remain the explicit remedy.
func TestClosePublishesOneStatusAndKeepsSiblingEdges(t *testing.T) {
	const traceID = "trace-close"
	ledger := taskledger.NewMemoryLedger()
	plan, err := protocol.NewEvent(traceID, "cli", 0, protocol.EventInsight, protocol.TaskPlanPayload{
		Kind: protocol.TaskEventPlan,
		Tasks: []protocol.TaskSpec{
			{TaskID: "task-1", Title: "Retire me", Bee: "builder"},
			{TaskID: "task-2", Title: "Keeps its edge", Bee: "builder", DependsOn: []string{"task-1"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Apply(plan); err != nil {
		t.Fatal(err)
	}
	pub := &recordingPublisher{}
	session := &tasks.LedgerSession{Publisher: pub, Ledger: ledger}

	if _, err := tasks.Close(context.Background(), session, traceID, "task-1", protocol.TaskStatusCancelled, "not doing this", "cli"); err != nil {
		t.Fatal(err)
	}
	if len(pub.events) != 1 {
		t.Fatalf("published %d events, want exactly one", len(pub.events))
	}
	ev := pub.events[0]
	if ev.Type != protocol.EventSignal {
		t.Fatalf("event type = %s, want SIGNAL", ev.Type)
	}
	var payload protocol.TaskStatusPayload
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Kind != protocol.TaskEventStatus || payload.TaskID != "task-1" ||
		payload.Status != protocol.TaskStatusCancelled || payload.Summary != "not doing this" {
		t.Fatalf("payload = %+v", payload)
	}

	if _, err := ledger.Apply(ev); err != nil {
		t.Fatal(err)
	}
	snap, err := ledger.Snapshot(traceID)
	if err != nil {
		t.Fatal(err)
	}
	if got := snap.Tasks["task-1"].Status; got != protocol.TaskStatusCancelled {
		t.Fatalf("task-1 status = %q, want cancelled", got)
	}
	if got := snap.Tasks["task-1"].Summary; got != "not doing this" {
		t.Fatalf("task-1 summary = %q", got)
	}
	if got := snap.Tasks["task-2"].Status; got != protocol.TaskStatusPlanned {
		t.Fatalf("sibling status = %q, want untouched planned", got)
	}
	if got := snap.Tasks["task-2"].DependsOn; len(got) != 1 || got[0] != "task-1" {
		t.Fatalf("sibling dependsOn = %#v, want the retired edge kept", got)
	}
}

func TestCloseRefusesIneligibleInputWithoutPublishing(t *testing.T) {
	const traceID = "trace-close"
	ledger := taskledger.NewMemoryLedger()
	plan, err := protocol.NewEvent(traceID, "cli", 0, protocol.EventInsight, protocol.TaskPlanPayload{
		Kind: protocol.TaskEventPlan,
		Tasks: []protocol.TaskSpec{
			{TaskID: "planned", Title: "Planned work"},
			{TaskID: "running", Title: "Running work"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Apply(plan); err != nil {
		t.Fatal(err)
	}
	run, err := protocol.NewEvent(traceID, "cli", 0, protocol.EventSignal, protocol.TaskStatusPayload{
		Kind: protocol.TaskEventStatus, TaskID: "running", Status: protocol.TaskStatusRunning,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Apply(run); err != nil {
		t.Fatal(err)
	}
	pub := &recordingPublisher{}
	session := &tasks.LedgerSession{Publisher: pub, Ledger: ledger}

	cases := []struct {
		name   string
		taskID string
		status protocol.TaskStatus
		reason string
		want   string
	}{
		{"blank reason", "planned", protocol.TaskStatusCancelled, "  ", "reason is required"},
		{"unknown task", "missing", protocol.TaskStatusCancelled, "gone", `task "missing" not found in trace ` + traceID},
		{"ineligible status", "running", protocol.TaskStatusCancelled, "stop", `is "running"`},
		{"wrong status", "planned", protocol.TaskStatusCompleted, "done", "not cancelled or skipped"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tasks.Close(context.Background(), session, traceID, tc.taskID, tc.status, tc.reason, "cli"); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
			if len(pub.events) != 0 {
				t.Fatalf("published %d events on a refused close", len(pub.events))
			}
		})
	}
}

type recordingPublisher struct {
	events []protocol.Event
}

func (p *recordingPublisher) PublishEvent(_ context.Context, event protocol.Event) error {
	p.events = append(p.events, event)
	return nil
}
