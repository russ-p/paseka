# Spec 054: Bee subscription conditions

## Status

**(Implemented)**
Approved after the design discussion on 2026-12-05, implemented the same day. Version 1 is a direct-dispatch admission filter for optional reactions. It does not change the task ledger, does not gate mandatory reviews or commits, and does not add a workflow language.

## Problem Statement

A Bee's `subscribes` block currently answers one question: which event type and payload kind does this role react to? It cannot answer the next question a colony actually asks: *is this particular event relevant enough to spend a run on?*

The workaround is a gatekeeper Bee. A script Bee subscribes to the event, runs as a full adapter invocation, decides whether the real Bee should run, and publishes another signal for it. That works, but it is expensive and indirect: one optional reaction costs a run directory, honey, an event, a second subscription, and a piece of routing logic that exists only to route. A colony with several such filters accumulates Bees whose only product is another Bee's dispatch.

Hard-coding the missing predicates into the runtime is the other extreme. Every new relevance rule becomes a release, every colony's idea of "large enough" or "interesting enough" becomes platform code, and the answer to "why did this Bee not run?" is buried in a runtime branch.

The colony author needs configurable predicates with the same context a script Bee already receives: the trail, the task, the event, the workspace, the config version, and the declared environment. The predicate should be cheap when it says no, and it should not require a model turn.

A naive version of this feature is dangerous in four specific ways:

- a predicate on a review or commit reaction can silently remove a mandatory step, because a false filter has no ledger state that says "this work was intentionally not reviewed";
- a predicate can run on every matching event, before honey and before attempt admission, so a broken or expensive script becomes a routing hot path;
- a predicate that lives in the worktree under review can be edited by the proposal it is supposed to filter;
- a predicate whose outcome is not recorded makes a quiet trail indistinguishable from a broken one.

The feature is therefore worth doing only with a narrow contract.

## Solution

A subscription rule may declare a `condition`. It is a pure admission predicate: when the rule matches an event, the runtime runs the declared command; exit `0` means the reaction runs, exit `1` means this reaction is not interested, and exit `2` or above means the predicate could not answer. A skip is a successful no-op: the event is acknowledged, the rest of the colony continues, no honey is spent, no run directory is created, and no task attempt is opened.

Version 1 is deliberately limited to **direct** subscriptions. A condition on a `task.ready` dispatch is rejected at load, because a false verdict has no ledger state: leaving the task ready would strand it without a wake-up, and cancelling or skipping it would be a new task policy, not a subscription filter. A condition is also not a way to skip guard review or a commit gate; those are mandatory transitions, and a filter is not an approval shortcut.

The condition script is colony configuration, resolved from the trail's pinned configuration tree rather than from the worktree under review. It receives the applicable `PASEKA_*` identity and event variables, plus an event file it can parse; it does not receive run-only variables that would imply it is a Bee run. A condition may declare its own environment, or opt in to the producing Bee's declared environment, but adapter credentials are not inherited by default.

The script is the first implementation, not the only possible one. `condition` is a block so a later version can add a named predicate or an expression predicate without migrating YAML. The script form is what makes the feature genuinely configurable: a colony can use git, `jq`, and its own tools without waiting for a runtime release.

Every evaluation produces a local decision record: which event, which Bee and rule, which command and config version, which workspace, the exit status, the verdict, the duration, and a bounded tail of the script's own explanation. A skip is not published as a bus event; a domain event is the wrong shape for an admission decision, and a new signal would create traffic and possibly wake another Bee. The record is the audit trail, and the CLI, Queen Console, `doctor`, and trail metrics read the same projection.

The topology graph marks conditional edges so a static picture does not promise a reaction that may not happen. `doctor` rejects configurations that cannot mean anything and warns when a condition sits on a mandatory review, commit, or rework path.

## User Stories

