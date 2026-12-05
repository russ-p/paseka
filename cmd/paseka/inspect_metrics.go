package main

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/spf13/cobra"
)

func newInspectMetricsCmd() *cobra.Command {
	var (
		startDir string
		traceID  string
		asJSON   bool
		write    bool
	)
	cmd := &cobra.Command{
		Use:   "metrics",
		Short: "Show a trail's cost, run counts, and work stage",
		Long: "Project one flight trail from its retained disk evidence: cue provenance,\n" +
			"entry task, work stage and revision, honey, tokens, run counts, durations, the per-task\n" +
			"rework and review observation, and byPurpose work/closing/analysis splits.\n" +
			"The read works without NATS.\n" +
			"--write persists the same projection to .paseka/runs/<traceId>/metrics.json\n" +
			"without declaring work completed.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if traceID == "" {
				return fmt.Errorf("--trace is required")
			}
			ctx, err := colony.ResolveContext(startDir)
			if err != nil {
				return err
			}
			// One projection, one observation time: the printed and persisted
			// forms are the same measurement, not two reads that may race.
			metrics, err := runs.BuildTrailMetrics(ctx.ColonyRoot, traceID, time.Now().UTC())
			if err != nil {
				return err
			}
			if write {
				if err := runs.WriteTrailMetrics(ctx.ColonyRoot, traceID, metrics); err != nil {
					return err
				}
			}
			out := cmd.OutOrStdout()
			if asJSON {
				data, err := json.MarshalIndent(metrics, "", "  ")
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(out, string(data))
				return err
			}
			return printTrailMetrics(out, metrics)
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().StringVar(&traceID, "trace", "", "flight trail id")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the projection as JSON")
	cmd.Flags().BoolVar(&write, "write", false, "persist the projection to .paseka/runs/<traceId>/metrics.json")
	_ = cmd.MarkFlagRequired("trace")
	return cmd
}

