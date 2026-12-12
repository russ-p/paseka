# Queen Shell CLI reference

`paseka` is the Queen Shell — a single binary for colony setup, one-shot bee runs, interactive sessions, NATS runtime, and housekeeping.

Build from the repo root — frontend first, then Go, which embeds the bundle at
compile time:

```bash
pnpm --dir web install --frozen-lockfile
pnpm --dir web build
go build -o paseka ./cmd/paseka
```

The frontend bundle is **not committed**. A bare
`go build -o paseka ./cmd/paseka` still compiles, but `/` answers with a page
saying the console bundle was not built and how to build it, and `_app` asset
requests return 404. Release archives and the container image already run both
steps, so `go install` is the only path that never carries a usable console.

---

## Conventions

### Resolving the colony

Most commands resolve the git repository and colony config from the current working directory. Use `--path` / `-C` to start resolution from another directory inside the repo:

```bash
paseka bee run scout --body "survey" --path /path/to/repo
```

Resolution requires:

- A git repository with `.paseka/colony.yaml` (run `paseka init` first)
- Machine-local config at `~/.config/paseka/<slug>/` (created by `paseka init`)

### Global flags

| Flag | Default | Description |
| ---- | ------- | ----------- |
| `--log-level` | `info` | Runtime log level: `error`, `warn`, `info`, or `debug` |
| `--no-color` | off | Disable ANSI colors in logs |
| `--profile` | | Named config overlay for this process (colony `.paseka/profiles/<name>.yaml` and/or home `profiles/<name>/`). Fails closed if the name is missing. Cannot combine with `--no-profile`. |
| `--no-profile` | off | Ignore sticky `profile:` in home `config.yaml` for this process |

Non-empty **`PASEKA_PROFILE`** selects a profile when the flags are omitted (flag wins over env; env wins over sticky home `profile:`). See [Colony layout](colony-layout.md).

### Identifiers

| Flag / field | Name in docs | Description |
| ------------ | ------------ | ----------- |
| `--trace` | `traceId` | Flight trail — groups runs, worktrees, and bus events for one feature chain |
| `--body` (bee run / chat) | task body | Free-text nectar passed into the prompt template (`{{.Task}}`) |
| `--task` (task / proposal) | `taskId` | Structured subtask id in the task ledger (e.g. `task-1`) |
| agent id | `agentId` | Unique id per adapter invocation (auto-generated for `bee run`) |

### NATS dependency

| Command | NATS required? |
| ------- | -------------- |
| `paseka init`, `bee run --no-bus`, `bee chat`, `session`, `status`, `colony topology`, `nuc`, `console`, `purge` (filesystem only), `export`, `inspect usage`, `inspect metrics`, `inspect conditions`, `skills` | No |
| `paseka purge --bus` | Yes — requires `nats.url` and `--trace` |
| `paseka bee run` (default) | Optional — publishes domain events when `nats.url` is configured |
| `paseka run`, `doctor`, `replay`, `verify`, `signal`, `cue`, `proposal approve\|reject\|discard`, `energy`, `task create`, `task start`, `task retry`, `task cancel`, `task skip`, `gate telegram` | Yes |
| `paseka task list`, `paseka task show`, `paseka task repair`, `paseka proposal list`, `export` | Optional — prefers JetStream KV, falls back to filesystem projection |

Default NATS URL after `paseka init`: `nats://127.0.0.1:4222` (see `docker-compose.yml`).

Non-empty **`PASEKA_NATS_URL`** overrides `nats.url` in home `config.yaml` (useful for containers and shared NATS hosts). Homelab / server container setup: [Homelab deployment](homelab-deployment.md). A home profile may overlay `nats.url`; `PASEKA_NATS_URL` still wins.

---

## Command tree

```
paseka
├── init
├── bee
│   ├── run <role>
│   └── chat <role> [prompt]
├── session
│   ├── list
│   ├── attach <sessionId>
│   ├── stop <sessionId>
│   └── run <role>          (hidden — Ghostty launcher)
├── run
├── runs
│   └── reconcile --trace <traceId> [--agent <agentId>] [--reason <why>] [--force]
├── task
│   ├── create
│   ├── list
│   ├── show
│   ├── start
│   ├── retry
│   └── repair
├── status
├── doctor
├── event
│   ├── emit
│   ├── validate
│   ├── pending
│   └── flush
├── inspect
│   ├── usage
│   └── metrics
├── replay <traceId>
├── verify <traceId>
├── cue
│   ├── list
│   └── run <id> <text>
├── skills
│   ├── list
│   ├── show <name>
│   ├── load <name> --trace <traceId> --agent <agentId>
│   ├── validate [reference|pattern|*]
│   ├── proposals [reference...]
│   ├── approve <reference>... [--trail <trace>] [--force] [--dry-run]
│   ├── reject <reference> [--reason <why>] [--dry-run]
│   ├── disable <name> --reason <why>
│   ├── enable <name>
│   └── remove <name> [--force] [--dry-run]
├── signal
├── proposal
│   ├── list
│   ├── approve
│   ├── reject
│   └── discard
├── energy
│   ├── show
│   └── add
├── invite
│   ├── list
│   ├── record
│   ├── accept
│   └── reject
├── kill
├── colony
│   └── topology
├── nuc
│   ├── export
│   └── import <file|url|->
├── console
├── gate
│   └── telegram
├── trail
│   ├── list
│   ├── show <traceId>
│   ├── config
│   │   ├── capture <traceId>
│   │   ├── apply <traceId>
│   │   ├── show <traceId>
│   │   └── cancel <traceId> [changeId]
│   ├── fork
│   │   ├── pending
│   │   ├── approve <requestId>
│   │   ├── reject <requestId>
│   │   └── cancel <requestId>
│   └── drop <traceId>
├── export
├── purge
├── prune
└── version
```

---

## `paseka init`

Bootstrap `.paseka/` in the current git repository and machine-local home config under `~/.config/paseka/<slug>/`.

| Flag | Short | Default | Description |
| ---- | ----- | ------- | ----------- |
| `--path` | `-C` | cwd | Directory inside the git repository |
| `--adapter` | | `cursor` | Scaffold bees and home config for this adapter (`cursor`, `pi`, `opencode`, `opencodev1`, or `opencodev2`; unknown values use `cursor`) |

**Creates (if missing):**

- `.paseka/colony.yaml`, `bees/`, `prompts/`, scout and builder bee definitions (using the selected adapter)
- `~/.config/paseka/<slug>/config.yaml` (includes `nats.url`; non-empty `PASEKA_NATS_URL` overrides it)
- `~/.config/paseka/<slug>/adapters/cursor.yaml` (default adapter)
- `~/.config/paseka/<slug>/adapters/pi.yaml` (when `--adapter pi`)
- `~/.config/paseka/<slug>/adapters/claude.yaml` (optional Claude adapter config)
- `~/.config/paseka/<slug>/adapters/opencode.yaml` (OpenCode binary; always written, with commented `version` / `v1_binary` / `v2_binary` / `detect_timeout` hints)

Idempotent — existing files are skipped.

```bash
paseka init
paseka init --adapter pi
paseka init --adapter opencode
paseka init --adapter opencodev2   # pin the V2 scaffold
paseka init -C /path/to/repo
```

---

## `paseka bee`

Run colony bees via adapters (Cursor Agent CLI by default; Pi CLI when `adapter: pi`; OpenCode when `adapter: opencode` — version-detecting — or pinned `opencodev1` / `opencodev2`; shell/python when `adapter: script`).

### `paseka bee run <role>`

Dispatch one bee — a single non-interactive adapter invocation (AFK run).

**Arguments:** `role` — bee name matching `.paseka/bees/<role>.yaml` (e.g. `scout`, `builder`).

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--body` | `-b` | * | Task body rendered into the prompt template |
| `--prompt` | | * | Inline prompt override (skips template file) |
| `--trace` | | | Flight trail id; generated if omitted |
| `--intent` | | | Task intent for the bee role (vocabulary from bee `intents` or `<role>-intent-*` partials; default from bee config or discovered vocabulary) |
| `--path` | `-C` | | Colony resolution start directory |
| `--no-bus` | | | Skip NATS publish (file-only run) |
| `--raw` | | | Debug only: request plain text instead of the runtime-owned structured output, logging the runtime features it degrades (usage, session tracking, summary normalization) |
| `--purpose` | | | Execution purpose: `work` (default) or `analysis`. Runtime task dispatch records `work`/`closing` from the task phase; an operator cannot label a run `closing` |
| `--analysis-of` | | | Work-completion milestone an `--purpose analysis` run studies. Required with analysis; refused with work. Recorded in the run record and exposed in `inspect metrics` `byPurpose` |

\* Provide `--body` or `--prompt` for LLM bees. Script bees (`adapter: script`) do not require a prompt; they run the bee's `command:` and receive runtime context via `PASEKA_*` env vars (see [architecture overview](../architecture/overview.md) § Script adapter).

**Behavior:**

- Renders prompt from `.paseka/prompts/` (see [prompt templates](prompt-templates.md))
- Writes run artifacts to `.paseka/runs/<traceId>/<agentId>/`
- Builder bees with `worktree: true` run in `.paseka/worktrees/<traceId>/`
- Publishes domain events (`SIGNAL`, `INSIGHT`, `MUTATION`, `VERIFICATION`) to NATS when configured
- Prints status, trace, agent id, workspace, run dir, output, and diff summary

`--purpose analysis --analysis-of <completionId>` starts an operator analysis action in the **original** trail: the run reads the work-completion milestone's retained checkpoint, result, and metrics evidence at the colony (or fork) root, and its usage, failures, and narrative stay in `byPurpose.analysis`. It does not hold work completion, reopen the work revision, emit another milestone, or block final approval, merge, or PR publication. `--analysis-of` is required with analysis and refused with work; `closing` is runtime-owned and cannot be requested from the CLI. See [bee routing](../reference/bee-routing.md#analysis-reactions) and [task ledger](../reference/task-ledger.md#execution-purpose-purpose-analysisof).

```bash
paseka bee run scout --body "Plan auth for the API"
paseka bee run builder --body "Implement login" --trace trace-abc123 --intent feature
paseka bee run scout --prompt "Quick spike: {{.Task}}" --body "rate limiting"
paseka bee run builder --body "hotfix" --no-bus
```

### `paseka bee chat <role> [prompt]`

Start an interactive human-in-the-loop session in a long-lived agent process.

**Arguments:**

- `role` — bee name
- `prompt` (optional) — initial prompt text; equivalent to `--prompt`

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--body` | `-b` | * | Task body for the prompt template |
| `--prompt` | | * | Inline prompt override |
| `--trace` | | | Flight trail id; generated if omitted |
| `--intent` | | | Task intent for the bee role (vocabulary from bee `intents` or `<role>-intent-*` partials) |
| `--path` | `-C` | | Colony resolution start directory |
| `--terminal` | | | `default` or `ghostty` (overrides `~/.config/paseka/<slug>/terminal.yaml`) |
| `--purpose` | | | Execution purpose: `work` (default) or `analysis` |
| `--analysis-of` | | | Work-completion milestone an `--purpose analysis` session studies (required with analysis) |

\* Provide a positional prompt, `--body`, or `--prompt`.

See [interactive sessions](interactive-sessions.md) for session architecture and Ghostty attach.

```bash
paseka bee chat scout "Discuss the auth design"
paseka bee chat builder --body "Walk through the login flow"
paseka bee chat scout "review PR" --terminal ghostty
```

---

## `paseka session`

Manage interactive agent sessions registered in `~/.config/paseka/<slug>/state.json`.

### `paseka session list`

List active sessions for the colony.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |

### `paseka session attach <sessionId>`

Attach to a session running in the **current** `paseka` process (in-process PTY relay). No flags.

### `paseka session stop <sessionId>`

Stop a session by id. Tries the in-process manager first, then signals a remote PID from `state.json`.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory (for remote stop) |

### `paseka session resume <sessionId>`

Continue a **finished Cursor or OpenCode** HITL session: new Paseka `sessionId` / run directory, same provider `providerSessionId`, no `create-chat` / pre-create. Cursor resumes with `--resume`; OpenCode with `--session`. Attaches in the current terminal. The continuation runs under the configuration version recorded by the source session, so a later `trail config apply` does not swap prompts, tools, or adapters inside an open chat; if that version is no longer retained, resume fails with `config_unavailable` instead of falling back to the active version. Ineligible sources (Pi/Claude/script, missing id, `command:` bee, still active, another live session on the same chat) exit non-zero.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--body` | `-b` | Optional continue line (positional prompt only; not a new task template) |

### `paseka session run <role>` (hidden)

Internal entry point used when `bee chat --terminal ghostty` launches a new terminal window. Same flags as `bee chat` (`--path`, `--body`, `--trace`, `--prompt`).

---

## `paseka run`

Start the long-running **Hive Runtime** — a NATS reactor that subscribes to colony events, updates the task ledger, and dispatches ready tasks to bees.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |

**Requires:** NATS with JetStream (`nats.url` in home config, or `PASEKA_NATS_URL`).

Runs until interrupted (`Ctrl+C`). On `SIGNAL` / `task.ready` events, dispatches the configured bee and publishes resulting domain events. See [task ledger](../reference/task-ledger.md).

```bash
# Terminal 1
docker compose up -d
paseka run