1. As a Beekeeper, I want an optional presenter Bee to run only when the accumulated diff is large, so that small trails do not pay for a presentation nobody needs.
2. As a Beekeeper, I want the relevance rule to be colony configuration, so that a new rule does not require a runtime release.
3. As a Beekeeper, I want to write the predicate as a script, so that I can use git, `jq`, and the tools the colony already trusts.
4. As a Beekeeper, I want the script to receive the same identity and event context as a script Bee, so that I can reuse existing scripts and habits.
5. As a Beekeeper, I want run-only variables to be absent rather than fake, so that a condition cannot mistake itself for a Bee run.
6. As a Beekeeper, I want exit `0` to mean run and exit `1` to mean skip, so that the common boolean is one line of shell.
7. As a Beekeeper, I want exit `2` and above to mean error, so that a broken predicate is distinguishable from a deliberate no.
8. As a Beekeeper, I want to choose whether an error runs or skips, so that a broken optional filter neither silently disables nor wastes a Bee.
9. As a Beekeeper, I want the error policy to be explicit, so that I cannot accidentally inherit a dangerous default.
10. As a Beekeeper, I want a timeout on every condition, so that a hung git command cannot hold a reaction forever.
11. As a Beekeeper, I want bounded output, so that a noisy script cannot fill the disk or the decision record.
12. As a Beekeeper, I want a false condition to spend no honey, so that filtering is cheaper than a gatekeeper Bee.
13. As a Beekeeper, I want a false condition to create no run directory and no attempt, so that the trail does not show work that never started.
14. As a Beekeeper, I want the event still acknowledged when a condition is false, so that the rest of the colony continues normally.
15. As a Beekeeper, I want to see why a condition skipped, so that a silent non-reaction is explainable.
16. As a Beekeeper, I want a durable decision record, so that the reason survives log rotation and a runtime restart.
17. As a Beekeeper, I want the record to name the event, Bee, rule, command hash, config version, workspace, exit code, and duration, so that I can audit the decision.
18. As a Beekeeper, I want the condition script to come from the committed, pinned configuration, so that a proposal cannot edit the filter that judges it.
19. As a Beekeeper, I want a live configuration edit not to change a bound trail, so that a running trail keeps the rules it started with.
20. As a Beekeeper, I want a missing script to be a `doctor` finding, so that a typo is caught before a trail is spent.
21. As a Beekeeper, I want `doctor` to warn when a condition sits on a mandatory review or commit reaction, so that I do not mistake a filter for a gate.
22. As a Beekeeper, I want `doctor` to reject a condition on a task-ready dispatch, so that a task cannot be left ready with no owner.
23. As a Beekeeper, I want the topology graph to mark conditional edges, so that the static graph does not promise reactions that may not happen.
24. As a Beekeeper, I want metrics for condition evaluations, skips, and errors, so that a predicate that always skips is visible as a pattern.
25. As a Beekeeper, I want the Queen Console to show skipped reactions, so that I do not have to read NDJSON to understand a quiet trail.
26. As a Beekeeper, I want `paseka inspect` to show the same decisions, so that the shell and the console cannot disagree.
27. As a Beekeeper, I want a condition on an analysis reaction to be allowed, so that a retrospective only runs when there is enough result to study.
28. As a Beekeeper, I want a false analysis condition not to consume the analysis identity, so that a later event can still study the result.
29. As a Beekeeper, I want a deferred direct dispatch to remember the condition verdict, so that energy exhaustion does not re-run the script or change the decision.
30. As a Beekeeper, I want a pending dispatch that becomes irrelevant on resume to be resolved, so that it does not stay pending forever.
31. As a Beekeeper, I want a condition to be evaluated after duplicate detection, so that a redelivery does not run the script twice.
32. As a Beekeeper, I want a condition to be evaluated after the self-publish check, so that a Bee that emitted the event does not evaluate itself.
33. As a Beekeeper, I want a condition to be evaluated before energy admission, so that a skip does not open a pause episode.
34. As a Beekeeper, I want a condition to be evaluated before attempt admission, so that a skip does not close or mark an attempt.
35. As a Beekeeper, I want a condition on an isolated proposal to see the trace worktree, so that a diff-size predicate can use git.
36. As a Beekeeper, I want a condition not to create a worktree, so that a filter stays read-only.
37. As a Beekeeper, I want a missing trace worktree to be an error, so that the condition does not silently evaluate an empty directory.
38. As a Beekeeper, I want a condition on a root proposal to resolve its script from the pinned configuration, so that the colony checkout under review cannot rewrite the filter.
39. As a Beekeeper, I want condition scripts to travel with a Nuc, so that a moved colony does not lose its rules.
40. As a Beekeeper, I want a trail export to carry the condition decisions, so that an audit does not depend on the machine that made them.
41. As a colony author, I want the schema to be a block, so that a future declarative predicate or named predicate can be added without a migration.
42. As a colony author, I want unknown keys to fail load, so that a typo does not silently broaden a rule.
43. As a colony author, I want to declare environment values and host references on the condition, so that it does not need the Bee's adapter credentials.
44. As a colony author, I want to opt in to the Bee's declared environment, so that a condition that genuinely needs the same token can have it.
45. As a colony author, I want the first matching rule to win, so that rule order is predictable.
46. As a colony author, I want an analysis rule to win over an ordinary rule, so that an analysis is never downgraded to work.
47. As a colony author, I want no boolean composition in version 1, so that one script remains the whole predicate and the semantics stay small.
48. As a colony author, I want a condition to be a pure predicate, so that routing does not become a hidden workflow.
49. As an operator, I want a condition false to be a normal event outcome, not a failure, so that the trail's health is not poisoned by an expected skip.
50. As an operator, I want a condition error to be visible as an error, so that a broken predicate is not counted as a deliberate no.
51. As an operator, I want the condition's stderr preserved, so that the script can explain itself in its own words.
52. As a maintainer, I want no new bus event kind for a skip, so that a filter does not create traffic or wake other Bees.
53. As a maintainer, I want no new task-ledger state for a condition, so that the task state machine stays unchanged.
54. As a maintainer, I want unconfigured colonies to behave byte-for-byte as before, so that this ships without a migration.
55. As a maintainer, I want the condition runner to reuse the existing bounded-process discipline, so that timeout and output handling do not fork into two behaviours.
56. As a maintainer, I want task-dispatch conditions to be a separate decision, so that a filter does not pretend to be a ledger policy.
57. As a maintainer, I want conditions on guard review and commit gates to be out of scope, so that an optional filter cannot become an approval shortcut.
58. As a maintainer, I want the script source and configuration version recorded, so that a decision can be explained after the configuration moved.
59. As a future colony author, I want named predicates to be addable later, so that repeated conditions do not have to be copy-pasted scripts.
60. As a future colony author, I want an expression predicate to be addable later, so that a simple comparison does not need a process.

