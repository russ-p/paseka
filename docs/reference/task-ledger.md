# Task Ledger Protocol

Paseka models a feature flow as a **trace** (`traceId`) containing one or more **tasks** (`taskId`). Each task may spawn one or more **agent runs** (`agentId`). The Task Ledger is the projected state of all tasks within a trace.

Implementation: [`internal/protocol/task.go`](../../internal/protocol/task.go), [`internal/taskledger`](../../internal/taskledger/).

---

## 1. Identifiers

| ID | Scope | Meaning |
| -- | ----- | ------- |
| `traceId` | Whole feature / PRD / bloom | One flight trail from initial signal through PR/merge |
| `taskId` | One subtask within a trace | A unit of work in the task queue (nectar) |
| `agentId` | One adapter invocation | A single bee run (Cursor CLI process) |

Auto-generated `traceId` values use a compact time-ordered format: `trace-` + 16 lowercase hex chars (48-bit UTC ms + 16-bit random). Lexicographic sort matches creation order. Manual ids via `--trace` (e.g. `trace-auth-01`) are allowed and need not follow this layout. See [`internal/colony/traceid.go`](../../internal/colony/traceid.go).

Relationship:

```text
traceId
  └── task-1
  │     └── agentId-a (builder run)
  │     └── agentId-b (guard run)
  └── task-2
        └── agentId-c (builder run)
```

**Important:** `RunStatus` (`completed`, `failed`, …) on an agent run is **not** the same as task completion. A task is complete only after the review/commit gate emits `task.completed`.

---

## 2. Task lifecycle

```mermaid
flowchart LR
  prd["SIGNAL: feature.requested"] --> plan["INSIGHT: task.plan"]
  plan --> ready["SIGNAL: task.ready"]
  ready --> run["Bee run with traceId and taskId"]
  run --> completed["VERIFICATION: task.completed"]
  completed --> nextReady["Next task.ready"]
```

| Status | Meaning |
| ------ | ------- |
| `planned` | Task registered from `task.plan`; waiting on dependencies |
| `ready` | Dependencies satisfied; eligible for dispatch |
| `running` | Bee dispatched for this task |
| `waiting_review` | Code changed or trace gate open; awaiting guard/HITL |
| `completed` | Task gate passed (AFK success or human approval) |
| `failed` | Adapter run failed or dispatch error; retry with `paseka task retry` or Queen Console |
| `blocked` | Cannot proceed (manual intervention, or a legacy honey-blocked task recorded before spec 044b) |
| `skipped` | Eligible work deliberately superseded before it ran (`paseka task skip` or a new standing allocation); terminal, and not a failure, cancellation, or completion |
| `cancelled` | Trace hard-killed via `system.kill`, or a task retired with `paseka task cancel`; task will not dispatch again on this trace |

Task lifecycle events use `payload.kind` inside existing top-level event types — no new `EventType` values.

### Retiring planned or ready work

An operator retires a task that has not run yet with `paseka task cancel` (`status=cancelled`) or `paseka task skip` (`status=skipped`). Both publish one `SIGNAL` / `task.status` carrying the reason in `summary`; the Queen Console task detail offers the same two actions on an eligible row. The guard accepts only `planned` and `ready`: `running` work is stopped with `paseka kill`, `waiting_review` work is closed by the review action, and terminal tasks are refused with the current status in the error. A cancellation is also what `system.kill` writes for a non-terminal task; the difference is scope — the kill closes the trail, the verb closes one task.

