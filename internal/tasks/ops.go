package tasks

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/russ-p/paseka/internal/bus"
	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/energy"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/trailconfig"
)

// Source identifies where a trace snapshot was loaded from.
type Source string

const (
	SourceKV Source = "jetstream-kv"
	SourceFS Source = "filesystem"
)

// LedgerSession holds a connected task ledger and event publisher for mutations.
type LedgerSession struct {
	Colony    colony.Context
	Publisher bus.Publisher
	Ledger    taskledger.Ledger
	close     func()
}

// Close releases the NATS connection when present.
func (s *LedgerSession) Close() {
	if s.close != nil {
		s.close()
	}
}

// OpenLedger connects to NATS and opens the JetStream KV task ledger.
func OpenLedger(ctx colony.Context) (*LedgerSession, error) {
	client, err := bus.ConnectColony(ctx, false)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return &LedgerSession{Colony: ctx}, nil
	}
	kv, err := client.JetStream().KeyValue(bus.TaskLedgerBucket(ctx.Slug))
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("task ledger kv: %w", err)
	}
	return &LedgerSession{
		Colony:    ctx,
		Publisher: client,
		Ledger:    taskledger.NewKVLedger(kv),
		close:     func() { client.Close() },
	}, nil
}

// TraceKilled reports whether a trace is durably stopped. When no ledger is
// available the state is unknown to this process and the call reports false.
func TraceKilled(ctx colony.Context, traceID string) (bool, error) {
	if strings.TrimSpace(traceID) == "" {
		return false, nil
	}
	session, err := OpenLedger(ctx)
	if err != nil {
		return false, err
	}
	defer session.Close()
	if session.Ledger == nil {
		return false, nil
	}
	snap, err := session.Ledger.Snapshot(traceID)
	if err != nil {
		return false, err
	}
	return snap.Killed, nil
}

// LoadTrace returns the task snapshot for a trace, preferring KV when populated.
func LoadTrace(ctx colony.Context, ledger taskledger.Ledger, traceID string) (taskledger.TraceSnapshot, Source, error) {
	if traceID == "" {
		return taskledger.TraceSnapshot{}, "", fmt.Errorf("trace id is required")
	}
	if ledger != nil {
		snap, err := ledger.Snapshot(traceID)
		if err != nil {
			return taskledger.TraceSnapshot{}, "", err
		}
		if len(snap.Tasks) > 0 {
			return snap, SourceKV, nil
		}
	}
	snap, err := runs.LoadTraceTasksFromFS(ctx.ColonyRoot, traceID)
	if err != nil {
		return taskledger.TraceSnapshot{}, "", err
	}
	return snap, SourceFS, nil
}

// CreateInput describes a new task to publish via task.plan.
type CreateInput struct {
	TraceID   string
	TaskID    string
	Title     string
	Body      string
	Bee       string
	Sector    string
	Intent    string
	Review    string
	DependsOn []string
	Autorun   bool
	AgentID   string
}

// CreateResult is returned after a task is created.
type CreateResult struct {
	TraceID string
	TaskID  string
	Bee     string
	Autorun bool
}