## Implementation Decisions

**1. A condition is a subscription admission filter, not a workflow step.**
It is local to one subscription rule. It may read, compare, and return a verdict; it may not mutate the ledger, publish an event, choose a fallback Bee, or sequence work. A false verdict means "this reaction is not interested in this event", not "the work does not happen". The event proceeds for every other subscriber. The moment a predicate needs to change state or select the next actor, it is a script Bee or a task-ledger decision, not a condition.

**2. The configuration is a block, with a strict schema.**
A subscription rule gains an optional `condition` mapping. Version 1 accepts:

- `command` — required; the same string-or-argv syntax as a Bee `command`, `post_exec`, or `checks`;
- `timeout` — optional duration, default `10s`, maximum `2m`, zero or negative rejected;
- `on_error` — required; `run` or `skip`;
- `workspace` — optional; `colony` or `trace`, default `colony`;
- `env` — optional map of literals or host references;
- `inherit_env` — optional; `none` (default) or `bee`.

A bare string value is rejected in version 1. The block is the extension point: a later version may add `predicate` or `expr` as a mutually exclusive alternative to `command`. Unknown keys fail colony load rather than being ignored, so a typo cannot silently broaden a rule. `condition` absent means the subscription behaves exactly as it does today.

A contract sketch:

```yaml
subscribes:
  - type: MUTATION
    kind: code.proposal.isolated
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/.paseka/conditions/diff-large.sh"]
      timeout: 10s
      on_error: run
      workspace: trace
      env:
        MIN_DIFF_LINES: "20000"
```

