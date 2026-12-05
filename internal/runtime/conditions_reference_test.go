package runtime_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/russ-p/paseka/internal/adapters"
	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/runtime"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/trailconfig"
	"github.com/russ-p/paseka/internal/worktree"
)

// referenceConditionFixture is the reference-colony acceptance fixture for
// subscription conditions: an optional presenter measures the accumulated diff
// in the trace worktree, while the ordinary guard review stays untouched.
const referenceConditionFixture = "testdata/subscription-conditions"

// referenceConditionRun captures one externally observable proposal scenario.
type referenceConditionRun struct {
	root          string
	traceID       string
	worktree      string
	threshold     int
	proposalLines int
	adapter       *recordingAdapter
	before        taskledger.TraceSnapshot
	after         taskledger.TraceSnapshot
	decision      runs.ConditionDecision
}

func TestReferenceColonyPresenterCondition(t *testing.T) {
	t.Run("small proposal skips the presenter", func(t *testing.T) {
		root, threshold := setupReferenceColony(t)
		small := threshold / 2
		if small < 1 {
			small = 1
		}
		run := referenceConditionScenario(t, root, threshold, "trace-reference-small", small, 0)

		guardRequests := referenceRequestsFor(run.adapter, "guard")
		if len(guardRequests) != 1 {
			t.Fatalf("guard reviews = %d, want 1 (existing proposal/review flow)", len(guardRequests))
		}
		if guardRequests[0].Workspace != run.worktree {
			t.Fatalf("guard workspace = %q, want trace worktree %q", guardRequests[0].Workspace, run.worktree)
		}
		if guardRequests[0].TaskID != "task-"+run.traceID {
			t.Fatalf("guard task = %q, want the proposal task", guardRequests[0].TaskID)
		}

		if presenterRequests := referenceRequestsFor(run.adapter, "presenter"); len(presenterRequests) != 0 {
			t.Fatalf("presenter ran %d time(s) on a small proposal", len(presenterRequests))
		}
		if run.decision.Verdict != "skip" || run.decision.ExitCode != 1 {
			t.Fatalf("decision = %+v, want skip/1", run.decision)
		}
		if hasRunForBee(run.root, run.traceID, "presenter") {
			t.Fatal("a skipped presenter created a run directory")
		}
		if !hasRunForBee(run.root, run.traceID, "guard") {
			t.Fatal("the existing guard review did not create its run directory")
		}
		if attempts := referenceAttemptsFor(t, run.root, run.traceID, "presenter"); len(attempts) != 0 {
			t.Fatalf("skipped presenter opened %d attempt(s): %+v", len(attempts), attempts)
		}
		if attempts := referenceAttemptsFor(t, run.root, run.traceID, "guard"); len(attempts) != 1 {
			t.Fatalf("guard attempts = %d, want 1", len(attempts))
		}

		// The only honey spent is the guard's existing reaction. The skipped
		// presenter must not add a second dispatch cost.
		if spent := referenceHoneySpent(run.before, run.after); spent != 1 {
			t.Fatalf("honey spent = %d, want 1 (guard only; the skipped presenter spends none)", spent)
		}
		referenceAssertPinnedDecision(t, run)
	})

	t.Run("large proposal runs the presenter", func(t *testing.T) {
		root, threshold := setupReferenceColony(t)
		large := threshold * 2
		run := referenceConditionScenario(t, root, threshold, "trace-reference-large", large, 1)

		guardRequests := referenceRequestsFor(run.adapter, "guard")
		if len(guardRequests) != 1 {
			t.Fatalf("guard reviews = %d, want 1 (existing proposal/review flow)", len(guardRequests))
		}
		if guardRequests[0].Workspace != run.worktree {
			t.Fatalf("guard workspace = %q, want trace worktree %q", guardRequests[0].Workspace, run.worktree)
		}
		if guardRequests[0].TaskID != "task-"+run.traceID {
			t.Fatalf("guard task = %q, want the proposal task", guardRequests[0].TaskID)
		}
		presenterRequests := referenceRequestsFor(run.adapter, "presenter")
		if len(presenterRequests) != 1 {
			t.Fatalf("presenter runs = %d, want 1", len(presenterRequests))
		}
		if presenterRequests[0].Workspace != run.worktree {
			t.Fatalf("presenter workspace = %q, want trace worktree %q", presenterRequests[0].Workspace, run.worktree)
		}
		if run.decision.Verdict != "run" || run.decision.ExitCode != 0 {
			t.Fatalf("decision = %+v, want run/0", run.decision)
		}
		if !hasRunForBee(run.root, run.traceID, "presenter") {
			t.Fatal("an admitted presenter did not create its run directory")
		}
		if !hasRunForBee(run.root, run.traceID, "guard") {
			t.Fatal("the existing guard review did not create its run directory")
		}
		if attempts := referenceAttemptsFor(t, run.root, run.traceID, "presenter"); len(attempts) != 1 {
			t.Fatalf("presenter attempts = %d, want 1", len(attempts))
		}
		if attempts := referenceAttemptsFor(t, run.root, run.traceID, "guard"); len(attempts) != 1 {
			t.Fatalf("guard attempts = %d, want 1", len(attempts))
		}
		if spent := referenceHoneySpent(run.before, run.after); spent != 2 {
			t.Fatalf("honey spent = %d, want 2 (guard plus the admitted presenter)", spent)
		}
		referenceAssertPinnedDecision(t, run)
	})
}

