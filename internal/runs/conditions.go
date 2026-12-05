package runs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// ConditionDirName is the reserved trace subdirectory holding condition
	// admission decisions.
	ConditionDirName = "conditions"
	// ConditionIndexFileName is the compact append-only decision index.
	ConditionIndexFileName = "index.ndjson"
	// ConditionDecisionFileName is the full decision object in one evaluation
	// directory.
	ConditionDecisionFileName = "decision.json"
	// ConditionEventFileName carries the full event envelope the predicate saw.
	ConditionEventFileName = "event.json"
	// ConditionPayloadFileName carries only the event payload.
	ConditionPayloadFileName = "payload.json"
	// ConditionStdoutFileName and ConditionStderrFileName retain the captured
	// output, capped by the runtime runner.
	ConditionStdoutFileName = "stdout.txt"
	ConditionStderrFileName = "stderr.txt"
	// ConditionSchemaVersion is the decision record schema this runtime writes.
	ConditionSchemaVersion = 1
)

// ConditionDecision is one durable admission decision. It is written before the
// verdict is acted on and is the audit source for a skipped reaction.
type ConditionDecision struct {
	SchemaVersion  int       `json:"schemaVersion"`
	EvaluationID   string    `json:"evaluationId"`
	EvaluatedAt    time.Time `json:"evaluatedAt"`
	TraceID        string    `json:"traceId"`
	EventID        string    `json:"eventId,omitempty"`
	EventType      string    `json:"eventType"`
	EventKind      string    `json:"eventKind,omitempty"`
	EventAgentID   string    `json:"eventAgentId,omitempty"`
	Bee            string    `json:"bee"`
	RuleIndex      int       `json:"ruleIndex"`
	Command        []string  `json:"command"`
	CommandHash    string    `json:"commandHash"`
	ConfigRef      string    `json:"configRef,omitempty"`
	ConfigRevision int       `json:"configRevision,omitempty"`
	Workspace      string    `json:"workspace"`
	TimeoutMs      int64     `json:"timeoutMs"`
	ExitCode       int       `json:"exitCode"`
	Verdict        string    `json:"verdict"`
	TimedOut       bool      `json:"timedOut,omitempty"`
	Signaled       bool      `json:"signaled,omitempty"`
	Signal         string    `json:"signal,omitempty"`
	DurationMs     int64     `json:"durationMs"`
	StdoutTail     string    `json:"stdoutTail,omitempty"`
	StderrTail     string    `json:"stderrTail,omitempty"`
	Truncated      bool      `json:"truncated,omitempty"`
	OnError        string    `json:"onError,omitempty"`
	Error          string    `json:"error,omitempty"`
}

// conditionIndexEntry is the compact projection appended to the index. Tails
// stay in the per-evaluation directory so the index remains cheap to scan.
type conditionIndexEntry struct {
	SchemaVersion  int       `json:"schemaVersion"`
	EvaluationID   string    `json:"evaluationId"`
	EvaluatedAt    time.Time `json:"evaluatedAt"`
	TraceID        string    `json:"traceId"`
	EventID        string    `json:"eventId,omitempty"`
	EventType      string    `json:"eventType"`
	EventKind      string    `json:"eventKind,omitempty"`
	EventAgentID   string    `json:"eventAgentId,omitempty"`
	Bee            string    `json:"bee"`
	RuleIndex      int       `json:"ruleIndex"`
	CommandHash    string    `json:"commandHash"`
	ConfigRef      string    `json:"configRef,omitempty"`
	ConfigRevision int       `json:"configRevision,omitempty"`
	Workspace      string    `json:"workspace"`
	TimeoutMs      int64     `json:"timeoutMs"`
	ExitCode       int       `json:"exitCode"`
	Verdict        string    `json:"verdict"`
	TimedOut       bool      `json:"timedOut,omitempty"`
	Signaled       bool      `json:"signaled,omitempty"`
	Signal         string    `json:"signal,omitempty"`
	DurationMs     int64     `json:"durationMs"`
	Truncated      bool      `json:"truncated,omitempty"`
	OnError        string    `json:"onError,omitempty"`
	Error          string    `json:"error,omitempty"`
}

