package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/tasks"
	"github.com/spf13/cobra"
)

func newTaskCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "task",
		Short: "Inspect, enqueue, and retire trace tasks",
	}
	cmd.AddCommand(newTaskListCmd())
	cmd.AddCommand(newTaskShowCmd())
	cmd.AddCommand(newTaskCreateCmd())
	cmd.AddCommand(newTaskStartCmd())
	cmd.AddCommand(newTaskRetryCmd())
	cmd.AddCommand(newTaskCancelCmd())
	cmd.AddCommand(newTaskSkipCmd())
	cmd.AddCommand(newTaskRepairCmd())
	return cmd
}

func newTaskListCmd() *cobra.Command {
	var startDir string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List tasks for a trace",
		RunE: func(cmd *cobra.Command, args []string) error {
			traceID, err := cmd.Flags().GetString("trace")
			if err != nil {
				return err
			}
			if traceID == "" {
				return fmt.Errorf("--trace is required")
			}
			ctxColony, snap, source, err := loadTaskTrace(startDir, traceID)
			if err != nil {
				return err
			}
			if len(snap.Tasks) == 0 {
				fmt.Printf("No tasks found for trace %s (%s)\n", traceID, source)
				return nil
			}
			writeTaskList(os.Stdout, snap)
			fmt.Printf("\nSource: %s (%s)\n", source, ctxColony.ColonyRoot)
			return nil
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().String("trace", "", "flight trail id")
	_ = cmd.MarkFlagRequired("trace")
	return cmd
}

// writeTaskList prints one row per task. Phase is its own column beside the
// status: a closing round is still planned, running, or failed, and folding the
// two into one word would lose whichever the operator was reading for.
func writeTaskList(w io.Writer, snap taskledger.TraceSnapshot) {
	tab := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tab, "TASK\tSTATUS\tPHASE\tBEE\tSECTOR\tTITLE\n")
	for _, id := range sortedTaskIDs(snap) {
		task := snap.Tasks[id]
		title := task.Title
		if title == "" {
			title = task.TaskID
		}
		fmt.Fprintf(tab, "%s\t%s\t%s\t%s\t%s\t%s\n", task.TaskID, task.Status, taskledger.TaskPhaseOf(task), task.Bee, task.Sector, title)
	}
	_ = tab.Flush()
}