This sketch is the schema, not a promise that a particular script exists in every colony.

**3. Version 1 is direct-only.**
A condition is accepted only when the rule resolves to `dispatch: direct`. A `task.ready` condition is a load error. The task ledger owns that dispatch; a false predicate would leave the task ready with no wake-up, while cancelling or skipping it would be a new task policy. A `purpose: analysis` rule remains allowed because it is a direct reaction to the work-completion milestone, and its condition is evaluated before the analysis admission is recorded.

**4. Exit codes are a three-way verdict.**
Exit `0` means run. Exit `1` means skip. Exit `2` or above, a signal, a timeout, or a process that cannot start means error. Exactly `1` is the only false value; every other non-zero status is an error, so a broken shell cannot masquerade as a deliberate no. A script that uses `git diff --quiet` or `grep` as its last command must invert or capture that status explicitly.

`on_error` is required and accepts `run` or `skip`. There is no `fail` mode in version 1. Direct dispatch runs in the reactor's asynchronous dispatch path, where an error is logged rather than returned to the bus consumer; a `fail` that looked like a retry would be a lie. A real fail-and-dead-letter policy needs either synchronous evaluation in the consumer or a separate dead-letter path, and that is a later decision. A decision-record write failure is treated as an error under the same policy; a verdict nobody can read is not allowed to become a silent skip.

**5. Evaluation order is before every expensive admission stage.**
The condition is evaluated after the trace-kill check, event payload parsing, the self-publish check, and duplicate/in-flight detection. It is evaluated before the dispatch purpose is noted, before analysis admission, before the configuration barrier, before the honey gate, before attempt admission, and before any run directory is created. The in-flight marker is taken before evaluation so two concurrent deliveries cannot run the same condition twice; a false result releases it and re-runs the work-completion boundary.

A false result is a successful no-op: the event is acknowledged, no honey is consumed, no attempt is marked, no run directory exists, and the analysis admission identity remains unused. A true result continues through the existing path unchanged. A trace killed while the condition is running cancels the process and never dispatches, regardless of `on_error`.

**6. Rule selection is deterministic.**
The reactor carries the matching rule's identity into evaluation. A configured analysis rule wins over an ordinary rule on the same Bee; if the analysis rule's condition is false, the Bee does not fall back to the ordinary rule, because an analysis reaction must never be silently downgraded to work. Otherwise the first matching ordinary rule in YAML order wins, and only its condition is evaluated. Version 1 has no `any`, `all`, `else`, or fallback rule. Multiple rules can express alternatives only by not sharing a Bee or by putting the alternatives inside one script.

**7. Workspace resolution is explicit and read-only.**
`workspace: colony` resolves the colony or fork root, plus the sector path, exactly as a dispatch would. `workspace: trace` resolves the trace worktree, plus the sector path, but never creates the worktree. If the requested worktree does not exist, the condition is an error; the runtime must not turn a filter into a workspace mutation. `PASEKA_COLONY_ROOT` is the real repository, `PASEKA_CONFIG_ROOT` is the pinned configuration tree, and `PASEKA_WORKSPACE` is the resolved read-only workspace. Root proposals use the colony workspace; isolated proposals normally use the trace workspace; analysis defaults to the colony workspace unless the rule explicitly asks for the trace.

**8. The environment is a condition contract, not a fake run.**
The script receives:

- identity: `PASEKA_TRACE_ID`, `PASEKA_TASK_ID`, `PASEKA_BEE`, `PASEKA_COLONY_ROOT`, `PASEKA_CONFIG_ROOT`, `PASEKA_CONFIG_REF`, `PASEKA_CONFIG_REVISION`, `PASEKA_WORKSPACE`, `PASEKA_CONDITION_ID`, `PASEKA_CONDITION_DIR`;
- event: `PASEKA_EVENT_ID`, `PASEKA_EVENT_TYPE`, `PASEKA_EVENT_KIND`, `PASEKA_EVENT_AGENT_ID`, `PASEKA_EVENT_SEQ`, `PASEKA_EVENT_FILE`, `PASEKA_EVENT_PAYLOAD_FILE`.