Only the named task changes. No run is killed, no worktree is touched, and no `dependsOn` edge is dropped, so `paseka doctor` still warns that a planned task depends on a retired one and [`paseka task repair`](../guide/cli.md#paseka-task-repair) stays the explicit remedy. They do not open or close the final gate on their own: the trail's completion predicates read the resulting ledger state.

### Task phase (`phase`)

Status answers *where a task is*; phase answers *what the task is for*. The two are separate axes: a closing card is still `planned`, `running`, `blocked`, or `failed`.

| `phase` | Created by | Meaning |
| ------- | ---------- | ------- |
| `work` (default) | Any planner | Ordinary trail work. An empty phase is `work`. |
| `closing` | The runtime only | A wrap-up round that reviews the whole trail before the gate. Seeded as `closing-1`, `closing-2`, … |
| `merge` | Derived from `review: final` | The trace-level gate. Never dispatched; presented at `waiting_review`, or auto-completed when there is nothing to merge. |

The phase is written into `task.plan` and persisted, so the ledger stays self-describing and replay, fork, `verify`, and the Console never consult colony configuration to read it. A `task.plan` published by anyone but the runtime is coerced to `work`; a plan with `review: final` is recorded as `merge`, and `phase: merge` with any other review policy is coerced back to `work`. A task record with `review: final` and no phase reads as `merge`; one with neither reads as `work`.

A task may also carry `cueId` and `cueInvocationId` — the cue that created it and the invocation that published it, empty for role- or manually-created tasks — and the `purpose`/`analysisOf` attribution it inherited from the execution that planned it. The task's `cueId` is not the trail's origin; see [Forage Cues](../guide/cues.md#invocation-identity-and-trail-origin).

Closing rounds come from the colony's pinned `closing` policy, not from a Bee. When every `work` task is completed and the policy predicates match, the runtime seeds exactly one closing round under the next free `closing-N` id and kicks it with the ordinary `task.ready` scheduler. Follow-up work planned by the closing Bee runs as `work`, and once it completes the runtime seeds the next round, up to `max_rounds`. A trail with no `work` task, an in-flight or unfinished round, or an already delivered (`merge` completed) trail seeds nothing.

A round skipped by the predicates or by the round cap is explained with one `INSIGHT` / `context.note`, written once on the boundary that opens the merge gate. A closing task that ends `failed`, `blocked`, or `cancelled` keeps the gate closed: nothing seeds a replacement, and the trail waits for a human.

### Honey reserve (`energyToken`)

Each trace carries a shared honey reserve on the task ledger snapshot:

| Field | Meaning |
| ----- | ------- |
| `energyBudget` | Initial seed from `colony.yaml` → `defaults.energy_budget` (default `12`), a Forage Cue `energy_budget` on a fresh bloom trail, or a standing cue `stipend` on a fresh Standing Trail. Frozen after first seed. |
| `energyRemaining` | Tokens left; each adapter dispatch consumes `1`; `energy.add` increments this; standing `energy.stipend` **sets** it to the cue stipend |
| `energyAdded` | Sum of `energy.add` amounts **after** seed. Pre-seed top-ups stay in `energyRemaining` only so `SeedEnergy` can still apply colony/cue budget. |
| `energySeed` | Durable provenance of the winning initial allocation: `seedId`, effective `budget`, actual `seededAt`, and `published` for its observation. Absent on a ledger written before seed provenance existed — that history stays unknown. |

Display uses **remaining / allocated**, where `allocated = energyBudget + energyAdded` once the trail is seeded. When `energyAdded > 0`, UIs also show `seed {budget} · topped {added}`. Queen Console **low** still means `remaining <= energyBudget/4` (seed, not allocated). Colony status attention still flags traces with `remaining <= 0`.

When `energyRemaining` reaches `0`, a **task** dispatch is deferred: the runtime records a durable pending task entry and keeps the task's lifecycle status (usually `ready`), so honey never writes a task defect. A **direct** dispatch — a reaction to an existing event, such as a guard on `code.proposal` or a builder on `verification.failed` — already leaves `task.status` untouched for the same reason. The first energy-caused deferral opens a pause episode and publishes one `SIGNAL` / `energy.paused`; `paseka energy show`, `paseka status` attention, and the task board read that projection (`paused`, `reason`, `pending`) rather than inferring a pause from a task status. Top up a live tick with `paseka energy add --trace <id> --amount <n>` (`SIGNAL` / `energy.add`). The top-up drains task and direct entries in creation order and closes the episode with one `SIGNAL` / `energy.resumed`. Runtime audit events use `SIGNAL` / `energy.consume`. A later standing cue run publishes `SIGNAL` / `energy.stipend`, which **sets** remaining to the cue stipend and never drains the previous tick's queue: it abandons active **energy-deferred** pending task and direct entries in the same reduction, marks those tasks `skipped` with a summary naming the superseded allocation, and closes the pause episode. Legacy honey-blocked tasks keep their old unblock-on-`energy.add` behavior until purged; no new energy path writes `blocked`. Work held by a pending configuration change is not energy waiting: a stipend leaves it active, and the change's own boundary releases or cancels it.

A pending dispatch is durable evidence in the ledger, not a task status. Each entry carries a status: `pending` still waits for admission; `consumed` marks a resumed dispatch; `unresolved` means the source event could no longer be recovered, so the entry stays visible and is never retried as runnable; `skipped` marks a deferred direct reaction that resolution proved irrelevant because its condition verdict was false or its Bee no longer subscribes — it is terminal and is never counted as active; and `abandoned` marks work a kill or a new stipend allocation closed, which a later top-up must not revive. Re-deferring the same dispatch key while an entry is still active adds no second entry and preserves its source event, but refreshes the reason that owns it: a configuration-barrier hold that meets an exhausted reserve becomes energy-deferred instead of stranding, and an energy-deferred entry that meets a pending configuration hands itself to the barrier. Task entries dedupe on `task:<taskId>:<bee>`; direct entries dedupe on the reaction key.

A deferred direct reaction carries its subscription-condition admission in the entry: the effective `verdict` (`run` or `skip` after `on_error`), the winning `ruleIndex`, the `commandHash`, and the pinned `configRef` / `configRevision` that produced it. Resume uses that stored verdict and never re-runs the script against a world that may have moved. An entry written before this record existed (no `condition` object, or no usable `run`/`skip` verdict) is evaluated on resume under the current pinned configuration; a false verdict, or a Bee that no longer subscribes to the source event, resolves the entry as `skipped` instead of leaving it pending forever. This is a pending-dispatch outcome only — there is no new task status and no condition-driven ledger transition.

A top-up applied while the reactor is down is not lost: on startup the runtime enumerates trails from the ledger, publishes an unpublished pause before draining, skips killed trails and trails without reserve, and drains each trail's active pending task and direct entries oldest-first, so the next start resumes the work the top-up already approved. A pending entry whose source event is gone becomes `unresolved` during that drain and does not block the entries behind it.

Duplicate-resume protection is process-local. The claim that stops two close `energy.add` events from starting the same pending entry lives in the reactor's memory, not in the ledger: it is taken before a resume and held for the whole synchronous adapter run. Cross-process protection therefore rests on the colony invariant **one `paseka run` consumer per colony subject prefix**. A second runtime, a hot spare, or a sharded consumer on the same prefix breaks that invariant and can start the same entry twice; the ledger mutation that consumes an entry when its task moves to `running` narrows the window but does not close it. See `claimPendingResume` in `internal/runtime/pending_dispatch.go`.

The task board and trace export keep the axes separate: `taskCounts` stays status-based, including `skipped` and legacy `blocked`, while `pendingDispatches` (board) and the export header's `Dispatch admission:` line carry the trail-level queue and pause rather than inventing a task status. A task row marks `pendingDispatch` beside its real status; older ledger snapshots without the pause or pending fields read as unpaused with an empty queue.

Hard-kill a trace with `paseka kill --trace <id> [--reason …]` (`SIGNAL` / `system.kill`). Sets `killed` on the trace snapshot, cancels non-terminal tasks, stops new dispatches, abandons active pending task and direct dispatches in the same mutation, and cancels in-flight AFK adapter processes. `energy.add` after kill tops up honey but does not redispatch killed tasks or revive abandoned pending work. A standing cue run on a killed trail fails closed (no stipend, no ingress). See [Spec 013](../specs/013-system-kill.md).

`energy.add` does not change `energyBudget`. After seed it also increments `energyAdded`. `energy.stipend` does not change `energyBudget` or `energyAdded`. Formal seeding (`SeedEnergy` / reactor dispatch) applies `defaults.energy_budget` from `colony.yaml` and clears `energyAdded`. **Forage Cues** may override the initial seed on a fresh bloom trail with per-cue `energy_budget`, or seed a Standing Trail from `standing.stipend` (ledger `SeedEnergy` on first sight; later ticks use `energy.stipend`) — see [Forage Cues](../guide/cues.md) § Honey. Out-of-process honey events (`energy.add` / `energy.stipend`) publish and let the reactor project when `paseka run` is alive, or apply locally when it is stopped, so remaining is not applied twice. Runtime-generated ledger events are applied locally before publish; the reactor skips its own JetStream echo so non-idempotent reducers (notably `energy.consume`) are not applied twice. The echo identity is the event id and stays suppressed for a generous window, and every redelivered copy is skipped: a handler can hold the durable consumer longer than `AckWait` (30s), which makes the server redeliver events the reactor published while it was busy.

#### Seed record (`energySeed`)

The seed transition is the single authoritative allocation: `EnsureEnergySeed` allocates once, records the winning `seedId`, effective `budget`, and actual `seededAt`, and returns the existing record to any competing request instead of allocating a second budget. It runs before the first charged dispatch on every seed path — colony defaults, a cue `energy_budget`, a standing first seed, a session entry, a fork, and an experimental budget. The record is observed as `SIGNAL` / `energy.seeded`; `published` marks that the observation reached the publisher, and an unpublished seed is retried on startup **with the same `seedId`**, so a crash never reseeds or mints a new identity. Replaying an `energy.seeded` event is a no-op: it does not seed, add, consume, or dispatch.

Top-ups and standing stipends leave `energySeed` and its `budget` untouched — the budget is the initial reserve, not total lifetime expenditure. A ledger with a positive `energyBudget` but no `energySeed` predates provenance and stays unknown; readers must not fill it from today's colony or cue defaults. Offline metrics read the seed record (never current defaults) for the initial budget.

### Execution purpose (`purpose`, `analysisOf`)

Admission records why an execution runs, on the run record (`result.json` / `meta.json`), `session.json`, `TaskRunEntry` rows in `runs.ndjson`, pending dispatch entries, task projections, and every event the execution emits:

| `purpose` | Meaning |
| --------- | ------- |
| `work` | Ordinary goal work. The default for a new admission with no other recorded purpose. |
| `closing` | The runtime-seeded closing round. Trail overhead, not goal work. |
| `analysis` | Studying an already-recorded result. Stays in the same trail but is accounted separately. |

For task dispatch the purpose follows the recorded task phase (`closing` is runtime-owned). An operator analysis action is `paseka bee run|chat --purpose analysis --analysis-of <completionId>`; a configured direct reaction sets `purpose: analysis` on its `SIGNAL/trail.work.completed` subscription. `analysisOf` names the studied completion's `completionId` and is required for analysis. Purpose travels with the causal chain — a task planned by an analysis run is an analysis task — and an unsupported or missing historical attribution stays unknown rather than being guessed from a Bee or intent name. `paseka inspect metrics` splits activity into `byPurpose.work`, `byPurpose.closing`, `byPurpose.analysis`, and `byPurpose.unknown`; root aggregates remain total observed activity.

### Work revision and completion (`workRevision`, `workCompletion`)

`workRevision` identifies the accepted goal work a completion describes. It advances when substantive work is accepted — a new `work`-phase task, a rework return, or rework planned from a gate rejection — and never for a closing round, analysis, the milestone itself, final approval, or delivery. That is what lets an older completion stay historical instead of describing the trail's current work.

A work task does not have to enter through `task.plan`: a session run, a direct reaction, or an importer can first name a task in `task.completed` or `task.status`. The first lifecycle status opens the revision exactly as a plan would, so the completion predicate and the completion identity cannot disagree about whether the trail accepted work. A ledger written before that rule is adopted once as revision 1 at the completion boundary; a positive revision is never lowered or reselected.

`workCompletion` is the trail's current completion episode: `completionId`, `workRevision`, `completedAt`, `resultRef`, `metricsRef`, and `published`. It is recorded before `SIGNAL` / `trail.work.completed` is published, its identity is derived from the trail and revision, and an unpublished record is retried with the same identity. The ledger is the authority for that identity; `.paseka/runs/<traceId>/work.json` and `completions/<completionId>/` retain the same facts for offline reads.

The predicate is "every non-merge task is completed": ordinary work plus every closing round, with analysis tasks excluded as study rather than product work, at least one working task, and no active deferred work dispatch. A merge task at `waiting_review` does not block, and a task whose phase/review evidence cannot prove it is final acceptance reads as work and holds the milestone rather than being guessed. A killed, failed, cancelled, or `skipped` task, an energy-deferred entry, or an empty ledger emits nothing. See [event contracts](event-contracts.md#work-completion-milestone) for the announced payload and its non-gating semantics.

### Review policy

Each task may declare an optional `review` field in `task.plan`:

| `review` | Behavior |
| -------- | -------- |
| `none` (default) | No human mid-task review. Runtime auto-completes on adapter success **unless** a colony bee explicitly declares `publishes: VERIFICATION/task.completed` and the run opened an **isolated** `code.proposal` gate (builder with diff); then status stays `waiting_review` until that publisher emits `task.completed`. Scout and other no-proposal bees still auto-complete. Root proposals (`code.proposal.root`) do **not** open this AFK commit-gate defer. |
| `required` | After a successful bee run, task moves to `waiting_review` until human approval. For **isolated** proposals this follows guard verification and may include receiver defer semantics. For **root** proposals (`hivewright` → `main-guard`), `waiting_review` is a **soft ack (R1)** only — no worktree merge implied. |
| `final` | Trace-level **isolated** merge gate (`phase: merge`) — activates when every other task completes; no AFK dispatch. **Forbidden** when the task's bee publishes `code.proposal.root` (doctor / `task.plan` load error). |

When a `MUTATION/code.proposal.*` event arrives, the ledger records `proposalWorkspace` on the task (`isolated` or `root`) from the mutation payload. Queen Console shows workspace tags on review tasks.

### Isolated merge gate vs root soft gate

| Aspect | Isolated (`code.proposal.isolated`) | Root (`code.proposal.root`) |
| ------ | ----------------------------------- | --------------------------- |
| AFK defer to receiver | Yes, when colony has `task.completed` publisher | No |
| `waiting_review` on `review: required` | After guard path (or defer) | After `main-guard` emits `verification.success` |
| `paseka proposal approve` | Merges the trace worktree on isolated `review: final` / `_review` when `defaults.delivery` is `local_merge`; **publishes a PR** (no local merge) when delivery is `pull_request` | **R1:** records ack + `task.completed`; **no** merge, **no** PR, **no** auto-commit |
| Beekeeper commit | Via merge approve on final gate | Manual git on colony root |

The merge gate is ensured, not synthesized ad hoc. On the boundary where every `work` and `closing` task has completed, the runtime ensures exactly one merge task — stable id `_review` for continuity with recorded trails and console routes, `phase: merge`, `review: final`, with the colony's configured copy — **only if** the trace has an isolated merge candidate: at least one task recorded `proposalWorkspace: isolated` (from `MUTATION/code.proposal.isolated`), or the trace worktree branch has a non-empty merge diff vs the default branch. Scout-only / no-diff runs do **not** open a hollow merge gate. An explicit `review: final` task authored by a Bee or operator wins, and the runtime adds no second one. An explicit `review: final` task with nothing to merge is auto-completed (`Nothing to merge — skipped final review gate`) instead of entering `waiting_review`.

Approval is refused while any other non-merge task — work or closing — is still incomplete, so a change set can never be merged underneath a running closing round or an unfinished rework task.

Human actions (CLI and Queen Console Reviews use the same domain flows):

- `paseka proposal approve --trace <id> --task <id>` — **isolated final gate:** merge the trace worktree (`local_merge`) or push the head and upsert a PR (`pull_request`; gate stays `waiting_review` until forge `merged`); **root / required soft gate:** ack only (no merge, no PR) and emit `task.completed`. See [pull-request delivery](../guide/pull-request-delivery.md).
- `paseka proposal reject --trace <id> --task <id>` — publish `human.feedback`; `required` tasks return to `ready` for rework. Optional `--comments-file` writes `review-comments.md` to the trail comb and announces `artifact.written` before feedback. On `review: final`, `--comments-file` also plans a new non-final rework task (`review: none`) for the last completed isolated-proposal Bee; the merge gate stays `waiting_review`. Unstructured reject on final does not plan rework.
- `paseka task retry --trace <id> --task <id>` — re-publish `task.ready` for a `failed` or stuck `running` task (same bee, intent, body)

For `review: final` / `_review`, Queen Console Reviews shows an accumulated worktree merge preview (`GET /api/traces/:traceId/merge-diff`) before approve; **Request changes** on the preview submits annotated comments via `POST .../reject` with a `comments` array and starts rework ([spec 017](../specs/017-console-diff-review.md)). See [specs/002-queen-console-mvp.md](../specs/002-queen-console-mvp.md).

### Adapter failure

When a `task.ready` dispatch returns a non-completed adapter result or a dispatch error, the runtime emits `SIGNAL` / `task.status` with `failed` and a summary (adapter error text or run status). Run-level `failed` in `.paseka/runs/.../status.json` and task-level `failed` are now aligned.

Retry transitions `failed` or `running` → `ready` via `task.ready`, then the reactor dispatches again when `paseka run` is active. Queen Console exposes the same flow as `POST /api/traces/:traceId/tasks/:taskId/retry`.

### Task order

When more than one planned task is eligible in the same tick, the **oldest `createdAt` runs first**; the task id breaks ties ([spec 031](../specs/031-task-scheduler.md)). A task with no `createdAt` — a trail planned before the ledger stamped one — sorts **last**, so an unstamped task never displaces one whose wait is actually measured. Ordering is by plan time, not by id: `task-10` planned before `task-2` runs first.

### Dependency validation

`dependsOn` is checked on the producer side. `paseka task create` (and the Console create route that shares it) refuses an id no task in the trace carries, a self dependency, an empty entry, and a cycle, so a typo fails the create while the operator is still looking at it. The check reads the ledger snapshot plus the spec being published, so a plan may depend on a sibling registered by the same `task.plan`. The reducer stays tolerant — replaying an older trail never fails — and a re-plan for an id that already has a status is judged by the stored edges, because the reducer would ignore the new ones.

`paseka event emit` runs the same check whenever a ledger snapshot is available, for a live publish and for `--defer`, before the event is accepted or queued. A failure returns `ok:false` with `dependency_validation_failed`; the details name the offending task and dependency and list the trace's existing task ids so the publisher can correct the plan in one pass. An emit with no readable snapshot skips the check rather than refusing a publish.

`paseka doctor` scans every trail in the ledger for the same defects plus a planned task whose dependency is `cancelled`, `skipped`, or `blocked`. The final gate opens only when every task except the merge gate has completed (`AllPreMergeCompleted`), so a planned task with an unsatisfiable dependency closes the trail for good; doctor names the trace and the task instead of leaving it silent.

`paseka task repair --trace <id>` recovers a trail that is already locked. It removes the unsatisfiable edges from planned tasks only — empty entries, self dependencies, unknown ids, dependencies on cancelled or skipped tasks or on a task blocked for a non-energy reason, and the edges of a dependency cycle — and leaves every non-planned task's recorded edges alone. An energy-blocked dependency is kept because a honey top-up makes it runnable again. After repair the task is eligible again (`task start` or the scheduler promotes it). The command writes the JetStream ledger when present and the filesystem task projection otherwise; it has no `--force` because it removes exactly the edges that cannot complete and reports each one.

### `task.status` — SIGNAL

Runtime publishes intermediate task transitions (`running`, `waiting_review`, `ready`, `failed`). The `summary` field on `task.status` replaces the previous task summary (omit or empty clears it — used when unblocking honey-exhausted tasks or clearing a failure reason on retry).

```json
{
  "traceId": "trace-auth-01",
  "type": "SIGNAL",
  "payload": {
    "kind": "task.status",
    "taskId": "task-1",
    "status": "waiting_review",
    "summary": "Awaiting human review"
  }
}
```

---

## 3. Event contract

### `task.plan` — INSIGHT

Scout (or planner bee) publishes a breakdown after analyzing the initial signal.

```json
{
  "traceId": "trace-auth-01",
  "type": "INSIGHT",
  "payload": {
    "kind": "task.plan",
    "tasks": [
      {
        "taskId": "task-1",
        "title": "Add backend endpoint",
        "body": "POST /api/auth/login with JWT",
        "bee": "builder",
        "sector": "backend-users",
        "intent": "feature",
        "dependsOn": []
      },
      {
        "taskId": "task-2",
        "title": "Add login UI",
        "body": "Login form component",
        "bee": "builder",
        "dependsOn": ["task-1"]
      },
      {
        "taskId": "review",
        "title": "Human review and merge",
        "review": "final",
        "dependsOn": ["task-2"]
      }
    ]
  }
}
```

### `task.ready` — SIGNAL

Runtime or Task Reactor marks a task as ready for dispatch. Emitted when:

- A task has no dependencies and is first in the queue, or
- All `dependsOn` tasks have `status: completed`.

Canonical task fields (`title`, `body`, `bee`, `intent`, `sector`) live on the task ledger from `task.plan`. `task.ready` only needs to identify the task; optional fields overlay the ledger snapshot when set.

Bees should emit **`task.plan` then `task.ready` both with `--defer`** (FIFO flush on successful run exit) when starting immediately — same ordering as `paseka task create --autorun`. Payload: `kind` + `taskId` only in prompts; do not duplicate the plan body.

If `task.ready` arrives before `task.plan` (e.g. live ready + deferred plan), the ledger parks the kick on `pendingReady` until the matching task registers; no dispatch until then. Cleared on `system.kill`. No TTL.

```json
{
  "traceId": "trace-auth-01",
  "type": "SIGNAL",
  "payload": {
    "kind": "task.ready",
    "taskId": "task-1"
  }
}
```

Optional overlay fields when not already on the ledger from `task.plan`:

```json
{
  "payload": {
    "kind": "task.ready",
    "taskId": "task-1",
    "bee": "builder",
    "sector": "backend-users",
    "intent": "feature"
  }
}
```

`sector` is optional. When set, it must match a name from `.paseka/colony.yaml` `sectors`. Runtime uses it to choose the adapter workspace (module/subfolder cwd). When omitted, the bee's default `sector` applies; otherwise the colony root (or trace worktree root) is used.

`intent` is optional. When omitted, Builder Bee renders with the `general` mission partial.

### `task.completed` — VERIFICATION

Task passed the AFK gate: implement → review → commit. Use `VERIFICATION` (not agent `RunStatus`) because completion is a verified domain fact.

```json
{
  "traceId": "trace-auth-01",
  "type": "VERIFICATION",
  "payload": {
    "kind": "task.completed",
    "taskId": "task-1",
    "status": "completed",
    "summary": "Endpoint implemented, reviewed, committed",
    "commit": "abc123def",
    "completedAt": "2026-07-05T08:30:00Z"
  }
}
```

After `task.completed`, the ledger unlocks dependent tasks and may emit `task.ready` for the next item.

---

## 4. End-to-end feature flow

**Short path** (clear PRD already exists):

```text
PRD (SIGNAL: feature.requested)
  → Scout INSIGHT task.plan
  → Task Reactor: task-1 → ready
  → Builder run (traceId + taskId)
  → AFK tasks auto-complete when no colony commit-gate publisher opened an isolated code.proposal; otherwise wait for receiver task.completed
  → Review-marked tasks (`review: required`) enter waiting_review — isolated (guard/receiver) or root soft ack (main-guard)
  → All AFK tasks done → closing round (closing-1) when the pinned policy says so, re-run after follow-up work up to max_rounds
  → All work and closing tasks done → merge gate when an isolated merge candidate exists (planned or ensured `_review`); otherwise skip / auto-complete empty final
  → Human approve → merge worktree → VERIFICATION task.completed
  → Task Reactor: next task.ready (if any)
  → … repeat …
  → Trace merge gate completed
```

**Ideation path** (raw idea → grilling → spec → breakdown → same ledger): see [specs/005-feature-ideation-flow.md](../specs/005-feature-ideation-flow.md). Scout `intake` and Drone breakdown auto-complete on the ledger when they do not declare `code.proposal`. Drone grilling uses Human Gateway invites (not this defer gate). Scout intake emits one-slice `task.plan` for clear features/bugs (`decision=plan`/`triage`); vague ideas get `decision=grill` only. Drone interactive grilling produces `docs/specs/…` + `SIGNAL/spec.ready` before breakdown publishes `task.plan`.

---

## 5. Ledger interface

The `taskledger.Ledger` interface defines how trace state is stored and updated:

```go
type Ledger interface {
    Snapshot(traceID string) (TraceSnapshot, error)
    Apply(event protocol.Event) (ApplyResult, error)
}
```

**Current scope:** protocol types, pure reducer (`taskledger.ApplyEvent`), in-memory ledger for tests, and JetStream KV ledger (`taskledger.KVLedger`) used by `paseka run`. See [bee routing](bee-routing.md) for declarative bee subscriptions.

`ApplyResult.Ready` lists tasks that newly transitioned to `ready` after applying an event — the hook for a future scheduler to dispatch the next bee.

---

## 6. Runtime integration (MVP)

| Field | Where | Notes |
| ----- | ----- | ----- |
| `taskId` | `protocol.Request`, `adapters.RunRequest`, `prompts.Context` | Optional; empty for one-shot CLI runs |
| `proposalWorkspace` | `taskledger.TaskSnapshot`, Queen Console task view | `isolated` or `root`; set from opening `MUTATION/code.proposal.*` |
| `{{.TaskID}}` | Prompt templates | Available when dispatch includes a task id |
| `intent` | `task.plan`, `task.ready`, CLI `--intent` | Optional builder mission hint; normalized at prompt render time |
| Task events | `paseka event emit --stdin` | Validated CLI publish with machine-readable feedback |

CLI behavior is unchanged when `taskId` is omitted.

---

## 6.1 Filesystem task projection

The runtime mirrors each trace task into `.paseka/runs/<traceId>/tasks/<taskId>/` as a **projection** of JetStream KV state (not a second source of truth).

```text
.paseka/runs/<traceId>/
  tasks/
    <taskId>/
      task.md        # markdown + YAML frontmatter snapshot
      runs.ndjson    # agent run history for this task
```

`task.md` frontmatter stores machine-readable fields (`traceId`, `taskId`, `title`, `bee`, `status`, `phase`, `dependsOn`, `summary`, `commit`, `proposalWorkspace`, `cueId`, `cueInvocationId`, `purpose`, `analysisOf`, `createdAt`, `updatedAt`). `phase` is omitted for `work`, so an older file without it still reads as work (or as `merge` when its `review` is `final`). `cueId`/`cueInvocationId` and `purpose`/`analysisOf` are omitted when the task has no such provenance. The markdown body stores the human-readable task description (`body`).

`createdAt` is stamped **once**, when the ledger first sees the task (normally on `task.plan`; a task first seen through `task.status`, `task.completed`, or `code.proposal` gets the same stamp at that point) and never moves afterwards, while `updatedAt` moves on every status write. Wait time is therefore `updatedAt - createdAt` read straight from the file, with no bus. `createdAt` is omitted when unknown, so trails written before it existed still parse — treat a missing `createdAt` as unknown rather than zero.

`runs.ndjson` links task executions to existing agent run directories (`agentId`, `bee`, `runDir`, `startedAt`, `finishedAt`, `runStatus`).

The hive runtime updates this projection after `ledger.Apply(...)` and when task-queue dispatches start or finish.

For human-friendly task injection from the CLI, use `paseka task create` to publish `task.plan` (and optionally `task.ready` with `--autorun`). See [CLI](../guide/cli.md).

---

## 7. Related docs

- [architecture overview](../architecture/overview.md) — colony layout, adapter contract, worktrees
- [prompt templates](../guide/prompt-templates.md) — template variables including `TaskID`
- [glossary](../idea/glossary.md) — Task/Nectar, TraceID/Flight Trail
- [specs/002-queen-console-mvp.md](../specs/002-queen-console-mvp.md) — Reviews UI and merge-diff preview
- [specs/005-feature-ideation-flow.md](../specs/005-feature-ideation-flow.md) — intake → invite → grilling → `spec.ready` → breakdown before ledger work