# Terminal 2 — inject a ready task
paseka signal --type SIGNAL --trace trace-1 \
  --payload '{"kind":"task.ready","taskId":"task-1","title":"Add endpoint","bee":"builder"}'
```

---

## `paseka runs reconcile`

Record a terminal failed outcome for a run whose `status.json` still says `running` (or `queued` with a pid) while the process it recorded is gone. This is the manual escape hatch for a run that died without writing `result.json`: the Console and `paseka trail list` otherwise show it as active forever.

The runtime also does this automatically once at startup, and detection is part of the read projection, so a stuck bee reads as failed even before anything is rewritten.

| Flag | Description |
| ---- | ----------- |
| `--trace` | Flight trail id (required) |
| `--agent` | Run id. Omitted: reconcile every orphaned run in the trail |
| `--reason` | Machine-readable reason; defaults to `process_gone`, or `operator_failed` with `--force` |
| `--force` | Reconcile even when the recorded pid is still running; requires `--reason` |
| `--path` / `-C` | Colony resolution start directory |

Both `status.json` and `result.json` are written (`result.json` is created when the adapter never wrote one) through the same reconciliation path finalization uses. A run that is already terminal is untouched, so repeating the command changes nothing.

```bash
paseka runs reconcile --trace trace-1 --agent 01a20d76b1f665d9
paseka runs reconcile --trace trace-1
```

**Limit:** pid liveness proves absence on this host only. A run recorded in another pid namespace, or a pid reused by an unrelated process, can be misread. That is why the manual per-run path refuses a live pid unless `--force` is passed, and why a run is never failed merely because its record carries no pid.

---

## `paseka task`

Inspect, enqueue, and retire tasks for a trace. Task execution still requires the long-running `paseka run` reactor.

### `paseka task create`

Create a new task by publishing `task.plan`. Generates `traceId` and `taskId` when omitted.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--title` | | * | Task title |
| `--body` | | * | Inline task body |
| `--stdin` | | * | Read task body from stdin |
| `--file` | | * | Read task body from file |
| `--trace` | | | Flight trail id (generated when omitted) |
| `--task` | | | Task id (generated when omitted) |
| `--bee` | | | Bee role (default: `defaults.default_bee` from `colony.yaml`, fallback `builder`) |
| `--intent` | | | Task intent for the bee role (vocabulary from bee `intents` or `<role>-intent-*` partials) |
| `--depends-on` | | | Task dependencies (repeatable or comma-separated) |
| `--review` | | | Review policy: `none`, `required`, `final` |
| `--autorun` | | | Publish `task.ready` immediately after `task.plan` |
| `--path` | `-C` | | Colony resolution start directory |

\* Provide `--title` and/or one body source (`--body`, `--stdin`, or `--file`).

```bash
paseka task create --title "Add health check" --body "Implement /healthz endpoint" --bee builder --intent feature
cat task.md | paseka task create --title "Implement auth" --stdin --autorun
paseka task create --file task.md --bee builder --autorun
```

On success prints `trace`, `task`, suggested `paseka task start` / `paseka task show` commands, and whether `task.ready` was published.

`--depends-on` is validated before `task.plan` is published: an unknown task id, a self dependency, an empty entry, or a cycle fails the create instead of publishing a task that would stay `planned` forever. Create the dependency first, or depend on a sibling planned in the same batch.

`phase` is runtime-owned: `task create` has no flag for it. A `--review final` task is recorded as the `merge` phase; the runtime seeds `closing` rounds. A Bee or operator cannot author either phase.

### `paseka task list`