// ConditionsRoot returns .paseka/runs/<traceId>/conditions/.
func ConditionsRoot(colonyRoot, traceID string) string {
	return filepath.Join(colonyRoot, ".paseka", "runs", traceID, ConditionDirName)
}

// ConditionEvaluationDir returns the directory for one evaluation.
func ConditionEvaluationDir(colonyRoot, traceID, evaluationID string) string {
	return filepath.Join(ConditionsRoot(colonyRoot, traceID), evaluationID)
}

// ConditionEventPath returns the full event JSON file path for one evaluation.
func ConditionEventPath(colonyRoot, traceID, evaluationID string) string {
	return filepath.Join(ConditionEvaluationDir(colonyRoot, traceID, evaluationID), ConditionEventFileName)
}

// ConditionPayloadPath returns the payload JSON file path for one evaluation.
func ConditionPayloadPath(colonyRoot, traceID, evaluationID string) string {
	return filepath.Join(ConditionEvaluationDir(colonyRoot, traceID, evaluationID), ConditionPayloadFileName)
}

// NewConditionEvaluationID derives a stable-ish identity for one evaluation.
// The timestamp keeps two evaluations of the same event and rule distinct while
// the hash keeps the directory name short and path-safe.
func NewConditionEvaluationID(traceID, eventID, bee string, ruleIndex int, at time.Time) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		strings.TrimSpace(traceID),
		strings.TrimSpace(eventID),
		strings.TrimSpace(bee),
		fmt.Sprintf("%d", ruleIndex),
		fmt.Sprintf("%d", at.UTC().UnixNano()),
	}, "\x00")))
	return "cond-" + hex.EncodeToString(sum[:8])
}

