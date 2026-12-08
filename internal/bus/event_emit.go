package bus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/trailconfig"
)

// TaskSnapshotProvider loads the task ledger snapshot for a trace when one is
// available. A false return means the producer has no snapshot to validate
// against, so the producer-side dependency check is skipped.
type TaskSnapshotProvider func(traceID string) (taskledger.TraceSnapshot, bool)

// ProcessEventInput validates stdin JSON and optionally publishes to NATS.
// When publish is true and colonyRoot is set, the event is also appended to
// .paseka/runs/<traceId>/<agentId>/events.ndjson for the emitting agent run.
// When deferEmit is true, the event is validated and appended to pending.ndjson
// instead of publishing; colonyRoot and an existing run directory are required.
func ProcessEventInput(ctx context.Context, pub Publisher, subjectPrefix string, raw []byte, defaultAgentID string, publish bool, deferEmit bool, colonyRoot string) (protocol.EventCLIResult, error) {
	return processEventInput(ctx, pub, subjectPrefix, raw, defaultAgentID, publish, deferEmit, colonyRoot, nil)
}

// ProcessEventInputWithSnapshot is ProcessEventInput plus a task-ledger snapshot
// provider. A task.plan is checked against that snapshot before it is accepted
// or queued, so an unsatisfiable dependency fails while the publisher can still
// correct it in one pass.
func ProcessEventInputWithSnapshot(ctx context.Context, pub Publisher, subjectPrefix string, raw []byte, defaultAgentID string, publish bool, deferEmit bool, colonyRoot string, snapshots TaskSnapshotProvider) (protocol.EventCLIResult, error) {
	return processEventInput(ctx, pub, subjectPrefix, raw, defaultAgentID, publish, deferEmit, colonyRoot, snapshots)
}

func processEventInput(ctx context.Context, pub Publisher, subjectPrefix string, raw []byte, defaultAgentID string, publish bool, deferEmit bool, colonyRoot string, snapshots TaskSnapshotProvider) (protocol.EventCLIResult, error) {
	in, err := protocol.ParseEventInput(raw)
	if err != nil {
		var verr *protocol.ValidationError
		if ok := asValidationError(err, &verr); ok {
			return protocol.EventCLIResult{
				OK:      false,
				Error:   verr.Code,
				Details: verr.Details,
			}, nil
		}
		return protocol.EventCLIResult{}, err
	}

	if details := in.Validate(); len(details) > 0 {
		return protocol.EventCLIResult{
			OK:      false,
			Error:   "schema_validation_failed",
			Details: details,
		}, nil
	}

	// A task.plan's dependencies are a producer-side graph: the reducer stays
	// tolerant so old trails replay, but a publisher with a snapshot has no
	// excuse for parking a trail on an edge that can never complete.
	if details := validateTaskPlanDependencies(in.TraceID, in.Payload, colonyRoot, snapshots); len(details) > 0 {
		return protocol.EventCLIResult{
			OK:      false,
			Error:   "dependency_validation_failed",
			TraceID: in.TraceID,
			Type:    in.Type,
			Kind:    protocol.PayloadKind(in.Payload),
			Details: details,
		}, nil
	}

	if rejected := rejectInvalidWorktreeBranch(in.Payload, colonyRoot); rejected != nil {
		return *rejected, nil
	}

	ev, err := in.ToEvent(defaultAgentID)
	if err != nil {
		var verr *protocol.ValidationError
		if ok := asValidationError(err, &verr); ok {
			return protocol.EventCLIResult{
				OK:      false,
				Error:   verr.Code,
				Details: verr.Details,
			}, nil
		}
		return protocol.EventCLIResult{}, err
	}

	stampRunProvenance(colonyRoot, &ev)

	kind := protocol.PayloadKind(ev.Payload)
	subject := ""
	if subjectPrefix != "" {
		subject = EventSubject(subjectPrefix, ev)
	}

	if deferEmit {
		return deferEmitEvent(colonyRoot, subject, kind, ev), nil
	}

	if !publish {
		return protocol.EventCLIResult{
			OK:      true,
			TraceID: ev.TraceID,
			Type:    ev.Type,
			Kind:    kind,
			Subject: subject,
		}, nil
	}

	if pub == nil {
		return protocol.EventCLIResult{
			OK:    false,
			Error: "nats_not_configured",
			Details: []protocol.ValidationDetail{{
				Path:    "",
				Message: "NATS URL is not configured for this colony",
			}},
		}, nil
	}

	// Bind the trail before its first event is published. The runtime repeats
	// this check, but an emit that reaches the bus first must not leave a trail
	// routable without the configuration snapshot that describes it.
	if colonyRoot != "" && trailconfig.IsNewTrail(colonyRoot, ev.TraceID) {
		if _, err := trailconfig.EnsureForRoot(colonyRoot, ev.TraceID); err != nil && !errors.Is(err, trailconfig.ErrNotColony) {
			return protocol.EventCLIResult{
				OK:      false,
				Error:   "config_capture_failed",
				TraceID: ev.TraceID,
				Type:    ev.Type,
				Kind:    kind,
				Details: []protocol.ValidationDetail{{
					Path:    "",
					Message: err.Error(),
				}},
			}, nil
		}
		if _, _, err := runs.EnsureTrailOrigin(colonyRoot, ev.TraceID, runs.TrailOrigin{
			Kind:   runs.OriginKindOther,
			Source: "event.emit",
			Actor:  ev.AgentID,
		}); err != nil {
			return protocol.EventCLIResult{
				OK:      false,
				Error:   "origin_capture_failed",
				TraceID: ev.TraceID,
				Type:    ev.Type,
				Kind:    kind,
				Details: []protocol.ValidationDetail{{
					Path:    "",
					Message: err.Error(),
				}},
			}, nil
		}
	}

	// The run-directory audit is the emit's authority check, not a postscript.
	// It must pass before the event reaches the bus, or an unrecorded sender
	// could publish a control event and only learn afterwards that it failed.
	eventLogPath, err := appendRunAuditLog(colonyRoot, ev)
	if err != nil {
		return protocol.EventCLIResult{
			OK:      false,
			Error:   "audit_log_failed",
			TraceID: ev.TraceID,
			Type:    ev.Type,
			Kind:    kind,
			Subject: subject,
			Details: []protocol.ValidationDetail{{
				Path:    "",
				Message: err.Error(),
			}},
		}, nil
	}

	if err := pub.PublishEvent(ctx, ev); err != nil {
		return protocol.EventCLIResult{
			OK:    false,
			Error: "publish_failed",
			Details: []protocol.ValidationDetail{{
				Path:    "",
				Message: err.Error(),
			}},
		}, nil
	}

	return protocol.EventCLIResult{
		OK:           true,
		TraceID:      ev.TraceID,
		Type:         ev.Type,
		Kind:         kind,
		Subject:      subject,
		EventLogPath: eventLogPath,
	}, nil
}