List tasks for one flight trail.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--path` | `-C` | | Colony resolution start directory |

The table prints `status` and, beside it, the ledger `phase` (`work`, `closing`, or `merge`) — a closing round is still `planned`, `running`, or `failed` in its status.

Reads JetStream KV when NATS is configured; otherwise falls back to `.paseka/runs/<traceId>/tasks/*/task.md`.

```bash
paseka task list --trace trace-1
```

### `paseka task show`

Show one task, its ledger phase, its markdown description, and linked agent runs.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--task` | | yes | Task id |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka task show --trace trace-1 --task task-1
```

### `paseka task start`

Publish `task.ready` for eligible planned tasks. Requires NATS.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--task` | | | Task id; when omitted, starts all eligible planned tasks |
| `--path` | `-C` | | Colony resolution start directory |

```bash
# Terminal 1
paseka run

# Terminal 2 — enqueue one task or all eligible tasks
paseka task start --trace trace-1 --task task-1
paseka task start --trace trace-1
```

### `paseka task retry`

Re-publish `task.ready` for a `failed` or stuck `running` task using the same bee, intent, and body from the task ledger. Requires NATS.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--task` | | yes | Task id |
| `--path` | `-C` | | Colony resolution start directory |

```bash
# Terminal 1
paseka run

# Terminal 2 — retry after a failed adapter run
paseka task retry --trace trace-1 --task task-1
```

### `paseka task cancel`

Retire a `planned` or `ready` task the operator has decided not to run. Publishes `task.status` with `status=cancelled` and stores `--reason` as the task summary. Requires NATS.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--task` | | yes | Task id |
| `--reason` | | yes | Why the task is retired; stored as its summary |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka task cancel --trace trace-1 --task task-1 --reason "superseded by the new plan"
```

Only `planned` and `ready` tasks can be cancelled. A `running` task is stopped with [`paseka kill`](#paseka-kill); a task at `waiting_review` is closed with the review action, not this verb. The command publishes exactly one event and prints a confirmation naming the task and trace.

### `paseka task skip`

Retire a `planned` or `ready` task that another allocation deliberately supersedes. Same flags and guard as `task cancel`, with `status=skipped`. Requires NATS.

```bash
paseka task skip --trace trace-1 --task task-1 --reason "standing tick superseded"
```

`skipped` is terminal but is not completed work, a failure, or a cancellation. Neither verb rewrites a sibling task or drops a `dependsOn` edge: `paseka doctor` still warns about a dependent left waiting on a retired task, and [`paseka task repair`](#paseka-task-repair) stays the explicit remedy.

### `paseka task repair`

Drop `dependsOn` edges that can never be satisfied from the planned tasks of one trace, so a trail locked by a typo, an empty entry, or a cycle can run again. Repairs the JetStream ledger when it is available and the filesystem task projection otherwise; an already-clean trace reports no changes. After repair, `paseka task start` or the scheduler can promote the task.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka doctor                              # names the trace and the stuck edge
paseka task repair --trace trace-1         # drop empty, unknown, self, terminal, and cycle edges
paseka task start --trace trace-1 --task task-2
```

Only planned tasks are repaired. Completed, running, failed, and other task states keep their recorded edges, so replay and history stay truthful. There is no `--force`: the command removes exactly the edges that cannot complete and names each one it drops.

---

## `paseka status`

Read-only colony snapshot: hive runtime, live bees (AFK + interactive), task counts, honey for recent Flight Trails, attention items, and a short recent-trace list. Observe-only — does not start the runtime, dispatch work, or mutate colony state.

Trails declared by a standing Forage Cue are marked `· standing` in the honey, low-honey, and recent-trace lines; JSON adds `standing: true` on those rows. The marker follows `.paseka/cues/*.yaml`, so removing the cue makes the trail read as an ordinary trail.

Attention task rows carry the task's ledger phase beside the status the section already names (`trace/task · merge`); `work` is omitted, because it is the ordinary case. JSON adds `phase` to `waitingReview` and `failedTasks` rows.

A trail whose honey reserve paused dispatch is listed under `paused trails` with its reason and pending count (`trace (2 pending) · Honey reserve exhausted`). The row comes from the shared trail admission projection, so `paseka energy show`, `paseka trail`, and Queen Console read the same pause; JSON adds `pausedTraces` to `attention`.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--json` | | Emit `schemaVersion` 1 JSON on stdout (machine contract for interface bees) |
| `--check` | | Exit non-zero when the hive **substrate** cannot choreograph (runtime not alive, or NATS configured but unreachable). Pending reviews, invites, failed tasks, and empty honey do **not** fail `--check`. |

Default exit code is **0** whenever the snapshot was produced (including when the reactor is stopped). Snapshot is printed before `--check` evaluates so probes can log JSON/text on failure.

**JSON blocks:** `runtime`, `nats` (light connectivity), `agents`, `activeWorktrees`, `taskCounts`, `energy` (recent-traces window), `attention`, `recentTraces`.

Minimal schema shape:

```json
{
  "schemaVersion": 1,
  "generatedAt": "RFC3339",
  "slug": "string",
  "colonyRoot": "string",
  "profile": "",
  "runtime": {"status": "running|stopped|stale|stopping", "alive": false},
  "nats": {"configured": false, "connected": false},
  "agents": {"count": 0, "afk": 0, "sessions": 0, "items": []},
  "activeWorktrees": 0,
  "taskCounts": {"running": 0, "waiting_review": 0, "failed": 0},
  "energy": {"available": false, "traces": []},
  "attention": {
    "waitingReview": [],
    "pendingInvites": [],
    "failedTasks": [],
    "pausedTraces": [],
    "lowEnergyTraces": []
  },
  "recentTraces": []
}
```

Additive fields may appear without changing `schemaVersion`; consumers should
ignore unknown fields.

**Follow-up commands (index, not new verbs):**

| Snapshot signal | Command |
| --------------- | ------- |
| Runtime not alive | Beekeeper starts `paseka run` (status never starts it) |
| Live `session` | `paseka session list` / `attach` / `stop` / `resume` |
| Live `afk` | `paseka task show`, `paseka kill` |
| `waitingReview` | `paseka proposal list`, then `paseka task show` / `paseka proposal approve\|reject` |
| `pendingInvites` | `paseka invite list` / `accept` / `reject` |
| `failedTasks` | `paseka task retry` |
| `lowEnergyTraces` | `paseka energy add --trace` |
| `recentTraces` | `paseka task list --trace`, `paseka energy show --trace`, `paseka replay` |
| `nats.connected == false` | `paseka doctor` |

```bash
paseka status
paseka status --json
paseka status --check          # health probe for systemd/cron
```

---

## `paseka doctor`

Check NATS connectivity, JetStream resources, and colony bee wiring for the colony.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |

**Reports:** connection, JetStream, event stream, task-ledger KV bucket, object store bucket; **config profile** (effective name or none, layers loaded, remapped roles, skipped `script` / `command:` bees, available names); **code proposal wiring** (worktree ↔ kind mismatches as errors, bare `code.proposal` alias as warnings, missing subscribers / verification publishes as advisories); **subscription conditions** (load-time condition defects as errors; warnings for a missing, unreadable, or non-executable script, a script outside the pinned configuration root, a condition on `verification.failed`, `verification.success`, or `task.completed`, a condition on a Bee that publishes a gate-like verification or code-proposal kind, and a wildcard rule with a condition; an advisory states that script semantics are not validated); **standing trails** (warnings when a standing SIGNAL kind has only `worktree: true` subscribers, a standing tick bee publishes isolated `code.proposal`, or an isolated proposal already sits on a standing trail); **pull-request delivery** (unknown `defaults.delivery` is an error; `pull_request` without origin or home `forge.command` is a warning); **task dependencies** (warnings for a trail with a planned task whose `dependsOn` names an unknown, cancelled, or blocked task, or forms a cycle — the state that keeps the final gate closed); **skills** (the same store scan `paseka skills validate` uses — an invalid `SKILL.md`, a stray entry at the store root, or a budget breach — as errors).

Exits with an error if any check fails.

```bash
paseka doctor
```

---

## `paseka replay <traceId>`

List domain events for a flight trail replayed from JetStream.

**Arguments:** `traceId` — flight trail to replay.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |

Prints event type, `payload.kind`, and agent id per event. Does not re-execute bees.

```bash
paseka replay trace-abc123
```

---

## `paseka verify <traceId>`

Compare a trail's local event record against what reached the bus.

**Arguments:** `traceId` — flight trail to verify.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--json` | | Emit the comparison as JSON |

Each trail keeps its own record of every domain event the colony published for
it (`.paseka/runs/<traceId>/trail-events.ndjson`), written before the broker
attempt. That record is what the colony decided to do; the stream is what was
broadcast. This command is where the two are compared, reporting events that are
**only local**, **only on the bus**, or **in both**, matched on the identity every
event carries. It exits non-zero when the two records disagree.

```bash
paseka verify trace-abc123
```

It waits until the stream has actually been drained rather than until it goes
quiet. If that read does not finish inside its budget the verdict is
**inconclusive**, not a divergence: an event still in flight would otherwise be
reported as one the broker never took. An inconclusive run exits non-zero too.

With no broker reachable it reports that verification was not possible and exits
non-zero — an unreachable broker is not evidence of divergence, so it never
claims one. Reading a trail needs no broker; only this comparison does.

---

## `paseka cue`

Run colony **Forage Cue** shortcuts from `.paseka/cues/<id>.yaml`. Publishes `signal` or `task` ingress immediately (no confirm). Full authoring, Console, Telegram, honey, and **external timer/webhook** rules: [Forage Cues](cues.md). Cron and GitHub hooks invoke this command on the hive host; Paseka does not listen for HTTP or run a scheduler.

Requires NATS (same as `paseka signal` / `task create`).

### `paseka cue list`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |

Lists cues sorted by id (id, optional standing trail, optional description).

### `paseka cue run`

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `<id>` | | yes | Cue id (filename without `.yaml`) |
| `<text>` | | yes | Operator text (`Text` / `Title` / `Body` in templates) |
| `--trace` | | | Flight trail id (new trail when omitted; standing cues use `standing.trace` and reject a mismatch) |
| `--set` | | | Template override `key=val` (repeatable; unused keys ignored) |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka cue list
paseka cue run feature "OAuth callback returns 500 on refresh"
paseka cue run hotfix "Fix nil deref in token refresh"
paseka cue run feature "Follow-up" --trace trace-abc123
paseka cue run daily-triage "tick $(date -I)"
```

Standing cues seed honey on the first tick and replace remaining with `standing.stipend` on later ticks (`SIGNAL` / `energy.stipend`). The first seed also sets `INSIGHT/trace.title` from the cue description (or cue id) when the trail has no title yet. A killed standing trail refuses the run. A busy standing trail (open ledger task or live AFK on that id) refuses the run without burning stipend.

---

## `paseka skills`

Inspect the colony-owned Agent Skills store at `.paseka/skills/`. The group is a namespace: bare `paseka skills` prints its help and changes nothing. Layout, `SKILL.md` rules, reference syntax, budgets, and the two delivery modes: [Colony skills](skills.md).

The reading verbs (`list`, `show`, `proposals`, `validate`) describe the live repository store or the trails' retained records. `load` is different: it serves a body to a named run from that run's frozen configuration, and it is the runtime route a `command`-mode advertisement points at.

### `paseka skills list`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--json` | | Emit the inventory as JSON on stdout |

Lists every skill in the repository store as a table of **name, state, roles, description, provenance**. The state is `ok`, `invalid` (with the reason from the same rule set `validate` uses), or `disabled` (with the ledger's reason). The roles column is computed from the role configurations on every run: it names every role whose selection resolves to the skill, and a role that lists `*` or a matching pattern is named against every skill it actually receives. Provenance comes from the skill's own `metadata.source` (`proposal`, `nuc`, or `hand`). A store-wide finding is printed after the table as a `store: …` line. Needs no NATS.

`--json` emits the stable machine contract — `store`, a `skills` array (`name`, `state`, optional `reason`, `roles`, `description`, `provenance`), and an `issues` array:

```bash
paseka skills list
paseka skills list --json
```

### `paseka skills proposals [reference...]`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--trail` | | Trail id for bare references, or the trail to list |
| `--json` | | Emit the inventory as JSON on stdout |

Lists every skill proposal the trails hold, one row per proposal: source trail, skill, proposal time, state, and the bundle's verdict. The state is `pending` (no decision), `installed`, `refused` (with the reason; terminal for the exact bundle), `trialled` (with the destination trail), or `missing` when the bundle is gone. The bundle column re-reads the bytes — a `SKILL.md` that fails the rule set, a non-regular entry, or a procedure hash that no longer matches the discovery is reported with its reason and the row is not valid.

Decisions are read from the runtime-owned, machine-local `.paseka/runs/<traceId>/skill-proposals/decisions.ndjson`; the newest line per destination is shown. Nothing is stored in the committed ledger, so deleting a trail deletes its proposals and their decisions. A malformed decision line or an unreadable trail is printed after the table rather than skipped.

A reference is a bare skill name or `<trail>/<skill>`. A bare name that matches more than one trail is refused and names the candidates; `--trail` selects one, and with no reference it filters the listing to that trail. A pattern is refused. `--json` emits `proposals` and `issues` arrays with the same facts, including `valid`, `validation`, and `decisions`:

```bash
paseka skills proposals
paseka skills proposals paseka-release
paseka skills proposals trace-abc123/paseka-release
paseka skills proposals --trail trace-abc123 --json
```

### `paseka skills approve <reference>...`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--trail` | | Trail id for bare references |
| `--into` | | Trial the batch on one trail's pinned configuration instead of the store |
| `--role` | | Role that must resolve the trialled skills (repeatable, required with `--into`) |
| `--force` | | Replace an existing store entry (a disable record is kept) |
| `--dry-run` | | Print the plan without touching the store or the decisions |

Installs one or more proposed skills into the repository store. Each reference is `<skill>` or `<trail>/<skill>`; `--trail` supplies the trail for a bare name, and a bare name that matches more than one trail is refused with every candidate named. A pattern is refused because a reference names one procedure.

The batch is atomic. Every bundle is resolved, hash-verified against its discovery, and validated against the destination name before anything is written, so one invalid, missing, refused, already-installed, or conflicting reference writes none of the good ones. The installed `SKILL.md` and all supporting files pass the same rule set `validate` uses.

Installation writes provenance into the skill's own `metadata` — `source: proposal`, the source `trail`, the proposing `role`, `approved_at`, and the procedure-content `procedure_hash` — preserving every other metadata key and the body. The hash covers the body and supporting files in a stable order and excludes the frontmatter, so writing provenance cannot change it. `paseka doctor` reports a skill whose body or supporting file no longer matches its recorded hash; a hand-authored skill without a hash is not checked.

An existing store entry is refused without `--force`. With `--force` the whole batch still validates before the replacement, and an existing disable record is kept: the skill remains disabled and the command says so. Approval makes the procedure available, not active — it reaches a bee only when that bee's role lists it.

The command appends one `installed` decision to each source trail's `.paseka/runs/<traceId>/skill-proposals/decisions.ndjson` with the destination (`store`), skill, procedure hash, and time. It names every path it wrote in the working tree and states that committing is the Beekeeper's decision: it never writes a commit. `--dry-run` prints the same plan, including the exact decision line it would append, and leaves the store, ledger, and decision files byte-identical.

With `--into <trace>`, the same batch is trialled on that one trail's pinned configuration instead of installed in the store, and `--role` (repeatable) names the roles that must resolve it. The command validates the whole candidate and applies exactly one new configuration revision. The active snapshot, the live store, and the working tree are untouched; each source trail gets one `trialled` decision naming the destination trail, the roles, the procedure hash, and the time, and the proposal stays pending for the store because a trial is evidence, not a store approval. The command refuses a trial without `--role`, a proposal that was already refused, is missing, invalid, or no longer hashes to its discovery, a candidate that fails the shared skill rules or procedure validation, and a trail with another configuration change pending or an execution blocker holding activation. The role-list change and the full refusal reasons: [Colony skills](skills.md) §19.

```bash
paseka skills approve paseka-release
paseka skills approve paseka-release --trail trace-abc123
paseka skills approve trace-abc123/paseka-release trace-abc456/another-skill
paseka skills approve paseka-release --force
paseka skills approve trace-abc123/paseka-release --dry-run
paseka skills approve trace-abc123/paseka-release --into trace-def456 --role builder
```

### `paseka skills reject <reference>`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--trail` | | Trail id for a bare reference |
| `--reason` | `-r` | Why the proposal is refused (optional) |
| `--dry-run` | | Print the decision line and change nothing |

Records a refusal for exactly one proposal. The reference is `<skill>` or `<trail>/<skill>`; `--trail` supplies the trail for a bare name, and a bare name that matches more than one trail is refused with the candidates named. A pattern is refused because a decision names one procedure.

The command appends one `refused` line to the proposing trail's `.paseka/runs/<traceId>/skill-proposals/decisions.ndjson` with the trail, skill, bundle procedure hash, `store` destination, reason, and time, serialized under the trail's proposal-decision lock. It refuses a missing or invalid bundle, a proposal already marked `installed`, and a name the store already holds. A refusal is terminal for that exact bundle: the same bytes cannot be approved or trialled, and rejecting them again reports the existing decision without adding a second line. A re-proposed bundle with a different hash is a new proposal and can still be decided. `--dry-run` prints the exact line it would append and leaves the store, ledger, decision file, and lock untouched. Nothing is committed.

```bash
paseka skills reject paseka-release --reason "not a procedure"
paseka skills reject trace-abc123/paseka-release --trail trace-abc123
paseka skills reject trace-abc123/paseka-release --dry-run
```

### `paseka skills show <name>`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--colony` | `-C` | Colony resolution start directory |
| `--path` | | Print only the resolved `SKILL.md` path |
| `--json` | | Emit the skill as JSON on stdout |

Prints one skill's metadata, its provenance, and its body without the frontmatter. Provenance comes from the skill's own `metadata.source`; a skill with no provenance record is `hand`. The reference must name one procedure: a pattern (`paseka-*`, `*`) is refused because a pattern names a set, and an unknown name is reported by name. An invalid skill is still shown, with its findings under `issues:`.

`--path` prints one line — the absolute `SKILL.md` path — so a script can consume the location without parsing prose. Because `--path` means the path-only mode here, this verb's colony flag is `-C`/`--colony` rather than the group's usual `--path`. Needs no NATS.

```bash
paseka skills show paseka-release
paseka skills show paseka-release --path
paseka skills show paseka-release --json
```

### `paseka skills load <name>`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony root, or a directory inside it |
| `--trace` | | Flight trail id of the run (required) |
| `--agent` | | Agent run id of the run (required) |

Serves one procedure to a run and records that the run opened it. The reference is resolved against the configuration the run was offered — read from the run's recorded configuration reference — not the live store, so a later store edit or configuration application cannot make `load` disagree with what the run was advertised.

On success it prints the absolute `SKILL.md` path, the skill directory, and the body without frontmatter:

```text
path: /repo/.paseka/runs/trace-abc123/config/tree/.paseka/skills/paseka-release/SKILL.md
dir:  /repo/.paseka/runs/trace-abc123/config/tree/.paseka/skills/paseka-release

# Release
```

The directory makes `scripts/`, `references/`, and `assets/` reachable while the path stays out of a `command`-mode advertisement. The command refuses a reference the run's role does not carry — including a pattern — with exit **2** and `skill_not_offered`.

Each successful load appends `{name, contentHash, at}` to `.paseka/runs/<traceId>/<agentId>/skills-used.ndjson`, where `contentHash` is the SHA-256 of the served `SKILL.md` bytes. At finalize the runtime folds the log into `result.json` as the deduplicated `skillsUsed` set, first load winning.

Colony resolution is `-C`, then `PASEKA_COLONY_ROOT`, then the nearest ancestor of the working directory holding both `.paseka/colony.yaml` and the run directory, so a run in a worktree is served by the primary checkout. With no candidate it exits 1 and names the roots tried, the trace, the agent, and the `-C` that fixes it. `load` speaks prose and works in either delivery mode.

```bash
paseka skills load paseka-release --trace trace-abc123 --agent agent-7f2c
```

### `paseka skills validate [reference|pattern|*]`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |

Validates the live repository store with the one rule set the runtime uses. With no argument the whole store is checked; with a reference only the skills it names are checked, plus the store-wide budgets. A pattern that matches nothing is itself a failure. `*` alone is allowed to match an empty store. Needs no NATS.

Exits non-zero on any invalid skill, unmatched reference, or budget breach, so it can guard a commit:

```bash
paseka skills validate
paseka skills validate "paseka-*"
paseka skills validate "*"
```

### `paseka skills disable <name>`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--reason` | `-r` | Why the skill must not be offered (required) |

Neutralises one skill without deleting it. The store entry stays in place, with its history, and the runtime stops offering it. The command writes a disabled record to the committed ledger, `.paseka/skills.index.json`, carrying the time and the reason; a role that still lists the skill is skipped and reported by `doctor` rather than failing the role, because the disable is the Beekeeper's own recorded decision.

`disable` is a reversible flip: `paseka skills enable <name>` removes the record and restores the offer. It needs no preview, but it names the roles whose resolved set changes as it runs — a wildcard or pattern role appears against every skill it actually resolves to. The verb acts on one procedure, so a pattern (`paseka-*`, `*`) is refused. It never commits: the ledger change is left in the working tree for the Beekeeper.

```bash
paseka skills disable paseka-release --reason "release step 2 is wrong"
```

### `paseka skills enable <name>`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |

Clears a skill's disabled record from `.paseka/skills.index.json`, so the next resolution offers it again. It is the exact undo of `disable`: disable then enable leaves no ledger record behind. It names the roles whose resolved set changes and never commits. A pattern is refused; a skill that was not disabled is reported as unchanged.

```bash
paseka skills enable paseka-release
```

### `paseka skills remove <name>`

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--force` | | Remove even while roles still reference the skill |
| `--dry-run` | | Print the plan without touching the store |

Deletes one skill's store entry and its ledger record, leaving no orphan. It refuses while any role still references the skill and names those roles, because deleting it would silently strip a procedure from them; `--force` proceeds anyway and still reports the blast radius. It does not delete a trail's decisions about the skill.

`--dry-run` prints the same plan — the store entry, the disabled record if there is one, the affected roles, and a refusal the real command would make — and leaves the store and ledger byte-identical. The verb acts on one procedure, so a pattern is refused.

A removal that must be shared is a change the Beekeeper commits: `remove` deletes the directory and updates the ledger in the working tree, and never writes a commit.

```bash
paseka skills remove paseka-release             # refuses if a role references it
paseka skills remove paseka-release --dry-run   # prints the plan, changes nothing
paseka skills remove paseka-release --force     # proceeds and names the roles
```

The store mutations read the committed ledger before they write. A **corrupt** ledger — bad JSON, an unknown schema version, or a record without `at`/`reason` — fails the command rather than being replaced, and no store entry is touched. A missing ledger is an empty one. See [Colony skills](skills.md#7-the-committed-ledger) for the record shape.

---

## `paseka signal`

Publish a domain event directly to the NATS bus (manual choreography / testing).

| Flag | Short | Required | Default | Description |
| ---- | ----- | -------- | ------- | ----------- |
| `--type` | | yes | | `SIGNAL`, `INSIGHT`, `MUTATION`, or `VERIFICATION` |
| `--payload` | | yes | | JSON object (include `kind` for task lifecycle events) |
| `--trace` | | | auto | Flight trail id |
| `--agent` | | | `cli` | Agent id on the event envelope |
| `--path` | `-C` | | | Colony resolution start directory |

```bash
# Plan tasks (scout output shape)
paseka signal --type INSIGHT --trace trace-1 \
  --payload '{"kind":"task.plan","tasks":[{"taskId":"task-1","title":"Add endpoint","bee":"builder"}]}'

# Mark task ready for the reactor
paseka signal --type SIGNAL --trace trace-1 \
  --payload '{"kind":"task.ready","taskId":"task-1","bee":"builder"}'
```

Event contracts: [task ledger](../reference/task-ledger.md), `.paseka/prompts/_partials/emit-howto.md` and type-scoped emit partials.

---

## `paseka event`

Validate and publish bus events with machine-readable feedback. This is the intended agent publish path.

By default, `emit` publishes to JetStream immediately. With **`--defer`**, the event is validated and appended to a per-run pending queue (`.paseka/runs/<traceId>/<agentId>/pending.ndjson`); runtime flushes FIFO on **successful** AFK or interactive session completion. Failed or cancelled runs leave pending on disk for inspect / manual flush. **`--defer` requires an existing run directory** for the event's `traceId` and `agentId` — missing run dir fails closed. End-of-session flush resolves home NATS settings from disk even when the session handle only stored the colony root (so a configured bus is not silently skipped).

Trail comb artifacts ([014](../specs/014-artifacts-protocol.md)) use runtime scan flush on success and do **not** depend on this buffer. See [015](../specs/015-deferred-event-emit.md) for the general deferred-emit contract.

**Live-only kinds** (CLI rejects `--defer`): `system.kill`, `energy.add`, `energy.consume`, `energy.stipend`, `energy.paused`, `energy.resumed`, `session.invite`, `beekeeper.ready`, `task.status`. The two observations are also excluded from direct dispatch and auto-invite matching, so receiving one never wakes a Bee.

**Task-plan dependencies** are validated on the emit path whenever a ledger snapshot is available — for both a live publish and `--defer` — before the event is accepted or queued. An empty entry, an unknown task id, a self dependency, or a cycle fails with `dependency_validation_failed`; the details name the offending task and dependency and list the trace's existing task ids. A sibling declared by the same `task.plan` counts as known. The reducer remains tolerant, so replaying an older trail still folds. An already-locked trail is repaired with [`paseka task repair`](#paseka-task-repair), not by editing ledger files.

### `paseka event emit`

| Flag | Short | Required | Default | Description |
| ---- | ----- | -------- | ------- | ----------- |
| `--stdin` | | yes | | Read one JSON event object from stdin |
| `--defer` | | | `false` | Queue for flush on successful run/session completion instead of publishing now |
| `--agent` | | | `agent` | Default agent id when omitted from JSON |
| `--path` | `-C` | | | Colony resolution start directory |

```bash
paseka event emit --stdin <<'EOF'
{"traceId":"trace-1","agentId":"agent-1","type":"VERIFICATION","payload":{"kind":"verification.success","summary":"All requirements met"}}
EOF
```

End-of-run handoff (deferred until successful exit):

```bash
paseka event emit --defer --stdin <<'EOF'
{"traceId":"trace-1","agentId":"agent-1","type":"INSIGHT","payload":{"kind":"task.plan","tasks":[{"taskId":"task-1","title":"Add endpoint","bee":"builder"}]}}
EOF
```

Live success response:

```json
{"ok":true,"traceId":"trace-1","type":"VERIFICATION","kind":"verification.success","subject":"paseka.events.VERIFICATION.verification.success","eventLogPath":"/path/to/.paseka/runs/trace-1/agent-1/events.ndjson"}
```

Deferred success response:

```json
{"ok":true,"deferred":true,"traceId":"trace-1","type":"INSIGHT","kind":"task.plan","pendingPath":"/path/to/.paseka/runs/trace-1/agent-1/pending.ndjson"}
```

Validation failure:

```json
{"ok":false,"error":"schema_validation_failed","details":[{"path":"payload.summary","message":"required"}]}
```

Defer denied (live-only kind):

```json
{"ok":false,"error":"defer_denied","details":[{"path":"payload.kind","message":"kind \"session.invite\" cannot be deferred; use live emit"}]}
```

### `paseka event validate`

Same stdin input as `emit`, but validates only and does not publish.

```bash
paseka event validate --stdin <<'EOF'
{"traceId":"trace-1","type":"INSIGHT","payload":{"kind":"task.plan","tasks":[{"taskId":"task-1","title":"Add endpoint"}]}}
EOF
```

### `paseka event pending`

Show deferred event count and kinds for a run (does not read raw `pending.ndjson` by hand).

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--agent` | | yes | Agent run id |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka event pending --trace trace-1 --agent agent-1
```

### `paseka event flush`

Publish pending events FIFO, or discard without publishing. Uses the same flush path as runtime on successful completion. Mid-flush publish errors stop at the first failure; already-published events stay on the bus and remaining items stay queued for retry.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--agent` | | yes | Agent run id |
| `--discard` | | | Clear pending queue without publishing |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka event flush --trace trace-1 --agent agent-1
paseka event flush --trace trace-1 --agent agent-1 --discard
```

---

## `paseka inspect`

Filesystem projections for flight trails and runs (no NATS).

### `paseka inspect usage`

Show recorded LLM token usage from the same run projection the Queen Console uses.

**One trail or one run.** With `--trace` the command prints the trail aggregate from `result.json` projections. Mirrors Queen Console trace/run usage fields (`inputTokens`, `outputTokens`, cache read/write). Only Cursor AFK runs report usage today; others print `usage: (none)`. With `--agent`, if the run stored a native **`providerSessionId`**, it is printed as `providerSessionId:` (Cursor stream-json `session_id`, Cursor HITL `create-chat` UUID, OpenCode HITL `ses_*`, or Pi session id).

**Colony report.** Without `--trace` the command prints the colony report for a date range, built by the same reader as `GET /api/usage` (`internal/runs`), so the page is never the only way to read the numbers. The range defaults to the **last 30 days ending now** and the zone defaults to the **host's local zone**; the text form always states the resolved range and zone, so neither default is silent. `--since` is inclusive and `--until` is exclusive, both read as local midnights in the chosen IANA zone. A record lands on the day of its **start** time, entirely: a run crossing midnight is not split. The range is capped at 366 days.

The text report carries the resolved range and zone, the observed range's filter set when there is one, the observation time, the retained-record start when known, coverage (executions, how many reported usage, distinct trails), the period component totals with recorded cost and its own reporting count, one row per day with components and counts, the period ranking for the requested axis with each key's share, the excluded-undated count when non-zero, and the report's warnings. `--group-by` chooses that axis: `adapter` (the default), `model`, `bee`, or `purpose`. An adapter's implementation version appears beside its name and a model's recorded alias beside its id; a missing adapter, model, Bee, or purpose is an explicit `unknown` key rather than an excluded execution. Any other value is refused, and the flag applies only without `--trace`. A day with no executions, a day whose executions reported nothing (`unmeasured`), and a day with an execution still in flight (`incomplete`) read differently. `--json` prints exactly the document `GET /api/usage` returns for the same query — same fields, same zero-filled days, same echoed zone and filter set — so a script can check the page against its source.

**Filters.** `--adapter`, `--model`, `--bee`, and `--purpose` restrict the records the report is built from, before aggregation. Each may be repeated: values on one axis are alternatives (`--adapter opencode --adapter cursor`) and the four axes combine (`--adapter opencode --purpose work`). A filter matches the same key the report groups by, so `--model unknown` selects the legacy group and `--adapter opencode` selects every implementation of that adapter. The filter never moves the range, the day boundaries, or the echoed zone: a filtered report covers exactly the same days, and every section — days, totals, axes, top trails, and coverage — counts only the matching records. The text form prints the applied set as `Filters: adapter=opencode; purpose=work`, and a filter that matches nothing is an empty zero-filled report rather than an error.

An unknown zone, an unparsable date, a reversed or empty range, and a range longer than 366 days exit non-zero with the reason and print no report.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | | Flight trail id; omit for the colony range report |
| `--agent` | | | Agent id (single run; requires `--trace`) |
| `--since` | | | First day of the range, `YYYY-MM-DD` (default: 30 days before today) |
| `--until` | | | Day after the last day of the range, `YYYY-MM-DD` (default: now) |
| `--timezone` | | | IANA zone for the day boundaries (default: the host's) |
| `--adapter` | | | Restrict to an adapter name; repeat for several |
| `--model` | | | Restrict to a resolved model id; repeat for several |
| `--bee` | | | Restrict to a Bee role; repeat for several |
| `--purpose` | | | Restrict to an execution purpose (`work`, `closing`, `analysis`); repeat for several |
| `--group-by` | | | Axis ranked in the period breakdown: `adapter` (default), `model`, `bee`, or `purpose` |
| `--json` | | | Print the report exactly as `GET /api/usage` returns it, all four axes included |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka inspect usage --trace trace-1
paseka inspect usage --trace trace-1 --agent agent-abc
paseka inspect usage                                  # last 30 days, host zone
paseka inspect usage --since 2026-10-01 --until 2026-11-01 --timezone Europe/Berlin
paseka inspect usage --since 2026-10-01 --json | jq '.period.tokens'
paseka inspect usage --since 2026-10-01 --group-by model
paseka inspect usage --since 2026-10-01 --adapter opencode --adapter cursor
paseka inspect usage --since 2026-10-01 --purpose work --bee builder --json
```

### `paseka inspect conditions`

Project one trail's durable subscription-condition decisions from `.paseka/runs/<traceId>/conditions/`. The read merges the compact `index.ndjson` with each evaluation's `decision.json`, falls back to the index when an evaluation record is missing or corrupt, and also reads evaluation records the index does not list. It works from disk without NATS and does not require the runtime to be alive. The same projection feeds `paseka inspect metrics`, the Queen Console trail view through `GET /api/traces/<traceId>/conditions`, and every trace export, so the shell and the Console cannot disagree about a verdict, exit status, or reason.

The human form prints the observation time, evaluation counts (`run`, `skip`, `error`, and `other`), duration total/average/max, coverage, an explicit `pattern` when every evaluation skipped or every evaluation errored, and one detailed block per decision: evaluation id and time, verdict and exit code, timeout/signal/truncation flags, event identity, Bee and rule index, command and hash, configuration ref/revision, workspace, applied `on_error`, stdout/stderr tails, and the execution error. Diagnostics follow the decisions.

`--json` prints one `ConditionDecisions` document:

- `schemaVersion`, `traceId`, `observedAt`;
- `summary` — `total`, `run`, `skip`, `error`, `other`, `durationMs`, `averageDurationMs`, `minDurationMs`, `maxDurationMs`, and `pattern` (`all-skip` or `all-error` when every evaluation reached that verdict);
- `decisions` — each full `ConditionDecision` record (the fields listed above, including `stdoutTail`, `stderrTail`, `timedOut`, `signaled`, `signal`, `truncated`, `onError`, and `error`);
- `coverage` — `complete`, `partial`, `unavailable`, or `absent`;
- `warnings` — `{group: "conditions", kind, detail}` entries.

A missing decision record, a corrupt index line, a decision missing from the index, or a decision that disagrees with the index produces a warning and leaves the valid decisions readable; the command still exits zero. A trail with no condition store is ordinary and reads as `coverage: absent` with no decisions.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--json` | | | Print the full projection document |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka inspect conditions --trace trace-1
paseka inspect conditions --trace trace-1 --json | jq '.decisions[] | select(.verdict == "skip")'
```

### `paseka inspect metrics`

Project one flight trail from its retained disk evidence — no NATS. The output is a versioned `TrailMetrics` object (`schemaVersion: 1`) covering cue origin and ingresses, the entry task class, fork lineage and configuration versions, work state/stage/revision/completion, the initial honey budget and spend, tokens, run and task counts (executions, retries, verification failures, gate rejections), `byPurpose` work/closing/analysis splits, review and feedback counts, subscription-condition evaluation totals and durations, active/wall time, and explicit coverage and warnings.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--json` | | | Print the projection as JSON (the same object `--write` persists) |
| `--write` | | | Persist the projection to `.paseka/runs/<traceId>/metrics.json` |
| `--path` | `-C` | | Colony resolution start directory |

Without `--json` it prints a short table: class, cue origin and ingress attribution counts, lineage and configuration, work state plus the derived `stage` (`work`, `closing`, `gate`, `delivered`) and revision, completion identity, pending/honey-pause admission, honey budget/spent by reason, tokens, run outcomes, the purpose buckets, subscription-condition totals, per-task rework rows, review/feedback counts, durations, coverage, and warnings.

The `conditions` block is the aggregate of the same projection `paseka inspect conditions` prints. It counts evaluations and the `run`/`skip`/`error` verdicts, sums their recorded durations, reports the average and maximum, and names a constant pattern: `all-skip` means every evaluation declined its reaction, and `all-error` means every evaluation failed. A predicate that always skips or always errors is therefore measurable as a pattern rather than invisible because it produced no run. The `--json` form carries the same values under `conditions` and reports `coverage.conditions` as `complete`, `partial`, `unavailable`, or `absent`; damaged records add `[conditions/…]` warnings without failing the projection.

Reading and writing are separate from completion. A default read changes no files and publishes nothing; `--write` persists the same projection the invocation printed and does **not** declare work completed — only the runtime's work-completion checkpoint certifies a completion snapshot, and it writes its own immutable copy under `.paseka/runs/<traceId>/completions/<completionId>/`. A missing trail is an error; a readable partial or legacy trail returns observed values with coverage and warnings instead of claiming exact zeros. Missing historical seed evidence reads as an unknown budget rather than today's defaults, and root aggregates stay total observed activity while `byPurpose.work` is the completion baseline.

```bash
paseka inspect metrics --trace trace-1
paseka inspect metrics --trace trace-1 --json
paseka inspect metrics --trace trace-1 --write
```

These fields, and the run-records they read, are described in [task ledger](../reference/task-ledger.md#work-revision-and-completion-workrevision-workcompletion) and [event contracts](../reference/event-contracts.md#work-completion-milestone).

---

## `paseka energy`

Manage per-trace honey reserve (`energyToken`). `paseka energy show` prints `budget:` (seed) and `remaining:`. After a post-seed top-up it also prints `added:` and remaining / allocated (`energyBudget + energyAdded`). Unseeded traces print remaining without a `/ 0` denominator. Admission is printed beside the reserve: `paused:` (always), `reason:` when an episode is open, and `pending:` for the deferred dispatches waiting behind it. Low-energy in Queen Console is remaining vs seed — see [Task ledger](../reference/task-ledger.md) § Honey reserve.

### `paseka energy show`

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--path` | `-C` | | Colony resolution start directory |

### `paseka energy add`

Inject honey into a trace (`SIGNAL` / `energy.add`). When `paseka run` is active, the command publishes only and the reactor projects the ledger update (avoids double-counting). When the reactor is stopped, the CLI applies the event locally after publish so `energy show` reflects the top-up immediately.

Deferred task and direct dispatches resume in creation order when the reactor is running, and the trail closes its pause episode with one `SIGNAL` / `energy.resumed`. A standing `energy.stipend` never drains this queue: it supersedes the previous tick's energy-deferred work as `skipped`/`abandoned` — see [Task ledger](../reference/task-ledger.md) § Honey reserve.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--amount` | | yes | Positive number of tokens to add |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka energy show --trace trace-1
paseka energy add --trace trace-1 --amount 5
```

---

## `paseka kill`

Hard-kill a trace (`SIGNAL` / `system.kill`). Cancels non-terminal tasks, stops new AFK dispatch, and cancels in-flight adapter processes for that `traceId`. Does not stop interactive sessions — use `paseka session stop` for those.

When `paseka run` is active, the command publishes and waits for the ledger projection. When the reactor is stopped, the CLI applies the event locally after publish.

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | yes | Flight trail id |
| `--reason` | | | Optional summary recorded on cancelled tasks |
| `--path` | `-C` | | Colony resolution start directory |

```bash
paseka kill --trace trace-1
paseka kill --trace trace-1 --reason "dispute avalanche"
```

---

## `paseka colony`

Colony configuration projections (filesystem only — no NATS).

### `paseka colony topology`

Print the colony EDA topology as a Mermaid `flowchart` derived from `.paseka/bees/*.yaml` and `.paseka/colony.yaml` `auto_invites`. Emits the same Mermaid string as Queen Console `GET /api/colony/topology` for the same colony root. Useful for docs, PRs, and offline inspection when `paseka run` is stopped.

A subscription whose rule declares a `condition` is still drawn, but as a dotted `-.->` edge labelled `conditional`, with a legend that says the condition may skip the reaction at runtime. The structured projection carries `conditional: true` plus the rule index, command hash, and workspace under `condition`; it never carries the command text, which may contain a secret.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--path` | `-C` | Colony resolution start directory |
| `--out` | | Write Mermaid to file instead of stdout |

```bash
paseka colony topology
paseka colony topology --out docs/colony-topology.mmd
paseka colony topology -C /path/to/repo
```

See [specs/007-colony-eda-topology.md](../specs/007-colony-eda-topology.md) for graph semantics (subscribe/publish/invite edges, implicit `task.ready`, intent annotations).

---

## `paseka nuc`

Export and import portable **Nuc** packs (bee YAML + prompts) between Colonies. Full format and conflict policy: [nuc](nuc.md).

### `paseka nuc export`

| Flag | Short | Default | Description |
| ---- | ----- | ------- | ----------- |
| `--output` | `-o` | stdout | Write nuc file; prints path when set |
| `--bees` | | all roles | Comma-separated bee roles to export |
| `--name` | | colony slug | `metadata.name` in the nuc file |
| `--description` | | | Optional `metadata.description` |
| `--path` | `-C` | cwd | Colony resolution start directory |

```bash
paseka nuc export -o minimal.nuc.yaml
paseka nuc export --bees scout,builder -o scout-builder.nuc.yaml
```

### `paseka nuc import <file|url|->`

| Flag | Default | Description |
| ---- | ------- | ----------- |
| `--force` | off | Overwrite existing bee and prompt files |
| `--dry-run` | off | Show import plan without writing |
| `--verbose` / `-v` | off | List created, skipped, and overwritten paths |
| `--path` / `-C` | cwd | Colony resolution start directory |

Default conflict policy is **skip** (same as `paseka init` for existing files). Use `--force` to replace whole files. No field-level merge — use git to review imports.

```bash
paseka nuc import ./minimal.nuc.yaml
paseka nuc import https://example.com/nucs/dev.nuc.yaml --dry-run -v
paseka nuc import ./dev.nuc.yaml --force
```

---

## `paseka gate`

Human Gateway surfaces outside Queen Console. MVP: Telegram only.

### `paseka gate telegram`

Long-poll Telegram Bot API for one colony: push notifications, `/status` `/energy` `/task` `/invites` `/help`, optional `commands.custom` `emit: signal` slash commands, invite and proposal buttons. Separate process from `paseka run`. Requires machine-local `~/.config/paseka/<slug>/telegram.yaml` and NATS.

| Flag | Short | Default | Description |
| ---- | ----- | ------- | ----------- |
| `--path` | `-C` | cwd | Directory inside the git repository |

```bash
paseka gate telegram
paseka gate telegram -C /path/to/repo
```

Setup, allowlist, and command reference: [Telegram gateway](telegram-gateway.md). Design: [specs/010-telegram-human-gateway.md](../specs/010-telegram-human-gateway.md).

---

## `paseka invite`

Manage Human Gateway requests for interactive beekeeper sessions.

### `paseka invite list`

Lists pending invites by default. Use `--trace` and `--status` to filter.
Known statuses are `pending`, `accepted`, `completed`, `incomplete`,
`cancelled`, and `deferred`.

### `paseka invite record`

Seeds a pending invite in machine-local state without publishing to NATS.
Pass `--trace`, `--bee`, and `--body`, or provide a `session.invite` payload
with `--stdin`. Optional fields include `--intent`, `--invite-id`, and
`--artifact-ref`.

### `paseka invite accept <inviteId>`

Publishes `beekeeper.ready`, consumes one honey, and starts an interactive
session on the invite's Flight Trail. The session starts detached unless
`--attach` is set. If honey is exhausted, add it with
`paseka energy add --trace <traceId> --amount 1` and retry.

### `paseka invite reject <inviteId>`

Cancels a pending invite. Add `--defer` to preserve it as deferred instead.

```bash
paseka invite list --trace trace-1
paseka invite record --trace trace-1 --bee drone --intent grilling --body "Review the feature"
paseka invite accept <inviteId> --attach
paseka invite reject <inviteId> --defer
```

Automatic invite creation is configured with `auto_invites` in
`.paseka/colony.yaml`; lifecycle and routing are described in
[Bee routing](../reference/bee-routing.md).

---

## `paseka console`

Start the local Queen Console web UI (embedded SPA + JSON API). See the
[Queen Console operator guide](queen-console.md) for its tabs, runtime
dependencies, reviews, Git operations, and troubleshooting.

| Flag | Short | Required | Default | Description |
| ---- | ----- | -------- | ------- | ----------- |
| `--addr` | | | `127.0.0.1:8787` | Listen address (keep on localhost unless you understand the exposure risk) |
| `--path` | `-C` | | | Colony resolution start directory |

```bash
paseka console
paseka console --addr 127.0.0.1:8787
```

Open the printed URL in a browser. Queen Console does not enforce authentication yet.

---

## `paseka proposal`

Human-in-the-loop actions for code proposals (`MUTATION` with `kind: code.proposal.isolated`, `code.proposal.root`, or legacy alias `code.proposal`).

### `paseka proposal list`

List what `proposal approve|reject|discard` can act on right now: every task in
`waiting_review` that carries a review gate (`review: required`, or a `final`
merge gate). The queue is Queen Console's **Reviews** projection, read through
the same code (`internal/console.ListReviewQueue`), so the CLI and the Console
cannot disagree about membership or order.

```text
TRACE/TASK              PHASE  REVIEW    TITLE
trace-1/_review         merge  final     Merge the live-bees work
trace-1/task-cfg-1      work   required  Update colony config
```

`TRACE/TASK` is `<traceId>/<taskId>` — the exact pair the decision verbs take,
so a row is copied verbatim into `--trace` and `--task`. Rows sort by last task
activity, newest first. An empty queue prints `No reviews waiting.`

| Flag | Short | Required | Default | Description |
| ---- | ----- | -------- | ------- | ----------- |
| `--trace` | | | | Narrow the queue to one flight trail id |
| `--json` | | | off | Print the queue as a JSON array of the shared review item (`traceId`, `taskId`, `title`, `phase`, `review`, `bee`, `delivery`, `updatedAt`, …); empty prints `[]` |
| `--path` | `-C` | | | Colony resolution start directory |

```bash
paseka proposal list
paseka proposal list --trace trace-1
paseka proposal list --json
```

**Scope.** Like Console Reviews, the command scans the 30 most recently active
trails (`hiveview.TaskBoardTraceLimit`) and nothing older. A gate on an older
trail does not appear, with or without `--trace` — `--trace` narrows the rows
the projection returned, it does not widen the window. Inspect such a trail
directly with `paseka task show --trace <id>`.

The command is read-only: it publishes no event and writes no ledger entry. It
reads the ledger the same way `paseka task list` does, so it works from the
filesystem projection when NATS is not configured.

### `paseka proposal approve`

Approve a review-gated task. Isolated **final** gates either merge locally or publish a pull request, depending on colony `defaults.delivery` (see [pull-request delivery](pull-request-delivery.md)). Root approve is always an ack.

| Task context | `local_merge` (default) | `pull_request` |
| ------------ | ----------------------- | -------------- |
| Isolated final gate (`review: final` / `_review`) | Merge worktree + `task.completed` | Push head + forge upsert; gate stays `waiting_review` until the host reports merged |
| Root soft gate (`proposalWorkspace: root`, `review: required`) | **No** merge (R1 ack) | Same — never a PR |
| Isolated `review: required` mid-task | No merge unless final | No publish unless final |

For **isolated** final gates, preview the accumulated worktree diff in Queen Console Reviews first (`paseka console`). Root approve advances the ledger only — beekeeper commits `.paseka/` / `docs/` changes on colony root manually.

| Flag | Short | Required | Default | Description |
| ---- | ----- | -------- | ------- | ----------- |
| `--trace` | | yes | | Flight trail id |
| `--task` | | yes | | Review task id (e.g. `task-1`, `_review`, or a `review: final` task) |
| `--summary` | | | `approved by human` | `VERIFICATION/task.completed` completion note (not `INSIGHT/trace.summary`) |
| `--merge-message` | | | | Merge commit **subject** for isolated final gate under `local_merge` (optional HITL body). **Error** when `defaults.delivery` is `pull_request` |
| `--pr-title` | | | | Pull request title overlay (`pull_request` delivery) |
| `--pr-body` | | | | Pull request body overlay (`pull_request` delivery) |
| `--draft` | | | off | Open the pull request as a draft |
| `--run-hooks` | | | off | Run git hooks on the worktree-branch push (default skips `--no-verify` + `HUSKY=0`) |
| `--path` | `-C` | | | Colony resolution start directory |

### `paseka proposal reject`

Reject a review-gated task — publishes human `INSIGHT` / `human.feedback` with `verdict: negative`. Tasks with `review: required` return to `ready` for another AFK pass when `paseka run` is active. On a **final merge gate**, unstructured `--feedback` is abandon-style (no rework). `--comments-file` writes the comb packet and, on `review: final`, also plans a rework task for the last isolated-proposal Bee.

| Flag | Short | Required | Default | Description |
| ---- | ----- | -------- | ------- | ----------- |
| `--trace` | | yes | | Flight trail id |
| `--task` | | yes | | Task id |
| `--feedback` | | | `Please revise the proposal.` | Short summary for the bee (also used as overall summary with `--comments-file`) |
| `--comments-file` | | | | Path to a Markdown file copied into `.paseka/runs/<traceId>/artifacts/review-comments.md` before publishing feedback and `artifact.written`. On `review: final`, also plans rework (same as Console Request changes) |
| `--path` | `-C` | | | Colony resolution start directory |

```bash
# Isolated final gate, local_merge — may print merge commit SHA
paseka proposal approve --trace trace-1 --task _review --summary "LGTM, merged"
# Isolated final gate, pull_request
paseka proposal approve --trace trace-1 --task _review --pr-title "Live bees" --pr-body "## Why\n…"
# Root soft ack — no merge commit line
paseka proposal approve --trace trace-1 --task task-cfg-1 --summary "Config changes acknowledged"
paseka proposal reject --trace trace-1 --task task-1 --feedback "Use the existing auth middleware"
# Attach a pre-written review packet (line comments authored offline or exported elsewhere)
paseka proposal reject --trace trace-1 --task task-1 --comments-file ./my-review.md --feedback "See line notes in comb"
```

### `paseka proposal discard`

Close a review-gated task without merging and without asking for rework — the deliberate "not doing this" outcome, analogous to closing a pull request. The task leaves the review queue in a terminal `cancelled` state: no worktree merge, no pull-request publish, no `human.feedback`, and no rework task. The worktree is left in place, so a discarded result can still be revived.

| Flag | Short | Required | Default | Description |
| ---- | ----- | -------- | ------- | ----------- |
| `--trace` | | yes | | Flight trail id |
| `--task` | | yes | | Task id |
| `--reason` | | | `discarded by human` | Why the result is being discarded (recorded as the task summary) |
| `--path` | `-C` | | | Colony resolution start directory |

```bash
paseka proposal discard --trace trace-1 --task _review --reason "Superseded by the rewrite"
```

---

## `paseka trail`

Inspect flight trails, manage their captured configuration, and run experimental
forks. `trail list`, `trail show`, and the `trail config` group read the same
trail collection as Queen Console; `trail fork` creates an experiment with its
own pinned configuration. Every subcommand takes `--path`/`-C` and `--json`.

```text
paseka trail list [--forks] [--source <traceId>] [--limit N] [--json]
paseka trail show <traceId> [--json]
paseka trail config capture <traceId> [--expected-revision N] [--json]
paseka trail config apply <traceId> (--from-colony | --snapshot <ConfigRef> | --set bee.<role>.<param>=<value>...)
                      [--reason <text>] [--expected-revision N] [--request-id <id>] [--dry-run] [--json]
paseka trail config show <traceId> [--json]
paseka trail config cancel <traceId> [changeId] [--reason <text>] [--json]
paseka trail fork --source <traceId> (--delta <proposal-patch> | --no-delta)
                  [--task <taskId>] [--source-run <agentId>] [--base <sha>]
                  [--honey N] [--title <text>] [--request-id <id>] [--dry-run] [--json]
paseka trail fork pending [--all] [--json]
paseka trail fork approve <requestId> [--reason <text>] [--json]
paseka trail fork reject <requestId> [--reason <text>] [--json]
paseka trail fork cancel <requestId> [--reason <text>] [--json]
paseka trail drop <traceId> [--reason <text>] [--dry-run] [--json]
```

### `paseka trail list`

List runnable trails with their binding and lineage: trace, admission state,
active `ConfigRef`, revision, policy, source trail (`FORK OF`), run count, last
activity, and title.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--forks` | | List only experimental forks; dropped records stay listed |
| `--source` | | List forks of one source trail (implies `--forks`) |
| `--limit` | | Maximum rows to print (0 = all) |
| `--json` | | Print `{trails, pendingForkRequests}` |
| `--path` | `-C` | Colony resolution start directory |

Pending fork requests are not trails and do not appear as rows. When any exist,
the command prints how many and points at `trail fork pending`.
`--json` includes them under `pendingForkRequests`.

### `paseka trail show <traceId>`

Show one trail's admission state, retained origin, active configuration, and lineage, then the full binding (policy, revision, initial/active `ConfigRef`, config directory, and any pending change with its blockers), the fork record (source task and attempt, source configuration, base, delta, workspace, branch, budget, state), the change history, and a `missing evidence` list.

The `origin:` line reads the trail's durable `.paseka/runs/<traceId>/origin.json`, not its tasks: a cue-created trail reads `cue cue=<id> invocation=<cueinv-…>`, and other trails read `manual`, `fork sourceTrace=<id>`, `other`, or `unknown` for a trail that predates the record or was admitted without one. A cue added later shows up in `paseka inspect metrics` ingress counts; it never replaces the origin. `--json` carries the same record.

A trail with configuration but no runnable history still answers from its manifest and says so; a trail with neither is an error.

### `paseka trail config capture <traceId>`

Capture the current colony configuration as revision 1 of a trail that predates
configuration capture. The trail must still be at revision 0, so the command
establishes a binding for **future** work without claiming a snapshot for runs
that already happened.

| Flag | Description |
| ---- | ----------- |
| `--expected-revision` | Revision the trail must have before capture (default 0) |
| `--json` | Print the resulting manifest |
| `--path` | Colony resolution start directory |

### `paseka trail config apply <traceId>`

Preview and apply one new configuration revision to an ordinary trail. Choose
exactly one source:

- `--from-colony` — capture the colony's current definitions, selected profile,
  and local contributions.
- `--snapshot <ConfigRef>` — reactivate a complete version this trail already
  retains, including a previous one for rollback.
- `--set bee.<role>.<param>=<value>` — derive a candidate from the active
  version with validated behavioural overrides (repeatable; never identity,
  transport, credentials, budget, or delivery policy).

| Flag | Description |
| ---- | ----------- |
| `--reason` | Operator reason recorded in the change history |
| `--expected-revision` | Fail if the active revision differs; when omitted the CLI reads and submits the current revision |
| `--request-id` | Idempotency identity for retried deliveries |
| `--dry-run` | Validate and preview without writing anything |
| `--json` | Print the full result |
| `--path` | Colony resolution start directory |

The preview reports old and new `ConfigRef`, remaining unstarted work, effective
and shadowed differences, and any blocking execution scope. Outcomes are
`applied` (boundary was already safe), `pending` (recorded with its blockers and
activated when they drain), `unchanged` (the selected content is already active;
no new revision), or `rejected` (policy, validation, or a stale expected
revision). A rejected outcome is a non-zero CLI error.

A dry run performs the same validation and preview without durable changes: it
creates no configuration directory, retains no snapshot, writes no history, and
leaves no lock file behind. While an action is pending, the running Reactor
stops admitting new work; a new independent direct reaction is recorded as
pending dispatch work and resumes when the action is activated or cancelled, and
ready tasks resume when the boundary clears.

Applying configuration never edits application code, resets task state, creates
a worktree, replenishes honey, launches an agent, or retries a task. A pinned
experimental trail refuses the action outright.

### `paseka trail config show <traceId>`

Show policy, revision, initial and active `ConfigRef`, the configuration
directory, any pending change with its blockers, and the append-only change
history (revision, outcome, source, actor, old/new refs, expected revision,
requested and applied times). A trail with no binding is an error.

### `paseka trail config cancel <traceId> [changeId]`

Cancel a pending configuration change without touching the active version. The
optional `changeId` must match the pending action when given; cancellation
records the actor and reason. It cannot undo a transition that already applied —
use `apply --snapshot` to roll forward again instead.

| Flag | Description |
| ---- | ----------- |
| `--reason` | Operator reason recorded in history |
| `--json` | Print the resulting manifest |
| `--path` | Colony resolution start directory |

### `paseka trail fork`

Preview and create an experimental fork of an existing trail. Choose exactly one
of `--delta <proposal-patch>` (apply a recorded proposal patch, named by archive
ref or agent id, to the source snapshot) or `--no-delta` (a control arm using the
source configuration).

| Flag | Description |
| ---- | ----------- |
| `--source` | Source trail id (required) |
| `--task` | Source task id; defaults to the single unambiguous root task |
| `--source-run` | Source agent run selecting one recorded attempt when several are eligible |
| `--base` | Explicit code base commit; recorded as an override and removes the equal-base guarantee |
| `--honey` | Initial honey reserve; defaults to the colony energy ceiling |
| `--title` | Fork trail title |
| `--request-id` | Idempotency identity recorded in lineage |
| `--dry-run` | Validate and preview without durable changes or agent launch |
| `--json` | Print the machine-readable plan |
| `--path` | Colony resolution start directory |

The preview names the selected source task and attempt, source configuration and
revision, task digest, base, delta (raw, effective, and shadowed differences),
policy, workspace, branch, budget, and comparison limitations. Creation is an
operator action: it proceeds in the same invocation unless `--dry-run` is set,
and it refuses an ambiguous root task, a dependency-bearing or final-review
task, a dirty or unrecorded source base, or missing source evidence.

The selected attempt — `--source-run`, or the single unambiguous attempt — is
recorded in the request and lineage, and approval uses that recorded attempt even
if the source later gains a retry. If creation fails after the request identity
exists, the error names it so the same identity can be retried with
`--request-id`; a retry finishes an interrupted publication instead of minting a
second fork.

### `paseka trail fork pending`

List requests that still need attention: those awaiting a decision and forks whose
creation has not finished (`creating`, including interrupted or failed creations
with their last error). Each row shows request id, state, sender trail/agent,
source trail and task, recorded attempt, delta form, budget, validation status,
title, and expiry.

| Flag | Description |
| ---- | ----------- |
| `--all` | Include decided, expired, refused, and cancelled requests |
| `--json` | Print the request records |
| `--path` | Colony resolution start directory |

Pending requests hold no trail, snapshot, worktree, honey, or task plan. They
are quota-bound and expire, and `--json` prints an empty list rather than `null`.
A `creating` request has started on-disk creation; its fork is not dispatchable
until recovery publishes the initial task and records it `runnable`.

### `paseka trail fork approve|reject|cancel <requestId>`

- `approve` advances a pending request and performs the on-disk creation:
  source and candidate snapshots, worktree and branch, lineage, honey reserve,
  task plan, and ready signal. It is idempotent, uses the attempt recorded when
  the request was submitted, and refuses approval once required source evidence
  is gone. A duplicate approval that arrives while the first creation is still
  running waits for it and returns the recorded outcome.
- `reject` records refusal and creates nothing.
- `cancel` records cancellation of a pending request and creates nothing.

All three take `--reason` and `--json`. The same actions reach the runtime as
`SIGNAL/trail.fork.approve|reject|cancel`, which are admitted only from the
reserved operator sender; an ordinary bee cannot decide its own request.

### `paseka trail drop <traceId>`

Stop an experimental fork and remove its execution resources while keeping its
evidence:

1. **Stop first.** Drop records the trace kill and waits for the task ledger to
   report it. In-flight dispatch is cancelled and no further work is admitted.
   If the stop cannot be recorded (no task ledger, or a failed publish), drop
   fails and removes nothing.
2. **Then remove execution resources.** The fork's worktree is removed, pruned
   from Git, unregistered from the machine-local state, and its branch deleted.
3. **Keep the record.** Configuration snapshots, fork lineage, attempt
   ownership, task and run records, and the comb stay under
   `.paseka/runs/<traceId>/`. `trail show` and `paseka export --include config`
   keep answering after the worktree is gone, and after the source trail is
   deleted with `paseka purge --trace <source> --runs`.

Dropping is idempotent: a second call reports `already dropped` and finishes any
leftover cleanup without needing a live ledger. A dropped fork can never dispatch
again, even if its ledger kill state is later reset. Ordinary (non-fork) trail
deletion uses `paseka purge`; `trail drop` refuses a trail without fork lineage.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--reason` | | Operator reason retained on the dropped lineage |
| `--dry-run` | | Report the stop and the worktree/branch that would be removed |
| `--json` | | Print machine-readable result |
| `--path` | `-C` | Colony resolution start directory |

---

## `paseka export`

Write a self-contained report for one flight trail to the current working directory. The file includes trace overview, tasks, condition decisions, runs (oldest first), and the full event timeline (oldest first). Use `--format html` (default) for a styled HTML page, or `--format md` for Markdown suitable for agent chats. Use `--include` to add optional analysis slices (usage, durations, committed config snapshots, agent logs, provider conversations, per-run offered and used skills) without changing the renderer.

Pass the flight trail id as a positional argument, matching `paseka replay <traceId>`. `--trace` is kept as an alternative; passing both is fine when they match, and passing two different ids is an error.

```text
paseka export <traceId> [--format html|md] [--include ...] [-C <dir>]
paseka export --trace <traceId> [--format html|md] [--include ...] [-C <dir>]
```

| Flag | Short | Required | Description |
| ---- | ----- | -------- | ----------- |
| `--trace` | | no | Flight trail id (alternative to the positional argument) |
| `--format` | | | Export renderer: `html` (default) or `md` |
| `--include` | | | Optional payload slices: `usage`, `durations`, `bees`, `colony`, `cues`, `artifacts`, `agent-logs`, `transcript`, `reasoning`, `patches`, `config`, `skills` (repeatable or comma-separated) |
| `--path` | `-C` | | Colony resolution start directory |

**Output file:** `paseka-export-<slug>-<traceId>.html` or `.md` (extension matches `--format`) in the current working directory.

**HTML** styling matches Queen Console (dark theme, JetBrains Mono from CDN with system fallbacks). Run and event summaries are rendered as Markdown inside the page; raw events are expandable JSON.

**Markdown** keeps run and event summaries as-is (no HTML conversion) and puts each raw event in a fenced `json` code block.

**Condition decisions** are always part of the report, in both formats. The section is the same read-only projection `paseka inspect conditions` prints: coverage, the run/skip/error counts and durations, an `all-skip` or `all-error` pattern, and one block per decision with the Bee, rule index, event identity, verdict, exit status, duration, timeout/signal/truncation flags, command and hash, configuration ref and revision, workspace, applied `on_error`, and the script's stdout/stderr reason tail. Diagnostics for damaged records follow the decisions, and a trail with no condition store says so explicitly rather than presenting an empty section. The export reads the decision store from disk, so an audit does not depend on the machine that made the decisions or on NATS.

**`--include` slices** (independent of `--format`):

| Token | Adds to export |
| ----- | -------------- |
| `usage` | Trace usage aggregate (when present) and per-run token lines from `result.json` |
| `durations` | Wall-clock duration per finished run (`FinishedAt - StartedAt`) |
| `bees` | Committed `.paseka/bees/<role>.yaml` for bees on this trail (no `*.local.yaml`) |
| `colony` | Raw `.paseka/colony.yaml` (or a short note when missing) |
| `cues` | All committed `.paseka/cues/*.yaml` in the colony |
| `artifacts` | Trail comb files under `.paseka/runs/<traceId>/artifacts/` (inline bodies; skips hidden/temp files; omits binary/oversize with a note) |
| `agent-logs` | Per-run **Agent log** — the **tool-call projection** over the run's **provider transcript**, resolved through the adapter by `providerSessionId` with the tool-call preset (tool input only; tool output is never materialized). Cursor reads `~/.cursor/projects/.../agent-transcripts/<uuid>/<uuid>.jsonl` in place; Pi reads the run-local `<runDir>/pi-sessions/*.jsonl`, choosing the file whose session header id matches `providerSessionId` and otherwise the newest file; OpenCode reads its 1.x storage tree or 2.x provider export/API behind the `opencode` proxy. The table keeps its shipped 200-rune argument summary and 100-row cap, and a cut table is marked `truncated`. Missing id (`no providerSessionId`), unsupported adapter (`unsupported`), missing transcript (`store not found`), parse error, resolve error, or timeout omits the section with one of those reasons; export still succeeds. Obvious secrets in tool arguments are replaced with `<redacted>` before caps. |
| `transcript` | Per-run **Conversation** — the **dialogue projection** over the same provider transcript, requested with the dialogue preset (text only). User and assistant turns appear in provider order, each tool call collapses to one line with its name and status, reasoning and system turns stay out, and tool input/output never appear. Text is capped at 8 000 runes per part; a capped part is marked `truncated` so the output reads as a prefix, not the whole turn. Missing id, unsupported adapter, missing store, parse error, resolve error, or timeout omits the section with one of the stable reasons (`no providerSessionId`, `unsupported`, `store not found`, `parse error`, `resolve error`, `timeout`) and the export still succeeds. Independent of `agent-logs`. Obvious secrets in text (authorization/bearer headers, well-known token prefixes, private-key blocks, secret-looking `KEY=value` assignments) are replaced with `<redacted>` before caps, so a secret cut by a cap is never emitted in part. |
| `reasoning` | The same per-run **Conversation** section with **thinking blocks**: the dialogue request asks for text and reasoning through the dialogue-with-reasoning preset. A bare `reasoning` implies `transcript`, and spelling both is equivalent and produces one section. Reasoning is capped at 16 000 runes per part and shares the shared redaction path with text; a capped reasoning block is marked `truncated`. System turns and tool payloads stay out. Cursor records no reasoning parts, so a Cursor session renders an ordinary dialogue with no blocks and no omission; providers whose readers record thinking show it here. Independent of `agent-logs` and `transcript`. |
| `patches` | Proposal patches under `.paseka/runs/<traceId>/proposals/` — one record per proposal attempt, with run identity, bee, AFK/HITL mode, proposal kind, workspace, base SHA, summary, size, capture time, and publication state. Bodies are inlined within per-patch and aggregate budgets; oversized, unsuitable-for-text, or unreadable entries keep their metadata and ref and say why. Filesystem-only: no broker is required, and a trail without a proposals directory reads as an empty slice. |
| `config` | The trail's retained configuration versions: policy, revision, initial/active `ConfigRef`, and each snapshot's files. Committed procedure files are inlined; private inputs (home-scoped adapter recipes and skills, and gitignored `*.local.yaml` overlays) are listed by path with `omitted: private configuration input is not exported`, and an **Export omissions** section repeats every gap. Oversized, binary, missing, or corrupt entries say why instead of disappearing. Filesystem-only: no broker is required. |
| `skills` | Two sections, both resolved from the run's own pinned configuration snapshot rather than the trail's current one. **Skills offered** lists, per run, the procedures that run was offered, with the name, description, and frozen `SKILL.md` path; a run that was offered nothing says `none` explicitly, and a run whose snapshot is missing, corrupt, or absent says why. **Skills used** lists, per run, the union of transcript evidence and the run's `skills-used.ndjson` load records, deduplicated by name with the first load winning. A tool call whose arguments name a file under the run's frozen skill directory — its `SKILL.md`, a `scripts/` entry, or a `references/`/`assets/` file — attributes that skill; the reading is lossless and separate from the Agent log's summarized arguments. Each used skill carries the evidence that attributed it and the body read from the frozen copy, with an omission reason when the body is unreadable. A command-mode run attributes from its load record even when its adapter has no transcript capability. A run whose usage cannot be determined says why (`no providerSessionId`, `unsupported`, `store not found`, …) rather than showing an empty set, because absence of evidence is not absence of use. Runs are isolated: one run's evidence never attributes another run's copy. A later store edit or removal does not change an existing export. Filesystem-only: no broker is required. |

Default export omits configuration contents. A `config` export carries the
trail's own retained copies, so it still works after the worktree is pruned or
the source trail is deleted; private inputs are never inlined.

A proposal patch is the diff the collector returned when a run finished, not a strict per-run delta, not a workspace backup, and not proof of the code a Guard approved. Earlier edits inside a changed file can be included, untracked files and changes committed during the run can be omitted, and applying a patch to its `baseSha` is not guaranteed to reconstruct the workspace. An export with omitted bodies is a history report, not a complete portable archive — a local `ref` does not make an omitted body available offline.

Data is read from `.paseka/runs/` (same as Queen Console). Task and energy fields prefer JetStream KV when NATS is configured; otherwise filesystem projections are used.

```bash
paseka export trace-abc123
paseka export trace-abc123 --format md
paseka export trace-abc123 --include usage,durations
paseka export trace-abc123 --include bees --include colony --format md
paseka export trace-abc123 --include artifacts --format md
paseka export trace-abc123 --include agent-logs --format md
paseka export trace-abc123 --include transcript --format md
paseka export trace-abc123 --include reasoning --format md
paseka export trace-abc123 --include patches --format md
paseka export trace-abc123 --include skills --format md
paseka export trace-abc123 -C /path/to/repo
paseka export --trace trace-abc123
```

---

## `paseka purge`

Remove ephemeral colony artifacts. Without `--yes`, shows a plan and asks for confirmation.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--runs` | | Remove `.paseka/runs/` trace directories |
| `--worktrees` | | Remove `.paseka/worktrees/` and associated git worktrees |
| `--cache` | | Remove `.paseka/cache/` |
| `--state` | | Reset `~/.config/paseka/<slug>/state.json` worktree registry |
| `--bus` | | Remove JetStream task-ledger KV, stream events, and object-store artifacts for `--trace` (requires NATS) |
| `--trace` | | Flight trail id; also scopes `--runs`, `--worktrees`, and `--state` to that trail (required with `--bus`) |
| `--reseed-energy` | | After `--bus` purge, seed honey to colony `defaults.energy_budget` (requires `--bus` and `--trace`) |
| `--all` | | Purge runs, worktrees, cache, and state (does **not** include `--bus`) |
| `--yes` | `-y` | Skip confirmation prompt |
| `--path` | `-C` | Colony resolution start directory |

At least one target flag (`--runs`, `--worktrees`, `--cache`, `--state`, `--all`, or `--bus`) is required.

**Whole-trail deletion:** with `--trace`, `--runs` removes only `.paseka/runs/<traceId>/`, `--worktrees` removes only that trail's checkout, and `--state` unregisters only that trail. Other trails are untouched, so deleting a fork's source needs no cross-trail update. Without `--trace` those targets remove every trace directory.

**`--bus` behavior:** Deletes the task-ledger KV entry for the trace (tasks, energy reserve), domain events for that `traceId` from the JetStream event stream, and trace-scoped object-store artifacts (`<traceId>-*.diff`). Requires a configured `nats.url` and `--trace`. Not included in `--all` — pass `--bus` explicitly when resetting bus state.

**Stop the reactor first:** Stop `paseka run` before `purge --bus` so the reactor is not reading or writing task-ledger KV while keys and stream messages are deleted. Running bus purge against an active reactor can cause races and stale in-memory state.

**`--reseed-energy`:** Operator hygiene for retrying work on a fixed trace — after a successful `--bus` purge, seeds the trace honey reserve (`budget` and `remaining`) to the colony `defaults.energy_budget` (same source as reactor first seed). Works with the reactor stopped; verify with `paseka energy show --trace <id>`. Not an eval harness command.

**Standing checkpoints:** `purge --runs` removes `.paseka/runs/<traceId>/`, including the trail comb. On a Standing Trail that directory is procedure memory (`checkpoint.json` and journals). Do not purge the standing `traceId` unless you intend to wipe skip lists; keep durable facts in git.

**Proposal patches ride on run retention.** The proposal store lives at `.paseka/runs/<traceId>/proposals/`, so `purge --runs` and `prune --runs` remove it with the trail — there is no separate cleanup command and no individual-patch TTL. `purge --bus` deliberately leaves the bytes and their last-known publication state on disk, because removing bus state must not destroy the code record. An active Standing Trail can therefore accumulate proposal records until it is explicitly cleaned.

```bash
paseka purge --runs --yes
paseka purge --all

# Reset bus state and reseed honey for a fixed trace (retry after failed run)
paseka purge --bus --trace my-trace --reseed-energy --yes

# Eval case reset (filesystem + bus for one fixed trace)
paseka purge --runs --worktrees --state --bus --trace eval-01-add-function --yes
```

---

## `paseka version`

Print the build stamp of the running binary: which release it is, which commit it was built from, whether that commit was a clean tree, and which Go toolchain compiled it. Answers outside a colony, so it works when the checkout is the thing that is broken.

```bash
paseka version
paseka version --json
```

```text
paseka 0.6.0+67730c4
  commit:  67730c4da70fbd912a575fe614e5e248c402fdf0
  built:   2026-10-01T05:43:51Z (commit date)
  channel: release
  go:      go1.25.1
```

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--json` | | Emit the stamp as JSON on stdout (machine contract) |

**What the fields mean:**

- `version` — the release tag without its `v`, or **`dev`** for any build no tag names. A build from `main`, a `goreleaser --snapshot`, and a `go install …@main` all report `dev`; the commit behind it is what identifies them.
- `commit` — full sha, printed unabbreviated because an abbreviated one does not paste into `git show`.
- `built` — the **commit** date, not the moment of the build, so two builds of one commit compare equal.
- `channel` — `release` only for a build off a version tag; anything else reads `development build (not a tagged release)`.
- `.dirty` in the version line — the tree carried uncommitted work, so the commit is a starting point rather than a claim about what shipped.

`paseka --version` prints the same one line as cobra's built-in flag.

**Where the stamp comes from:** a release build gets it from `-ldflags -X` ([architecture overview](../architecture/overview.md) § Build stamp); every other build reads it from the VCS data the Go toolchain embeds on its own, so `go build` in a worktree still names its commit with no flags at all. A binary built outside a module — a Docker context without `.git` — reports a bare `dev`, which is the honest answer for a build that cannot know.

Queen Console serves the same stamp at `GET /api/version` and shows it in the side menu's foot, where the version itself links to this build's commit on GitHub. `paseka console` also prints it in its startup banner, under the listening URL:

```text
Queen Console 🐝 listening at http://127.0.0.1:8787
  Build: dev+67730c4.dirty (development build)
```

The channel is spelled out because that is the question a banner answers: `dev+67730c4.dirty` reads as a name until the words beside it say it is not a release.

---

## `paseka prune`

Remove worktrees and run data **older than a retention period** (default 14 days). Without `--yes`, shows a plan and asks for confirmation.

| Flag | Short | Description |
| ---- | ----- | ----------- |
| `--older-than` | | Retention period: `14d`, `2w`, or any Go duration such as `336h` (default `14d`) |
| `--runs` | | Prune `.paseka/runs/` trace directories last used before the cutoff |
| `--worktrees` | | Prune `.paseka/worktrees/` and associated git worktrees last used before the cutoff |
| `--bus` | | Also remove JetStream task-ledger KV, stream events, and artifacts for correlatable traces (requires NATS) |
| `--all` | | Prune runs and worktrees (does **not** include `--bus`) |
| `--yes` | `-y` | Skip confirmation prompt |
| `--path` | `-C` | Colony resolution start directory |

When neither `--runs` nor `--worktrees` is given (and `--bus` is not the only target), both are pruned. `--bus` is never implied by `--all` — pass it explicitly.

**Age is last activity, not creation time:** a trace is eligible when its newest filesystem activity predates the cutoff. A worktree is protected when a run for the same trace was active recently or when it has **uncommitted changes**. When `--bus` is set, the newest task-ledger `updatedAt` overrides stale file mtimes, so a trace whose files have been idle but whose tasks were touched recently is kept.

**`--bus` correlation:** prune lists task-ledger KV traces and removes the ones that are stale, including ledger-only traces with no filesystem directory left. A ledger entry with no task timestamps cannot be correlated and is skipped. Requires a configured `nats.url`.

**Standing checkpoints:** `prune --runs` removes `.paseka/runs/<traceId>/`, including the trail comb. Do not prune a standing `traceId` unless you intend to wipe skip lists; keep durable facts in git.

**Proposal patches ride on run retention.** `prune --runs` removes the trail's proposal store with the rest of `.paseka/runs/<traceId>/`; there is no per-patch age target, and an active Standing Trail retains its full proposal history until the whole trail is pruned.

```bash
# Remove runs and worktrees idle for more than 14 days
paseka prune

# Reclaim run logs but keep worktrees for 30 days
paseka prune --runs --older-than 30d

# Age-aware filesystem and bus cleanup in a scheduled job
paseka prune --all --bus --older-than 2w --yes
```

---

## Troubleshooting

| Symptom | Check | Action |
| ------- | ----- | ------ |
| `paseka run` cannot connect | `paseka doctor`; inspect `PASEKA_NATS_URL` | Start local NATS with `docker compose up -d` or fix machine-local `nats.url` |
| Runtime appears stale or stopped | `paseka status --check` | Start or restart `paseka run` |
| Task stays planned | `paseka task show`; inspect dependencies and honey | Complete dependencies, add honey, then `task start` |
| Task failed or is stuck running | `paseka task show`, run logs | Fix the cause, then `paseka task retry` |
| Review is waiting | `paseka status`, `paseka task show` | Use Queen Console or `proposal approve\|reject` |
| Publish PR fails | `paseka doctor`; origin; home `forge.command` | See [pull-request delivery](pull-request-delivery.md) troubleshooting |
| Invite cannot start | `paseka invite list`, `energy show` | Ensure NATS is reachable and at least one honey remains |
| Deferred events do not appear | `paseka event pending` | Start NATS and run `paseka event flush` |
| Console has filesystem data but no live updates | `paseka status --check` | Start the reactor and verify NATS |
| Homelab shows the wrong colony | compare `colony_root` and mounted path | Fix the container bind mount and machine-local config |

Use `status` for a read-only operational snapshot and `doctor` for active NATS,
JetStream, and colony-wiring diagnostics. Stop `paseka run` before destructive
`paseka purge --bus` maintenance so the reactor cannot project events while
state is being reset.

---

## Typical workflows

### First-time setup

```bash
paseka init                    # Cursor adapter (default)
paseka init --adapter pi       # Pi adapter
paseka init --adapter opencode # OpenCode adapter (detects V1 or V2)
paseka init --adapter opencodev2 # OpenCode pinned to V2
agent login                    # or export CURSOR_API_KEY (cursor init)
docker compose up -d           # local NATS + JetStream
paseka doctor
```

### One-shot scout → builder (no reactor)

```bash
TRACE=$(paseka bee run scout --body "Plan user settings page" | awk '/trace:/ {print $2}')
paseka bee run builder --trace "$TRACE" --body "Implement settings form"
```

### Choreographed run with reactor

```bash
paseka run &                   # background reactor
paseka task create --title "Add health check" --body "Implement /healthz" --bee builder --autorun
paseka task list --trace <printed-trace>
paseka replay <printed-trace>
```

### Manual plan + start

```bash
paseka run &                   # background reactor
paseka signal --type INSIGHT --trace trace-1 \
  --payload '{"kind":"task.plan","tasks":[{"taskId":"task-1","title":"Add health check","bee":"builder"}]}'
paseka task start --trace trace-1
paseka task list --trace trace-1
paseka replay trace-1
```

### Interactive design session

```bash
paseka bee chat scout "Let's design the notification system"
paseka session list
paseka session resume <sessionId>   # finished Cursor/OpenCode HITL
paseka session stop <sessionId>
```

### Feature ideation (soft path)

Manual Phase 0 flow for raw ideas → spec → task ledger. See [specs/005-feature-ideation-flow.md](../specs/005-feature-ideation-flow.md).

Ideation `SIGNAL` kinds (`feature.requested`, `feature.classified`, `spec.ready`) are **colony choreography contracts** — field shapes are defined in the ideation spec and bee emit partials, not enforced by `internal/protocol`. Platform HITL kinds (`session.invite`, `beekeeper.ready`) are documented in [specs/006-human-gateway-invites.md](../specs/006-human-gateway-invites.md).

```bash
TRACE=trace-$(date +%s)
paseka signal --type SIGNAL --trace "$TRACE" \
  --payload '{"kind":"feature.requested","title":"…","body":"…"}'
paseka bee run scout --intent intake --trace "$TRACE" \
  --body "Intake the feature.requested on this trail"
# With paseka run up and default auto_invites: invite list shows pending grilling invite
paseka invite accept <inviteId>
# Or manual path before accept:
# paseka bee chat drone --intent grilling --trace "$TRACE" "Grill: …"
# After grilling writes docs/specs/… and emits spec.ready:
paseka bee chat drone --intent breakdown --trace "$TRACE" "Break down docs/specs/…"
```

### Session invites (Human Gateway)

```bash
paseka invite list [--trace <id>] [--status pending|accepted|completed|incomplete]
paseka invite record --trace "$TRACE" --bee drone --intent grilling --body "Grill: …"
paseka invite accept <inviteId>          # detached session; costs 1 honey; attach with session attach
paseka invite accept <inviteId> --attach # attach terminal immediately
paseka invite reject <inviteId>
paseka invite reject <inviteId> --defer  # mark deferred
```

Accept consumes **1 honey** from the trace reserve. If exhausted, invite stays `pending` — run `paseka energy add --trace "$TRACE" --amount 1` (or more) and retry. Ad-hoc `bee chat` does not consume honey.

Invite statuses: `pending`, `accepted`, `completed`, `incomplete`, `cancelled`, `deferred`. Accepted invites become `completed` when a bus event matches the invite's persisted `done_when` contract (optional file-at-`ref` check); `incomplete` when the session ends without a valid artifact.

Seed offline with `invite record`, or configure **`auto_invites`** in `.paseka/colony.yaml` so `paseka run` auto-publishes when a matching bus event arrives. With empty `auto_invites`, no auto-invite runs. Accept publishes `beekeeper.ready` and starts an interactive session on the **same** `traceId`.

See [specs/006-human-gateway-invites.md](../specs/006-human-gateway-invites.md) and [bee routing](../reference/bee-routing.md) §7–8.

---

## Related documentation

| Doc | Topic |
| --- | ----- |
| [Brief](../idea/brief.md) | Product vision, EDA, NATS role |
| [architecture overview](../architecture/overview.md) | Colony layout, adapters, runs IPC |
| [prompt templates](prompt-templates.md) | Prompt template resolution |
| [task ledger](../reference/task-ledger.md) | Task lifecycle events on the bus |
| [Pull-request delivery](pull-request-delivery.md) | `defaults.delivery`, forge script, `proposal approve` PR flags |
| [interactive sessions](interactive-sessions.md) | `bee chat`, sessions, Ghostty |
| [Telegram gateway](telegram-gateway.md) | Setup and run `paseka gate telegram` |
| [specs/005-feature-ideation-flow.md](../specs/005-feature-ideation-flow.md) | Feature ideation soft path (intake → grill → breakdown) |
| [specs/006-human-gateway-invites.md](../specs/006-human-gateway-invites.md) | Session invites, auto_invites, done_when |
| [specs/010-telegram-human-gateway.md](../specs/010-telegram-human-gateway.md) | Telegram Human Gateway design |