// Create publishes task.plan and optionally task.ready for a new task.
func Create(ctx context.Context, session *LedgerSession, in CreateInput) (CreateResult, error) {
	if session == nil || session.Publisher == nil {
		return CreateResult{}, fmt.Errorf("nats url not configured (task create requires NATS)")
	}

	resolvedTitle := DeriveTitle(in.Title, in.Body)
	if resolvedTitle == "" && strings.TrimSpace(in.Body) == "" {
		return CreateResult{}, fmt.Errorf("title and/or body is required")
	}

	traceID := in.TraceID
	if traceID == "" {
		id, err := colony.NewTraceID()
		if err != nil {
			return CreateResult{}, err
		}
		traceID = id
	}
	if trailconfig.IsNewTrail(session.Colony.ColonyRoot, traceID) {
		if _, err := trailconfig.Ensure(session.Colony, traceID); err != nil {
			return CreateResult{}, fmt.Errorf("task config: %w", err)
		}
	}

	agentID := in.AgentID
	if agentID == "" {
		agentID = "cli"
	}
	// Task creation is a manual admission path: record a known non-cue origin
	// before seeding or publishing, and never invent a cue identity here.
	if session.Colony.ColonyRoot != "" {
		if _, _, err := runs.EnsureTrailOrigin(session.Colony.ColonyRoot, traceID, runs.TrailOrigin{
			Kind:   runs.OriginKindManual,
			Source: "task.create",
			Actor:  agentID,
		}); err != nil {
			return CreateResult{}, fmt.Errorf("task origin: %w", err)
		}
	}

	taskID := in.TaskID
	if taskID == "" {
		id, err := colony.NewTaskID()
		if err != nil {
			return CreateResult{}, err
		}
		taskID = id
	}

	manifest, err := colony.LoadColony(session.Colony.ColonyRoot)
	if err != nil {
		return CreateResult{}, err
	}
	bee := colony.EffectiveTaskBee(in.Bee, manifest.Defaults)
	if in.Sector != "" {
		if _, err := manifest.ResolveSector(in.Sector); err != nil {
			return CreateResult{}, err
		}
	}

	if session.Ledger != nil {
		if _, err := energy.Seed(ctx, session.Ledger, session.Publisher, energy.SeedInput{
			TraceID: traceID,
			Budget:  manifest.ResolvedEnergyBudget(),
			AgentID: agentID,
		}); err != nil {
			return CreateResult{}, err
		}
	}

	spec := protocol.TaskSpec{
		TaskID:    taskID,
		Title:     resolvedTitle,
		Body:      strings.TrimSpace(in.Body),
		Bee:       bee,
		Sector:    in.Sector,
		Intent:    in.Intent,
		Review:    protocol.TaskReviewPolicy(strings.TrimSpace(in.Review)),
		DependsOn: ParseDependsOn(in.DependsOn),
	}
	bees, err := session.Colony.LoadAllBees()
	if err != nil {
		return CreateResult{}, err
	}
	if err := colony.ValidateTaskReviewPolicy(spec, bees, manifest.Defaults); err != nil {
		return CreateResult{}, err
	}
	// A typo in --depends-on used to be published as-is: the task then waited on
	// an id that never completes, so it stayed planned and the final gate never
	// opened. Refuse the create while the operator is still looking at it.
	if session.Ledger != nil {
		snap, err := session.Ledger.Snapshot(traceID)
		if err != nil {
			return CreateResult{}, err
		}
		if err := taskledger.ValidateDependencies(snap, spec); err != nil {
			return CreateResult{}, fmt.Errorf("task %s: invalid depends-on: %w", taskID, err)
		}
	}
	planEv, err := PlanEvent(traceID, agentID, spec)
	if err != nil {
		return CreateResult{}, err
	}
	if err := session.Publisher.PublishEvent(ctx, planEv); err != nil {
		return CreateResult{}, err
	}

	if in.Autorun {
		readyEv, err := ReadyEvent(traceID, agentID, taskledger.TaskSnapshot{
			TaskID: taskID,
			Title:  resolvedTitle,
			Body:   strings.TrimSpace(in.Body),
			Bee:    bee,
			Sector: in.Sector,
			Intent: in.Intent,
		}, manifest.Defaults)
		if err != nil {
			return CreateResult{}, err
		}
		if err := session.Publisher.PublishEvent(ctx, readyEv); err != nil {
			return CreateResult{}, err
		}
	}

	return CreateResult{
		TraceID: traceID,
		TaskID:  taskID,
		Bee:     bee,
		Autorun: in.Autorun,
	}, nil
}

