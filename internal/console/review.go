package console

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/russ-p/paseka/internal/artifacts"
	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/hiveview"
	"github.com/russ-p/paseka/internal/homestate"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/review"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/tasks"
)

// PullRequestView is machine-local forge identity for Console.
type PullRequestView struct {
	URL    string `json:"url,omitempty"`
	Number int    `json:"number,omitempty"`
	Head   string `json:"head,omitempty"`
	Base   string `json:"base,omitempty"`
	State  string `json:"state,omitempty"`
	Draft  bool   `json:"draft,omitempty"`
}

// ReviewQueueItem is one task awaiting human review.
type ReviewQueueItem struct {
	TraceID string `json:"traceId"`
	TaskID  string `json:"taskId"`
	Title   string `json:"title"`
	// Status is the task's lifecycle status. The queue only lists
	// `waiting_review`, but a deep link or a stale row re-read from the task
	// itself needs the real word to render a finished review read-only.
	Status string `json:"status"`
	// Phase is the ledger phase: `merge` is the final gate, `closing` a wrap-up
	// round, `work` an ordinary task that stopped at a review gate.
	Phase  string `json:"phase"`
	Review string `json:"review"`
	// Body is the task body the gate was planned with — the configured merge
	// copy, so the review screen says what the trail did.
	Body                 string           `json:"body,omitempty"`
	Summary              string           `json:"summary,omitempty"`
	TraceSummary         string           `json:"traceSummary,omitempty"`
	Bee                  string           `json:"bee,omitempty"`
	Sector               string           `json:"sector,omitempty"`
	RunCount             int              `json:"runCount"`
	UpdatedAt            time.Time        `json:"updatedAt,omitempty"`
	IsFinal              bool             `json:"isFinal"`
	ApproveBlockedReason string           `json:"approveBlockedReason,omitempty"`
	ProposalWorkspace    string           `json:"proposalWorkspace,omitempty"`
	Delivery             string           `json:"delivery,omitempty"`
	PRTitle              string           `json:"prTitle,omitempty"`
	PRBody               string           `json:"prBody,omitempty"`
	PullRequest          *PullRequestView `json:"pullRequest,omitempty"`
	CanApprove           bool             `json:"canApprove"`
	CanReject            bool             `json:"canReject"`
	CanDiscard           bool             `json:"canDiscard"`
	CanRequestChanges    bool             `json:"canRequestChanges,omitempty"`
	ReworkTaskID         string           `json:"reworkTaskId,omitempty"`
	ReworkStatus         string           `json:"reworkStatus,omitempty"`
}

// ReviewQueueView is the colony-wide review queue projection.
type ReviewQueueView struct {
	Items []ReviewQueueItem `json:"items"`
	Count int               `json:"count"`
}

// ApproveTaskRequest is the JSON body for POST .../approve.
type ApproveTaskRequest struct {
	Summary      string `json:"summary"`
	MergeMessage string `json:"mergeMessage"`
	PRTitle      string `json:"prTitle"`
	PRBody       string `json:"prBody"`
	Draft        bool   `json:"draft"`
	RunHooks     bool   `json:"runHooks"`
}

// ApproveTaskResponse is returned after approving a review-gated task.
type ApproveTaskResponse struct {
	TraceID   string `json:"traceId"`
	TaskID    string `json:"taskId"`
	CommitSHA string `json:"commitSha,omitempty"`
	PRURL     string `json:"prUrl,omitempty"`
	PRState   string `json:"prState,omitempty"`
	Published bool   `json:"published,omitempty"`
	Message   string `json:"message,omitempty"`
}

// RejectTaskRequest is the JSON body for POST .../reject.
type RejectTaskRequest struct {
	Feedback string                `json:"feedback"`
	HeadSHA  string                `json:"headSha,omitempty"`
	Comments *[]ReviewCommentInput `json:"comments,omitempty"`
}

// ReviewCommentInput is one line-anchored comment from Queen Console.
type ReviewCommentInput struct {
	Path      string `json:"path"`
	Side      string `json:"side"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine,omitempty"`
	Snippet   string `json:"snippet,omitempty"`
	Body      string `json:"body"`
}

