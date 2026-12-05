package runtime_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/runtime"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/trailconfig"
)

const conditionCounterFile = "condition-count"

func conditionCounterScript(exitCode int) string {
	return fmt.Sprintf(`#!/bin/sh
echo run >> "$PASEKA_COLONY_ROOT/%s"
exit %d
`, conditionCounterFile, exitCode)
}

func conditionRunCount(t *testing.T, root string) int {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, conditionCounterFile))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(splitNonEmptyLines(string(body)))
}

func splitNonEmptyLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '\n' {
			continue
		}
		if i > start {
			lines = append(lines, s[start:i])
		}
		start = i + 1
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func conditionDecisionCount(t *testing.T, root, traceID string) int {
	t.Helper()
	decisions, err := runs.ListConditionDecisions(root, traceID)
	if err != nil {
		t.Fatal(err)
	}
	return len(decisions)
}

func newConditionPendingReactor(t *testing.T, root string, ledger taskledger.Ledger, replayer fakeReplayer, adapter *recordingAdapter) *runtime.Reactor {
	t.Helper()
	bees, err := colony.LoadAllBees(root)
	if err != nil {
		t.Fatal(err)
	}
	d := runtime.NewDispatcher()
	reg := runtime.NewBeeRegistryFromBees(bees)
	d.SetBeeRegistry(reg)
	if adapter != nil {
		d.RegisterAdapter("cursor", adapter)
	}
	return runtime.NewTestReactor(runtime.TestReactorOptions{
		ColonyRoot: root,
		Dispatcher: d,
		Registry:   reg,
		Ledger:     ledger,
		Replayer:   replayer,
	})
}

