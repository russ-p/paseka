# Bee event routing

Declarative `subscribes` and `publishes` in `.paseka/bees/<role>.yaml` describe how bees participate in choreographed bus flows without giving each bee its own NATS consumer.

Implementation: [`internal/colony/routing.go`](../../internal/colony/routing.go), [`internal/runtime/reactor.go`](../../internal/runtime/reactor.go).

For a static graph of how these rules connect in your colony config, see [spec 007: Colony EDA Topology](../specs/007-colony-eda-topology.md) (Queen Console **Topology** tab and `paseka colony topology`) — observability only; routing semantics remain in this doc.

---

## 1. Principles

- **One reactor** — `paseka run` keeps a single JetStream consumer (`Reactor`) that applies routing rules from all bee configs.
- **Failure is bounded** — a handler error is logged with the event identity and delivery count, retried with exponential backoff, and terminated after five attempts with a durable `.paseka/runs/<traceId>/rejected-events.ndjson` record (also surfaced by `paseka doctor`). One deterministic failure can no longer be redelivered forever.
- **Task ledger stays canonical** — `task.plan` → `task.ready` → `task.completed` still drives dependency-aware work queues.
- **Hybrid dispatch** — some subscriptions trigger task-ledger dispatches; others trigger **direct** bee runs on domain events (e.g. code review).
- **Advisory publishes** — `publishes` documents expected output; runtime logs warnings for undeclared domain events but does not block them (MVP).
- **Role vs intent** — routing selects the bee role (`builder`, `guard`, …). Optional `intent` on tasks tunes prompt guidance inside a role without creating separate bees.

---

## 2. Config shape

Each rule matches bus events by **top-level `type`** (`SIGNAL`, `INSIGHT`, `MUTATION`, `VERIFICATION`) and optional **`payload.kind`**.

```yaml
# .paseka/bees/builder.yaml
subscribes:
  - type: SIGNAL
    kind: task.ready
    dispatch: task
  - type: VERIFICATION
    kind: verification.failed
    dispatch: direct
publishes:
  - type: MUTATION
    kind: code.proposal.isolated
  - type: VERIFICATION
    kind: task.completed
```

```yaml
# .paseka/bees/guard.yaml
subscribes:
  - type: MUTATION
    kind: code.proposal.isolated
    dispatch: direct
publishes:
  - type: VERIFICATION
    kind: verification.success
  - type: VERIFICATION
    kind: verification.failed
```

```yaml
# .paseka/bees/hivewright.yaml — root proposals on colony checkout
worktree: false
publishes:
  - type: MUTATION
    kind: code.proposal.root
```

```yaml
# .paseka/bees/main-guard.yaml — reviews root proposals on colony root
worktree: false
subscribes:
  - type: MUTATION
    kind: code.proposal.root
    dispatch: direct
publishes:
  - type: VERIFICATION
    kind: verification.success
  - type: VERIFICATION
    kind: verification.failed
```

### Fields

| Field | Meaning |
| ----- | ------- |
| `type` | `protocol.EventType` published on the bus |
| `kind` | `payload.kind` inside the event JSON (optional wildcard when omitted) |
| `dispatch` | `task` — capability for task-ledger dispatches; `direct` — reactor runs this bee when the event arrives |
| `purpose` | Optional admission purpose for the reaction. Only `analysis` may be configured, and only on a direct `SIGNAL/trail.work.completed` rule; it records the milestone as `analysisOf`. Work is the default and closing is runtime-owned. |
| `condition` | Optional admission predicate on a direct rule. See §2.1. |

If `dispatch` is omitted:

- `task.*` kinds default to `task`
- other kinds default to `direct`

### Backward compatibility

Bees **without** `subscribes` behave as before: any `task.ready` dispatch is allowed.

### Analysis reactions

A configured reaction may study the trail's result instead of producing it:

```yaml
# .paseka/bees/analyst.yaml
subscribes:
  - type: SIGNAL
    kind: trail.work.completed
    dispatch: direct
    purpose: analysis
```

