package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/spf13/cobra"
)

func newInspectConditionsCmd() *cobra.Command {
	var (
		startDir string
		traceID  string
		asJSON   bool
	)
	cmd := &cobra.Command{
		Use:   "conditions",
		Short: "Show a trail's subscription condition decisions",
		Long: "Project the durable condition decision store for one flight trail.\n\n" +
			"The projection merges the compact append-only index with each\n" +
			"evaluation's decision.json, showing the event, Bee, rule index, command\n" +
			"and hash, configuration ref and revision, workspace, exit code, verdict,\n" +
			"duration, timeout/signal/truncation flags, captured tails, and the applied\n" +
			"on_error. It is the same projection `paseka inspect metrics` aggregates and\n" +
			"the Queen Console will read.\n\n" +
			"A missing or corrupt record becomes a warning; valid decisions stay\n" +
			"readable and the command still exits zero. The read works without NATS.\n\n" +
			"--json prints the projection document, including the summary and warnings.",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(traceID) == "" {
				return fmt.Errorf("--trace is required")
			}
			ctx, err := colony.ResolveContext(startDir)
			if err != nil {
				return err
			}
			projection, err := runs.BuildConditionDecisions(ctx.ColonyRoot, traceID, time.Now().UTC())
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetEscapeHTML(false)
				return enc.Encode(projection)
			}
			return printConditionDecisions(out, projection)
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().StringVar(&traceID, "trace", "", "flight trail id")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the projection as JSON")
	_ = cmd.MarkFlagRequired("trace")
	return cmd
}

func printConditionDecisions(w io.Writer, p runs.ConditionDecisions) error {
	fmt.Fprintf(w, "Trace: %s\n", p.TraceID)
	fmt.Fprintf(w, "  observedAt: %s\n", p.ObservedAt.UTC().Format(time.RFC3339))
	fmt.Fprintf(w, "  decisions: %d (run %d, skip %d, error %d", p.Summary.Total,
		p.Summary.Run, p.Summary.Skip, p.Summary.Error)
	if p.Summary.Other > 0 {
		fmt.Fprintf(w, ", other %d", p.Summary.Other)
	}
	fmt.Fprintln(w, ")")
	fmt.Fprintf(w, "  duration: total %dms, average %.1fms, max %dms\n",
		p.Summary.DurationMs, p.Summary.AverageDurationMs, p.Summary.MaxDurationMs)
	fmt.Fprintf(w, "  coverage: %s\n", p.Coverage)
	if p.Summary.Pattern != "" {
		fmt.Fprintf(w, "  pattern: %s (%s)\n", p.Summary.Pattern, conditionPatternNote(p.Summary.Pattern))
	}
	if len(p.Decisions) == 0 {
		fmt.Fprintln(w, "  (no condition decisions recorded)")
	}
	for _, decision := range p.Decisions {
		printConditionDecision(w, decision)
	}
	if len(p.Warnings) > 0 {
		fmt.Fprintln(w, "  warnings:")
		for _, warning := range p.Warnings {
			fmt.Fprintf(w, "    - [%s/%s] %s\n", warning.Group, warning.Kind, warning.Detail)
		}
	}
	return nil
}

func printConditionDecision(w io.Writer, d runs.ConditionDecision) {
	fmt.Fprintf(w, "\n  decision: %s\n", d.EvaluationID)
	if !d.EvaluatedAt.IsZero() {
		fmt.Fprintf(w, "    at: %s\n", d.EvaluatedAt.UTC().Format(time.RFC3339Nano))
	}
	fmt.Fprintf(w, "    verdict: %s (exit %d, duration %dms, timeout %dms)\n",
		d.Verdict, d.ExitCode, d.DurationMs, d.TimeoutMs)
	if flags := conditionDecisionFlags(d); flags != "" {
		fmt.Fprintf(w, "    flags: %s\n", flags)
	}
	printConditionEvent(w, d)
	fmt.Fprintf(w, "    bee: %s rule: %d\n", orNone(d.Bee), d.RuleIndex)
	if len(d.Command) > 0 || d.CommandHash != "" {
		fmt.Fprintf(w, "    command: %s (hash %s)\n", strings.Join(d.Command, " "), orNone(d.CommandHash))
	}
	fmt.Fprintf(w, "    config: %s revision %d\n", orNone(d.ConfigRef), d.ConfigRevision)
	fmt.Fprintf(w, "    workspace: %s\n", orNone(d.Workspace))
	if d.OnError != "" {
		fmt.Fprintf(w, "    onError: %s\n", d.OnError)
	}
	printConditionTail(w, "stdout", d.StdoutTail)
	printConditionTail(w, "stderr", d.StderrTail)
	if strings.TrimSpace(d.Error) != "" {
		fmt.Fprintf(w, "    error: %s\n", strings.TrimSpace(d.Error))
	}
}

func printConditionEvent(w io.Writer, d runs.ConditionDecision) {
	if d.EventType == "" && d.EventID == "" && d.EventKind == "" && d.EventAgentID == "" {
		return
	}
	fmt.Fprintf(w, "    event: %s %s id=%s agent=%s\n",
		orNone(d.EventType), orNone(d.EventKind), orNone(d.EventID), orNone(d.EventAgentID))
}

func conditionDecisionFlags(d runs.ConditionDecision) string {
	var flags []string
	if d.TimedOut {
		flags = append(flags, "timedOut")
	}
	if d.Signaled {
		signal := "signaled"
		if strings.TrimSpace(d.Signal) != "" {
			signal += "(" + d.Signal + ")"
		}
		flags = append(flags, signal)
	}
	if d.Truncated {
		flags = append(flags, "truncated")
	}
	return strings.Join(flags, ", ")
}

func printConditionTail(w io.Writer, label, tail string) {
	tail = strings.TrimRight(tail, "\r\n")
	if tail == "" {
		return
	}
	fmt.Fprintf(w, "    %s:\n", label)
	for _, line := range strings.Split(tail, "\n") {
		fmt.Fprintf(w, "      %s\n", line)
	}
}

func conditionPatternNote(pattern string) string {
	switch pattern {
	case runs.ConditionPatternAllSkip:
		return "every evaluation skipped; the rule currently admits nothing"
	case runs.ConditionPatternAllError:
		return "every evaluation errored; the predicate is broken"
	default:
		return "every evaluation reached the same verdict"
	}
}

func orNone(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}
