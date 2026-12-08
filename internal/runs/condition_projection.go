package runs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// ConditionProjectionSchemaVersion is the version of the read-only
	// condition decision projection shared by the CLI, trail metrics, and the
	// Console.
	ConditionProjectionSchemaVersion = 1

	// ConditionWarningGroup names the diagnostics produced while reading the
	// condition decision store.
	ConditionWarningGroup = "conditions"

	// ConditionPatternAllSkip and ConditionPatternAllError make a degenerate
	// predicate visible as a pattern: every evaluation reached the same verdict.
	ConditionPatternAllSkip  = "all-skip"
	ConditionPatternAllError = "all-error"
)

// ConditionDecisions is the read-only projection of one trail's condition
// decision store. It merges the compact append-only index with the per
// evaluation decision records, so a damaged index line or a missing record
// costs only its own diagnostic and never hides the valid decisions.
type ConditionDecisions struct {
	SchemaVersion int                        `json:"schemaVersion"`
	TraceID       string                     `json:"traceId"`
	ObservedAt    time.Time                  `json:"observedAt"`
	Summary       ConditionEvaluationSummary `json:"summary"`
	Decisions     []ConditionDecision        `json:"decisions"`
	Coverage      string                     `json:"coverage"`
	Warnings      []MetricsWarning           `json:"warnings"`
}

// ConditionEvaluationSummary is the aggregate a trail metric or a shell
// overview reports. Durations are milliseconds from the recorded decisions.
// Pattern is set only when every evaluation reached the same verdict.
type ConditionEvaluationSummary struct {
	Total             int     `json:"total"`
	Run               int     `json:"run"`
	Skip              int     `json:"skip"`
	Error             int     `json:"error"`
	Other             int     `json:"other,omitempty"`
	DurationMs        int64   `json:"durationMs"`
	AverageDurationMs float64 `json:"averageDurationMs"`
	MinDurationMs     int64   `json:"minDurationMs"`
	MaxDurationMs     int64   `json:"maxDurationMs"`
	Pattern           string  `json:"pattern,omitempty"`
}