// WriteConditionDecision persists one decision and appends its compact index
// entry. The decision directory also carries stdout and stderr; the caller has
// already written the event and payload files the script saw.
func WriteConditionDecision(colonyRoot string, decision ConditionDecision, stdout, stderr []byte) (string, error) {
	if decision.EvaluationID == "" {
		return "", fmt.Errorf("runs: condition evaluation id is required")
	}
	if err := validateTrailRecordIDs(colonyRoot, decision.TraceID, decision.EvaluationID); err != nil {
		return "", err
	}
	if decision.SchemaVersion == 0 {
		decision.SchemaVersion = ConditionSchemaVersion
	}
	if decision.EvaluatedAt.IsZero() {
		decision.EvaluatedAt = time.Now().UTC()
	}
	dir := ConditionEvaluationDir(colonyRoot, decision.TraceID, decision.EvaluationID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("runs: mkdir condition decision: %w", err)
	}
	data, err := json.MarshalIndent(decision, "", "  ")
	if err != nil {
		return "", fmt.Errorf("runs: encode condition decision: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(dir, ConditionDecisionFileName), append(data, '\n'), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, ConditionStdoutFileName), stdout, 0o644); err != nil {
		return "", fmt.Errorf("runs: write condition stdout: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ConditionStderrFileName), stderr, 0o644); err != nil {
		return "", fmt.Errorf("runs: write condition stderr: %w", err)
	}
	if err := appendConditionIndex(colonyRoot, decision); err != nil {
		return "", err
	}
	return dir, nil
}

func appendConditionIndex(colonyRoot string, decision ConditionDecision) error {
	entry := conditionIndexEntry{
		SchemaVersion:  decision.SchemaVersion,
		EvaluationID:   decision.EvaluationID,
		EvaluatedAt:    decision.EvaluatedAt,
		TraceID:        decision.TraceID,
		EventID:        decision.EventID,
		EventType:      decision.EventType,
		EventKind:      decision.EventKind,
		EventAgentID:   decision.EventAgentID,
		Bee:            decision.Bee,
		RuleIndex:      decision.RuleIndex,
		CommandHash:    decision.CommandHash,
		ConfigRef:      decision.ConfigRef,
		ConfigRevision: decision.ConfigRevision,
		Workspace:      decision.Workspace,
		TimeoutMs:      decision.TimeoutMs,
		ExitCode:       decision.ExitCode,
		Verdict:        decision.Verdict,
		TimedOut:       decision.TimedOut,
		Signaled:       decision.Signaled,
		Signal:         decision.Signal,
		DurationMs:     decision.DurationMs,
		Truncated:      decision.Truncated,
		OnError:        decision.OnError,
		Error:          decision.Error,
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("runs: encode condition index: %w", err)
	}
	root := ConditionsRoot(colonyRoot, decision.TraceID)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("runs: mkdir conditions: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(root, ConditionIndexFileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("runs: open condition index: %w", err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("runs: append condition index: %w", err)
	}
	return nil
}

// ListConditionDecisions reads the compact append-only index for a trace.
func ListConditionDecisions(colonyRoot, traceID string) ([]ConditionDecision, error) {
	if err := validateTrailRecordIDs(colonyRoot, traceID, "index"); err != nil {
		return nil, err
	}
	path := filepath.Join(ConditionsRoot(colonyRoot, traceID), ConditionIndexFileName)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("runs: read condition index: %w", err)
	}
	defer func() { _ = f.Close() }()
	var out []ConditionDecision
	scanner := newLineScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry conditionIndexEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return nil, fmt.Errorf("runs: parse condition index: %w", err)
		}
		out = append(out, ConditionDecision{
			SchemaVersion:  entry.SchemaVersion,
			EvaluationID:   entry.EvaluationID,
			EvaluatedAt:    entry.EvaluatedAt,
			TraceID:        entry.TraceID,
			EventID:        entry.EventID,
			EventType:      entry.EventType,
			EventKind:      entry.EventKind,
			EventAgentID:   entry.EventAgentID,
			Bee:            entry.Bee,
			RuleIndex:      entry.RuleIndex,
			CommandHash:    entry.CommandHash,
			ConfigRef:      entry.ConfigRef,
			ConfigRevision: entry.ConfigRevision,
			Workspace:      entry.Workspace,
			TimeoutMs:      entry.TimeoutMs,
			ExitCode:       entry.ExitCode,
			Verdict:        entry.Verdict,
			TimedOut:       entry.TimedOut,
			Signaled:       entry.Signaled,
			Signal:         entry.Signal,
			DurationMs:     entry.DurationMs,
			Truncated:      entry.Truncated,
			OnError:        entry.OnError,
			Error:          entry.Error,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("runs: scan condition index: %w", err)
	}
	return out, nil
}

// ReadConditionDecision reads the full decision object for one evaluation.
func ReadConditionDecision(colonyRoot, traceID, evaluationID string) (ConditionDecision, bool, error) {
	if err := validateTrailRecordIDs(colonyRoot, traceID, evaluationID); err != nil {
		return ConditionDecision{}, false, err
	}
	path := filepath.Join(ConditionEvaluationDir(colonyRoot, traceID, evaluationID), ConditionDecisionFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ConditionDecision{}, false, nil
		}
		return ConditionDecision{}, false, fmt.Errorf("runs: read condition decision: %w", err)
	}
	var decision ConditionDecision
	if err := json.Unmarshal(data, &decision); err != nil {
		return ConditionDecision{}, false, fmt.Errorf("runs: parse condition decision: %w", err)
	}
	return decision, true, nil
}

// ReadConditionOutput reads the captured stdout and stderr for one evaluation.
func ReadConditionOutput(colonyRoot, traceID, evaluationID string) (stdout, stderr []byte, err error) {
	dir := ConditionEvaluationDir(colonyRoot, traceID, evaluationID)
	stdout, err = os.ReadFile(filepath.Join(dir, ConditionStdoutFileName))
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	stderr, err = os.ReadFile(filepath.Join(dir, ConditionStderrFileName))
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	return stdout, stderr, nil
}