// RejectTaskResponse is returned after rejecting a review-gated task.
type RejectTaskResponse struct {
	TraceID      string `json:"traceId"`
	TaskID       string `json:"taskId"`
	ReworkTaskID string `json:"reworkTaskId,omitempty"`
	Message      string `json:"message,omitempty"`
}

// DiscardTaskRequest is the JSON body for POST .../discard.
type DiscardTaskRequest struct {
	Reason string `json:"reason"`
}

// DiscardTaskResponse is returned after discarding a review-gated task.
type DiscardTaskResponse struct {
	TraceID string `json:"traceId"`
	TaskID  string `json:"taskId"`
	Message string `json:"message,omitempty"`
}

// ListReviewQueue returns tasks awaiting human review across recent traces.
func ListReviewQueue(ctx colony.Context) (ReviewQueueView, error) {
	traceSummaries, err := runs.ScanRecentTraces(ctx.ColonyRoot, hiveview.TaskBoardTraceLimit)
	if err != nil {
		return ReviewQueueView{}, err
	}

	session, err := tasks.OpenLedger(ctx)
	if err != nil {
		return ReviewQueueView{}, err
	}
	defer session.Close()

	// Empty, not nil: the queue is the console's `items` array, and a colony
	// with nothing awaiting review has to answer `[]` rather than `null`.
	queue := []ReviewQueueItem{}
	for _, trace := range traceSummaries {
		snap, _, err := tasks.LoadTrace(ctx, session.Ledger, trace.TraceID)
		if err != nil {
			continue
		}
		// One pending set per trace snapshot, shared by every review row: the
		// queue can span several traces, but the set is never rebuilt per task.
		pending := taskledger.PendingTaskIDs(snap)
		for _, task := range snap.Tasks {
			if task.Status != protocol.TaskStatusWaitingReview || !taskledger.IsReviewGate(task) {
				continue
			}
			item := hiveview.TaskItemFromSnapshotWithPending(ctx, trace.TraceID, snap, task, pending)
			qi := reviewQueueItemFromTask(item)
			qi.Summary = task.Summary
			if taskledger.IsMergeTask(task) {
				// The planned body is the rendered gate copy: the review screen
				// shows what the colony authored instead of a fixed sentence.
				qi.Body = task.Body
				if traceSummary, err := runs.ResolveTraceSummary(ctx.ColonyRoot, trace.TraceID); err == nil {
					qi.TraceSummary = traceSummary
				}
				attachReviewDelivery(ctx, trace.TraceID, &qi)
			}
			queue = append(queue, qi)
		}
	}
	sortReviewQueue(queue)
	return ReviewQueueView{Items: queue, Count: len(queue)}, nil
}

// ApproveTask approves a review-gated task using the shared review domain flow.
func ApproveTask(ctx context.Context, colonyCtx colony.Context, traceID, taskID string, req ApproveTaskRequest) (ApproveTaskResponse, error) {
	session, err := tasks.OpenLedger(colonyCtx)
	if err != nil {
		return ApproveTaskResponse{}, err
	}
	defer session.Close()
	if session.Publisher == nil || session.Ledger == nil {
		return ApproveTaskResponse{}, fmt.Errorf("nats url not configured")
	}
	// Refuse the merge gate while any other non-merge task is unfinished: the
	// console must not present a change set for delivery before it is complete.
	snap, err := validateReviewTaskTarget(colonyCtx, session, traceID, taskID)
	if err != nil {
		return ApproveTaskResponse{}, err
	}
	if err := review.EnsureApprovable(snap, taskID); err != nil {
		return ApproveTaskResponse{}, err
	}

	approveRes, err := review.Approve(ctx, colonyCtx, session.Publisher, session.Ledger, review.ApproveInput{
		TraceID:      traceID,
		TaskID:       taskID,
		Summary:      req.Summary,
		MergeMessage: req.MergeMessage,
		PRTitle:      req.PRTitle,
		PRBody:       req.PRBody,
		Draft:        req.Draft,
		RunHooks:     req.RunHooks,
		AgentID:      "console",
	}, review.WriteOptions{})
	if err != nil {
		return ApproveTaskResponse{}, err
	}

	snap, _, err = tasks.LoadTrace(colonyCtx, session.Ledger, traceID)
	if err != nil {
		return ApproveTaskResponse{}, err
	}
	task := snap.Tasks[taskID]

	msg := review.ApproveMessage(review.ApproveMessageOptions{
		ProposalWorkspace: task.ProposalWorkspace,
		CommitSHA:         approveRes.CommitSHA,
		StashOutcome:      approveRes.StashOutcome,
		Published:         approveRes.Published,
		PRURL:             approveRes.PRURL,
		Experimental:      approveRes.Experimental,
	})
	return ApproveTaskResponse{
		TraceID:   traceID,
		TaskID:    taskID,
		CommitSHA: approveRes.CommitSHA,
		PRURL:     approveRes.PRURL,
		PRState:   approveRes.PRState,
		Published: approveRes.Published,
		Message:   msg,
	}, nil
}