// BuildConditionDecisions projects one trail's condition decisions from disk.
// observedAt is the single observation time the projection reports; zero means
// now. It never fails because of a damaged record: every such record becomes a
// warning and the remaining decisions stay readable.
func BuildConditionDecisions(colonyRoot, traceID string, observedAt time.Time) (ConditionDecisions, error) {
	if strings.TrimSpace(colonyRoot) == "" {
		return ConditionDecisions{}, fmt.Errorf("runs: colony root is required")
	}
	if err := validateTrailRecordID("traceId", traceID); err != nil {
		return ConditionDecisions{}, err
	}
	if observedAt.IsZero() {
		observedAt = time.Now().UTC()
	}
	p := ConditionDecisions{
		SchemaVersion: ConditionProjectionSchemaVersion,
		TraceID:       traceID,
		ObservedAt:    observedAt.UTC(),
		Decisions:     []ConditionDecision{},
		Warnings:      []MetricsWarning{},
	}

	root := ConditionsRoot(colonyRoot, traceID)
	entries, order, indexPresent, indexReadable := readConditionIndex(&p, root)

	decisions := make([]ConditionDecision, 0, len(order))
	seen := make(map[string]struct{}, len(order))
	for _, evaluationID := range order {
		entry := entries[evaluationID]
		seen[evaluationID] = struct{}{}
		full, ok, err := ReadConditionDecision(colonyRoot, traceID, evaluationID)
		switch {
		case err != nil:
			// The index still carries the verdict and the decision identity. Do
			// not lose an evaluation because its explanation file is damaged.
			p.warnCondition(WarningUnreadable,
				fmt.Sprintf("condition decision %s: %v", evaluationID, err))
			decisions = append(decisions, conditionDecisionFromIndexEntry(entry))
		case !ok:
			p.warnCondition(WarningMissing,
				fmt.Sprintf("condition decision %s has no decision.json; the index entry is used", evaluationID))
			decisions = append(decisions, conditionDecisionFromIndexEntry(entry))
		default:
			mergeConditionDecision(&p, &full, entry, evaluationID, traceID)
			decisions = append(decisions, full)
		}
	}

	rootPresent := false
	rootEntries, err := os.ReadDir(root)
	switch {
	case err == nil:
		rootPresent = true
	case os.IsNotExist(err):
	default:
		p.warnCondition(WarningUnreadable, fmt.Sprintf("condition directory: %v", err))
	}
	if !indexPresent && rootPresent && len(rootEntries) > 0 {
		p.warnCondition(WarningMissing,
			"condition index is absent; decisions were read from their evaluation records")
	}
	for _, entry := range rootEntries {
		if !entry.IsDir() {
			continue
		}
		evaluationID := entry.Name()
		if _, ok := seen[evaluationID]; ok {
			continue
		}
		full, ok, err := ReadConditionDecision(colonyRoot, traceID, evaluationID)
		switch {
		case err != nil:
			p.warnCondition(WarningUnreadable,
				fmt.Sprintf("condition evaluation %s: %v", evaluationID, err))
			continue
		case !ok:
			p.warnCondition(WarningMissing,
				fmt.Sprintf("condition evaluation %s has no decision.json", evaluationID))
			continue
		}
		if full.EvaluationID == "" {
			full.EvaluationID = evaluationID
		}
		if full.TraceID == "" {
			full.TraceID = traceID
		}
		p.warnCondition(WarningMissing,
			fmt.Sprintf("condition evaluation %s is not in the index; its decision record is used", evaluationID))
		decisions = append(decisions, full)
	}

	sort.SliceStable(decisions, func(i, j int) bool {
		if !decisions[i].EvaluatedAt.Equal(decisions[j].EvaluatedAt) {
			return decisions[i].EvaluatedAt.Before(decisions[j].EvaluatedAt)
		}
		return decisions[i].EvaluationID < decisions[j].EvaluationID
	})
	p.Decisions = decisions
	p.Summary = SummarizeConditionDecisions(decisions)
	p.Coverage = conditionProjectionCoverage(len(p.Warnings), indexPresent, indexReadable, len(decisions))
	sortConditionWarnings(p.Warnings)
	return p, nil
}

// SummarizeConditionDecisions counts verdicts and durations for one decision
// set. It is the single summary the CLI, metrics, and the Console report.
func SummarizeConditionDecisions(decisions []ConditionDecision) ConditionEvaluationSummary {
	summary := ConditionEvaluationSummary{Total: len(decisions)}
	if len(decisions) == 0 {
		return summary
	}
	summary.MinDurationMs = decisions[0].DurationMs
	summary.MaxDurationMs = decisions[0].DurationMs
	for _, decision := range decisions {
		accumulateConditionDecision(&summary, decision)
	}
	summary.AverageDurationMs = float64(summary.DurationMs) / float64(summary.Total)
	switch {
	case summary.Skip == summary.Total:
		summary.Pattern = ConditionPatternAllSkip
	case summary.Error == summary.Total:
		summary.Pattern = ConditionPatternAllError
	}
	return summary
}

// accumulateConditionDecision folds one decision's verdict and duration into
// the running summary.
func accumulateConditionDecision(summary *ConditionEvaluationSummary, decision ConditionDecision) {
	switch decision.Verdict {
	case "run":
		summary.Run++
	case "skip":
		summary.Skip++
	case "error":
		summary.Error++
	default:
		summary.Other++
	}
	summary.DurationMs += decision.DurationMs
	if decision.DurationMs < summary.MinDurationMs {
		summary.MinDurationMs = decision.DurationMs
	}
	if decision.DurationMs > summary.MaxDurationMs {
		summary.MaxDurationMs = decision.DurationMs
	}
}