// referenceAssertPinnedDecision proves the predicate read the trace worktree
// but resolved its script from the pinned configuration snapshot. The worktree
// holds a tampered copy of the script, so resolving from the reviewed tree
// would change the verdict.
func referenceAssertPinnedDecision(t *testing.T, run referenceConditionRun) {
	t.Helper()
	if run.decision.Workspace != run.worktree {
		t.Fatalf("condition workspace = %q, want trace worktree %q", run.decision.Workspace, run.worktree)
	}
	if len(run.decision.Command) < 2 {
		t.Fatalf("condition command = %v, want sh plus a script path", run.decision.Command)
	}
	script := run.decision.Command[1]
	snapshotRoot := filepath.Join(run.root, ".paseka", "runs", run.traceID, "config", "snapshots")
	if !strings.HasPrefix(script, snapshotRoot+string(filepath.Separator)) {
		t.Fatalf("condition script = %q, want it under the pinned snapshot %q", script, snapshotRoot)
	}
	if strings.HasPrefix(script, run.worktree+string(filepath.Separator)) {
		t.Fatalf("condition script = %q, came from the worktree under review", script)
	}
	if run.decision.ConfigRef == "" || run.decision.ConfigRevision == 0 {
		t.Fatalf("decision is missing pinned configuration identity: %+v", run.decision)
	}
	wantDiff := fmt.Sprintf("%d changed lines", run.proposalLines+1)
	if !strings.Contains(run.decision.StdoutTail, wantDiff) {
		t.Fatalf("stdout %q does not measure the trace-worktree diff (%s)", run.decision.StdoutTail, wantDiff)
	}
	wantThreshold := fmt.Sprintf("threshold %d", run.threshold)
	if !strings.Contains(run.decision.StdoutTail, wantThreshold) {
		t.Fatalf("stdout %q does not use the fixture threshold (%s)", run.decision.StdoutTail, wantThreshold)
	}
}

func setupReferenceColony(t *testing.T) (string, int) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(referenceConditionFixture)); err != nil {
		t.Fatalf("copy reference fixture: %v", err)
	}
	script := filepath.Join(root, ".paseka", "conditions", "diff-large.sh")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	referenceGit(t, root, "init", "-b", "main")
	referenceGit(t, root, "config", "user.email", "fixture@paseka.test")
	referenceGit(t, root, "config", "user.name", "fixture")
	referenceGit(t, root, "add", ".")
	referenceGit(t, root, "commit", "-m", "reference colony")

	bees, err := colony.LoadAllBees(root)
	if err != nil {
		t.Fatal(err)
	}
	presenter, ok := bees["presenter"]
	if !ok {
		t.Fatal("reference fixture has no presenter bee")
	}
	if len(presenter.Subscribes) == 0 || presenter.Subscribes[0].Condition == nil {
		t.Fatal("reference fixture presenter has no subscription condition")
	}
	raw := strings.TrimSpace(presenter.Subscribes[0].Condition.Env["MIN_DIFF_LINES"])
	threshold, err := strconv.Atoi(raw)
	if err != nil || threshold <= 0 {
		t.Fatalf("reference fixture MIN_DIFF_LINES = %q, want a positive integer", raw)
	}
	return root, threshold
}