The runtime admits the run with purpose `analysis` and `analysisOf` set to the milestone's `completionId`. The run executes at the colony (or fork) root, not the removable delivery worktree, and reads the retained checkpoint/result/metrics evidence. Its tasks, runs, sessions, and emitted events keep the analysis attribution, so they stay out of `byPurpose.work` and never reopen the work revision, hold completion, or block merge/PR publication.

Dispatch is deduplicated by source milestone and reaction identity in `.paseka/runs/<traceId>/analysis/`, including after a reactor restart. A failed analysis is recorded as an analysis failure; retrying it is an explicit operator action (`paseka bee run|chat --purpose analysis --analysis-of <completionId>`), not an automatic redelivery. Accepting substantive findings is ordinary work admission: plan a work task, which reopens the episode and can produce a later completion.

### 2.1 Subscription conditions

A **direct** rule may declare an optional `condition`. It is a pure admission filter, not a workflow step: when the rule wins, the runtime runs a trusted command and reads its exit status.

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

| Field | Meaning |
| ----- | ------- |
| `command` | Required string or argv. `$CONFIG_ROOT` and the fixed command variables are substituted. |
| `timeout` | Optional duration; default `10s`, maximum `2m`, positive. |
| `on_error` | Required `run` or `skip`. There is no `fail` mode in v1. |
| `workspace` | `colony` (default; colony or fork root plus sector) or `trace` (trace worktree plus sector, never created). |
| `env` | Optional literals or `$HOST_VAR` references. |
| `inherit_env` | `none` (default) or `bee`; only `bee` receives the producing Bee's declared `params.env` and adapter credential. |

**Verdicts.** Exit `0` runs the reaction. Exit `1` acknowledges the event as a deliberate no-op: no honey, no attempt, no run directory, no analysis admission, and every other subscriber still reacts. Exit `2` or above, a signal, a timeout, and a command that cannot start are errors governed by `on_error`.

**Order.** Evaluation happens after the trace-kill check, payload parsing, self-publish suppression, and duplicate/in-flight detection, and before the dispatch purpose is noted, analysis admission, the configuration barrier, the honey gate, attempt admission, and run-directory creation. The in-flight marker is taken first, so two deliveries cannot run the predicate twice; a false verdict releases it and re-runs completion. A trace killed during evaluation cancels the process and never dispatches, regardless of `on_error`.

**Selection.** An analysis rule wins over an ordinary rule on the same Bee, and a false analysis condition does not fall back to the ordinary rule. Otherwise the first matching ordinary rule in YAML order wins and only its condition is evaluated.

**Topology.** The configuration-derived graph still draws a conditional subscribe edge, but marks it `conditional` and carries the winning rule's index, command hash, and workspace so the predicate can be found without putting a command that may contain secrets into the projection. The Mermaid view uses a dotted subscribe arrow and a legend; the Queen Console styles the same edge and shows the same legend from the shared `TopologyEdge` type. A drawn conditional edge is a potential reaction, not a guarantee: the condition can turn it into a runtime no-op without changing the rest of the graph.

**Trust.** Condition scripts live in committed colony configuration (recommended: `.paseka/conditions/`) and are captured into the trail's configuration snapshot. `$CONFIG_ROOT` resolves to that pinned tree, so a live edit does not change a bound trail and a proposal cannot rewrite the filter judging it. An unbound legacy trail keeps the live configuration. A condition may not be placed on `task.ready` or any other ledger-owned dispatch: a false verdict has no task state, so it is a load error.

**Environment.** The condition receives the documented identity and event variables plus `PASEKA_EVENT_FILE` (full envelope JSON) and `PASEKA_EVENT_PAYLOAD_FILE` (payload JSON). Run-only variables are absent by design. Payload fields are not environment variables; use `jq` on the files.

**Record.** Every evaluation writes a durable decision under `.paseka/runs/<traceId>/conditions/<evaluationId>/` and appends to `conditions/index.ndjson` before the verdict is acted on. The record includes the event identity, Bee, rule index, command hash, config ref/revision, workspace, timeout, exit code, verdict, timeout/signal flags, duration, output tails, truncation, applied `on_error`, and any execution error. A skip is a local admission fact, not a bus event, so no new event kind or task status is introduced. A record write failure applies `on_error`.

