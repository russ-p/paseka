package bus

import (
	"context"
	"strings"
	"testing"

	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
)

func TestProcessEventInputRejectsEmptyTaskPlanDependency(t *testing.T) {
	root := t.TempDir()
	runDir := prepareRun(t, root, "trace-1", "agent-1")
	seedTask(t, root, "trace-1", taskledger.TaskSnapshot{
		TaskID: "task-1",
		Title:  "Existing work",
		Status: protocol.TaskStatusCompleted,
	})

	raw := []byte(`{"traceId":"trace-1","agentId":"agent-1","type":"INSIGHT","payload":{"kind":"task.plan","tasks":[{"taskId":"task-2","title":"Next","dependsOn":[""]}]}}`)
	result, err := ProcessEventInput(context.Background(), LocalPublisher{ColonyRoot: root}, "", raw, "agent-1", true, false, root)
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.Error != "dependency_validation_failed" {
		t.Fatalf("result = %#v, want a dependency rejection", result)
	}

	details := detailText(result.Details)
	for _, want := range []string{`task "task-2"`, "empty dependency", "existing task ids:", "task-1"} {
		if !strings.Contains(details, want) {
			t.Fatalf("details %q missing %q", details, want)
		}
	}
	assertRejectedEmitWroteNothing(t, runDir)
}

func TestProcessEventInputRejectsUnknownSelfAndCycleDependencies(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		want    string
	}{
		{
			name:    "unknown",
			payload: `{"kind":"task.plan","tasks":[{"taskId":"task-2","title":"Next","dependsOn":["taks-1"]}]}`,
			want:    `depends on unknown task "taks-1"`,
		},
		{
			name:    "self",
			payload: `{"kind":"task.plan","tasks":[{"taskId":"task-2","title":"Next","dependsOn":["task-2"]}]}`,
			want:    `depends on itself`,
		},
		{
			name:    "cycle",
			payload: `{"kind":"task.plan","tasks":[{"taskId":"task-2","title":"Next","dependsOn":["task-3"]},{"taskId":"task-3","title":"After","dependsOn":["task-2"]}]}`,
			want:    "dependency cycle",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			prepareRun(t, root, "trace-1", "agent-1")
			raw := []byte(`{"traceId":"trace-1","agentId":"agent-1","type":"INSIGHT","payload":` + tc.payload + `}`)
			result, err := ProcessEventInput(context.Background(), LocalPublisher{ColonyRoot: root}, "", raw, "agent-1", true, false, root)
			if err != nil {
				t.Fatal(err)
			}
			if result.OK || result.Error != "dependency_validation_failed" {
				t.Fatalf("result = %#v", result)
			}
			if got := detailText(result.Details); !strings.Contains(got, tc.want) {
				t.Fatalf("details %q missing %q", got, tc.want)
			}
		})
	}
}

func TestProcessEventInputAcceptsSiblingDependencyInSamePlan(t *testing.T) {
	root := t.TempDir()
	runDir := prepareRun(t, root, "trace-1", "agent-1")

	raw := []byte(`{"traceId":"trace-1","agentId":"agent-1","type":"INSIGHT","payload":{"kind":"task.plan","tasks":[{"taskId":"task-2","title":"First"},{"taskId":"task-3","title":"Second","dependsOn":["task-2"]}]}}`)
	result, err := ProcessEventInput(context.Background(), LocalPublisher{ColonyRoot: root}, "", raw, "agent-1", true, false, root)
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK {
		t.Fatalf("result = %#v", result)
	}
	events, err := runDir.ReadEvents()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(events))
	}
}

func TestProcessEventInputDeferredRejectsTaskPlanBeforeQueueing(t *testing.T) {
	root := t.TempDir()
	runDir := prepareRun(t, root, "trace-1", "agent-1")
	seedTask(t, root, "trace-1", taskledger.TaskSnapshot{
		TaskID: "task-1",
		Title:  "Existing work",
		Status: protocol.TaskStatusCompleted,
	})

	raw := []byte(`{"traceId":"trace-1","agentId":"agent-1","type":"INSIGHT","payload":{"kind":"task.plan","tasks":[{"taskId":"task-2","title":"Next","dependsOn":[""]}]}}`)
	result, err := ProcessEventInput(context.Background(), nil, "", raw, "agent-1", true, true, root)
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.Error != "dependency_validation_failed" {
		t.Fatalf("result = %#v, want a dependency rejection", result)
	}
	pending, err := runDir.ReadPending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("rejected plan was queued: %+v", pending)
	}
	assertRejectedEmitWroteNothing(t, runDir)
}

func TestProcessEventInputUsesProvidedSnapshot(t *testing.T) {
	snapshot := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-1": {TaskID: "task-1", Status: protocol.TaskStatusCompleted},
		},
	}
	provider := func(string) (taskledger.TraceSnapshot, bool) { return snapshot, true }

	raw := []byte(`{"traceId":"trace-1","agentId":"agent-1","type":"INSIGHT","payload":{"kind":"task.plan","tasks":[{"taskId":"task-2","title":"Next","dependsOn":["taks-1"]}]}}`)
	result, err := ProcessEventInputWithSnapshot(context.Background(), nil, "", raw, "agent-1", false, false, "", provider)
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.Error != "dependency_validation_failed" {
		t.Fatalf("result = %#v", result)
	}
	if got := detailText(result.Details); !strings.Contains(got, "task-1") {
		t.Fatalf("details %q missing the existing task id", got)
	}
}

func seedTask(t *testing.T, root, traceID string, task taskledger.TaskSnapshot) {
	t.Helper()
	if err := runs.WriteTaskSnapshot(root, traceID, task); err != nil {
		t.Fatal(err)
	}
}

func detailText(details []protocol.ValidationDetail) string {
	lines := make([]string, 0, len(details))
	for _, detail := range details {
		lines = append(lines, detail.Message)
	}
	return strings.Join(lines, "\n")
}

func assertRejectedEmitWroteNothing(t *testing.T, runDir runs.Dir) {
	t.Helper()
	events, err := runDir.ReadEvents()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("rejected emit wrote %d audit event(s)", len(events))
	}
	recorded, err := runs.ReadTraceEvents(runDir.ColonyRoot, runDir.TraceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recorded) != 0 {
		t.Fatalf("rejected emit wrote %d trail event(s)", len(recorded))
	}
}