// readConditionIndex reads the compact append-only index leniently. A single
// malformed line is reported and skipped; the rest of the index remains usable.
func readConditionIndex(p *ConditionDecisions, root string) (map[string]conditionIndexEntry, []string, bool, bool) {
	entries := map[string]conditionIndexEntry{}
	path := filepath.Join(root, ConditionIndexFileName)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return entries, nil, false, true
		}
		p.warnCondition(WarningUnreadable, fmt.Sprintf("condition index: %v", err))
		return entries, nil, false, false
	}
	defer func() { _ = f.Close() }()

	var order []string
	lineNo := 0
	readable := true
	scanner := newLineScanner(f)
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry conditionIndexEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			p.warnCondition(WarningUnreadable,
				fmt.Sprintf("condition index line %d: %v", lineNo, err))
			readable = false
			continue
		}
		if strings.TrimSpace(entry.EvaluationID) == "" {
			p.warnCondition(WarningMissing,
				fmt.Sprintf("condition index line %d has no evaluationId", lineNo))
			readable = false
			continue
		}
		if _, exists := entries[entry.EvaluationID]; exists {
			p.warnCondition(WarningConflicting,
				fmt.Sprintf("condition index repeats evaluation %s; the first entry is used", entry.EvaluationID))
			readable = false
			continue
		}
		entries[entry.EvaluationID] = entry
		order = append(order, entry.EvaluationID)
	}
	if err := scanner.Err(); err != nil {
		p.warnCondition(WarningUnreadable, fmt.Sprintf("condition index: %v", err))
		readable = false
	}
	return entries, order, true, readable
}

func conditionDecisionFromIndexEntry(entry conditionIndexEntry) ConditionDecision {
	return ConditionDecision{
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
	}
}

// mergeConditionDecision keeps the richer decision record and reports when its
// identity or verdict disagrees with the index that listed it.
func mergeConditionDecision(p *ConditionDecisions, full *ConditionDecision, entry conditionIndexEntry, evaluationID, traceID string) {
	if full.EvaluationID == "" {
		full.EvaluationID = evaluationID
	}
	if full.TraceID == "" {
		full.TraceID = traceID
	}
	if full.EvaluationID != evaluationID {
		p.warnCondition(WarningConflicting,
			fmt.Sprintf("condition evaluation %s contains decision %s", evaluationID, full.EvaluationID))
	}
	if entry.Verdict != "" && full.Verdict != "" && entry.Verdict != full.Verdict {
		p.warnCondition(WarningConflicting,
			fmt.Sprintf("condition evaluation %s verdict disagrees with the index (%s vs %s)",
				evaluationID, full.Verdict, entry.Verdict))
	}
}

func conditionProjectionCoverage(warnings int, indexPresent, indexReadable bool, decisions int) string {
	switch {
	case indexPresent && !indexReadable && decisions == 0:
		return CoverageUnavailable
	case !indexPresent && decisions == 0 && warnings == 0:
		// No store at all is ordinary: this trail simply used no conditions.
		return CoverageAbsent
	case warnings > 0 || !indexPresent:
		return CoveragePartial
	default:
		return CoverageComplete
	}
}

func (p *ConditionDecisions) warnCondition(kind, detail string) {
	if strings.TrimSpace(detail) == "" {
		return
	}
	p.Warnings = append(p.Warnings, MetricsWarning{
		Group:  ConditionWarningGroup,
		Kind:   kind,
		Detail: detail,
	})
}

func sortConditionWarnings(warnings []MetricsWarning) {
	sort.SliceStable(warnings, func(i, j int) bool {
		if warnings[i].Group != warnings[j].Group {
			return warnings[i].Group < warnings[j].Group
		}
		if warnings[i].Kind != warnings[j].Kind {
			return warnings[i].Kind < warnings[j].Kind
		}
		return warnings[i].Detail < warnings[j].Detail
	})
}