**Inspection.** `paseka inspect conditions --trace <id>` reads the index and the per-evaluation records through one read-only projection and prints every decision with its full detail; `--json` carries the same fields the Queen Console will use. Missing or corrupt records become `[conditions/…]` diagnostics while valid decisions stay readable, and the read needs neither NATS nor a live runtime. `paseka inspect metrics` aggregates the same projection: total evaluations, `run`/`skip`/`error` counts, summed/average/max duration, and a named `all-skip` or `all-error` pattern so a predicate that admits nothing or fails every time is visible as a measurement rather than an absence. An absent store is ordinary (`coverage: absent`), not an error.

**Doctor.** Load-time defects stay errors: a condition on a task dispatch, a malformed block, an unknown key, an invalid timeout, `on_error`, `workspace`, environment declaration, or `inherit_env` is the same load error the runtime would report. `paseka doctor` warns, with the Bee and rule index, when:

- the condition script is missing, unreadable, or not executable;
- the script path resolves outside the pinned configuration root (`$CONFIG_ROOT`);
- the condition is on a mandatory `verification.failed`, `verification.success`, or `task.completed` reaction;
- the condition is on a Bee that publishes a verification or code-proposal kind that looks like a mandatory review or commit gate;
- a wildcard rule with no `kind` would run the predicate on every event of its type.

A safe condition on an ordinary direct reaction produces no warning. In every colony that declares a condition, doctor also states that it checks only the script's location, readability, and executability — never the predicate's semantics — so a warning-free condition is not proof that the script is correct. A colony with no conditions gets no condition findings.

**Reference example.** The acceptance fixture at [`internal/runtime/testdata/subscription-conditions/`](../../internal/runtime/testdata/subscription-conditions/) wires the first intended use: a presenter subscribes directly to isolated proposals, runs `.paseka/conditions/diff-large.sh` against the trace worktree, and takes its `MIN_DIFF_LINES` threshold from `presenter.yaml`. A small accumulated diff records a skip with no presenter run, attempt, run directory, or honey cost while the guard review still runs; a large diff records a run and dispatches the presenter. The reviewed worktree carries a decoy copy of the script, which is ignored because the command resolves from the pinned configuration tree.

Full YAML field reference: [bee config](../guide/bee-config.md) §12.

---

## 3. NATS subject mapping

Subjects follow [`internal/bus/subject.go`](../../internal/bus/subject.go):

```text
<prefix>.events.<EventType>[.<payload.kind>]
```

Examples:

- `paseka.demo.events.SIGNAL.task.ready`
- `paseka.demo.events.MUTATION.code.proposal.isolated`
- `paseka.demo.events.MUTATION.code.proposal.root`
- `paseka.demo.events.VERIFICATION.verification.failed`

Routing matches on parsed event `type` + `payload.kind`, not on raw subject strings.

### Code proposal kinds and alias

| `payload.kind` | Workspace | Typical publisher | Typical reviewer |
| -------------- | --------- | ----------------- | ---------------- |
| `code.proposal.isolated` | `.paseka/worktrees/<traceId>/` (+ sector) | `builder` (`worktree: true`) | `guard` (`worktree: true`) |
| `code.proposal.root` | Colony root (+ sector) | `hivewright` (`worktree: false`) | `main-guard` (`worktree: false`) |
| `code.proposal` (alias) | Same as isolated | Legacy YAML | Matches isolated subscribers |

- Bare `code.proposal` in bee YAML is accepted as an **alias of `code.proposal.isolated`**.
- Runtime **normalizes alias → `code.proposal.isolated` on auto-publish write** (never leaves bare alias on the wire).
- Subscription matching: a subscriber of `code.proposal` **or** `code.proposal.isolated` matches isolated events. A subscriber of only `code.proposal.root` does **not** match isolated (or alias).
- `paseka doctor` warns when bare alias is still in use; prefer explicit kinds.

