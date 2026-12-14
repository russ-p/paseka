package runtime

import (
	"context"

	"github.com/russ-p/paseka/internal/adapters"
	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/logging"
	"github.com/russ-p/paseka/internal/proposal"
	"github.com/russ-p/paseka/internal/protocol"
)

// publishRunOutcome publishes what a finished run decided, in three passes: the events the
// adapter reported, the events the runtime synthesized, and finally the code proposal.
//
// The proposal pass is not conditional on a publisher being configured. A colony with no
// broker still archives the proposal diff on disk and reports the record as unpublished,
// because losing the code record to bus availability is exactly the failure the archive
// exists to prevent.
func (d *Dispatcher) publishRunOutcome(
	ctx context.Context,
	req DispatchRequest,
	bee colony.Bee,
	baseline adapters.WorkspaceBaseline,
	result *adapters.RunResult,
	synthesized []protocol.Event,
	explicitProposal bool,
) error {
	if result == nil {
		return nil
	}
	if err := d.publishRunEvents(ctx, req, result, synthesized); err != nil {
		return err
	}

	res, err := proposal.Archive(ctx, d.publisher, d.proposalArchiveRequestFromRun(req, bee, baseline, result, explicitProposal))
	if res.Misconfigured != "" {
		logAutoProposalSkip(bee, res.Misconfigured)
		result.Warnings = append(result.Warnings, res.Misconfigured)
	}
	if res.Event != nil {
		advisePublish(req.Registry, req.Bee, *res.Event, result)
	}
	return err
}

// publishRunEvents publishes the events the adapter reported, then the ones the
// runtime synthesized. A colony with no broker configured has nothing to publish.
func (d *Dispatcher) publishRunEvents(
	ctx context.Context,
	req DispatchRequest,
	result *adapters.RunResult,
	synthesized []protocol.Event,
) error {
	if d.publisher == nil {
		return nil
	}
	for _, ev := range result.Events {
		if !protocol.IsDomainEvent(ev.Type) {
			continue
		}
		advisePublish(req.Registry, req.Bee, ev, result)
		if err := d.publisher.PublishEvent(ctx, ev); err != nil {
			return err
		}
	}
	for _, ev := range synthesized {
		// Runtime-authored events are not the producing bee's declared
		// outputs, so the bee's publish rules do not apply to them.
		if ev.AgentID != protocol.RuntimeAgentID {
			advisePublish(req.Registry, req.Bee, ev, result)
		}
		if err := d.publisher.PublishEvent(ctx, ev); err != nil {
			return err
		}
	}
	return nil
}

func shouldAutoPublishMutation(registry *BeeRegistry, bee colony.Bee) bool {
	if len(bee.Publishes) == 0 {
		return false
	}
	if registry != nil {
		return registry.ShouldAutoPublishMutation(bee.Role)
	}
	return proposal.ShouldAutoPublish(bee)
}

func advisePublish(registry *BeeRegistry, beeRole string, ev protocol.Event, result *adapters.RunResult) {
	if registry == nil {
		return
	}
	warning, ok := registry.ValidatePublish(beeRole, ev)
	if ok {
		return
	}
	runtimeLog.Warn("advisory publish", logging.F("warning", warning))
	if result != nil {
		result.Warnings = append(result.Warnings, warning)
	}
}
