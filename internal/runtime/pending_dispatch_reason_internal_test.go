package runtime

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/logging"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/taskledger"
)

// Both resume paths must log the cause they actually observed. A stored skip
// verdict means the condition declined; a Bee that no longer subscribes must
// not be reported as a condition skip.
func TestPendingResumePathsLogTheObservedSkipReason(t *testing.T) {
	repo := initProposalDispatchRepo(t)
	setupProposalDispatchHome(t, repo)

	cases := []struct {
		name      string
		key       string
		bee       colony.Bee
		condition *taskledger.PendingCondition
		want      string
	}{
		{
			name: "condition declined",
			key:  "condition",
			bee: colony.Bee{Role: "guard", Subscribes: []colony.SubscriptionRule{{
				EventRule: colony.EventRule{Type: "SIGNAL", Kind: "feature.requested"},
				Dispatch:  colony.DispatchDirect,
			}}},
			condition: &taskledger.PendingCondition{Verdict: string(conditionVerdictSkip), RuleIndex: 0},
			want:      pendingSkipReasonCondition,
		},
		{
			name: "bee no longer subscribes",
			key:  "unsubscribed",
			bee: colony.Bee{Role: "guard", Subscribes: []colony.SubscriptionRule{{
				EventRule: colony.EventRule{Type: "SIGNAL", Kind: "other.tick"},
				Dispatch:  colony.DispatchDirect,
			}}},
			condition: &taskledger.PendingCondition{Verdict: string(conditionVerdictRun), RuleIndex: 0},
			want:      pendingSkipReasonUnsubscribed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bees := map[string]colony.Bee{"guard": tc.bee}
			for _, path := range []string{"energy", "barrier"} {
				t.Run(path, func(t *testing.T) {
					r := newProposalDispatchReactor(t, repo, bees)
					ledger, ok := r.ledger.(*taskledger.MemoryLedger)
					if !ok {
						t.Fatalf("ledger = %T, want *taskledger.MemoryLedger", r.ledger)
					}
					traceID := "trace-" + tc.key + "-" + path
					ev, err := protocol.NewEvent(traceID, "scout-1", 0, protocol.EventSignal, map[string]any{
						"kind":  "feature.requested",
						"title": "held",
						"body":  "held",
					})
					if err != nil {
						t.Fatal(err)
					}
					item := taskledger.PendingDispatch{
						ID:            "pending-direct",
						Kind:          taskledger.PendingDispatchDirect,
						Bee:           "guard",
						SourceEventID: ev.ID,
						Reason:        protocol.HoneyReserveExhaustedSummary,
						Status:        taskledger.PendingDispatchPending,
						CreatedAt:     time.Now().UTC(),
						Condition:     tc.condition,
					}
					if added, err := ledger.DeferPendingDispatch(traceID, item); err != nil || !added {
						t.Fatalf("seed pending direct: added=%v err=%v", added, err)
					}

					var buf bytes.Buffer
					previous := runtimeLog
					runtimeLog = logging.New(logging.Options{
						Level:   logging.LevelInfo,
						Writer:  &buf,
						NoColor: true,
					}).WithComponent("runtime")
					t.Cleanup(func() { runtimeLog = previous })

					switch path {
					case "energy":
						_, err = r.resumeDirectPendingDispatch(context.Background(), traceID, item, map[string]protocol.Event{ev.ID: ev})
					case "barrier":
						_, err = r.resumeBarrierHeldDispatch(context.Background(), traceID, item, ev)
					}
					if err != nil {
						t.Fatal(err)
					}
					if got := pendingStatusForReasonTest(t, ledger, traceID); got != taskledger.PendingDispatchSkipped {
						t.Fatalf("pending status = %q, want skipped", got)
					}
					out := buf.String()
					if !strings.Contains(out, "pending direct dispatch skipped") || !strings.Contains(out, "reason="+tc.want) {
						t.Fatalf("log = %q, want skip reason %q", out, tc.want)
					}
					if tc.want == pendingSkipReasonUnsubscribed && strings.Contains(out, pendingSkipReasonCondition) {
						t.Fatalf("log = %q, unsubscribed cause misreported as a condition decline", out)
					}
				})
			}
		})
	}
}

func pendingStatusForReasonTest(t *testing.T, ledger taskledger.Ledger, traceID string) taskledger.PendingDispatchStatus {
	t.Helper()
	snap, err := ledger.Snapshot(traceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range snap.PendingDispatches {
		if item.ID == "pending-direct" {
			return item.Status
		}
	}
	t.Fatal("pending direct dispatch not found")
	return ""
}