---

## 4. Runtime flow

```mermaid
flowchart LR
  busEvent[BusEvent] --> reactor[Reactor]
  reactor --> ledger[TaskLedger]
  ledger --> taskDispatch[TaskDispatch]
  reactor --> directDispatch[DirectDispatch]
  taskDispatch --> dispatcher[Dispatcher]
  directDispatch --> dispatcher
  dispatcher --> adapter[AdapterRun]
  adapter --> publish[PublishOutcome]
```

### Task path

1. `INSIGHT/task.plan` registers tasks in the ledger.
2. `SIGNAL/task.ready` (or dependency unlock after `task.completed`) marks tasks ready.
3. Reactor dispatches the bee named in `task.Bee` when set; otherwise `defaults.default_bee` from `colony.yaml` (platform fallback `builder`). Dispatch runs **only if** that bee subscribes to `task.ready` (or has no `subscribes` block).
4. On successful run with `review: none`:
   - If the run already emitted `VERIFICATION/task.completed`, apply it.
   - Else if a colony bee explicitly declares `publishes: VERIFICATION/task.completed` **and** this run opened an **isolated** `code.proposal` (emitted `code.proposal.isolated` / alias, or non-empty diff with explicit isolated publish on the dispatched bee), set `waiting_review` and wait for the commit-gate publisher (typically receiver).
   - Else runtime publishes `VERIFICATION/task.completed` (fallback for scout, no-diff runs, colonies without a commit-gate publisher).

**AFK defer scope:** only **isolated** proposals (`code.proposal.isolated` and alias) open the receiver commit-gate defer. `code.proposal.root` does **not** defer AFK completion — root human review uses the soft-ack path when `review: required` (see [task ledger](task-ledger.md)).

### Direct path

When a domain event arrives, reactor finds all bees with `dispatch: direct` subscriptions and runs them with context derived from the event payload. **Workspace affinity:** isolated proposals dispatch reviewers into the trace worktree (reuse existing dirty tree); root proposals dispatch reviewers to colony root (never ensure worktree).

| Event | Typical bee | Workspace | Task context |
| ----- | ----------- | --------- | ------------ |
| `MUTATION/code.proposal.isolated` (+ alias) | `guard` | Trace worktree (+ sector) | diff + summary; review truth is disk |
| `MUTATION/code.proposal.root` | `main-guard` | Colony root (+ sector) | diff + summary; review truth is disk |
| `VERIFICATION/verification.failed` | `builder` | Per bee/task rules | failure summary for fix-up |
| `VERIFICATION/verification.success` | `receiver` | — | approval summary for commit gate |
| `SIGNAL/feature.requested` (colony) | `scout` | Colony root | title/body from payload; bee `default_intent` (e.g. `intake`) |
| `SIGNAL/spec.ready` (colony) | `drone` (when subscribed) | Colony root | body/summary/ref from payload |

**Platform SIGNAL kinds** (`task.ready`, `task.status`, `energy.*`, `session.invite`, `beekeeper.ready`) are **not** valid direct-dispatch targets — they use the task ledger, energy subsystem, or Human Gateway. Runtime refuses them even if a bee misconfigures `dispatch: direct`.

Operational `INSIGHT` kinds (`trace.title`, `trace.summary`, `worktree.branch`, `pr.body`) must not use `dispatch: direct`. Pull-request hosting is home `forge.command`, not a bee run. See [pull-request delivery](../guide/pull-request-delivery.md).

**Trail comb `artifact.written`** is a platform-known `SIGNAL` shape (validated payload, not ledger-denied). Colonies may subscribe with `dispatch: direct` like colony `SIGNAL` kinds. Matching is **type + kind** only; filter by `artifactKind` in the bee prompt, not YAML matchers. Comb files live under `.paseka/runs/<traceId>/artifacts/`; bees write via `{{.ArtifactsDir}}`. Standing procedure files typically use `checkpoint.json` (`artifactKind` `checkpoint`) and optional `journal/YYYY-MM-DD.md` (014 `artifactKind` is the date basename). See [Spec 014](../specs/014-artifacts-protocol.md) and [Forage Cues](../guide/cues.md) § Checkpoints.

