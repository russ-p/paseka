package tasks

import (
	"fmt"
	"strings"

	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
)

// RepairDependencies drops dependsOn edges that can never be satisfied from the
// planned tasks of one trace, so a trail that was soft-locked by a bad edge can
// become eligible again without hand-editing ledger files. It returns the edges
// it removed; an already-clean trace reports none.
//
// The writer-aware ledger is preferred. When the colony has no broker, the
// filesystem task projection is repaired instead, matching the read path
// `paseka task list` uses.
func RepairDependencies(session *LedgerSession, traceID string) (taskledger.DependencyRepairResult, error) {
	if strings.TrimSpace(traceID) == "" {
		return taskledger.DependencyRepairResult{}, fmt.Errorf("trace id is required")
	}
	if session == nil {
		return taskledger.DependencyRepairResult{}, fmt.Errorf("task ledger is required")
	}

	if session.Ledger != nil {
		if repairer, ok := session.Ledger.(taskledger.DependencyRepairer); ok {
			return repairLedger(session, repairer, traceID)
		}
	}
	return repairProjection(session, traceID)
}

func repairLedger(session *LedgerSession, repairer taskledger.DependencyRepairer, traceID string) (taskledger.DependencyRepairResult, error) {
	result, err := repairer.RepairTaskDependencies(traceID)
	if err != nil {
		return taskledger.DependencyRepairResult{}, err
	}
	if err := syncRepairedProjection(session, result.Trace); err != nil {
		return taskledger.DependencyRepairResult{}, err
	}
	return result, nil
}

func repairProjection(session *LedgerSession, traceID string) (taskledger.DependencyRepairResult, error) {
	if strings.TrimSpace(session.Colony.ColonyRoot) == "" {
		return taskledger.DependencyRepairResult{}, fmt.Errorf("colony root is required to repair the task projection")
	}
	snapshot, err := runs.LoadTraceTasksFromFS(session.Colony.ColonyRoot, traceID)
	if err != nil {
		return taskledger.DependencyRepairResult{}, err
	}
	repaired, dropped := taskledger.RepairPlannedDependencies(snapshot)
	for _, task := range repaired.Tasks {
		if err := runs.WriteTaskSnapshot(session.Colony.ColonyRoot, traceID, task); err != nil {
			return taskledger.DependencyRepairResult{}, fmt.Errorf("write task projection: %w", err)
		}
	}
	return taskledger.DependencyRepairResult{Trace: repaired, Dropped: dropped}, nil
}

func syncRepairedProjection(session *LedgerSession, trace taskledger.TraceSnapshot) error {
	if strings.TrimSpace(session.Colony.ColonyRoot) == "" || trace.TraceID == "" {
		return nil
	}
	if err := runs.SyncTraceTasks(session.Colony.ColonyRoot, trace); err != nil {
		return fmt.Errorf("sync task projection: %w", err)
	}
	return nil
}