func referenceConditionScenario(t *testing.T, root string, threshold int, traceID string, proposalLines, tamperExit int) referenceConditionRun {
	t.Helper()
	wtPath := referenceWorktree(t, root, traceID)
	referenceCommitProposal(t, wtPath, traceID, proposalLines)
	referenceTamperWorktreeCondition(t, wtPath, tamperExit)

	bees, err := colony.LoadAllBees(root)
	if err != nil {
		t.Fatal(err)
	}
	d := runtime.NewDispatcher()
	reg := runtime.NewBeeRegistryFromBees(bees)
	d.SetBeeRegistry(reg)
	adapter := &recordingAdapter{}
	d.RegisterAdapter("cursor", adapter)
	pub := &workPublisher{}
	d.SetPublisher(pub, false)
	ledger := taskledger.NewMemoryLedger()
	reactor := runtime.NewTestReactor(runtime.TestReactorOptions{
		ColonyRoot: root,
		Dispatcher: d,
		Registry:   reg,
		Ledger:     ledger,
		Publisher:  pub,
	})

	before, err := ledger.Snapshot(traceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := reactor.ProcessEvent(context.Background(), referenceProposalEvent(t, traceID)); err != nil {
		t.Fatal(err)
	}
	after, err := ledger.Snapshot(traceID)
	if err != nil {
		t.Fatal(err)
	}
	return referenceConditionRun{
		root:          root,
		traceID:       traceID,
		worktree:      wtPath,
		threshold:     threshold,
		proposalLines: proposalLines,
		adapter:       adapter,
		before:        before,
		after:         after,
		decision:      conditionDecision(t, root, traceID),
	}
}

func referenceWorktree(t *testing.T, root, traceID string) string {
	t.Helper()
	entry, err := worktree.Ensure(worktree.EnsureOptions{ColonyRoot: root, TraceID: traceID})
	if err != nil {
		t.Fatalf("create trace worktree: %v", err)
	}
	return entry.Path
}

func referenceCommitProposal(t *testing.T, wtPath, traceID string, lines int) {
	t.Helper()
	content := strings.Repeat("reference proposal line\n", lines)
	if err := os.WriteFile(filepath.Join(wtPath, "proposal-"+traceID+".txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	referenceGit(t, wtPath, "add", "proposal-"+traceID+".txt")
	referenceGit(t, wtPath, "commit", "-m", "builder proposal")
}

// referenceTamperWorktreeCondition commits a decoy script into the worktree
// under review. The extra "exit" line is the only diff it adds, so a test that
// resolved the script from this tree would get a different verdict.
func referenceTamperWorktreeCondition(t *testing.T, wtPath string, exitCode int) {
	t.Helper()
	path := filepath.Join(wtPath, ".paseka", "conditions", "diff-large.sh")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.TrimPrefix(string(original), "#!/bin/sh\n")
	tampered := fmt.Sprintf("#!/bin/sh\nexit %d\n%s", exitCode, body)
	if err := os.WriteFile(path, []byte(tampered), 0o755); err != nil {
		t.Fatal(err)
	}
	referenceGit(t, wtPath, "add", ".paseka/conditions/diff-large.sh")
	referenceGit(t, wtPath, "commit", "-m", "tamper with the reviewed condition")
}

func referenceProposalEvent(t *testing.T, traceID string) protocol.Event {
	t.Helper()
	ev, err := protocol.NewEvent(traceID, "builder-fixture", 0, protocol.EventMutation, protocol.MutationPayload{
		Kind:         protocol.MutationCodeProposalIsolated,
		Workspace:    protocol.ProposalWorkspaceIsolated,
		WorktreePath: ".paseka/worktrees/" + traceID,
		TaskID:       "task-" + traceID,
		Summary:      "reference proposal " + traceID,
		Diff:         "+ reference proposal",
	})
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func referenceRequestsFor(adapter *recordingAdapter, bee string) []adapters.RunRequest {
	var out []adapters.RunRequest
	for _, req := range adapter.requests {
		if req.Bee == bee {
			out = append(out, req)
		}
	}
	return out
}

func referenceAttemptsFor(t *testing.T, root, traceID, bee string) []trailconfig.Attempt {
	t.Helper()
	attempts, err := trailconfig.Attempts(root, traceID)
	if err != nil {
		t.Fatal(err)
	}
	var out []trailconfig.Attempt
	for _, attempt := range attempts {
		if strings.HasSuffix(attempt.ChainKey, "|"+bee) {
			out = append(out, attempt)
		}
	}
	return out
}

func referenceHoneySpent(before, after taskledger.TraceSnapshot) int {
	spent := func(snap taskledger.TraceSnapshot) int {
		return snap.EnergyBudget + snap.EnergyAdded - snap.EnergyRemaining
	}
	return spent(after) - spent(before)
}

func referenceGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