func newTaskShowCmd() *cobra.Command {
	var startDir string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show one task and related runs",
		RunE: func(cmd *cobra.Command, args []string) error {
			traceID, err := cmd.Flags().GetString("trace")
			if err != nil {
				return err
			}
			taskID, err := cmd.Flags().GetString("task")
			if err != nil {
				return err
			}
			if traceID == "" || taskID == "" {
				return fmt.Errorf("--trace and --task are required")
			}
			ctxColony, snap, source, err := loadTaskTrace(startDir, traceID)
			if err != nil {
				return err
			}
			task, ok := snap.Tasks[taskID]
			if !ok {
				return fmt.Errorf("task %q not found in trace %s (%s)", taskID, traceID, source)
			}

			fmt.Printf("Task %s on trace %s\n", taskID, traceID)
			fmt.Printf("  status:    %s\n", task.Status)
			fmt.Printf("  phase:     %s\n", taskledger.TaskPhaseOf(task))
			if task.Bee != "" {
				fmt.Printf("  bee:       %s\n", task.Bee)
			}
			if task.Sector != "" {
				fmt.Printf("  sector:    %s\n", task.Sector)
			}
			if task.Title != "" {
				fmt.Printf("  title:     %s\n", task.Title)
			}
			if len(task.DependsOn) > 0 {
				fmt.Printf("  depends:   %s\n", strings.Join(task.DependsOn, ", "))
			}
			if task.Summary != "" {
				fmt.Printf("  summary:   %s\n", task.Summary)
			}
			if task.Commit != "" {
				fmt.Printf("  commit:    %s\n", task.Commit)
			}
			if !task.UpdatedAt.IsZero() {
				fmt.Printf("  updated:   %s\n", task.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"))
			}
			if strings.TrimSpace(task.Body) != "" {
				fmt.Printf("\nDescription:\n%s\n", strings.TrimSpace(task.Body))
			}

			taskDir, err := runs.NewTaskDir(ctxColony.ColonyRoot, traceID, taskID)
			if err != nil {
				return err
			}
			fmt.Printf("\nProjection: %s\n", taskDir.TaskPath())
			runEntries, err := taskDir.ReadTaskRuns()
			if err != nil {
				return err
			}
			if len(runEntries) == 0 {
				fmt.Println("\nRuns: none")
				return nil
			}
			fmt.Println("\nRuns:")
			for i, entry := range runEntries {
				line := fmt.Sprintf("  %d. agent=%s status=%s", i+1, entry.AgentID, entry.RunStatus)
				if entry.Bee != "" {
					line += " bee=" + entry.Bee
				}
				if entry.RunDir != "" {
					line += " dir=" + entry.RunDir
				}
				fmt.Println(line)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().String("trace", "", "flight trail id")
	cmd.Flags().String("task", "", "task id")
	_ = cmd.MarkFlagRequired("trace")
	_ = cmd.MarkFlagRequired("task")
	return cmd
}

func newTaskCreateCmd() *cobra.Command {
	var (
		startDir     string
		traceID      string
		taskID       string
		title        string
		body         string
		bodyFile     string
		fromStdin    bool
		bee          string
		sector       string
		intent       string
		dependsOn    []string
		reviewPolicy string
		autorun      bool
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new task and publish task.plan",
		Long:  "Creates a trace and task when omitted, publishes task.plan, and optionally publishes task.ready with --autorun. Execution requires a separate paseka run process.",
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedBody, err := resolveTaskCreateBody(body, bodyFile, fromStdin, os.Stdin)
			if err != nil {
				return err
			}

			session, err := openTaskSession(startDir)
			if err != nil {
				return err
			}
			defer session.Close()

			res, err := tasks.Create(cmd.Context(), session, tasks.CreateInput{
				TraceID:   traceID,
				TaskID:    taskID,
				Title:     title,
				Body:      resolvedBody,
				Bee:       bee,
				Sector:    sector,
				Intent:    intent,
				Review:    reviewPolicy,
				DependsOn: dependsOn,
				Autorun:   autorun,
				AgentID:   "cli",
			})
			if err != nil {
				return err
			}

			printTaskCreateResult(res.TraceID, res.TaskID, res.Bee, res.Autorun)
			return nil
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().StringVar(&traceID, "trace", "", "flight trail id (generated when omitted)")
	cmd.Flags().StringVar(&taskID, "task", "", "task id (generated when omitted)")
	cmd.Flags().StringVar(&title, "title", "", "task title")
	cmd.Flags().StringVar(&body, "body", "", "task body text")
	cmd.Flags().StringVar(&bodyFile, "file", "", "read task body from file")
	cmd.Flags().BoolVar(&fromStdin, "stdin", false, "read task body from stdin")
	cmd.Flags().StringVar(&bee, "bee", "", "bee role (default: builder)")
	cmd.Flags().StringVar(&sector, "sector", "", "colony sector name (from colony.yaml sectors)")
	cmd.Flags().StringVar(&intent, "intent", "", "task intent for the bee role (see bee intents or <role>-intent-* prompt partials)")
	cmd.Flags().StringVar(&reviewPolicy, "review", "", "review policy: none, required, final")
	cmd.Flags().StringSliceVar(&dependsOn, "depends-on", nil, "task dependencies (repeatable or comma-separated)")
	cmd.Flags().BoolVar(&autorun, "autorun", false, "publish task.ready immediately after task.plan")
	return cmd
}

func newTaskStartCmd() *cobra.Command {
	var (
		startDir string
		traceID  string
		taskID   string
	)
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Enqueue eligible task(s) by publishing task.ready",
		Long:  "Publishes task.ready for eligible planned tasks. Actual execution requires a separate paseka run process.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if traceID == "" {
				return fmt.Errorf("--trace is required")
			}
			session, err := openTaskSession(startDir)
			if err != nil {
				return err
			}
			defer session.Close()

			started, err := tasks.Start(cmd.Context(), session, traceID, taskID, "cli")
			if err != nil {
				return err
			}

			for _, task := range started {
				fmt.Printf("Published task.ready for %s on trace %s (bee=%s)\n", task.TaskID, traceID, task.Bee)
			}
			fmt.Println("\nEnsure paseka run is active to dispatch queued tasks.")
			return nil
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().StringVar(&traceID, "trace", "", "flight trail id")
	cmd.Flags().StringVar(&taskID, "task", "", "task id (optional; starts all eligible planned tasks when omitted)")
	_ = cmd.MarkFlagRequired("trace")
	return cmd
}

func newTaskRetryCmd() *cobra.Command {
	var (
		startDir string
		traceID  string
		taskID   string
	)
	cmd := &cobra.Command{
		Use:   "retry",
		Short: "Re-queue a failed or stuck task by publishing task.ready",
		Long:  "Re-publishes task.ready for a failed or stuck running task using the same bee, intent, and body. Actual execution requires a separate paseka run process.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if traceID == "" {
				return fmt.Errorf("--trace is required")
			}
			if taskID == "" {
				return fmt.Errorf("--task is required")
			}
			session, err := openTaskSession(startDir)
			if err != nil {
				return err
			}
			defer session.Close()

			task, err := tasks.Retry(cmd.Context(), session, traceID, taskID, "cli")
			if err != nil {
				return err
			}

			fmt.Printf("Published task.ready for retry of %s on trace %s (bee=%s)\n", task.TaskID, traceID, task.Bee)
			fmt.Println("\nEnsure paseka run is active to dispatch queued tasks.")
			return nil
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().StringVar(&traceID, "trace", "", "flight trail id")
	cmd.Flags().StringVar(&taskID, "task", "", "task id")
	_ = cmd.MarkFlagRequired("trace")
	_ = cmd.MarkFlagRequired("task")
	return cmd
}

func newTaskCancelCmd() *cobra.Command {
	return newTaskCloseCmd(
		"cancel",
		"Cancelled",
		protocol.TaskStatusCancelled,
		"Cancel a planned or ready task by publishing task.status",
		"Retires a planned or ready task the operator has decided not to run: publishes task.status cancelled with the reason as the task summary. In-flight work is stopped with `paseka kill`; a task waiting on human review is closed with the review action instead.",
	)
}

func newTaskSkipCmd() *cobra.Command {
	return newTaskCloseCmd(
		"skip",
		"Skipped",
		protocol.TaskStatusSkipped,
		"Skip a planned or ready task by publishing task.status",
		"Retires a planned or ready task that another allocation deliberately supersedes: publishes task.status skipped with the reason as the task summary. Skipped is terminal but is not a failure, a cancellation, or completed work.",
	)
}

func newTaskCloseCmd(use, verb string, status protocol.TaskStatus, short, long string) *cobra.Command {
	var (
		startDir string
		traceID  string
		taskID   string
		reason   string
	)
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long + " Requires NATS.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if traceID == "" {
				return fmt.Errorf("--trace is required")
			}
			if taskID == "" {
				return fmt.Errorf("--task is required")
			}
			if strings.TrimSpace(reason) == "" {
				return fmt.Errorf("--reason is required")
			}
			session, err := openTaskSession(startDir)
			if err != nil {
				return err
			}
			defer session.Close()

			task, err := tasks.Close(cmd.Context(), session, traceID, taskID, status, reason, "cli")
			if err != nil {
				return err
			}
			printTaskCloseResult(os.Stdout, verb, task.TaskID, traceID, status, reason)
			return nil
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().StringVar(&traceID, "trace", "", "flight trail id")
	cmd.Flags().StringVar(&taskID, "task", "", "task id")
	cmd.Flags().StringVar(&reason, "reason", "", "why the task is retired (stored as its summary)")
	_ = cmd.MarkFlagRequired("trace")
	_ = cmd.MarkFlagRequired("task")
	_ = cmd.MarkFlagRequired("reason")
	return cmd
}

func printTaskCloseResult(w io.Writer, verb, taskID, traceID string, status protocol.TaskStatus, reason string) {
	fmt.Fprintf(w, "%s task %s on trace %s\n", verb, taskID, traceID)
	fmt.Fprintf(w, "  status: %s\n", status)
	fmt.Fprintf(w, "  reason: %s\n", strings.TrimSpace(reason))
	fmt.Fprintln(w, "\nEnsure paseka run is active to apply the task.status event.")
}

func newTaskRepairCmd() *cobra.Command {
	var (
		startDir string
		traceID  string
	)
	cmd := &cobra.Command{
		Use:   "repair",
		Short: "Drop unsatisfiable dependencies from planned tasks",
		Long: "Removes dependsOn edges that can never be satisfied from planned tasks on one trace, " +
			"so a trail locked by a typo, an empty entry, or a cycle can run again. " +
			"After repair, start the task with `paseka task start` or let the scheduler promote it.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if traceID == "" {
				return fmt.Errorf("--trace is required")
			}
			session, err := openTaskSession(startDir)
			if err != nil {
				return err
			}
			defer session.Close()

			result, err := tasks.RepairDependencies(session, traceID)
			if err != nil {
				return err
			}
			writeTaskRepairResult(os.Stdout, traceID, result)
			return nil
		},
	}
	cmd.Flags().StringVarP(&startDir, "path", "C", "", "directory inside the git repository")
	cmd.Flags().StringVar(&traceID, "trace", "", "flight trail id")
	_ = cmd.MarkFlagRequired("trace")
	return cmd
}