// ReadEventInput reads one JSON object from stdin.
func ReadEventInput(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("bus: read stdin: %w", err)
	}
	if len(data) == 0 {
		return nil, &protocol.ValidationError{
			Code: "invalid_json",
			Details: []protocol.ValidationDetail{{
				Path:    "",
				Message: "stdin is empty; expected one JSON object",
			}},
		}
	}
	return data, nil
}

// WriteEventCLIResult prints a machine-readable result as JSON.
func WriteEventCLIResult(w io.Writer, result protocol.EventCLIResult) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}

func asValidationError(err error, target **protocol.ValidationError) bool {
	if err == nil {
		return false
	}
	verr, ok := err.(*protocol.ValidationError)
	if !ok {
		return false
	}
	*target = verr
	return true
}

// rejectInvalidWorktreeBranch checks a worktree.branch payload when the colony
// root is available. A malformed payload is left to schema validation.
func rejectInvalidWorktreeBranch(payload json.RawMessage, colonyRoot string) *protocol.EventCLIResult {
	if colonyRoot == "" || protocol.PayloadKind(payload) != string(protocol.InsightWorktreeBranch) {
		return nil
	}
	var p protocol.WorktreeBranchPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil
	}
	details := protocol.ValidateBranchRef(p.Branch, colonyRoot)
	if len(details) == 0 {
		return nil
	}
	return &protocol.EventCLIResult{
		OK:      false,
		Error:   "schema_validation_failed",
		Details: details,
	}
}

