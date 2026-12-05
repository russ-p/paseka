package taskledger

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nats-io/nats.go"
	"github.com/russ-p/paseka/internal/protocol"
)

const kvApplyMaxRetries = 16

// KVLedger persists trace snapshots in a JetStream KV bucket.
type KVLedger struct {
	kv nats.KeyValue
}

// NewKVLedger wraps a JetStream KV bucket as a task ledger.
func NewKVLedger(kv nats.KeyValue) *KVLedger {
	return &KVLedger{kv: kv}
}

// TraceIDs lists the traces present in the bucket, so a diagnostic can walk
// every trail instead of only the one an operator already suspects.
func (l *KVLedger) TraceIDs() ([]string, error) {
	keys, err := l.kv.Keys()
	if err != nil {
		if errors.Is(err, nats.ErrNoKeysFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("taskledger: kv keys: %w", err)
	}
	return keys, nil
}

// Snapshot returns the current task ledger for a trace.
func (l *KVLedger) Snapshot(traceID string) (TraceSnapshot, error) {
	if traceID == "" {
		return TraceSnapshot{}, fmt.Errorf("taskledger: traceId is required")
	}
	trace, _, err := l.loadTrace(traceID)
	return trace, err
}

// Apply processes one bus event and persists the updated snapshot.
func (l *KVLedger) Apply(event protocol.Event) (ApplyResult, error) {
	traceID := event.TraceID
	if traceID == "" {
		return ApplyResult{}, fmt.Errorf("taskledger: event missing traceId")
	}
	return l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		res, err := ApplyEvent(trace, event)
		if err != nil {
			return TraceSnapshot{}, ApplyResult{}, err
		}
		return res.Trace, res, nil
	})
}

// EnsureWorkRevision adopts a legacy ledger whose accepted work never opened a
// revision. The mutation is compare-and-set like every other ledger write, so
// concurrent adopters converge on revision 1.
func (l *KVLedger) EnsureWorkRevision(traceID string) (TraceSnapshot, bool, error) {
	if traceID == "" {
		return TraceSnapshot{}, false, fmt.Errorf("taskledger: traceId is required")
	}
	var snapshot TraceSnapshot
	changed := false
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, adopted := EnsureWorkRevision(trace)
		snapshot, changed = updated, adopted
		return updated, ApplyResult{Trace: updated, Changed: adopted}, nil
	})
	if err != nil {
		return TraceSnapshot{}, false, err
	}
	return snapshot, changed, nil
}

// SeedEnergy initializes the honey reserve when not yet seeded.
func (l *KVLedger) SeedEnergy(traceID string, budget int) error {
	_, _, err := l.EnsureEnergySeed(traceID, budget)
	return err
}

// EnsureEnergySeed performs the authoritative seed transition through the same
// compare-and-set path as every other ledger mutation. Concurrent callers
// converge on one winner: the loser re-reads the stored snapshot and observes
// the recorded seed instead of allocating again.
func (l *KVLedger) EnsureEnergySeed(traceID string, budget int) (EnergySeedSnapshot, bool, error) {
	if traceID == "" {
		return EnergySeedSnapshot{}, false, fmt.Errorf("taskledger: traceId is required")
	}
	var seed EnergySeedSnapshot
	created := false
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, winner, added := EnsureEnergySeed(trace, budget)
		seed, created = winner, added
		return updated, ApplyResult{Trace: updated, Changed: added}, nil
	})
	if err != nil {
		return EnergySeedSnapshot{}, false, err
	}
	return seed, created, nil
}

// MarkEnergySeedPublished persists the send flag on the winning seed record.
func (l *KVLedger) MarkEnergySeedPublished(traceID, seedID string) error {
	if traceID == "" {
		return fmt.Errorf("taskledger: traceId is required")
	}
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, changed, err := MarkEnergySeedPublished(trace, seedID)
		if err != nil {
			return TraceSnapshot{}, ApplyResult{}, err
		}
		return updated, ApplyResult{Trace: updated, Changed: changed}, nil
	})
	return err
}

// DeferPendingDispatch records deferred work in the trace snapshot.
func (l *KVLedger) DeferPendingDispatch(traceID string, dispatch PendingDispatch) (bool, error) {
	if traceID == "" {
		return false, fmt.Errorf("taskledger: traceId is required")
	}
	added := false
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, wasAdded, changed := deferPendingDispatch(trace, dispatch)
		added = wasAdded
		return updated, ApplyResult{Trace: updated, Changed: changed}, nil
	})
	return added, err
}

// ResolvePendingDispatch closes one deferred item in the trace snapshot.
func (l *KVLedger) ResolvePendingDispatch(traceID, dispatchID string, status PendingDispatchStatus) error {
	if traceID == "" {
		return fmt.Errorf("taskledger: traceId is required")
	}
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, changed := ResolvePendingDispatch(trace, dispatchID, status)
		return updated, ApplyResult{Trace: updated, Changed: changed}, nil
	})
	return err
}

// MarkPendingDispatchUnresolved keeps deferred work visible when its source
// event is gone.
func (l *KVLedger) MarkPendingDispatchUnresolved(traceID, dispatchID, diagnostic string) error {
	if traceID == "" {
		return fmt.Errorf("taskledger: traceId is required")
	}
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, changed := MarkPendingDispatchUnresolved(trace, dispatchID, diagnostic)
		return updated, ApplyResult{Trace: updated, Changed: changed}, nil
	})
	return err
}

