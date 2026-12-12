package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/tasks"
)

func TestTaskListPrintsPhaseBesideStatus(t *testing.T) {
	snap := taskledger.TraceSnapshot{TraceID: "trace-cli-phase", Tasks: map[string]taskledger.TaskSnapshot{
		"task-1":    {TaskID: "task-1", Title: "Work", Bee: "scout", Status: protocol.TaskStatusCompleted},
		"closing-1": {TaskID: "closing-1", Title: "Review the trail", Phase: protocol.TaskPhaseClosing, Status: protocol.TaskStatusRunning, Bee: "scout"},
	}}

	var out bytes.Buffer
	writeTaskList(&out, snap)
	got := out.String()
	if !strings.Contains(got, "STATUS") || !strings.Contains(got, "PHASE") {
		t.Fatalf("header missing status/phase:\n%s", got)
	}
	for _, want := range []string{"running    closing", "completed  work"} {
		if !strings.Contains(got, want) {
			t.Fatalf("row missing %q:\n%s", want, got)
		}
	}
}

func TestTaskCreateCannotSetPhase(t *testing.T) {
	root := newRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"task", "create", "--title", "Smuggled phase", "--phase", "merge"})
	err := root.Execute()
	if err == nil {
		t.Fatalf("task create accepted --phase:\n%s", out.String())
	}
	if !strings.Contains(err.Error(), "unknown flag: --phase") {
		t.Fatalf("error = %v, want unknown flag", err)
	}
}

func TestResolveTaskCreateBodyPrecedence(t *testing.T) {
	_, err := resolveTaskCreateBody("inline", "file.txt", true, strings.NewReader("stdin"))
	if err == nil {
		t.Fatal("expected error for multiple body sources")
	}

	got, err := resolveTaskCreateBody("inline body", "", false, nil)
	if err != nil || got != "inline body" {
		t.Fatalf("body = %q, err = %v", got, err)
	}

	got, err = resolveTaskCreateBody("", "", true, strings.NewReader("from stdin\n"))
	if err != nil || got != "from stdin\n" {
		t.Fatalf("stdin body = %q, err = %v", got, err)
	}
}

func TestDeriveTaskTitle(t *testing.T) {
	if got := tasks.DeriveTitle("Explicit title", "body"); got != "Explicit title" {
		t.Fatalf("title = %q", got)
	}
	if got := tasks.DeriveTitle("", "First line\nSecond line"); got != "First line" {
		t.Fatalf("derived title = %q", got)
	}
}

func TestParseDependsOn(t *testing.T) {
	got := tasks.ParseDependsOn([]string{"task-1", "task-2, task-3"})
	want := []string{"task-1", "task-2", "task-3"}
	if len(got) != len(want) {
		t.Fatalf("depends = %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("depends[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTaskReadyEventIncludesIntent(t *testing.T) {
	ev, err := tasks.ReadyEvent("trace-1", "cli", taskledger.TaskSnapshot{
		TaskID: "task-1",
		Title:  "Fix bug",
		Bee:    "builder",
		Intent: "bugfix",
	}, colony.Defaults{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ev.Payload), `"intent":"bugfix"`) {
		t.Fatalf("payload = %s", ev.Payload)
	}
}

func TestTaskPlanEventIncludesIntent(t *testing.T) {
	ev, err := tasks.PlanEvent("trace-1", "cli", protocol.TaskSpec{
		TaskID: "task-1",
		Title:  "Add endpoint",
		Bee:    "builder",
		Intent: "feature",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ev.Payload), `"intent":"feature"`) {
		t.Fatalf("payload = %s", ev.Payload)
	}
}

func TestTaskPlanEvent(t *testing.T) {
	ev, err := tasks.PlanEvent("trace-1", "cli", protocol.TaskSpec{
		TaskID: "task-1",
		Title:  "Add endpoint",
		Bee:    "builder",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ev.Type != protocol.EventInsight || ev.TraceID != "trace-1" {
		t.Fatalf("event = %+v", ev)
	}
}

func TestTaskCancelAndSkipRequireAReason(t *testing.T) {
	for _, verb := range []string{"cancel", "skip"} {
		t.Run(verb+" missing", func(t *testing.T) {
			root := newRoot()
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			root.SetArgs([]string{"task", verb, "--trace", "trace-1", "--task", "task-1"})
			err := root.Execute()
			if err == nil || !strings.Contains(err.Error(), "reason") {
				t.Fatalf("err = %v, want a missing --reason error", err)
			}
		})
		t.Run(verb+" blank", func(t *testing.T) {
			root := newRoot()
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			root.SetArgs([]string{"task", verb, "--trace", "trace-1", "--task", "task-1", "--reason", "  "})
			err := root.Execute()
			if err == nil || !strings.Contains(err.Error(), "--reason is required") {
				t.Fatalf("err = %v, want a blank --reason error", err)
			}
		})
	}
}

func TestTaskCloseConfirmationNamesTaskAndTrace(t *testing.T) {
	var out bytes.Buffer
	printTaskCloseResult(&out, "Cancelled", "task-1", "trace-1", protocol.TaskStatusCancelled, "not needed")
	got := out.String()
	for _, want := range []string{"Cancelled task task-1", "trace-1", "cancelled", "not needed"} {
		if !strings.Contains(got, want) {
			t.Fatalf("confirmation %q missing %q", got, want)
		}
	}
}

func TestTaskRepairDropsEmptyDependencyFromProjection(t *testing.T) {
	repo := initTopologyFixtureRepoCLI(t)
	setupCLIHome(t, repo)
	const traceID = "trace-repair"
	if err := runs.WriteTaskSnapshot(repo, traceID, taskledger.TaskSnapshot{
		TaskID:    "task-1",
		Title:     "Locked work",
		Status:    protocol.TaskStatusPlanned,
		DependsOn: []string{""},
	}); err != nil {
		t.Fatal(err)
	}

	restoreOut, capture := captureStdout(t)
	defer restoreOut()
	cmd := newRoot()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"task", "repair", "--trace", traceID, "-C", repo})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("task repair: %v\n%s", err, capture())
	}
	out := capture()
	for _, want := range []string{"task-1", `dependency ""`, "empty"} {
		if !strings.Contains(out, want) {
			t.Fatalf("repair output %q missing %q", out, want)
		}
	}

	snapshot, err := runs.LoadTraceTasksFromFS(repo, traceID)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Tasks["task-1"].DependsOn; len(got) != 0 {
		t.Fatalf("repaired dependsOn = %#v, want none", got)
	}
}

func TestTasksToStartSingleTask(t *testing.T) {
	snap := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-1": {TaskID: "task-1", Status: protocol.TaskStatusPlanned},
		},
	}
	started, err := tasks.TasksToStart(snap, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(started) != 1 || started[0].TaskID != "task-1" {
		t.Fatalf("tasks = %+v", started)
	}
}

func TestTasksToStartEligibleBatch(t *testing.T) {
	snap := taskledger.TraceSnapshot{
		TraceID: "trace-1",
		Tasks: map[string]taskledger.TaskSnapshot{
			"task-1": {TaskID: "task-1", Status: protocol.TaskStatusCompleted},
			"task-2": {TaskID: "task-2", Status: protocol.TaskStatusPlanned, DependsOn: []string{"task-1"}},
			"task-3": {TaskID: "task-3", Status: protocol.TaskStatusPlanned, DependsOn: []string{"task-2"}},
		},
	}
	started, err := tasks.TasksToStart(snap, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(started) != 1 || started[0].TaskID != "task-2" {
		t.Fatalf("tasks = %+v", started)
	}
}