// deferEmitEvent queues one validated event for flush after the run succeeds.
func deferEmitEvent(colonyRoot, subject, kind string, ev protocol.Event) protocol.EventCLIResult {
	if IsDeferDenied(kind) {
		return protocol.EventCLIResult{
			OK:      false,
			Error:   "defer_denied",
			TraceID: ev.TraceID,
			Type:    ev.Type,
			Kind:    kind,
			Details: []protocol.ValidationDetail{{
				Path:    "payload.kind",
				Message: fmt.Sprintf("kind %q cannot be deferred; use live emit", kind),
			}},
		}
	}
	if colonyRoot == "" {
		return protocol.EventCLIResult{
			OK:    false,
			Error: "run_required",
			Details: []protocol.ValidationDetail{{
				Path:    "",
				Message: "colony root is required for deferred emit",
			}},
		}
	}
	pendingPath, err := deferEvent(colonyRoot, ev)
	if err != nil {
		return protocol.EventCLIResult{
			OK:      false,
			Error:   "defer_failed",
			TraceID: ev.TraceID,
			Type:    ev.Type,
			Kind:    kind,
			Details: []protocol.ValidationDetail{{
				Path:    "",
				Message: err.Error(),
			}},
		}
	}
	return protocol.EventCLIResult{
		OK:          true,
		Deferred:    true,
		TraceID:     ev.TraceID,
		Type:        ev.Type,
		Kind:        kind,
		Subject:     subject,
		PendingPath: pendingPath,
	}
}

// validateTaskPlanDependencies checks a task.plan against the trace snapshot.
// It returns no details when the payload is not a plan or no snapshot is
// available: the check augments emit, it never turns an unreadable ledger into
// a refused publish.
func validateTaskPlanDependencies(traceID string, payload json.RawMessage, colonyRoot string, snapshots TaskSnapshotProvider) []protocol.ValidationDetail {
	var plan protocol.TaskPlanPayload
	if err := json.Unmarshal(payload, &plan); err != nil || plan.Kind != protocol.TaskEventPlan {
		return nil
	}
	snapshot, ok := taskSnapshotFor(traceID, colonyRoot, snapshots)
	if !ok {
		return nil
	}
	if err := taskledger.ValidateDependencies(snapshot, plan.Tasks...); err != nil {
		var details []protocol.ValidationDetail
		for _, problem := range strings.Split(err.Error(), "\n") {
			details = append(details, protocol.ValidationDetail{
				Path:    "payload.tasks.dependsOn",
				Message: problem,
			})
		}
		details = append(details, protocol.ValidationDetail{
			Path:    "traceId",
			Message: fmt.Sprintf("existing task ids: %s", formatTaskIDs(snapshot)),
		})
		return details
	}
	return nil
}

// taskSnapshotFor prefers the caller's ledger-backed provider and falls back to
// the trail's filesystem task projection, the same read path `task list` uses
// when no broker is available.
func taskSnapshotFor(traceID, colonyRoot string, snapshots TaskSnapshotProvider) (taskledger.TraceSnapshot, bool) {
	if strings.TrimSpace(traceID) == "" {
		return taskledger.TraceSnapshot{}, false
	}
	if snapshots != nil {
		if snapshot, ok := snapshots(traceID); ok {
			return snapshot, true
		}
	}
	if strings.TrimSpace(colonyRoot) == "" {
		return taskledger.TraceSnapshot{}, false
	}
	snapshot, err := runs.LoadTraceTasksFromFS(colonyRoot, traceID)
	if err != nil {
		return taskledger.TraceSnapshot{}, false
	}
	return snapshot, true
}

func formatTaskIDs(snapshot taskledger.TraceSnapshot) string {
	ids := make([]string, 0, len(snapshot.Tasks))
	for id := range snapshot.Tasks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return "none"
	}
	return strings.Join(ids, ", ")
}

func appendRunAuditLog(colonyRoot string, ev protocol.Event) (string, error) {
	if colonyRoot == "" {
		return "", fmt.Errorf("colony root is required to write run audit log")
	}
	if ev.TraceID == "" || ev.AgentID == "" {
		return "", fmt.Errorf("traceId and agentId are required to write run audit log")
	}

	runDir := runs.Dir{
		ColonyRoot: colonyRoot,
		TraceID:    ev.TraceID,
		AgentID:    ev.AgentID,
	}
	if _, err := os.Stat(runDir.Root()); err != nil {
		return "", fmt.Errorf("run directory not found for trace %s agent %s: %w", ev.TraceID, ev.AgentID, err)
	}
	if err := runDir.AppendEvent(ev); err != nil {
		return "", fmt.Errorf("append events.ndjson: %w", err)
	}
	abs, err := filepath.Abs(runDir.EventsPath())
	if err != nil {
		return runDir.EventsPath(), nil
	}
	return abs, nil
}