Duplicate runs are suppressed per `traceId + taskId + bee + type + kind` when `payload.taskId` is set, except for rework-cycle gates (`MUTATION/code.proposal.isolated`, `MUTATION/code.proposal.root`, `code.proposal` alias, `VERIFICATION/verification.failed`): those key by event identity so each publisher→reviewer pass can run again on the same task. Direct dispatch also skips when the publishing run's bee role matches the subscriber (prevents receiver self-loops if it mistakenly re-emits `verification.success`).

---

## 5. Advisory publishes

After an adapter run, `Dispatcher.publishRunOutcome` compares emitted domain events against `bee.publishes`:

- **Declared** — no action
- **Undeclared** — log warning + append to `RunResult.Warnings`
- Events are still published (no enforcement in MVP)

Auto-generated `MUTATION/code.proposal.isolated` or `code.proposal.root` from workspace diffs is published **only** when the bee declares the matching kind in `publishes` and `worktree` matches the kind (see [bee config](../guide/bee-config.md) § worktree invariants). Runtime captures a **baseline-attributed** tracked diff (MVP: tracked changes only). Reviewer bees like `guard` run `git diff` for artifacts but do not emit a bus mutation unless they declare one.

Runtime may also auto-publish `INSIGHT/run.summary` after successful AFK runs when the bee `run_summary` policy allows (`auto` by default). Set `run_summary: disabled` to skip synthesis or `run_summary: required` to fail the run when no summary event is present. A missing required summary is a runtime check in its own right and writes reason `run_summary_missing`; it is never reported as a completion-contract failure, and a bee with no declared contract gains no contract field because of it.

```yaml
# .paseka/bees/builder.yaml
run_summary: auto   # auto | required | disabled
```

---

## 6. Completion contracts

Bees may declare required post-run domain events via `completion_contract` in `bees/<role>.yaml`. Runtime validates `events.ndjson` after the adapter exits and marks the run **failed** when the contract is violated, even if the process completed successfully.

Example for `guard`:

```yaml
completion_contract:
  required:
    - type: VERIFICATION
      kind_one_of:
        - verification.success
        - verification.failed
      count: 1
```

An intent may override the default rules, so one role can require different output per intent:

```yaml
completion_contract:
  required:
    - type: INSIGHT
      kind_one_of:
        - context.note
  intents:
    skill:
      required:
        - type: INSIGHT
          kind_one_of:
            - skill.proposed
```

Finalization selects the contract by the run's normalized intent: an empty or unknown `--intent` falls back to the role's `default_intent`, and an intent without an override uses the default `required` list. Load-time validation rejects an empty intent key, an override with no rules, and any invalid rule.

Narrative `INSIGHT` events are optional and do not satisfy completion contracts. See [insight kinds](insight-kinds.md).

### Recorded verdict

Finalization persists the verdict before a successful outcome is exposed or published. A bee that declares a contract carries an additive `contract` record on `result.json`:

```json
{
  "contract": {
    "status": "failed",
    "intent": "review",
    "rules": [{"type": "VERIFICATION", "kindOneOf": ["verification.success", "verification.failed"], "count": 1}],
    "observations": [{"type": "VERIFICATION", "kindOneOf": ["verification.success", "verification.failed"], "want": 1, "got": 0, "satisfied": false}],
    "error": "runtime: completion contract: expected at least 1 VERIFICATION event(s) with kind in [verification.success verification.failed], got 0"
  }
}
```

- `status` is `passed`, `failed`, or `unavailable`. An unreadable `events.ndjson` is `unavailable` (with `error`) and never a pass; an otherwise completed run then fails with reason `completion_contract`. A run already failed by the adapter, the gate, or another runtime check keeps its own reason and still records the verdict.
  - `error` carries the contract's own message: the evaluation error when the verdict is `unavailable`, and the violated-rule message when it is `failed`. This is where the contract's reason stays visible when an earlier primary failure owns the run's error text.