func printTrailMetrics(w io.Writer, m runs.TrailMetrics) error {
	fmt.Fprintf(w, "Trace: %s\n", m.TraceID)
	fmt.Fprintf(w, "  observedAt: %s\n", m.ObservedAt.UTC().Format(time.RFC3339))

	if m.Class == nil {
		fmt.Fprintln(w, "  class: (unknown)")
	} else {
		descriptor := m.Class.TaskID
		var details []string
		if m.Class.Bee != "" {
			details = append(details, m.Class.Bee)
		}
		if m.Class.Intent != "" {
			details = append(details, m.Class.Intent)
		}
		if len(details) > 0 {
			descriptor += " (" + strings.Join(details, ", ") + ")"
		}
		fmt.Fprintf(w, "  class: %s, %d task(s)\n", descriptor, m.Class.TaskCount)
	}

	fmt.Fprintf(w, "  cue: %s (origin coverage: %s)\n", cueLabel(m), m.Coverage.Origin)
	if len(m.CueIngresses) > 0 {
		origin, addition, unknown := 0, 0, 0
		for _, ingress := range m.CueIngresses {
			switch ingress.Attribution {
			case runs.CueAttributionOrigin:
				origin++
			case runs.CueAttributionAddition:
				addition++
			default:
				unknown++
			}
		}
		fmt.Fprintf(w, "  ingresses: %d (origin %d, addition %d, unknown %d)\n",
			len(m.CueIngresses), origin, addition, unknown)
	}

	if m.ForkOf == nil {
		fmt.Fprintf(w, "  forkOf: (none, lineage coverage %s)\n", m.Coverage.Lineage)
	} else {
		fork := m.ForkOf
		fmt.Fprintf(w, "  forkOf: %s (task %s, attempt %s", fork.SourceTrace, fork.SourceTask, fork.SourceAttempt)
		if fork.SourceRun != "" {
			fmt.Fprintf(w, ", run %s", fork.SourceRun)
		}
		fmt.Fprintf(w, ")\n")
		fmt.Fprintf(w, "    source configuration: %s (revision %d), coverage %s\n",
			orUnknown(fork.SourceConfigRef), fork.SourceConfigRevision, m.Coverage.Lineage)
	}

	if m.Configuration == nil {
		fmt.Fprintf(w, "  configuration: (unavailable, coverage %s)\n", m.Coverage.Configuration)
	} else {
		config := m.Configuration
		multiple := ""
		if config.MultipleVersions {
			multiple = ", multiple versions"
		}
		fmt.Fprintf(w, "  configuration: initial %s, active %s, revision %d (%s%s, coverage %s)\n",
			orUnknown(config.InitialConfigRef), orUnknown(config.ActiveConfigRef),
			config.ConfigRevision, orUnknown(config.Policy), multiple, m.Coverage.Configuration)
		for _, use := range config.Used {
			fmt.Fprintf(w, "    used %s (revision %d, %d run(s))\n",
				use.ConfigRef, use.ConfigRevision, use.Runs)
		}
		if config.UnknownRuns > 0 {
			fmt.Fprintf(w, "    %d run(s) recorded no configuration reference (unknown)\n", config.UnknownRuns)
		}
	}

	state := "unknown"
	if m.Work.State != nil {
		state = *m.Work.State
	}
	fmt.Fprintf(w, "  work: %s (stage %s)\n", state, m.Work.Stage)
	if m.Work.Revision != nil {
		fmt.Fprintf(w, "  work revision: %d\n", *m.Work.Revision)
	}
	if m.Work.Completion != nil {
		fmt.Fprintf(w, "  completion: %s at %s (metrics %s)\n",
			m.Work.Completion.CompletionID,
			m.Work.Completion.CompletedAt.UTC().Format(time.RFC3339),
			m.Work.Completion.MetricsRef)
	}
	if m.Work.PendingCount > 0 || m.Work.Pause != nil {
		fmt.Fprintf(w, "  pending dispatches: %d\n", m.Work.PendingCount)
		for _, reason := range m.Work.PendingReasons {
			fmt.Fprintf(w, "    %s: %d\n", reason.Reason, reason.Count)
		}
		if m.Work.Pause != nil {
			reason := m.Work.Pause.Reason
			if reason == "" {
				reason = "(no reason recorded)"
			}
			fmt.Fprintf(w, "  paused: %s (%s, %d pending)\n",
				m.Work.Pause.EpisodeID, reason, m.Work.Pause.PendingCount)
		}
	}

	budget := "unknown"
	if m.Honey.Budget != nil {
		budget = strconv.Itoa(*m.Honey.Budget)
	}
	spent := "unknown"
	if m.Honey.Spent != nil {
		spent = strconv.Itoa(*m.Honey.Spent)
	}
	fmt.Fprintf(w, "  honey: budget %s, spent %s\n", budget, spent)
	reasons := make([]string, 0, len(m.Honey.ByReason))
	for reason := range m.Honey.ByReason {
		reasons = append(reasons, reason)
	}
	sort.Strings(reasons)
	for _, reason := range reasons {
		fmt.Fprintf(w, "    %s: %d\n", reason, m.Honey.ByReason[reason])
	}

	if m.Tokens == nil {
		fmt.Fprintln(w, "  tokens: (unavailable)")
	} else {
		partial := ""
		if m.Tokens.Partial {
			partial = ", partial"
		}
		fmt.Fprintf(w, "  tokens: input %d, output %d, cache read %d, cache write %d (%d/%d runs with usage%s)\n",
			m.Tokens.InputTokens, m.Tokens.OutputTokens, m.Tokens.CacheReadTokens, m.Tokens.CacheWriteTokens,
			m.Tokens.RunsWithUsage, m.Tokens.Runs, partial)
	}

	fmt.Fprintf(w, "  runs: %d", m.Runs.Retained)
	if len(m.Runs.ByBee) > 0 {
		bees := make([]string, 0, len(m.Runs.ByBee))
		for bee := range m.Runs.ByBee {
			bees = append(bees, bee)
		}
		sort.Strings(bees)
		var parts []string
		for _, bee := range bees {
			parts = append(parts, fmt.Sprintf("%s %d", bee, m.Runs.ByBee[bee]))
		}
		fmt.Fprintf(w, " (%s)", strings.Join(parts, ", "))
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "    failed %d, cancelled %d, contract failed %d, contract unavailable %d, timeout %d, checks failed %d, checks passed %d\n",
		m.Runs.Failed, m.Runs.Cancelled, m.Runs.ContractFailed, m.Runs.ContractUnavailable,
		m.Runs.Timeout, m.Runs.ChecksFailed, m.Runs.ChecksPassed)

	fmt.Fprintf(w, "  by purpose (completion baseline is work; coverage: %s)\n", m.ByPurpose.Coverage)
	printPurposeBucket(w, "work", m.ByPurpose.Work)
	printPurposeBucket(w, "closing", m.ByPurpose.Closing)
	printPurposeBucket(w, "analysis", m.ByPurpose.Analysis)
	printPurposeBucket(w, "unknown", m.ByPurpose.Unknown)

	printConditionSummary(w, m.Conditions, m.Coverage.Conditions)

	if len(m.Tasks) > 0 {
		fmt.Fprintf(w, "  tasks: %d (stable task-id order)\n", len(m.Tasks))
		for _, task := range m.Tasks {
			descriptor := task.Phase
			if descriptor == "" {
				descriptor = "work"
			}
			if task.Bee != "" {
				descriptor += ", " + task.Bee
			}
			if task.Intent != "" {
				descriptor += ", " + task.Intent
			}
			markers := ""
			if task.Started {
				markers += ", started"
			}
			if task.Completed {
				markers += ", completed"
			}
			fmt.Fprintf(w, "    %s: %s (%s%s)\n", task.TaskID, task.Status, descriptor, markers)
			fmt.Fprintf(w, "      runs %d, executions %s, retries %s, verification failed %d, gate rejections %d\n",
				len(task.Runs), countLabel(task.Executions), countLabel(task.Retries),
				task.VerificationFailed, task.GateRejections)
		}
	}

	fmt.Fprintf(w, "  verification failed: %d (per-task sums may be smaller)\n", m.VerificationFailed)
	fmt.Fprintf(w, "  gate rejections: %d\n", m.GateRejections)
	fmt.Fprintf(w, "  review notes: info %d, low %d, medium %d, high %d, critical %d, unspecified %d, unknown %d\n",
		m.ReviewNotes.Info, m.ReviewNotes.Low, m.ReviewNotes.Medium, m.ReviewNotes.High,
		m.ReviewNotes.Critical, m.ReviewNotes.Unspecified, m.ReviewNotes.Unknown)
	fmt.Fprintf(w, "  human feedback: negative %d, positive %d, neutral %d, unspecified %d, unknown %d\n",
		m.HumanFeedback.Negative, m.HumanFeedback.Positive, m.HumanFeedback.Neutral,
		m.HumanFeedback.Unspecified, m.HumanFeedback.Unknown)

	fmt.Fprintf(w, "  active: %s\n", secondsLabel(m.ActiveTimeSec))
	fmt.Fprintf(w, "  wall: %s\n", secondsLabel(m.WallTimeSec))

	fmt.Fprintf(w, "  coverage: events %s, runs %s, tasks %s, origin %s, lineage %s, configuration %s, honey %s, tokens %s, durations %s, purpose %s, conditions %s\n",
		m.Coverage.Events, m.Coverage.Runs, m.Coverage.Tasks, m.Coverage.Origin,
		m.Coverage.Lineage, m.Coverage.Configuration,
		m.Coverage.Honey, m.Coverage.Tokens, m.Coverage.Durations, m.Coverage.Purpose,
		m.Coverage.Conditions)

	if len(m.Warnings) == 0 {
		fmt.Fprintln(w, "  warnings: (none)")
		return nil
	}
	fmt.Fprintln(w, "  warnings:")
	for _, warning := range m.Warnings {
		fmt.Fprintf(w, "    - [%s/%s] %s\n", warning.Group, warning.Kind, warning.Detail)
	}
	return nil
}