// Start publishes task.ready for one eligible task in a trace.
func Start(ctx context.Context, session *LedgerSession, traceID, taskID, agentID string) ([]taskledger.TaskSnapshot, error) {
	if session == nil || session.Publisher == nil {
		return nil, fmt.Errorf("nats url not configured (task start requires JetStream KV)")
	}
	if traceID == "" {
		return nil, fmt.Errorf("trace id is required")
	}

	snap, err := session.Ledger.Snapshot(traceID)
	if err != nil {
		return nil, err
	}
	toStart, err := TasksToStart(snap, taskID)
	if err != nil {
		return nil, err
	}
	if agentID == "" {
		agentID = "cli"
	}
	manifest, err := colony.LoadColony(session.Colony.ColonyRoot)
	if err != nil {
		return nil, err
	}

	return publishReady(ctx, session, traceID, agentID, toStart, manifest.Defaults)
}

func publishReady(ctx context.Context, session *LedgerSession, traceID, agentID string, tasks []taskledger.TaskSnapshot, defaults colony.Defaults) ([]taskledger.TaskSnapshot, error) {
	var started []taskledger.TaskSnapshot
	for _, task := range tasks {
		ev, err := ReadyEvent(traceID, agentID, task, defaults)
		if err != nil {
			return nil, err
		}
		if err := session.Publisher.PublishEvent(ctx, ev); err != nil {
			return nil, err
		}
		started = append(started, task)
	}
	return started, nil
}

// Retry publishes task.ready to re-queue a failed or stuck running task.
func Retry(ctx context.Context, session *LedgerSession, traceID, taskID, agentID string) (taskledger.TaskSnapshot, error) {
	if err := validateRetryInputs(session, traceID, taskID); err != nil {
		return taskledger.TaskSnapshot{}, err
	}

	snap, err := session.Ledger.Snapshot(traceID)
	if err != nil {
		return taskledger.TaskSnapshot{}, err
	}
	task, err := taskledger.CanRetry(snap, taskID)
	if err != nil {
		return taskledger.TaskSnapshot{}, err
	}
	if agentID == "" {
		agentID = "cli"
	}
	manifest, err := colony.LoadColony(session.Colony.ColonyRoot)
	if err != nil {
		return taskledger.TaskSnapshot{}, err
	}

	ev, err := ReadyEvent(traceID, agentID, task, manifest.Defaults)
	if err != nil {
		return taskledger.TaskSnapshot{}, err
	}
	if err := session.Publisher.PublishEvent(ctx, ev); err != nil {
		return taskledger.TaskSnapshot{}, err
	}
	return task, nil
}

func validateRetryInputs(session *LedgerSession, traceID, taskID string) error {
	if session == nil || session.Publisher == nil {
		return fmt.Errorf("nats url not configured (task retry requires JetStream KV)")
	}
	if traceID == "" {
		return fmt.Errorf("trace id is required")
	}
	if taskID == "" {
		return fmt.Errorf("task id is required")
	}
	return nil
}

// CanCloseTask reports whether a task may be retired from the UI.
func CanCloseTask(snap taskledger.TraceSnapshot, taskID string) bool {
	_, err := taskledger.CanClose(snap, taskID)
	return err == nil
}