`PASEKA_EVENT_FILE` carries the full event envelope as JSON; `PASEKA_EVENT_PAYLOAD_FILE` carries only the payload. Arbitrary payload fields are not projected into environment variables: a payload can contain spaces, newlines, and secrets, and `jq` against a file is the stable interface.

Run-only variables are absent by design: `PASEKA_AGENT_ID`, `PASEKA_RUN_DIR`, `PASEKA_RESULT_FILE`, `PASEKA_PROMPT_FILE`, `PASEKA_SYSTEM_FILE`, and `PASEKA_SKILLS` do not exist for a condition. A script that needs them is a run, not a predicate. The absence is a contract, not an oversight.

The process inherits the runtime environment. `condition.env` adds declared literals or host references. The producing Bee's declared environment and adapter credential are not inherited by default; `inherit_env: bee` opts in for a condition that genuinely needs the same token. A condition that reads a credential must be trusted and committed like any other configuration.

**9. Trust is anchored in the pinned configuration tree.**
Conditions are trusted colony code, in the same family as `checks`. They are resolved from the trail's configuration tree, not from the worktree under review. The recommended location is the colony's conditions directory under its `.paseka` configuration, which is captured by the configuration snapshot. `$CONFIG_ROOT` substitution resolves to that pinned tree; a script path outside the configuration root is a `doctor` finding and is not a supported default.

A bound trail reads its frozen snapshot, so editing the live colony or the proposal under review does not change the filter. A legacy unbound trail keeps the live configuration, exactly as it does for Bee definitions today. Root proposals are the sharp case: the colony checkout is both the configuration source and the tree under review, so the pinned snapshot is what prevents the reviewed diff from rewriting its own filter.

Condition files must travel with the configuration: Nuc export/import, trail configuration capture, candidate validation, and export must include or validate them. Missing one of those paths would make a moved or forked colony behave differently from its source.

**10. The runner reuses bounded-process discipline.**
The runtime uses the same process-control family as `checks`: context timeout, process-group termination, a bounded wait for inherited output pipes, capped output, and an explicit classification of exit code, signal, timeout, and exec failure. The default timeout is `10s`; the maximum is `2m`; output is capped at 64 KiB with a truncation flag. A condition is not a place for a long build, a network crawl, or an unbounded diff over a giant repository.

The implementation should avoid a second, subtly different process runner. If the existing gate runner can be shared without changing gate behaviour, that is preferred; otherwise the condition runner must reproduce the same timeout, process-group, output-cap, and truncation semantics and be tested against them.

**11. Every evaluation writes a decision record.**
The record has a compact append-only index plus a bounded per-evaluation directory containing the event JSON, stdout, stderr, and a decision object. The index answers "what happened" without opening every directory; the per-evaluation files answer "why" with the script's own words.

The record carries: schema version, evaluation time, trace ID, event ID, event type and kind, event agent ID, subscriber Bee, rule index, command and command hash, configuration ref and revision, workspace, timeout, exit code, verdict (`run`, `skip`, or `error`), timeout/signal flags, duration, stdout and stderr tails, truncation, the applied `on_error`, and any execution error. The record is written before the dispatch decision is acted on. If it cannot be written, the evaluation is an error under `on_error`, because silent invisibility is the failure mode this feature most needs to avoid.

A skip is not published as a bus event. It is an admission fact, not a domain fact; `context.note` would pollute prompt memory, and a new signal would create traffic and could wake another Bee. The local record is the audit source, and export includes it.

**12. Pending dispatch remembers the verdict.**
When a true condition leads to an energy or configuration deferral, the pending direct-dispatch entry stores the condition verdict, rule index, command hash, and configuration identity. On resume, the stored verdict is used; the script is not re-run against a world that may have moved. A legacy pending entry without a verdict is evaluated on resume. A pending entry whose condition is false or whose role no longer subscribes is resolved with an explicit terminal pending-dispatch status (`skipped`), distinct from `consumed`, `abandoned`, and `unresolved`; it must never remain active forever. This is a pending-dispatch status, not a new task status.