// RejectTask rejects a review-gated task by publishing human feedback.
func RejectTask(ctx context.Context, colonyCtx colony.Context, traceID, taskID string, req RejectTaskRequest) (RejectTaskResponse, error) {
	session, err := tasks.OpenLedger(colonyCtx)
	if err != nil {
		return RejectTaskResponse{}, err
	}
	defer session.Close()

	snap, err := validateReviewTaskTarget(colonyCtx, session, traceID, taskID)
	if err != nil {
		return RejectTaskResponse{}, err
	}
	task := snap.Tasks[taskID]
	if session.Publisher == nil || session.Ledger == nil {
		return RejectTaskResponse{}, fmt.Errorf("nats url not configured")
	}

	isFinal := taskledger.IsFinalReviewTask(task)
	if req.Comments != nil {
		packet := review.CommentsPacket{
			HeadSHA:  req.HeadSHA,
			Summary:  req.Feedback,
			Comments: reviewCommentsFromInput(*req.Comments),
		}
		res, err := review.SubmitAnnotatedReview(ctx, session.Publisher, colonyCtx.ColonyRoot, session.Ledger, review.AnnotatedReviewInput{
			TraceID:  traceID,
			TaskID:   taskID,
			AgentID:  "console",
			Producer: artifacts.ProducerConsole,
			Packet:   packet,
		})
		if err != nil {
			return RejectTaskResponse{}, err
		}
		return RejectTaskResponse{
			TraceID:      traceID,
			TaskID:       taskID,
			ReworkTaskID: res.ReworkTaskID,
			Message:      review.RejectResponseMessage(isFinal, true, res.ReworkTaskID),
		}, nil
	}

	if err := review.Reject(ctx, session.Publisher, session.Ledger, review.RejectInput{
		TraceID:  traceID,
		TaskID:   taskID,
		Feedback: req.Feedback,
		AgentID:  "console",
	}); err != nil {
		return RejectTaskResponse{}, err
	}

	return RejectTaskResponse{
		TraceID: traceID,
		TaskID:  taskID,
		Message: review.RejectResponseMessage(isFinal, false, ""),
	}, nil
}

// DiscardTask closes a review-gated task without merging or requesting rework.
func DiscardTask(ctx context.Context, colonyCtx colony.Context, traceID, taskID string, req DiscardTaskRequest) (DiscardTaskResponse, error) {
	session, err := tasks.OpenLedger(colonyCtx)
	if err != nil {
		return DiscardTaskResponse{}, err
	}
	defer session.Close()

	if _, err := validateReviewTaskTarget(colonyCtx, session, traceID, taskID); err != nil {
		return DiscardTaskResponse{}, err
	}
	if session.Publisher == nil || session.Ledger == nil {
		return DiscardTaskResponse{}, fmt.Errorf("nats url not configured")
	}

	if err := review.Discard(ctx, session.Publisher, session.Ledger, review.DiscardInput{
		TraceID: traceID,
		TaskID:  taskID,
		Reason:  req.Reason,
		AgentID: "console",
	}); err != nil {
		return DiscardTaskResponse{}, err
	}

	return DiscardTaskResponse{
		TraceID: traceID,
		TaskID:  taskID,
		Message: review.DiscardResponseMessage(),
	}, nil
}