// Close retires one planned or ready task by publishing task.status with
// cancelled or skipped. It writes no other task and drops no dependency edge:
// a sibling that depended on the retired task keeps its edge, so doctor still
// names the trail and task repair stays the explicit remedy.
func Close(ctx context.Context, session *LedgerSession, traceID, taskID string, status protocol.TaskStatus, reason, agentID string) (taskledger.TaskSnapshot, error) {
	if traceID == "" {
		return taskledger.TaskSnapshot{}, fmt.Errorf("trace id is required")
	}
	if taskID == "" {
		return taskledger.TaskSnapshot{}, fmt.Errorf("task id is required")
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return taskledger.TaskSnapshot{}, fmt.Errorf("task reason is required")
	}
	switch status {
	case protocol.TaskStatusCancelled, protocol.TaskStatusSkipped:
	default:
		return taskledger.TaskSnapshot{}, fmt.Errorf("task close status %q is not cancelled or skipped", status)
	}
	if session == nil {
		return taskledger.TaskSnapshot{}, fmt.Errorf("nats url not configured (task cancel and skip require JetStream KV)")
	}

	snap, _, err := LoadTrace(session.Colony, session.Ledger, traceID)
	if err != nil {
		return taskledger.TaskSnapshot{}, err
	}
	task, err := taskledger.CanClose(snap, taskID)
	if err != nil {
		if errors.Is(err, taskledger.ErrTaskNotFound) {
			return taskledger.TaskSnapshot{}, fmt.Errorf("task %q not found in trace %s", taskID, traceID)
		}
		return taskledger.TaskSnapshot{}, err
	}
	if session.Publisher == nil {
		return taskledger.TaskSnapshot{}, fmt.Errorf("nats url not configured (task cancel and skip require JetStream KV)")
	}
	if agentID == "" {
		agentID = "cli"
	}

	ev, err := protocol.NewEvent(traceID, agentID, 0, protocol.EventSignal, protocol.TaskStatusPayload{
		Kind:    protocol.TaskEventStatus,
		TaskID:  task.TaskID,
		Status:  status,
		Summary: reason,
	})
	if err != nil {
		return taskledger.TaskSnapshot{}, err
	}
	if err := session.Publisher.PublishEvent(ctx, ev); err != nil {
		return taskledger.TaskSnapshot{}, err
	}
	return task, nil
}

// TasksToStart resolves which task(s) should receive task.ready.
func TasksToStart(snap taskledger.TraceSnapshot, taskID string) ([]taskledger.TaskSnapshot, error) {
	if taskID != "" {
		task, err := taskledger.CanStart(snap, taskID)
		if err == taskledger.ErrTaskAlreadyReady {
			return nil, fmt.Errorf("task %q is already ready", taskID)
		}
		if err != nil {
			return nil, err
		}
		return []taskledger.TaskSnapshot{task}, nil
	}
	eligible := taskledger.EligiblePlanned(snap)
	if len(eligible) == 0 {
		return nil, taskledger.ErrNoEligibleTasks
	}
	return []taskledger.TaskSnapshot{eligible[0]}, nil
}

// PlanEvent builds an INSIGHT/task.plan event.
func PlanEvent(traceID, agentID string, spec protocol.TaskSpec) (protocol.Event, error) {
	return protocol.NewEvent(traceID, agentID, 0, protocol.EventInsight, protocol.TaskPlanPayload{
		Kind:  protocol.TaskEventPlan,
		Tasks: []protocol.TaskSpec{spec},
	})
}

// ReadyEvent builds a SIGNAL/task.ready event.
func ReadyEvent(traceID, agentID string, task taskledger.TaskSnapshot, defaults colony.Defaults) (protocol.Event, error) {
	bee := colony.EffectiveTaskBee(task.Bee, defaults)
	return protocol.NewEvent(traceID, agentID, 0, protocol.EventSignal, protocol.TaskReadyPayload{
		Kind:            protocol.TaskEventReady,
		TaskID:          task.TaskID,
		Title:           task.Title,
		Body:            task.Body,
		Bee:             bee,
		Sector:          task.Sector,
		Intent:          task.Intent,
		CueID:           task.CueID,
		CueInvocationID: task.CueInvocationID,
	})
}

// DeriveTitle returns an explicit title or the first non-empty body line.
func DeriveTitle(title, body string) string {
	if strings.TrimSpace(title) != "" {
		return strings.TrimSpace(title)
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 120 {
				return line[:120]
			}
			return line
		}
	}
	return ""
}

// ParseDependsOn splits comma-separated dependency lists.
func ParseDependsOn(values []string) []string {
	var out []string
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// CanStartTask reports whether a task may be started from the UI.
func CanStartTask(snap taskledger.TraceSnapshot, taskID string) bool {
	_, err := taskledger.CanStart(snap, taskID)
	return err == nil
}

// CanRetryTask reports whether a task may be retried from the UI.
func CanRetryTask(snap taskledger.TraceSnapshot, taskID string) bool {
	_, err := taskledger.CanRetry(snap, taskID)
	return err == nil
}