func cueLabel(m runs.TrailMetrics) string {
	if m.CueID != "" {
		return m.CueID
	}
	if len(m.CueIngresses) > 0 {
		return "(unknown origin)"
	}
	return "(none)"
}

func orUnknown(value string) string {
	if strings.TrimSpace(value) == "" {
		return "(unknown)"
	}
	return value
}

func secondsLabel(value *float64) string {
	if value == nil {
		return "unknown"
	}
	return strconv.FormatFloat(*value, 'f', -1, 64) + "s"
}

func countLabel(value *int) string {
	if value == nil {
		return "unknown"
	}
	return strconv.Itoa(*value)
}

// printPurposeBucket prints one purpose split. Work is the completion baseline;
// closing and analysis are overhead/study and are never folded into it.
func printPurposeBucket(w io.Writer, label string, bucket runs.MetricsPurpose) {
	honey := "unknown"
	if bucket.HoneySpent != nil {
		honey = strconv.Itoa(*bucket.HoneySpent)
	}
	tokens := "unknown"
	if bucket.Tokens != nil {
		tokens = fmt.Sprintf("in %d, out %d, cache read %d, cache write %d (%d run(s))",
			bucket.Tokens.InputTokens, bucket.Tokens.OutputTokens,
			bucket.Tokens.CacheReadTokens, bucket.Tokens.CacheWriteTokens, bucket.Tokens.RunsWithUsage)
	}
	fmt.Fprintf(w, "    %s: runs %d, failed %d, retries %s, honey %s, tokens %s, active %s\n",
		label, bucket.Runs, bucket.Failed, countLabel(bucket.Retries), honey, tokens, secondsLabel(bucket.ActiveTimeSec))
	fmt.Fprintf(w, "      verification failed %d, review notes %d, gate rejections %d\n",
		bucket.VerificationFailed, bucket.ReviewNotes, bucket.GateRejections)
}

// printConditionSummary reports subscription condition evaluations as a
// measurement, not as an absence. A constant verdict is named so a predicate
// that always skips or always errors is visible without reading the decisions.
func printConditionSummary(w io.Writer, summary runs.ConditionEvaluationSummary, coverage string) {
	if summary.Total == 0 {
		if coverage == runs.CoverageAbsent {
			fmt.Fprintln(w, "  conditions: (none recorded)")
		} else {
			fmt.Fprintf(w, "  conditions: evaluations 0 (coverage %s)\n", coverage)
		}
		return
	}
	other := ""
	if summary.Other > 0 {
		other = fmt.Sprintf(", other %d", summary.Other)
	}
	fmt.Fprintf(w, "  conditions: evaluations %d (run %d, skip %d, error %d%s), duration total %dms, average %.1fms, max %dms (coverage %s)\n",
		summary.Total, summary.Run, summary.Skip, summary.Error, other,
		summary.DurationMs, summary.AverageDurationMs, summary.MaxDurationMs, coverage)
	switch summary.Pattern {
	case runs.ConditionPatternAllSkip:
		fmt.Fprintln(w, "  conditions note: pattern all-skip — every evaluation skipped; the rule currently admits nothing")
	case runs.ConditionPatternAllError:
		fmt.Fprintln(w, "  conditions note: pattern all-error — every evaluation errored; the predicate is broken")
	}
}