func writeTaskRepairResult(w io.Writer, traceID string, result taskledger.DependencyRepairResult) {
	if len(result.Dropped) == 0 {
		fmt.Fprintf(w, "No unsatisfiable dependencies on trace %s.\n", traceID)
		return
	}
	fmt.Fprintf(w, "Repaired trace %s\n", traceID)
	for _, drop := range result.Dropped {
		dependency := drop.Dependency
		if dependency == "" {
			dependency = `""`
		}
		fmt.Fprintf(w, "  %s: dropped dependency %s (%s)\n", drop.TaskID, dependency, drop.Reason)
	}
	fmt.Fprintf(w, "\nDropped %d unsatisfiable edge(s).\n", len(result.Dropped))
	fmt.Fprintf(w, "\nContinue:\n  paseka task start --trace %s\n", traceID)
}

func loadTaskTrace(startDir, traceID string) (colony.Context, taskledger.TraceSnapshot, tasks.Source, error) {
	ctxColony, err := colony.ResolveContext(startDir)
	if err != nil {
		return colony.Context{}, taskledger.TraceSnapshot{}, "", err
	}
	session, err := openTaskSession(startDir)
	if err != nil {
		return colony.Context{}, taskledger.TraceSnapshot{}, "", err
	}
	defer session.Close()
	snap, source, err := tasks.LoadTrace(ctxColony, session.Ledger, traceID)
	if err != nil {
		return colony.Context{}, taskledger.TraceSnapshot{}, "", err
	}
	return ctxColony, snap, source, nil
}