func reviewCommentsFromInput(in []ReviewCommentInput) []review.ReviewComment {
	out := make([]review.ReviewComment, 0, len(in))
	for _, c := range in {
		out = append(out, review.ReviewComment{
			Path:      c.Path,
			Side:      c.Side,
			StartLine: c.StartLine,
			EndLine:   c.EndLine,
			Snippet:   c.Snippet,
			Body:      c.Body,
		})
	}
	return out
}

func reviewQueueItemFromTask(item hiveview.TaskListItem) ReviewQueueItem {
	return ReviewQueueItem{
		TraceID:              item.TraceID,
		TaskID:               item.TaskID,
		Title:                item.Title,
		Status:               item.Status,
		Phase:                item.Phase,
		Review:               item.Review,
		Bee:                  item.Bee,
		Sector:               item.Sector,
		RunCount:             item.RunCount,
		UpdatedAt:            item.UpdatedAt,
		IsFinal:              item.IsFinal,
		ApproveBlockedReason: item.ApproveBlockedReason,
		ProposalWorkspace:    item.ProposalWorkspace,
		CanApprove:           item.CanApprove,
		CanReject:            item.CanReject,
		CanDiscard:           item.CanDiscard,
		CanRequestChanges:    item.CanRequestChanges,
		ReworkTaskID:         item.ReworkTaskID,
		ReworkStatus:         item.ReworkStatus,
	}
}

func attachReviewDelivery(ctx colony.Context, traceID string, qi *ReviewQueueItem) {
	manifest, err := colony.LoadColony(ctx.ColonyRoot)
	if err != nil {
		return
	}
	qi.Delivery = manifest.Defaults.ResolvedDelivery()
	if pubCopy, err := review.ResolvePublishCopy(ctx.ColonyRoot, traceID, "", ""); err == nil {
		qi.PRTitle = pubCopy.Title
		qi.PRBody = pubCopy.Body
	}
	if pr, ok, err := homestate.FindPullRequest(ctx.Slug, traceID); err == nil && ok {
		qi.PullRequest = &PullRequestView{
			URL:    pr.URL,
			Number: pr.Number,
			Head:   pr.Head,
			Base:   pr.Base,
			State:  pr.State,
			Draft:  pr.Draft,
		}
	}
}

func validateReviewTaskTarget(colonyCtx colony.Context, session *tasks.LedgerSession, traceID, taskID string) (taskledger.TraceSnapshot, error) {
	if traceID == "" || taskID == "" {
		return taskledger.TraceSnapshot{}, fmt.Errorf("trace and task id are required")
	}
	var ledger taskledger.Ledger
	if session != nil {
		ledger = session.Ledger
	}
	snap, _, err := tasks.LoadTrace(colonyCtx, ledger, traceID)
	if err != nil {
		return taskledger.TraceSnapshot{}, err
	}
	task, ok := snap.Tasks[taskID]
	if !ok {
		return taskledger.TraceSnapshot{}, fmt.Errorf("task %q not found in trace %s", taskID, traceID)
	}
	if task.Status != protocol.TaskStatusWaitingReview {
		return taskledger.TraceSnapshot{}, fmt.Errorf("task %q is %q, expected waiting_review", taskID, task.Status)
	}
	if !taskledger.IsReviewGate(task) {
		return taskledger.TraceSnapshot{}, fmt.Errorf("task %q is not a review gate task", taskID)
	}
	return snap, nil
}

func sortReviewQueue(items []ReviewQueueItem) {
	sort.Slice(items, func(i, j int) bool {
		if !items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].UpdatedAt.After(items[j].UpdatedAt)
		}
		if items[i].TraceID != items[j].TraceID {
			return items[i].TraceID < items[j].TraceID
		}
		return items[i].TaskID < items[j].TaskID
	})
}