func pendingConditionEntry(t *testing.T, ledger taskledger.Ledger, traceID string) taskledger.PendingDispatch {
	t.Helper()
	snap, err := ledger.Snapshot(traceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range snap.PendingDispatches {
		if item.Kind == taskledger.PendingDispatchDirect {
			return item
		}
	}
	t.Fatalf("direct pending dispatch not found in trace %s", traceID)
	return taskledger.PendingDispatch{}
}

func seedLegacyPendingDirect(t *testing.T, ledger taskledger.Ledger, traceID string, ev protocol.Event) string {
	t.Helper()
	const dispatchID = "legacy-presenter"
	added, err := ledger.DeferPendingDispatch(traceID, taskledger.PendingDispatch{
		ID:            dispatchID,
		Kind:          taskledger.PendingDispatchDirect,
		Bee:           "presenter",
		SourceEventID: ev.ID,
		Reason:        protocol.HoneyReserveExhaustedSummary,
		Status:        taskledger.PendingDispatchPending,
		CreatedAt:     time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !added {
		t.Fatal("legacy pending dispatch was not recorded")
	}
	return dispatchID
}

func assertPendingDirectStatus(t *testing.T, ledger taskledger.Ledger, traceID string, want taskledger.PendingDispatchStatus) taskledger.PendingDispatch {
	t.Helper()
	item := pendingConditionEntry(t, ledger, traceID)
	if item.Status != want {
		t.Fatalf("pending direct status = %q, want %q", item.Status, want)
	}
	if want != taskledger.PendingDispatchPending {
		if active := taskledger.ActivePendingDispatches(mustSnapshot(t, ledger, traceID)); len(active) != 0 {
			t.Fatalf("terminal %q entry is still active: %+v", want, active)
		}
	}
	return item
}

func TestConditionTrueDeferralResumesWithoutRerunningScript(t *testing.T) {
	root := t.TempDir()
	writeConditionColony(t, root, map[string]string{
		"presenter": conditionBeeYAML("      on_error: run\n"),
	}, map[string]string{conditionScriptPath: conditionCounterScript(0)})

	traceID := "trace-condition-energy"
	ev := conditionEvent(t, traceID, "energy")
	ledger := taskledger.NewMemoryLedger()
	exhaustEnergyIn(t, ledger, traceID)

	first := &recordingAdapter{}
	before := newConditionPendingReactor(t, root, ledger, fakeReplayer{events: []protocol.Event{ev}}, first)
	mustProcess(t, before, ev)
	if first.calls != 0 {
		t.Fatalf("conditional bee ran while energy was exhausted: calls = %d", first.calls)
	}
	if got := conditionRunCount(t, root); got != 1 {
		t.Fatalf("condition runs after deferral = %d, want 1", got)
	}
	deferred := pendingConditionEntry(t, ledger, traceID)
	if deferred.Condition == nil {
		t.Fatal("deferred condition verdict was not stored")
	}
	if deferred.Condition.Verdict != "run" {
		t.Fatalf("stored verdict = %q, want run", deferred.Condition.Verdict)
	}
	if deferred.Condition.CommandHash == "" || deferred.Condition.ConfigRef == "" {
		t.Fatalf("stored condition identity is incomplete: %+v", deferred.Condition)
	}
	if deferred.Condition.RuleIndex != 0 {
		t.Fatalf("stored rule index = %d, want 0", deferred.Condition.RuleIndex)
	}

	// A fresh reactor over the same ledger proves the verdict is durable.
	second := &recordingAdapter{}
	after := newConditionPendingReactor(t, root, ledger, fakeReplayer{events: []protocol.Event{ev}}, second)
	add := mustEvent(t, traceID, "cli", protocol.EventSignal, `{"kind":"energy.add","amount":1}`)
	mustProcess(t, after, add)

	if second.calls != 1 {
		t.Fatalf("resumed adapter calls = %d, want 1", second.calls)
	}
	if got := conditionRunCount(t, root); got != 1 {
		t.Fatalf("resume re-ran the condition: runs = %d, want 1", got)
	}
	if got := conditionDecisionCount(t, root, traceID); got != 1 {
		t.Fatalf("resume wrote a second decision record: decisions = %d, want 1", got)
	}
	assertPendingDirectStatus(t, ledger, traceID, taskledger.PendingDispatchConsumed)
}

func TestConditionStoredVerdictSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	writeConditionColony(t, root, map[string]string{
		"presenter": conditionBeeYAML("      on_error: run\n"),
	}, map[string]string{conditionScriptPath: conditionCounterScript(0)})

	traceID := "trace-condition-restart"
	ev := conditionEvent(t, traceID, "restart")
	ledger := taskledger.NewMemoryLedger()
	exhaustEnergyIn(t, ledger, traceID)

	first := &recordingAdapter{}
	before := newConditionPendingReactor(t, root, ledger, fakeReplayer{events: []protocol.Event{ev}}, first)
	mustProcess(t, before, ev)
	if got := conditionRunCount(t, root); got != 1 {
		t.Fatalf("condition runs = %d, want 1", got)
	}

	// Restart means a new reactor, a new in-flight set, and no cached verdict:
	// only the ledger entry can keep the decision.
	restarted := &recordingAdapter{}
	after := newConditionPendingReactor(t, root, ledger, fakeReplayer{events: []protocol.Event{ev}}, restarted)
	add := mustEvent(t, traceID, "cli", protocol.EventSignal, `{"kind":"energy.add","amount":1}`)
	mustProcess(t, after, add)

	if restarted.calls != 1 {
		t.Fatalf("restarted adapter calls = %d, want 1", restarted.calls)
	}
	if got := conditionRunCount(t, root); got != 1 {
		t.Fatalf("restart re-ran the condition: runs = %d, want 1", got)
	}
	if got := conditionDecisionCount(t, root, traceID); got != 1 {
		t.Fatalf("restart wrote a second decision record: decisions = %d, want 1", got)
	}
	entry := assertPendingDirectStatus(t, ledger, traceID, taskledger.PendingDispatchConsumed)
	if entry.Condition == nil || entry.Condition.Verdict != "run" {
		t.Fatalf("stored verdict did not survive restart: %+v", entry.Condition)
	}
}

func TestConditionLegacyPendingEntryEvaluatedOnResume(t *testing.T) {
	t.Run("true runs", func(t *testing.T) {
		root := t.TempDir()
		writeConditionColony(t, root, map[string]string{
			"presenter": conditionBeeYAML("      on_error: run\n"),
		}, map[string]string{conditionScriptPath: conditionCounterScript(0)})

		traceID := "trace-condition-legacy-true"
		ev := conditionEvent(t, traceID, "legacy-true")
		ledger := taskledger.NewMemoryLedger()
		exhaustEnergyIn(t, ledger, traceID)
		seedLegacyPendingDirect(t, ledger, traceID, ev)

		rec := &recordingAdapter{}
		r := newConditionPendingReactor(t, root, ledger, fakeReplayer{events: []protocol.Event{ev}}, rec)
		add := mustEvent(t, traceID, "cli", protocol.EventSignal, `{"kind":"energy.add","amount":1}`)
		mustProcess(t, r, add)

		if rec.calls != 1 {
			t.Fatalf("adapter calls = %d, want 1 after legacy evaluation ran", rec.calls)
		}
		if got := conditionRunCount(t, root); got != 1 {
			t.Fatalf("condition runs = %d, want 1 (legacy entry was evaluated)", got)
		}
		if got := conditionDecisionCount(t, root, traceID); got != 1 {
			t.Fatalf("decision records = %d, want 1", got)
		}
		assertPendingDirectStatus(t, ledger, traceID, taskledger.PendingDispatchConsumed)
	})

	t.Run("false is skipped", func(t *testing.T) {
		root := t.TempDir()
		writeConditionColony(t, root, map[string]string{
			"presenter": conditionBeeYAML("      on_error: run\n"),
		}, map[string]string{conditionScriptPath: conditionCounterScript(1)})

		traceID := "trace-condition-legacy-false"
		ev := conditionEvent(t, traceID, "legacy-false")
		ledger := taskledger.NewMemoryLedger()
		exhaustEnergyIn(t, ledger, traceID)
		seedLegacyPendingDirect(t, ledger, traceID, ev)

		rec := &recordingAdapter{}
		r := newConditionPendingReactor(t, root, ledger, fakeReplayer{events: []protocol.Event{ev}}, rec)
		add := mustEvent(t, traceID, "cli", protocol.EventSignal, `{"kind":"energy.add","amount":1}`)
		mustProcess(t, r, add)

		if rec.calls != 0 {
			t.Fatalf("adapter calls = %d, want 0 for a false condition", rec.calls)
		}
		if got := conditionRunCount(t, root); got != 1 {
			t.Fatalf("condition runs = %d, want 1 (legacy entry was evaluated)", got)
		}
		assertPendingDirectStatus(t, ledger, traceID, taskledger.PendingDispatchSkipped)
		if got := taskledger.ActivePendingCount(mustSnapshot(t, ledger, traceID)); got != 0 {
			t.Fatalf("active pending count = %d, want 0", got)
		}
	})
}

func TestConditionResumeSkipsWhenBeeNoLongerSubscribes(t *testing.T) {
	root := t.TempDir()
	writeConditionColony(t, root, map[string]string{
		"presenter": `role: presenter
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: other.tick
    dispatch: direct
`,
	}, nil)

	traceID := "trace-condition-unsubscribed"
	ev := conditionEvent(t, traceID, "unsubscribed")
	ledger := taskledger.NewMemoryLedger()
	exhaustEnergyIn(t, ledger, traceID)
	if added, err := ledger.DeferPendingDispatch(traceID, taskledger.PendingDispatch{
		ID:            "stored-presenter",
		Kind:          taskledger.PendingDispatchDirect,
		Bee:           "presenter",
		SourceEventID: ev.ID,
		Reason:        protocol.HoneyReserveExhaustedSummary,
		Status:        taskledger.PendingDispatchPending,
		CreatedAt:     time.Now().UTC(),
		Condition: &taskledger.PendingCondition{
			Verdict:   "run",
			RuleIndex: 0,
		},
	}); err != nil || !added {
		t.Fatalf("seed stored pending direct: added=%v err=%v", added, err)
	}

	rec := &recordingAdapter{}
	r := newConditionPendingReactor(t, root, ledger, fakeReplayer{events: []protocol.Event{ev}}, rec)
	add := mustEvent(t, traceID, "cli", protocol.EventSignal, `{"kind":"energy.add","amount":1}`)
	mustProcess(t, r, add)

	if rec.calls != 0 {
		t.Fatalf("adapter calls = %d, want 0 for an unsubscribed bee", rec.calls)
	}
	assertPendingDirectStatus(t, ledger, traceID, taskledger.PendingDispatchSkipped)
	if got := taskledger.ActivePendingCount(mustSnapshot(t, ledger, traceID)); got != 0 {
		t.Fatalf("active pending count = %d, want 0", got)
	}
}

// conditionBarrierHarness is a configuration-barrier fixture whose guard has a
// subscription condition. It mirrors barrierDirectHarness but writes the guard
// YAML with the condition block so the pinned configuration captures it.
type conditionBarrierHarness struct {
	root     string
	traceID  string
	ledger   *taskledger.MemoryLedger
	replayer *barrierReplayer
	r        *runtime.Reactor
	rec      *recordingAdapter
	held     protocol.Event
}

func newConditionBarrierHarness(t *testing.T, traceID string) *conditionBarrierHarness {
	t.Helper()
	root := t.TempDir()
	writeConditionColony(t, root, map[string]string{
		"builder": `role: builder
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: task.ready
    dispatch: task
`,
		"guard": fmt.Sprintf(`role: guard
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: feature.requested
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/%s"]
      on_error: run
`, guardConditionPath),
	}, map[string]string{guardConditionPath: conditionCounterScript(0)})

	bees, err := colony.LoadAllBees(root)
	if err != nil {
		t.Fatal(err)
	}
	h := &conditionBarrierHarness{
		root:     root,
		traceID:  traceID,
		ledger:   taskledger.NewMemoryLedger(),
		replayer: &barrierReplayer{},
		held:     featureEvent(t, traceID, "scout", "held work"),
	}
	d := runtime.NewDispatcher()
	reg := runtime.NewBeeRegistryFromBees(bees)
	d.SetBeeRegistry(reg)
	h.rec = &recordingAdapter{}
	d.RegisterAdapter("cursor", h.rec)
	h.r = runtime.NewTestReactor(runtime.TestReactorOptions{
		ColonyRoot: root,
		Dispatcher: d,
		Registry:   reg,
		Ledger:     h.ledger,
		Replayer:   h.replayer,
	})

	plan, ready := barrierTaskEvents(t, traceID, "task-1")
	mustProcess(t, h.r, plan)
	mustProcess(t, h.r, ready)
	if h.rec.calls != 1 {
		t.Fatalf("initial task calls = %d, want 1", h.rec.calls)
	}
	writeRunCompleted(t, root, traceID, h.rec.lastReq.AgentID)
	return h
}

const guardConditionPath = ".paseka/conditions/guard.sh"

// applyPendingChange records one pending configuration change after running
// mutate against the live colony checkout.
func (h *conditionBarrierHarness) applyPendingChange(t *testing.T, mutate func()) {
	t.Helper()
	mutate()
	manifest, err := trailconfig.Load(h.root, h.traceID)
	if err != nil {
		t.Fatal(err)
	}
	expected := manifest.ConfigRevision
	applied, err := trailconfig.Apply(trailconfig.ApplyOptions{
		Context:          colony.Context{ColonyRoot: h.root, Slug: "test"},
		TraceID:          h.traceID,
		Source:           trailconfig.SourceColony,
		Actor:            "operator",
		ExpectedRevision: &expected,
	})
	if err != nil {
		t.Fatal(err)
	}
	if applied.Change.Outcome != trailconfig.OutcomePending {
		t.Fatalf("apply outcome = %q, want pending", applied.Change.Outcome)
	}
}

func (h *conditionBarrierHarness) holdDirect(t *testing.T) {
	t.Helper()
	h.replayer.events = []protocol.Event{h.held}
	before := h.rec.calls
	mustProcess(t, h.r, h.held)
	if h.rec.calls != before {
		t.Fatalf("held direct work ran while pending: calls %d -> %d", before, h.rec.calls)
	}
	assertBarrierHoldStatus(t, h.ledger, h.traceID, taskledger.PendingDispatchPending)
}

func (h *conditionBarrierHarness) clearBlocker(t *testing.T) {
	t.Helper()
	ev, err := protocol.NewEvent(h.traceID, "runtime", 10, protocol.EventVerification, protocol.TaskCompletedPayload{
		Kind: protocol.TaskEventCompleted, TaskID: "task-1", Status: protocol.TaskStatusFailed, Summary: "give up",
	})
	if err != nil {
		t.Fatal(err)
	}
	mustProcess(t, h.r, ev)
}

func (h *conditionBarrierHarness) drainEnergy(t *testing.T) {
	t.Helper()
	snap, err := h.ledger.Snapshot(h.traceID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.EnergyRemaining <= 0 {
		return
	}
	consume, err := protocol.NewEvent(h.traceID, "runtime", 20, protocol.EventSignal, protocol.EnergyConsumePayload{
		Kind:   protocol.SignalEnergyConsume,
		Amount: snap.EnergyRemaining,
		Reason: "test drain",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.ledger.Apply(consume); err != nil {
		t.Fatal(err)
	}
}

func (h *conditionBarrierHarness) pendingDirect(t *testing.T) taskledger.PendingDispatch {
	t.Helper()
	snap, err := h.ledger.Snapshot(h.traceID)
	if err != nil {
		t.Fatal(err)
	}
	var found []taskledger.PendingDispatch
	for _, item := range snap.PendingDispatches {
		if item.Kind == taskledger.PendingDispatchDirect {
			found = append(found, item)
		}
	}
	if len(found) != 1 {
		t.Fatalf("direct pending entries = %d, want 1 (%+v)", len(found), found)
	}
	return found[0]
}

func TestConditionBarrierHoldStoresVerdictAndResumesOnce(t *testing.T) {
	h := newConditionBarrierHarness(t, "trace-condition-barrier")
	h.applyPendingChange(t, func() {
		if err := os.WriteFile(filepath.Join(h.root, ".paseka", "prompts", "default.md"), []byte("NEW {{.Task}}"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	h.holdDirect(t)

	held := h.pendingDirect(t)
	if held.Reason != barrierHoldReason {
		t.Fatalf("held reason = %q, want %q", held.Reason, barrierHoldReason)
	}
	if held.Condition == nil || held.Condition.Verdict != "run" {
		t.Fatalf("barrier hold did not store the verdict: %+v", held.Condition)
	}
	if got := conditionRunCount(t, h.root); got != 1 {
		t.Fatalf("condition runs = %d, want 1 before release", got)
	}

	h.clearBlocker(t)
	if h.rec.calls != 2 {
		t.Fatalf("calls after release = %d, want the builder plus the held guard", h.rec.calls)
	}
	if h.rec.lastReq.Bee != "guard" {
		t.Fatalf("resumed bee = %q, want guard", h.rec.lastReq.Bee)
	}
	if got := conditionRunCount(t, h.root); got != 1 {
		t.Fatalf("barrier release re-ran the condition: runs = %d, want 1", got)
	}
	assertPendingDirectStatus(t, h.ledger, h.traceID, taskledger.PendingDispatchConsumed)
}

func TestConditionBarrierHoldHandsOffToEnergyWithoutStranding(t *testing.T) {
	h := newConditionBarrierHarness(t, "trace-condition-barrier-energy")
	h.applyPendingChange(t, func() {
		if err := os.WriteFile(filepath.Join(h.root, ".paseka", "prompts", "default.md"), []byte("NEW {{.Task}}"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	h.holdDirect(t)
	h.drainEnergy(t)

	h.clearBlocker(t)
	held := h.pendingDirect(t)
	if held.Status != taskledger.PendingDispatchPending {
		t.Fatalf("handed-off status = %q, want pending", held.Status)
	}
	if held.Reason != protocol.HoneyReserveExhaustedSummary {
		t.Fatalf("handed-off reason = %q, want the energy deferral", held.Reason)
	}
	if held.Condition == nil || held.Condition.Verdict != "run" {
		t.Fatalf("hand-off lost the stored verdict: %+v", held.Condition)
	}
	if h.rec.calls != 1 {
		t.Fatalf("calls before the top-up = %d, want only the builder", h.rec.calls)
	}

	add := mustEvent(t, h.traceID, "cli", protocol.EventSignal, `{"kind":"energy.add","amount":1}`)
	mustProcess(t, h.r, add)
	if h.rec.calls != 2 {
		t.Fatalf("calls after the top-up = %d, want the held guard to run", h.rec.calls)
	}
	if got := conditionRunCount(t, h.root); got != 1 {
		t.Fatalf("energy resume re-ran the condition: runs = %d, want 1", got)
	}
	assertPendingDirectStatus(t, h.ledger, h.traceID, taskledger.PendingDispatchConsumed)
}

func TestConditionBarrierReleaseSkipsWhenBeeNoLongerSubscribes(t *testing.T) {
	h := newConditionBarrierHarness(t, "trace-condition-barrier-unsubscribed")
	h.applyPendingChange(t, func() {
		body := `role: guard
adapter: cursor
prompt_template: default.md
subscribes:
  - type: SIGNAL
    kind: other.tick
    dispatch: direct
`
		if err := os.WriteFile(filepath.Join(h.root, ".paseka", "bees", "guard.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	h.holdDirect(t)

	h.clearBlocker(t)
	if h.rec.calls != 1 {
		t.Fatalf("calls after release = %d, want the unsubscribed guard to stay unrun", h.rec.calls)
	}
	if got := conditionRunCount(t, h.root); got != 1 {
		t.Fatalf("condition runs = %d, want 1 from the original hold only", got)
	}
	assertPendingDirectStatus(t, h.ledger, h.traceID, taskledger.PendingDispatchSkipped)
	if got := taskledger.ActivePendingCount(mustSnapshot(t, h.ledger, h.traceID)); got != 0 {
		t.Fatalf("active pending count = %d, want 0", got)
	}
}