func openTaskSession(startDir string) (*tasks.LedgerSession, error) {
	ctxColony, err := colony.ResolveContext(startDir)
	if err != nil {
		return nil, err
	}
	return tasks.OpenLedger(ctxColony)
}

func resolveTaskCreateBody(body, filePath string, fromStdin bool, stdin io.Reader) (string, error) {
	sources := 0
	if strings.TrimSpace(body) != "" {
		sources++
	}
	if filePath != "" {
		sources++
	}
	if fromStdin {
		sources++
	}
	if sources > 1 {
		return "", fmt.Errorf("use only one body source: --body, --file, or --stdin")
	}
	if body != "" {
		return body, nil
	}
	if filePath != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return "", fmt.Errorf("read task body file: %w", err)
		}
		return string(data), nil
	}
	if fromStdin {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("read task body from stdin: %w", err)
		}
		return string(data), nil
	}
	return "", nil
}

func printTaskCreateResult(traceID, taskID, bee string, autorun bool) {
	fmt.Println("Created task")
	fmt.Printf("  trace: %s\n", traceID)
	fmt.Printf("  task:  %s\n", taskID)
	fmt.Printf("  bee:   %s\n", bee)
	if autorun {
		fmt.Println("\nPublished task.ready. Ensure paseka run is active to dispatch the task.")
	} else {
		fmt.Printf("\nStart:\n  paseka task start --trace %s --task %s\n", traceID, taskID)
	}
	fmt.Printf("\nInspect:\n  paseka task show --trace %s --task %s\n", traceID, taskID)
}

func sortedTaskIDs(snap taskledger.TraceSnapshot) []string {
	ids := make([]string, 0, len(snap.Tasks))
	for id := range snap.Tasks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