**13. Analysis reactions are filtered before admission.**
An analysis rule may carry a condition. The condition is evaluated before the durable analysis admission is written. A false result does not consume the analysis identity, so a later milestone or a later event can still study the result. A true result proceeds through the existing admission and deduplication path. The analysis purpose remains higher priority than an ordinary work reaction on the same Bee.

**14. `doctor` distinguishes impossible configurations from dangerous ones.**
Load rejects a condition on a task dispatch, a missing or empty command, an invalid timeout, an unknown `on_error` or `workspace`, an invalid environment declaration, and unknown keys. `doctor` warns when the script is missing, unreadable, or not executable; when the script path is outside the pinned configuration; when a condition sits on `verification.failed`, `verification.success`, or `task.completed`; when a condition sits on a Bee that publishes a verification or mutation kind that looks like a mandatory gate; and when a wildcard rule with a condition would evaluate on every event of a type. `doctor` cannot validate the semantics of a script, and it should say so rather than imply that a warning-free condition is correct.

**15. Topology must show conditional edges.**
The EDA topology is a static, configuration-derived graph. A conditional edge is still an edge, but it is not a guarantee. The topology projection marks the edge as conditional and carries enough identity to explain the predicate; the Mermaid view uses a distinct style, and the Queen Console topology shows the same marker. The routing reference explains that a condition can turn a drawn edge into a no-op at runtime.

**16. Observability is part of the contract.**
The CLI inspection surface and the Queen Console read the same decision projection. The trail metrics count evaluations, run/skip/error outcomes, and duration; a predicate that is 100% skip or 100% error over a window is visible as a pattern, not as an absence. The Console trail view shows skipped reactions with their reason and exit status; the shell view carries the same fields in JSON. Export includes the decisions so an audit does not depend on the machine that made them.

**17. Compatibility is byte-for-byte for colonies without conditions.**
Absent `condition` means the subscription is exactly the rule it was before. No new bus event kinds, no new task statuses, no change to `checks`, no change to the completion contract, and no change to the task ledger. A condition can only add a local admission decision in front of an existing direct reaction. Profiles and machine-local Bee overlays do not override routing; conditions stay committed configuration, like `subscribes` and `publishes` today.

**18. Rejected alternatives, recorded so they are not re-litigated.**
A bare string `condition: ./script.sh` is rejected because it freezes the shape and makes a later declarative predicate a migration. A condition on `task.ready` is rejected because a false verdict has no ledger meaning. `on_error: fail` is rejected in version 1 because the asynchronous dispatch path cannot honestly propagate a failure to JetStream. A bus event for every skip is rejected because it creates traffic, may wake another Bee, and treats a routing decision as a domain fact. Reading the script from the worktree under review is rejected because a proposal could weaken its own filter. Creating a worktree for `workspace: trace` is rejected because a filter must not mutate the workspace. Inheriting adapter credentials by default is rejected because a routing filter should not silently receive a provider key. Using a condition to skip guard review or a commit gate is rejected because the ledger has no "approved by condition" state. A declarative DSL, CEL, boolean composition, and a named predicate library are deferred; the script form covers the cases and keeps version 1 small.

**19. Deferred extensions.**
Named predicates (a stable name mapped to one command), expression predicates for simple payload comparisons, task-dispatch conditions backed by a real ledger policy, conditions on auto-invites and cues, boolean composition, a concurrency limiter for many conditions on a high-volume event, condition cost accounting, and Windows support are all future work. The `condition` block is shaped so those can be added without breaking version 1, but none of them is required to ship it.

## Testing Decisions

Tests should assert externally visible behaviour: whether a reaction ran, whether honey changed, whether an attempt or run directory exists, what the decision record says, and what `doctor` and the topology report. They should not assert private helper structure or the exact implementation of process control.

