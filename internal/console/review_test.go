package console

import (
	"testing"

	"github.com/russ-p/paseka/internal/hiveview"
	"github.com/russ-p/paseka/internal/protocol"
)

// The queue only lists waiting_review rows, but the status is part of the row
// so a finished review read through the task detail can render its real state
// instead of the hardcoded "waiting review" badge.
func TestReviewQueueItemFromTaskCarriesStatus(t *testing.T) {
	item := reviewQueueItemFromTask(hiveview.TaskListItem{
		TraceID: "trace-1",
		TaskID:  "task-1",
		Status:  string(protocol.TaskStatusWaitingReview),
	})

	if item.Status != string(protocol.TaskStatusWaitingReview) {
		t.Fatalf("status = %q, want %q", item.Status, protocol.TaskStatusWaitingReview)
	}
}