// ClaimEnergyPausePublished marks the open pause episode published. The
// compare-and-set write is the claim: only the caller that wins it may send the
// paused observation.
func (l *KVLedger) ClaimEnergyPausePublished(traceID string) (EnergyPauseSnapshot, bool, error) {
	if traceID == "" {
		return EnergyPauseSnapshot{}, false, fmt.Errorf("taskledger: traceId is required")
	}
	var pause EnergyPauseSnapshot
	claimed := false
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, episode, ok := ClaimEnergyPausePublished(trace)
		pause, claimed = episode, ok
		return updated, ApplyResult{Trace: updated, Changed: ok}, nil
	})
	if err != nil {
		return EnergyPauseSnapshot{}, false, err
	}
	return pause, claimed, nil
}

// ClearEnergyPause closes the open pause episode in the same compare-and-set
// path, so the runtime sends at most one resumed observation per episode.
func (l *KVLedger) ClearEnergyPause(traceID string) (EnergyPauseSnapshot, bool, error) {
	if traceID == "" {
		return EnergyPauseSnapshot{}, false, fmt.Errorf("taskledger: traceId is required")
	}
	var pause EnergyPauseSnapshot
	closed := false
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, episode, ok := CloseEnergyPause(trace)
		pause, closed = episode, ok
		return updated, ApplyResult{Trace: updated, Changed: ok}, nil
	})
	if err != nil {
		return EnergyPauseSnapshot{}, false, err
	}
	return pause, closed, nil
}

// RecordWorkCompletion stores one work-completion episode in the trace
// snapshot. The first identity for a revision wins.
func (l *KVLedger) RecordWorkCompletion(traceID string, completion WorkCompletionSnapshot) (WorkCompletionSnapshot, bool, error) {
	if traceID == "" {
		return WorkCompletionSnapshot{}, false, fmt.Errorf("taskledger: traceId is required")
	}
	var recorded WorkCompletionSnapshot
	created := false
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, winner, added, err := RecordWorkCompletion(trace, completion)
		if err != nil {
			return TraceSnapshot{}, ApplyResult{}, err
		}
		recorded, created = winner, added
		return updated, ApplyResult{Trace: updated, Changed: added}, nil
	})
	if err != nil {
		return WorkCompletionSnapshot{}, false, err
	}
	return recorded, created, nil
}

// MarkWorkCompletionPublished persists the milestone send flag.
func (l *KVLedger) MarkWorkCompletionPublished(traceID, completionID string) error {
	if traceID == "" {
		return fmt.Errorf("taskledger: traceId is required")
	}
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, changed, err := MarkWorkCompletionPublished(trace, completionID)
		if err != nil {
			return TraceSnapshot{}, ApplyResult{}, err
		}
		return updated, ApplyResult{Trace: updated, Changed: changed}, nil
	})
	return err
}

func (l *KVLedger) loadTrace(traceID string) (TraceSnapshot, uint64, error) {
	entry, err := l.kv.Get(traceID)
	if err != nil {
		if errors.Is(err, nats.ErrKeyNotFound) {
			return TraceSnapshot{TraceID: traceID, Tasks: map[string]TaskSnapshot{}}, 0, nil
		}
		return TraceSnapshot{}, 0, fmt.Errorf("taskledger: kv get: %w", err)
	}
	var snap TraceSnapshot
	if err := json.Unmarshal(entry.Value(), &snap); err != nil {
		return TraceSnapshot{}, 0, fmt.Errorf("taskledger: decode snapshot: %w", err)
	}
	if snap.Tasks == nil {
		snap.Tasks = map[string]TaskSnapshot{}
	}
	if snap.TraceID == "" {
		snap.TraceID = traceID
	}
	return snap, entry.Revision(), nil
}

func (l *KVLedger) mutateCAS(traceID string, mutate func(TraceSnapshot) (TraceSnapshot, ApplyResult, error)) (ApplyResult, error) {
	for attempt := 0; attempt < kvApplyMaxRetries; attempt++ {
		trace, revision, err := l.loadTrace(traceID)
		if err != nil {
			return ApplyResult{}, err
		}

		updated, res, err := mutate(trace)
		if err != nil {
			return ApplyResult{}, err
		}
		if !res.Changed {
			return res, nil
		}

		data, err := json.Marshal(updated)
		if err != nil {
			return ApplyResult{}, err
		}

		var putErr error
		if revision == 0 {
			_, putErr = l.kv.Create(traceID, data)
		} else {
			_, putErr = l.kv.Update(traceID, data, revision)
		}
		if putErr == nil {
			res.Trace = updated
			return res, nil
		}
		if errors.Is(putErr, nats.ErrKeyExists) || errors.Is(putErr, nats.ErrKeyNotFound) {
			continue
		}
		return ApplyResult{}, fmt.Errorf("taskledger: kv put: %w", putErr)
	}
	return ApplyResult{}, fmt.Errorf("taskledger: kv apply conflict after %d retries", kvApplyMaxRetries)
}