The configuration tests cover: absent condition unchanged; unknown keys rejected; a bare string rejected; direct-only enforcement; a task-dispatch condition rejected; invalid timeout, `on_error`, `workspace`, and environment entries rejected; analysis rules accepted; and a condition on a rule with no `kind` accepted or warned according to the final wildcard decision.

The runner tests cover: exit `0`, `1`, and `2+`; timeout; signal kill; missing binary; process output beyond the cap; stdout and stderr capture; event and payload files; spaces in paths; `$CONFIG_ROOT` resolution; the documented environment set; and the absence of run-only variables.

The reactor tests cover: true dispatch unchanged; false skip with no honey, no attempt, no run directory, and an acknowledged event; error with `on_error: run` and `on_error: skip`; self-publish and duplicate suppression before the script; analysis admission not consumed on false; the first matching rule and analysis precedence; a trace kill during evaluation; a condition on an isolated proposal seeing the trace worktree; `workspace: trace` not creating a missing worktree; root proposals resolving the script from the pinned configuration; and a live configuration edit not affecting a bound trail.

The pending-dispatch tests cover: a true condition deferred by energy, resumed without re-running the script; a stored verdict used after restart; a legacy entry evaluated on resume; a false condition on resume resolved as skipped rather than left active; and a configuration barrier interaction that does not duplicate or strand the entry.

The observability tests cover: a decision record for every evaluation, including error and skip; record write failure applying `on_error`; `doctor` findings for missing scripts, task dispatches, and mandatory-reaction warnings; topology marking a conditional edge; `inspect` and Console reading the same projection; and metrics counting run/skip/error and duration.

The integration test uses a reference colony with a presenter Bee that subscribes to isolated code proposals and a condition that measures the accumulated diff. A small proposal must leave the presenter unrun, with a skip record and no honey change; a large proposal must run it, with a run record and the existing proposal/review flow unchanged. The threshold should be configurable in the fixture, not hard-coded into the test.

Prior art is the `checks` gate tests for exit-code and bounded-output behaviour, the pending-dispatch tests for energy and configuration resume, the routing tests for direct dispatch, and the topology tests for configuration-derived edges.

## Out of Scope

- Conditions on `task.ready` or any ledger-owned dispatch, and any `skipped` task state or fallback-Bee selection.
- Conditions that gate guard review, main-guard review, the commit gate, or the rework loop.
- Boolean composition (`and`, `or`, `not`), `else`, fallback rules, or priority expressions.
- A declarative predicate DSL, CEL, or a named predicate library.
- Conditions on `auto_invites`, cues, or `done_when`.
- Condition actions: publishing, mutating the ledger, writing artifacts, or choosing the next actor.
- Sandboxing or a capability model for condition scripts; the trust boundary is committed colony configuration.
- Honey accounting or a separate budget for condition execution.
- Windows support.
- A condition editor in the Queen Console.
- Bus-replay determinism of a skip decision; the local decision record is the audit source.

## Further Notes

This spec sits beside two existing mechanisms. `checks` is the post-run gate: the runtime runs a command after the adapter exits, and the exit code decides pass or reject. A subscription condition is the pre-dispatch filter: the runtime runs a command before a direct reaction is admitted, and the exit code decides run or skip. Both use the same bounded-process discipline, but they answer different questions and must not be merged into one concept.

The topology in spec 007 remains a configuration-derived graph, not a runtime trace. A conditional edge is a potential reaction, not a guaranteed one; the graph and the routing reference must say that explicitly.

The first intended use is the large-diff presenter: an optional Bee subscribes directly to an isolated code proposal, asks whether the accumulated diff is large enough, and skips otherwise. That use case exercises the whole contract: pinned script, trace workspace, event payload, no honey on skip, a decision record, and a visible skip in the Console. It also demonstrates the boundary: if the colony instead wants "do not review small proposals", that is a review-policy change, not a condition.

A condition that always skips is not a load error. It is a configuration that has become a no-op, and it should surface through metrics, `doctor`, and the Console over time rather than fail a trail on the first evaluation. The same applies to a condition that always errors under `on_error: run`: the work continues, but the error rate and the decision record make the broken predicate visible.