- `intent` is the run's normalized intent, which selected the contract; `rules` are the effective declared rules for that intent (a missing `count` is recorded as `1`); `observations` carry the measured `got` per rule when the contract was evaluated.
- A bee without a contract omits the field entirely, so "no declared contract" stays distinguishable from "contract passed". Legacy records without it read as unknown.
- Only events the run's own bee emitted count; runtime-authored events, including the check gate's rejection, never satisfy a contract.
- A missing required `run.summary` is a separate runtime check: it fails the run with reason `run_summary_missing`, never `completion_contract`.

A contract that changes an otherwise completed run to failed writes `state=failed` with reason `completion_contract` to `status.json`, and `status=failed` with the message in `diagnostics.error` to `result.json`, preserving usage, provider session identity, process exit code, timestamps, artifacts, and the rest of diagnostics.

Primary failures outrank the contract verdict, and precedence lives in the shared record reconciliation both writers use. A run the gate rejected keeps `failed` with reason `checks_failed` on both records while `contract.status=failed` is still recorded; adapter failure, timeout, and cancellation likewise keep their own status and reason. A suppressed verdict never rewrites the primary error text and never counts as a second rejection: the gate verdict stays on the record as the single rejection for that run.

### Reading the pair

The run projection (`RunMeta`, served by `paseka inspect` / Queen Console) reads the two outcome records honestly instead of letting one overwrite the other:

- `contract` is always present on the projection. It carries the persisted verdict, `rules`, and `observations` or `error`; a record without the field projects `status: "unknown"`. An absent contract — a bee that declared none, an interactive session, or an older run — is never assumed to have passed.
- `records.status` is `conflict` when `status.json` and `result.json` both carry terminal states that disagree. The projected state is never `completed`: a stale `completed` result cannot mask a recorded failure.
- `records.status` is `incomplete` when one terminal outcome record exists while its partner is missing or still non-terminal. A run still in flight, with no terminal result yet, is not flagged. Interactive sessions write no `result.json`, and legacy text-only records (`summary.md` / `result.txt`) keep their readable shape; neither is mislabelled as an interruption.
- The trail summary counts a conflicting or incomplete run as a failure, so a scan does not overstate a trail's success. A contract-downgraded run scans as failed through the same projection.

Interactive sessions stay ungated and carry no contract record.

---

## 7. Colony `auto_invites` (Human Gateway)

Bee `subscribes` imply `Adapter.Run()` dispatch. **Auto-invite** is separate colony choreography: when a bus event matches, `paseka run` publishes a pending `session.invite` for Beekeeper accept/reject.

**`payload.decision` vs routing:** On colony events (e.g. `feature.classified`), `payload.decision` is a **classification tag** on the branch (`grill`, `plan`, …). Colony rules may match it via `auto_invites.match.decision`. That is distinct from (1) bee **`subscribes`** dispatch (`type` + `payload.kind` → AFK run) and (2) glossary **Flight Route** — the NATS subject (`events.<EventType>[.<kind>]`, §3). See [specs/005-feature-ideation-flow.md](../specs/005-feature-ideation-flow.md).

Rules live in **`.paseka/colony.yaml`** (not bee YAML). Implementation: [`internal/colony/invite_rules.go`](../../internal/colony/invite_rules.go), [`internal/invites/auto_invite.go`](../../internal/invites/auto_invite.go), [`internal/runtime/invite_publisher.go`](../../internal/runtime/invite_publisher.go).

```yaml
auto_invites:
  - when:
      type: SIGNAL
      kind: feature.classified
    match:
      decision: grill
    invite:
      bee: { default: drone }
      intent: { default: grilling }
      task:
        from_trace_kind: feature.requested
        from_trace_field: title
        prefix: "Grill feature: "
        fallback_from: rationale
        default: Grill feature
      status: pending
      done_when:
        when: { type: SIGNAL, kind: spec.ready }
        require_file: { from: ref }
        set_artifact_ref: { from: ref }
    dedupe: [bee, intent]
  - when:
      type: SIGNAL
      kind: spec.ready
    invite:
      bee: { default: drone }
      intent: { default: breakdown }
      artifactRef: { from: ref }
      task: { from: ref, prefix: "Break down ", default: Break down spec }
      status: pending
    dedupe: [intent, artifactRef]
```

