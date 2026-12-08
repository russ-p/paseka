package taskledger

import (
	"fmt"
	"sort"

	"github.com/russ-p/paseka/internal/protocol"
)

// DependencyRepair records one edge RepairPlannedDependencies removed.
type DependencyRepair struct {
	TaskID     string `json:"taskId"`
	Dependency string `json:"dependency"`
	Reason     string `json:"reason"`
}

// DependencyRepairResult is the repaired snapshot and the edges it dropped.
type DependencyRepairResult struct {
	Trace   TraceSnapshot
	Dropped []DependencyRepair
}

// DependencyRepairer is implemented by ledgers that can persist a dependency
// repair. Callers type-assert it so a read-only ledger does not have to grow a
// write method it cannot honour.
type DependencyRepairer interface {
	RepairTaskDependencies(traceID string) (DependencyRepairResult, error)
}

// RepairPlannedDependencies drops dependsOn edges a planned task can never
// satisfy: an empty entry, a self dependency, an id no task in the trace
// carries, a dependency on a cancelled, skipped, or blocked task, and the edges
// that make up a dependency cycle. It never changes a task's status and never
// touches a task that is not planned, so replaying history stays truthful.
//
// Removing every edge inside a cycle (one edge per detected cycle, repeated
// until the graph is acyclic) leaves the planned graph a DAG while keeping any
// dependency that can eventually complete. The caller decides when to run this;
// it is a repair for a trail that is already locked, not a reducer rule.
func RepairPlannedDependencies(trace TraceSnapshot) (TraceSnapshot, []DependencyRepair) {
	if trace.Tasks == nil {
		return trace, nil
	}

	ids := make([]string, 0, len(trace.Tasks))
	for id := range trace.Tasks {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var dropped []DependencyRepair
	for _, id := range ids {
		task := trace.Tasks[id]
		if task.Status != protocol.TaskStatusPlanned {
			continue
		}
		kept := make([]string, 0, len(task.DependsOn))
		for _, dep := range task.DependsOn {
			switch dep {
			case "":
				dropped = append(dropped, DependencyRepair{TaskID: id, Dependency: dep, Reason: "empty"})
			case id:
				dropped = append(dropped, DependencyRepair{TaskID: id, Dependency: dep, Reason: "self"})
			default:
				target, ok := trace.Tasks[dep]
				if !ok {
					dropped = append(dropped, DependencyRepair{TaskID: id, Dependency: dep, Reason: "unknown"})
					continue
				}
				// A honey-blocked task is recoverable by topping up the reserve;
				// dropping the edge would bypass admission instead of repairing it.
				if target.Status == protocol.TaskStatusBlocked && IsEnergyBlockedTask(target) {
					kept = append(kept, dep)
					continue
				}
				if terminalDependency(target.Status) {
					dropped = append(dropped, DependencyRepair{TaskID: id, Dependency: dep, Reason: string(target.Status)})
					continue
				}
				kept = append(kept, dep)
			}
		}
		task.DependsOn = kept
		trace.Tasks[id] = task
	}

	for {
		cycle := plannedDependencyCycle(trace)
		if len(cycle) < 2 {
			break
		}
		from, to := cycle[0], cycle[1]
		task := trace.Tasks[from]
		kept := make([]string, 0, len(task.DependsOn))
		removed := false
		for _, dep := range task.DependsOn {
			if !removed && dep == to {
				dropped = append(dropped, DependencyRepair{TaskID: from, Dependency: to, Reason: "cycle"})
				removed = true
				continue
			}
			kept = append(kept, dep)
		}
		task.DependsOn = kept
		trace.Tasks[from] = task
		if !removed {
			// The cycle detector and the stored edges disagree; stop rather than
			// loop forever on a graph this function cannot make acyclic.
			break
		}
	}

	return trace, dropped
}

// terminalDependency reports a dependency whose status can never become
// completed. Failed is not terminal here because it can be retried.
func terminalDependency(status protocol.TaskStatus) bool {
	switch status {
	case protocol.TaskStatusCancelled, protocol.TaskStatusSkipped, protocol.TaskStatusBlocked:
		return true
	default:
		return false
	}
}

// plannedDependencyCycle runs the shared cycle detector over the planned tasks
// only. Edges to finished tasks cannot hold the gate shut and are not cycles.
func plannedDependencyCycle(trace TraceSnapshot) []string {
	deps := make(map[string][]string, len(trace.Tasks))
	for id, task := range trace.Tasks {
		if task.Status != protocol.TaskStatusPlanned {
			continue
		}
		deps[id] = task.DependsOn
	}
	return dependencyCycle(deps)
}

// RepairTaskDependencies drops unsatisfiable edges from every planned task in
// one trace and persists the repaired snapshot. It is idempotent: a repaired
// trace reports no dropped edges on the next run.
func (l *KVLedger) RepairTaskDependencies(traceID string) (DependencyRepairResult, error) {
	if traceID == "" {
		return DependencyRepairResult{}, fmt.Errorf("taskledger: traceId is required")
	}
	var result DependencyRepairResult
	_, err := l.mutateCAS(traceID, func(trace TraceSnapshot) (TraceSnapshot, ApplyResult, error) {
		updated, dropped := RepairPlannedDependencies(trace)
		result.Trace = updated
		result.Dropped = dropped
		return updated, ApplyResult{Trace: updated, Changed: len(dropped) > 0}, nil
	})
	if err != nil {
		return DependencyRepairResult{}, err
	}
	return result, nil
}

// RepairTaskDependencies is the in-memory implementation of DependencyRepairer.
func (l *MemoryLedger) RepairTaskDependencies(traceID string) (DependencyRepairResult, error) {
	if traceID == "" {
		return DependencyRepairResult{}, fmt.Errorf("taskledger: traceId is required")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	trace, ok := l.traces[traceID]
	if !ok {
		trace = TraceSnapshot{TraceID: traceID, Tasks: map[string]TaskSnapshot{}}
	}
	updated, dropped := RepairPlannedDependencies(trace)
	if len(dropped) > 0 {
		l.traces[traceID] = updated
	}
	return DependencyRepairResult{Trace: updated, Dropped: dropped}, nil
}