| Field | Meaning |
| ----- | ------- |
| `when` | Same as bee `subscribes`: `type` + optional `kind` |
| `match` | AND equality on top-level payload string fields |
| `invite.*.from` / `default` | Copy string from trigger payload or fallback |
| `invite.task.from_trace_*` | Latest prior trace event with that `kind`; read field |
| `invite.task.fallback_from` | Field on trigger payload if trace lookup fails |
| `invite.done_when` | Optional completion contract persisted on the invite (see §8) |
| `dedupe` | Skip when a **pending** invite on the trace matches those invite fields |

`paseka init` seeds the grill and breakdown rules above (feature ideation reference). With **empty** `auto_invites`, no auto-invite runs. See [specs/005-feature-ideation-flow.md](../specs/005-feature-ideation-flow.md) and [specs/006-human-gateway-invites.md](../specs/006-human-gateway-invites.md).

---

## 8. Invite `done_when` (completion contract)

An invite is a **work contract**: required `task` (input) plus optional `done_when` (expected result). When a bus event matches a persisted invite's `done_when`, `paseka run` updates that invite by `inviteId` to `completed` (file exists at `ref`) or `incomplete` (missing file). Implementation: [`internal/invites/completion.go`](../../internal/invites/completion.go), [`internal/runtime/invite_completer.go`](../../internal/runtime/invite_completer.go).

```yaml
invite:
  task: { ... }
  done_when:
    when: { type: SIGNAL, kind: spec.ready }
    match: { optional: equality }
    require_file: { from: ref }
    set_artifact_ref: { from: ref }
```

| Field | Meaning |
| ----- | ------- |
| `done_when.when` | Same as `auto_invites.when`: `type` + optional `kind` |
| `done_when.match` | Optional AND equality on trigger payload string fields |
| `done_when.require_file.from` | Payload field with repo-relative path; file must exist under colony root or trace worktree |
| `done_when.set_artifact_ref.from` | Copy payload field into invite `artifactRef` on success |

Only **accepted** or **incomplete** invites with a `doneWhen` on the same trace are evaluated. Without `done_when`, bus-driven completion does not run (session-end `incomplete` still applies).

---

## 9. Operator playbook for invites

1. A matching `auto_invites` rule publishes and records
   `SIGNAL/session.invite`, or the beekeeper seeds one with
   `paseka invite record`.
2. Inspect pending work with `paseka invite list` or Queen Console.
3. Accepting publishes `SIGNAL/beekeeper.ready`, consumes one honey, and
   starts a detached interactive session on the same `traceId`.
4. Attach with `paseka session attach <sessionId>`, or accept with
   `paseka invite accept <inviteId> --attach`.
5. A matching `done_when` event completes the invite; session exit without
   the required artifact marks it incomplete.
6. Reject to cancel, or use `--defer` to keep the request for later.

Telegram and Queen Console expose the same invite state. If accept fails,
check NATS and the trail's Honey Reserve before retrying.

---

## 10. Related docs

- [specs/007-colony-eda-topology.md](../specs/007-colony-eda-topology.md) — config-derived EDA graph (Console Topology tab, `paseka colony topology`)
- [task ledger](task-ledger.md) — task lifecycle events
- [architecture overview](../architecture/overview.md) — colony layout and adapters
- [bee config](../guide/bee-config.md) — full bee YAML schema (`role`, `adapter`, contracts, …)
- [insight kinds](insight-kinds.md) — INSIGHT taxonomy and prompt memory projection
- [event contracts](event-contracts.md) — platform event kinds and deferred publishing
- [CLI](../guide/cli.md) — `paseka invite` command reference
- [specs/006-human-gateway-invites.md](../specs/006-human-gateway-invites.md) — invite lifecycle, CLI/Console, energy