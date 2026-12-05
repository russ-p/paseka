# Bee role config (`.paseka/bees/<role>.yaml`)

A **bee** is a named role bound to an adapter, prompt template, and optional routing / completion rules. Each file under `.paseka/bees/` defines one role.

Implementation: [`internal/colony/bee.go`](../../internal/colony/bee.go) (`Bee` struct, `LoadBee`), plus [`command.go`](../../internal/colony/command.go), [`params.go`](../../internal/colony/params.go), [`routing.go`](../../internal/colony/routing.go), [`run_summary.go`](../../internal/colony/run_summary.go), [`completion.go`](../../internal/colony/completion.go), [`bee_validate.go`](../../internal/colony/bee_validate.go).

Related: [bee routing](../reference/bee-routing.md) (`subscribes` / `publishes`), [prompt templates](prompt-templates.md), [architecture overview](../architecture/overview.md) (adapters, colony layout), [pull-request delivery](pull-request-delivery.md) (`pr.body`; forge is not an adapter).

---

## 1. Files and loading

```
.paseka/bees/
├── scout.yaml
├── builder.yaml
├── guard.yaml
└── builder.local.yaml   # optional, gitignored overlay
```

| Path | Purpose |
| ---- | ------- |
| `.paseka/bees/<role>.yaml` | Canonical role definition (committed) |
| `.paseka/bees/<role>.local.yaml` | Machine-local overlay; `prompt_template` and `system_template` applied at resolve time |

`paseka` loads committed bees via `colony.LoadBee(colonyRoot, role)` / `LoadAllBees` (files on disk). Dispatch, doctor, status topology, reactor, and Console use the **effective** bee after a config profile is applied (see [colony layout](colony-layout.md)):

1. Role must be non-empty and must not contain `/` or `..`.
2. Base file is `.paseka/bees/<role>.yaml` (filename stem = role when `role:` is omitted).
3. Event rules, `run_summary`, and adapter requirements are validated at load time.
4. If `<role>.local.yaml` exists, its `prompt_template` and `system_template` override the base at resolve time (see [prompt templates](prompt-templates.md)). Profiles do **not** overlay prompts, routing, `command:`, or `post_exec` — `*.local.yaml` stays prompt-only. A `skills` key in `<role>.local.yaml` is a load error naming the file and the key: the skill gate is committed, and a profile is the supported per-machine override.

Trail export `--include bees` and Nuc pack the committed YAML files, not the overlayed view.

`*.local.yaml` files are listed in `.paseka/.gitignore` and are skipped by `LoadAllBees`.

---

## 2. Schema

Go type (`internal/colony/bee.go`):

```go
type Bee struct {
    Role               string
    Adapter            string
    PromptTemplate     string
    SystemTemplate     string
    Sector             string
    Worktree           bool
    Intents            []string
    DefaultIntent      string
    Skills             SkillSelection
    Command            Command
    PostExec           Command
    Checks             *Checks
    Params             map[string]any
    Subscribes         []SubscriptionRule
    Publishes          []PublicationRule
    CompletionContract CompletionContract
    RunSummary         RunSummaryPolicy
}
```

### Field reference

| YAML field | Required | Meaning |
| ---------- | -------- | ------- |
| `role` | recommended | Role name. If empty, defaults to the filename stem (`builder.yaml` → `builder`). |
| `adapter` | no | `cursor` (default), `pi`, `claude`, `opencode`, `opencodev1`, `opencodev2`, or `script`. Unknown names fail load. A process `--profile` with global `adapter:` **replaces** this for LLM bees that have no `command:`. |
| `prompt_template` | usually | Path relative to `.paseka/prompts/`. User/task turn. Optional for `adapter: script` (no colony default applied when omitted). |
| `system_template` | no | Path relative to `.paseka/prompts/`. Role / standing instructions injected by the adapter (see [prompt templates](prompt-templates.md)). |
| `sector` | no | Default sector name from `colony.yaml` `sectors`. Task `sector` wins when set. |
| `worktree` | no | When `true`, adapter cwd is under `.paseka/worktrees/<traceId>/` (plus sector path if any). |
| `intents` | no | Explicit intent vocabulary for this bee. When omitted, runtime discovers intents from `_partials/<role>-intent-*.md` prompt partials. |
| `default_intent` | no | Default intent when the caller omits `--intent` or passes an unknown value. When omitted, `general` is used if present in the vocabulary; otherwise the first discovered intent. |
| `skills` | no | Presence-aware list of skill references this role may use: a bare name, a `*` pattern, or `*`. **Absent** inherits `defaults.skills`; `skills: []` opts out explicitly; a non-empty list is the whole set and replaces the colony default. A missing reference, an unmatched non-`*` pattern, an invalid skill, or more than 32 resolved skills fails the run and `doctor`. See [colony skills](skills.md). |
| `params` | no | Adapter flag map (`model`, `yolo`, `plan`, `reasoning`, …). Mutually exclusive with `command`: a bee that sets `command` may only carry params that equal the adapter defaults; any non-default param fails load. |
| `command` | script: **yes** | Full agent argv (string or YAML list). Replaces `params`-based flag mapping. |
| `post_exec` | no | Hook after AFK `bee run` and interactive `bee chat`. Failures are logged; they do not fail the bee run. |
| `checks` | no | Runtime-owned mechanical gate for AFK proposals: `command`, optional `timeout` (default `10m`), optional `rejection_cap` (default `2`, `0` = no cap). A failure fails the run with reason `checks_failed`, suppresses the proposal, and emits a platform-authored `verification.failed` that drives builder rework. See §6. |
| `subscribes` | no | Event → dispatch rules. Empty = backward-compatible allow any `task.ready`. A rule may set `purpose: analysis` on a direct `SIGNAL/trail.work.completed` subscription to start a same-trail analysis run, and an optional `condition` block filters a direct reaction. See [bee routing](../reference/bee-routing.md) and §12. |
| `publishes` | no | Advisory expected outputs; undeclared domain publishes warn only (MVP). |
| `completion_contract` | no | Hard post-run event requirements; violation fails the run. |
| `run_summary` | no | `auto` (default) \| `required` \| `disabled` — controls `INSIGHT/run.summary` synthesis/enforcement. |

---

## 3. Example

```yaml
# .paseka/bees/builder.yaml
role: builder
adapter: cursor
sector: frontend
params:
  model: composer-2.5
  yolo: true
# Optional: override adapter flag mapping (docker-compose style).
# command: agent -p --yolo --workspace $WORKSPACE $PROMPT
prompt_template: builder.md   # relative to .paseka/prompts/
worktree: true                  # run inside .paseka/worktrees/<traceId>/
subscribes:
  - type: SIGNAL
    kind: task.ready
    dispatch: task
publishes:
  - type: MUTATION
    kind: code.proposal.isolated
```

Guard with a completion contract:

```yaml
# .paseka/bees/guard.yaml
role: guard
adapter: cursor
prompt_template: guard.md
params:
  model: composer-2.5
  yolo: true
worktree: true
subscribes:
  - type: MUTATION
    kind: code.proposal.isolated
    dispatch: direct
publishes:
  - type: VERIFICATION
    kind: verification.success
  - type: VERIFICATION
    kind: verification.failed
completion_contract:
  required:
    - type: VERIFICATION
      kind_one_of:
        - verification.success
        - verification.failed
      count: 1
```

Hivewright and main-guard (root proposal path):

```yaml
# .paseka/bees/hivewright.yaml
role: hivewright
adapter: cursor
worktree: false
publishes:
  - type: MUTATION
    kind: code.proposal.root

# .paseka/bees/main-guard.yaml
role: main-guard
adapter: cursor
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

---

## 4. Adapters

`ResolveAdapter()` defaults empty `adapter` to `cursor`. Allowed values: `cursor`, `pi`, `claude`, `opencode`, `opencodev1`, `opencodev2`, `script`.

| Adapter | Notes |
| ------- | ----- |
| `cursor` | Cursor Agent CLI (`agent`). Params map to CLI flags unless `command` is set. With `system_template`, runtime merges system + task into the positional prompt (`$PROMPT`); Pi/Claude use separate append-system flags instead; OpenCode also merges into one message. |
| `pi` | Pi CLI (`pi`). Params: `model`, `reasoning`, `plan`, `binary` (no `yolo` equivalent; `paseka doctor` warns when set). A `vendor/model[:suffix]` model is split at the first `/` into `--provider <vendor> --model <rest>`; the rest keeps inner slashes and colon suffixes. Output mode is runtime-owned (`--mode json`; `text` only under `bee run --raw`). Reports token `usage` on AFK `result.json` (`--mode json` events, else the run-scoped session file) and on interactive `session.json`. |
| `claude` | Claude Code CLI; same params plumbing as other LLM adapters. |
| `opencode` | OpenCode version proxy. Detects the installed major with `opencode --version` and delegates to the `opencodev1` or `opencodev2` implementation, while still reporting itself as `opencode` in trails and Console. Params: `model`, `yolo` → `--auto` (V1 and V2 AFK), `reasoning` (V1 `--variant`; V2 folds it into `provider/model#variant`), `plan` → `--agent plan`, `binary`, and `options` for version pinning. Output format is runtime-owned (`run --format json`; `default` only under `bee run --raw`). Auth via `opencode auth login` / env. |
| `opencodev1` | Frozen OpenCode 1 line. Same behavior as the pre-split adapter: AFK `opencode run --dir <workspace> --format json`; HITL pre-creates a session through a throwaway `opencode serve` + `POST /session`, launches the TUI with `--session` plus a loopback control server, and reports usage from `GET /session/<id>` (source `opencode.server-json`). Pinning skips detection. |
| `opencodev2` | OpenCode 2 line. AFK `opencode run` scoped by process cwd (no `--dir`), with the reasoning variant on the model as `provider/model#variant`; usage comes from the session record (source `opencode.v2-session-record`) when the stream emits no token event. HITL runs against a Paseka-managed `opencode serve`: Paseka creates the session with a caller-supplied id over `/api/session`, then launches the TUI with only `--server`, `--session`, `--prompt`, and `--auto`. Pinning skips detection. |
| `script` | **Requires** `command`. AFK-only (`bee run`); `bee chat` is LLM-only. `params` ignored. `prompt_template` optional. |

The three OpenCode names share one machine-local file, `~/.config/paseka/<slug>/adapters/opencode.yaml`. `opencode` stays version-agnostic; `opencodev1` / `opencodev2` pin a major and prefer `v1_binary` / `v2_binary`. Install the major you need with `npm install -g opencode-ai@1` or `npm install -g opencode-ai@2`; with both installed, point `v1_binary` and `v2_binary` at the two executables. Detection is fail-closed: an unreadable `--version` is an error, not a fallback to V1 flags. See [adapter launch resolution](../reference/adapter-launch-resolution.md#opencode-version-proxy) for the full resolution and caching rules, and [interactive sessions](interactive-sessions.md#10-opencode-adapter-interactive) for the V2 session lifecycle.

Adapter drivers and flag mapping live in [architecture overview](../architecture/overview.md) §1. Machine-local credentials stay in `~/.config/paseka/<slug>/adapters/*.yaml`.

Script bee example:

```yaml
# .paseka/bees/oracle-guard.yaml
role: oracle-guard
adapter: script
command: ./scripts/oracle-guard.sh
run_summary: disabled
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

Script process env (in addition to `command` variable substitution): `PASEKA_TRACE_ID`, `PASEKA_AGENT_ID`, `PASEKA_TASK_ID`, `PASEKA_WORKSPACE`, `PASEKA_COLONY_ROOT`, `PASEKA_RUN_DIR`, `PASEKA_BEE`, `PASEKA_EVENT_LOG`, `PASEKA_RESULT_FILE`, `PASEKA_PROMPT_FILE`, and `PASEKA_SKILLS` when the role resolves at least one skill. Domain events still go through `paseka event emit --stdin`.

`PASEKA_SKILLS` is the resolved skill set as data: a JSON array of `{"name", "description", "path"}` objects, one per skill, where `path` is the absolute location of the frozen `SKILL.md`. It is the same set the system-prompt advertisement describes, and it is present in both `path` and `command` delivery modes, so a script never needs `paseka skills load`. The variable is absent when the set is empty, and a script that ignores it behaves exactly as before. JSON keeps a path containing spaces in one value, so parse it rather than word-splitting it:

```sh
printf '%s' "$PASEKA_SKILLS" | jq -r '.[] | "\(.name)\t\(.path)"'
```

---

## 5. `params`

Mapped by `LayerFromBee` (`internal/colony/params.go`). Defaults: `yolo: true`.

| Key | Type | Used by |
| --- | ---- | ------- |
| `model` | string | cursor, pi, claude, opencode — alias key from `colony.yaml` `model_aliases` or a full id: `vendor/model[:suffix]`, or a bare id with no vendor |
| `yolo` | bool | cursor (`--trust --force`); claude (`bypassPermissions`); opencode AFK (`--auto`); pi has no equivalent (doctor warns) |
| `plan` | bool | cursor (`--plan`); pi (`--plan`); claude (`plan`); opencode (`--agent plan`). Wins over `yolo`: the read-only plan mode drops trust/force. |
| `binary` | string | override CLI binary name |
| `options` | map | adapter-specific settings with no shared semantic key. OpenCode family: `version` (`auto` \| `1` \| `2`), `v1_binary`, `v2_binary`, `detect_timeout` (for example `10s`). Bee values win over the machine-local `adapters/opencode.yaml` defaults; other adapters ignore unknown keys. |
| `reasoning` | string | `low` \| `medium` \| `high` \| `passthrough` — pi (`--thinking`); opencode (`--variant` on V1, folded into `provider/model#variant` on V2); cursor and claude have no mapping (doctor warns) |
| `env` | map | declared pass-through environment for the child and its `post_exec` hook. Values are literals or host references (`GITHUB_TOKEN: $HOST_GITHUB_TOKEN`). The declared keys are redacted in adapter logs. |
| `env_mode` | string | `strict` opts into denying undeclared environment: the child keeps only process essentials (`PATH`, `HOME`, locale, `PASEKA_*`), declared `env`, and the injected credential. Default inherits the whole parent environment. |
| `timeout` | duration | **AFK only**, opt-in. Bounds the run (e.g. `90s`, `5m`), measured from launch: a timeout is enforced as SIGTERM, then SIGKILL after a short grace, and the run reports `cancelled` with reason `timeout` on `status.json` so a post-mortem can tell slow from stuck. Absent means unbounded (the default). Compatible with `command`: it is process control, not an adapter flag. Interactive `bee chat` sessions ignore it — the human is the timeout. |

Adapter output format is **runtime-owned**, not a bee param. The runtime always requests each adapter's structured mode (cursor `--output-format stream-json`, pi `--mode json`, claude `--output-format stream-json --verbose`, opencode `run --format json`) so it can parse usage, session ids, and summaries. `paseka bee run --raw` is a per-invocation debugging escape hatch that falls back to plain text and logs the runtime features it degrades (usage, session tracking, summary normalization); it is never committed to a bee file.

The launch plan assembles the child environment explicitly: the inherited environment, the adapter's resolved `api_key_env` credential (recorded on the plan so logs redact it), and `params.env`. `post_exec` receives that same plan environment, so a credential handed to a bee also reaches its post-run hook. `paseka doctor` warns when a machine-local adapter declares an `api_key_env` whose host variable is unset, so a credential that resolves empty is visible rather than mistaken for valid auth.

The legacy aliases `trust`, `force`, `thinking`, `provider`, and `output_format` are **removed**: they shipped deprecated through `v0.6.0` and `v0.7.0`, and a bee or profile that still declares one now fails strict load naming the replacement (`trust`/`force` → `yolo`, `thinking` → `reasoning`, `provider` → fold the vendor into `model`, `output_format` → runtime-owned). For example `params.trust was removed; use params.yolo`. `paseka doctor` reports a leftover key with the same sentence, so the migration is one edit per key.

When `command` is set, these params are **not** turned into CLI flags. `command` and non-default `params` are mutually exclusive and fail at load (`paseka bee run`/`bee chat`/`init`); params that equal the adapter defaults (e.g. `yolo: true`) are accepted as a no-op. `adapter` still selects result parsing, session PTY, and home-config credential injection.

**Model aliases:** bees may set `params.model` to a key from `colony.yaml` `model_aliases` (e.g. `high`) or to a full id (e.g. `anthropic/claude-sonnet-4`, or a bare `composer-2.5`). Alias values carry the vendor so switching a profile's `model_aliases` switches vendor for every bee on that alias. Runtime resolves aliases once at dispatch/session start, then maps the id per adapter (cursor/claude and opencode pass it through; pi splits the vendor into `--provider`/`--model`). Home `config.yaml` `model_aliases` overlays colony keys on this machine. Unknown names pass through unchanged. Per-bee exceptions stay in that bee's YAML; `*.local.yaml` does not override `params`. See [colony layout](colony-layout.md) and [spec 019](../specs/019-model-aliases.md).

The resolved id is recorded per run on `request.json` as `model` (plus `modelAlias` for the alias key the bee declared), so a run's model stays readable after `model_aliases`, `params`, or the active profile change. The Console shows it on the run page and an export carries it in the run's block.

---

## 6. `command` and `post_exec`

Both accept a shell-like string or a YAML list of strings (`colony.Command`). String form is split into argv without invoking a shell (quotes supported; unclosed quotes error).

```yaml
command: agent -p --trust --workspace $WORKSPACE $PROMPT
# or
command: ["agent", "-p", "--model", "composer-2.5", "$PROMPT"]
```

```yaml
post_exec: notify.sh --bee builder --status ok --summary "$RESULT"
# or
post_exec: ["curl", "-fsS", "-d", "@$META", "https://hooks.example.com/paseka"]
```

### Variable substitution

Supports `$NAME` and `${NAME}`:

| Variable | When set | Value |
| -------- | -------- | ----- |
| `$PROMPT` / `${PROMPT}` | dispatch + post_exec | rendered user/task prompt; for `cursor`, includes `system_template` when set (newline-separated) |
| `$SYSTEM_PROMPT` / `${SYSTEM_PROMPT}` | dispatch + post_exec | rendered system prompt (still written to `system.txt`; not duplicated in Cursor positional when using default adapter mapping) |
| `$SYSTEM_FILE` / `${SYSTEM_FILE}` | dispatch + post_exec | path to `system.txt` |
| `$CURSOR_PLUGIN` / `${CURSOR_PLUGIN}` | dispatch + chat | **deprecated** — no longer materialized; `$PROMPT` carries merged system+task for Cursor |
| `$WORKSPACE` / `${WORKSPACE}` | dispatch + post_exec | agent working directory |
| `$TRACE_ID` / `${TRACE_ID}` | dispatch + post_exec | current flight trail |
| `$AGENT_ID` / `${AGENT_ID}` | dispatch + post_exec | this invocation id |
| `$TASK_ID` / `${TASK_ID}` | dispatch + post_exec | task id when dispatched from ledger |
| `$COLONY_ROOT` / `${COLONY_ROOT}` | dispatch + post_exec | git repo root |
| `$RUN_DIR` / `${RUN_DIR}` | dispatch + post_exec | `.paseka/runs/<traceId>/<agentId>/` |
| `$RESULT_FILE` / `${RESULT_FILE}` | dispatch + post_exec | path to `summary.md` |
| `$RESULT` / `${RESULT}` | post_exec only | human-readable run summary text |
| `$META` / `${META}` | post_exec only | path to `meta.json` |
| `${<NAME>}` | command dispatch | any name in the launch plan's assembled environment, so custom argv shares the child's conventions (e.g. `PASEKA_RESULT_FILE`, `PASEKA_RUN_DIR` for `script`, the injected credential for LLM adapters). A fixed variable of the same name above wins. |

### `checks` — the runtime-owned gate

`checks` declares a mechanical verification the **runtime** runs, not a Bee. It
is colony configuration and is read from the resolved configuration snapshot,
never from the workspace under review, so a proposal cannot weaken the gate that
judges it.

```yaml
checks:
  command: ["go", "test", "./..."]   # same string/list syntax as command/post_exec
  timeout: 10m                        # optional; absent = 10m; zero or negative is a load error
  rejection_cap: 2                    # optional; absent = 2; 0 = no cap
```

The stage runs after the adapter exits and before any deferred proposal can
leave the run, in the dispatch workspace (the trace worktree for isolated
proposals, the colony checkout for root proposals), with the launch plan's
environment plus the `PASEKA_*` identity variables. It runs by argv without an
intervening shell; declare a shell as the command if you need a pipeline.

The process exit status is the verdict. Zero passes; any non-zero exit, a signal
kill, a timeout, or a command that cannot start fails closed. Captured output is
written under a hard size cap with a truncation marker to the run's `checks.log`;
the verdict is recorded on the run record and on the proposal archive record,
with a bounded output head appended to the run's error note.

The gate inherits the environment the runtime was started in, so the declared
toolchain must be installed on that host: a missing binary fails the gate rather
than silently skipping it.

### Running a committed script from the trusted tree

A gate may be a script committed to the repository, provided the command points
at the **colony checkout** rather than at the workspace:

```yaml
checks:
  command: ["sh", "$COLONY_ROOT/scripts/checks.sh"]
```

`$COLONY_ROOT` is substituted at dispatch with the absolute colony root, so the
script body comes from the tree a human merged, while the working directory
stays the dispatch workspace, so the checks apply to the diff under review. A
diff that edits the script has no effect on the gate that judges it. The
resolved path is recorded in the gate result, so the run record says which file
executed.

Root proposals (`worktree: false`) are the exception: there the colony checkout
*is* the tree under review, so the trusted-copy property does not hold.

Scoping belongs to the script, not to the runtime: the runtime never infers
which paths a gate should cover. `scripts/checks.sh` in this repository reads
`git status` and adds the console checks when the diff touches `web/`, and runs
them unconditionally when the changed paths cannot be determined — an unscoped
gate runs more, never less.

A rejection sets the run to `failed` with reason `checks_failed` and suppresses
the proposal through the existing completion contract. With a task, the runtime
emits a `VERIFICATION/verification.failed` authored by the runtime (reason
`checks_failed`, one-line summary, colony-root-relative log path in `details`),
and the builder is redispatched through the normal rework loop with the same
attempt and worktree. After `rejection_cap` consecutive rejections for one
attempt the runtime stops signalling, fails the task with the gate summary, and
dispatches nothing further; a pass clears the count. A taskless run fails
quietly. Interactive sessions are not gated.

---

## 7. Sector and worktree

- **`sector`** — default named path from `colony.yaml` `sectors`. Effective sector = task sector if set, else bee default (`EffectiveSector`). Workspace becomes `colonyRoot/<sector.path>` or worktree + sector path when `worktree: true`.
- **`worktree: true`** — mutations under `.paseka/worktrees/<traceId>/`; audit I/O stays in `.paseka/runs/`.
- **`worktree: false`** — adapter cwd is colony root (+ sector). Used for hivewright / main-guard root proposals.

### Worktree ↔ proposal kind invariants (hard)

Auto-synthesis and `paseka doctor` enforce matching `worktree` and declared publish/subscribe kinds:

| Bee `worktree` | Declares publish | Auto-publish kind | Else |
| -------------- | ---------------- | ----------------- | ---- |
| `true` | `isolated` or alias `code.proposal` | `code.proposal.isolated` | Skip auto mutation + warn |
| `false` | `code.proposal.root` | `code.proposal.root` | Skip + warn |
| `true` | only `root` | — | Skip + **doctor error** |
| `false` | only `isolated` / alias | — | Skip + **doctor error** |

Subscriber mismatches (`guard` with `worktree: false`, `main-guard` with `worktree: true`) are **doctor errors**. Bare `code.proposal` alias use is a **doctor warning**. `review: final` on a task whose bee publishes `code.proposal.root` is rejected at `task.plan` load.

Fail closed: empty / missing `publishes` must **not** auto-publish mutations.

An auto-published proposal is archived as a patch under `.paseka/runs/<traceId>/proposals/` and the `MUTATION` carries a colony-root-relative `ref` instead of an inline diff. This is runtime-owned: a bee declares the kind and nothing else, and it never sees or writes the store. A bee that emits its own `MUTATION` (with an inline `diff`) is passed through unchanged and gets no automatic patch conversion. See [Spec 039](../specs/039-proposal-patch-records.md).

Colony sector definitions remain in [architecture overview](../architecture/overview.md).

---

## 8. `run_summary`

Controls runtime handling of `INSIGHT/run.summary`:

| Value | Behavior |
| ----- | -------- |
| `auto` (default / empty) | Runtime may synthesize a summary when missing and policy allows |
| `required` | Run fails with reason `run_summary_missing` if no summary event is present after the adapter exits; never reported as `completion_contract` |
| `disabled` | No synthesis; useful for script / oracle bees |

Invalid values fail bee load. See also [bee routing](../reference/bee-routing.md) §5 and [insight kinds](../reference/insight-kinds.md).

---

## 9. `completion_contract`

Hard requirements checked against `events.ndjson` after the adapter exits. Violation → run **failed** even if the process exit code was zero, with reason `completion_contract` on both `status.json` and `result.json`.

```yaml
completion_contract:
  required:
    - type: VERIFICATION
      kind_one_of:
        - verification.success
        - verification.failed
      count: 1   # default 1; must match exactly that count among allowed kinds
```

| Field | Meaning |
| ----- | ------- |
| `type` | Domain event type (`SIGNAL`, `INSIGHT`, `MUTATION`, `VERIFICATION`) |
| `kind_one_of` | Allowed `payload.kind` values (required, non-empty) |
| `count` | Exact match count among those kinds (default `1`) |

### Per-intent contracts

A role whose output differs by intent can override the default `required` rules per intent. `completion_contract.intents` maps an intent name to its own `required` list; an intent with no entry uses the default contract.

```yaml
completion_contract:
  required:                      # default contract, used by every other intent
    - type: INSIGHT
      kind_one_of:
        - context.note
      count: 1
  intents:
    skill:                       # override for the skill intent
      required:
        - type: INSIGHT
          kind_one_of:
            - skill.proposed
          count: 1
```

Finalization selects the contract by the run's **normalized** intent, the same value the prompt renderer uses. An empty or unknown `--intent` therefore falls back to the role's `default_intent` and, unless that intent is itself overridden, to the default contract. The persisted contract record names the selected intent in `contract.intent` and lists the effective rules that were applied, so a reader does not need to replay the configuration.

Load-time validation rejects an empty intent key, an override with no rules, a duplicate intent name, and any rule that is invalid in the default contract. A contract without `intents` loads and behaves exactly as before.

A bee that declares a contract gets an additive `contract` record on `result.json` with the verdict (`passed` / `failed` / `unavailable`), the selected intent, the effective rules, and the per-rule observations (or the evaluation error when the event record was unreadable). An unreadable event record is always `unavailable`, never a pass; it fails an otherwise completed run with reason `completion_contract`, while a run the adapter, the gate, or another runtime check already failed keeps its own reason and still records the verdict. Bees without a contract omit it. A gate rejection keeps reason `checks_failed` and still records the contract verdict.

Narrative INSIGHTs do not satisfy contracts unless listed. Full routing semantics: [bee routing](../reference/bee-routing.md) §6.

---

## 10. Routing fields (`subscribes` / `publishes`)

Documented in [bee routing](../reference/bee-routing.md). Summary:

- `subscribes[].dispatch`: `task` (task-ledger) or `direct` (reactor runs the bee on the event).
- Empty `subscribes` → any `task.ready` dispatch allowed.
- `publishes` is advisory in MVP.
- Declaring `VERIFICATION/task.completed` marks the AFK commit gate: when another bee explicitly publishes an **isolated** `MUTATION/code.proposal` with a diff, runtime defers auto-complete until that commit-gate bee emits `task.completed`. Root proposals do not open this defer.
- Declaring `MUTATION/code.proposal.isolated` (or alias `code.proposal`) on the dispatched bee (typically builder) is what opens the isolated defer path when a commit-gate publisher exists in the colony.
- Declaring `MUTATION/code.proposal.root` on a `worktree: false` bee (typically hivewright) publishes from colony root; `main-guard` reviews on the same disk.
- Do **not** subscribe to `INSIGHT/pr.body` with `dispatch: direct`. Pull-request copy is operational metadata; hosting is home `forge.command`, not a bee adapter. See [pull-request delivery](pull-request-delivery.md).

---

## 11. Prompt template resolution

Precedence (highest wins), from [prompt templates](prompt-templates.md):

1. Inline `prompt:` / CLI `--prompt`
2. `bees/<role>.local.yaml` → `prompt_template`
3. `bees/<role>.yaml` → `prompt_template`
4. `colony.yaml` → `defaults.prompt_template`

Do not store prompts in `~/.config/paseka/`.

---

## 12. Subscription conditions

A **direct** subscription rule may declare an optional `condition` block. It is a pure admission predicate: when the rule matches an event, the runtime runs the command before any expensive admission, and the process exit status decides whether this reaction runs.

```yaml
# .paseka/bees/presenter.yaml
worktree: true
subscribes:
  - type: MUTATION
    kind: code.proposal.isolated
    dispatch: direct
    condition:
      command: ["sh", "$CONFIG_ROOT/.paseka/conditions/diff-large.sh"]
      timeout: 10s          # default 10s, maximum 2m
      on_error: run         # required: run | skip
      workspace: trace      # colony (default) | trace
      env:
        MIN_DIFF_LINES: "20000"
        GITHUB_TOKEN: $HOST_GITHUB_TOKEN
      inherit_env: none     # none (default) | bee
```

| Field | Required | Meaning |
| ----- | -------- | ------- |
| `command` | yes | String or argv, same syntax as `command`, `post_exec`, and `checks.command`. `$CONFIG_ROOT` and the fixed command variables are substituted. |
| `timeout` | no | Duration; default `10s`, maximum `2m`. Zero, negative, unparsable, and over-limit values fail load. |
| `on_error` | yes | `run` or `skip`. There is no `fail` mode: direct dispatch is asynchronous and cannot honestly propagate a retry to the bus. |
| `workspace` | no | `colony` (colony or fork root, plus sector path) or `trace` (trace worktree, plus sector path). `trace` never creates a missing worktree; that is an error under `on_error`. |
| `env` | no | Declared literals or host references (`$HOST_VAR`). Values are passed to the condition process only. |
| `inherit_env` | no | `none` (default) or `bee`. `bee` opts in to the producing Bee's declared `params.env` and adapter credential. |

**Exit codes.** `0` runs the reaction. `1` acknowledges the event as a deliberate no-op: no honey, no attempt, no run directory, no analysis admission, and other subscribers still react. `2` or above, a signal, a timeout, or a command that cannot start is an error governed by `on_error`.

**Evaluation order.** A condition is evaluated after the trace-kill check, event payload parsing, self-publish suppression, and duplicate/in-flight detection, and before the dispatch purpose is noted, analysis admission, the configuration barrier, honey, attempt admission, and run-directory creation. The in-flight marker is taken before evaluation, so concurrent deliveries cannot run the predicate twice; a false verdict releases it and re-runs the work-completion boundary. A trace killed during evaluation cancels the process and never dispatches, regardless of `on_error`.

**Rule selection.** An analysis rule wins over an ordinary rule on the same Bee; a false analysis condition never falls back to the ordinary rule, because an analysis must not silently become work. Otherwise the first matching ordinary rule (YAML order) wins and only its condition is evaluated.

**Trust boundary.** Condition scripts are trusted colony configuration, like `checks`. They are resolved from the trail's **pinned** configuration tree (`.paseka/conditions/` is captured into the snapshot) through `$CONFIG_ROOT`, never from the worktree under review. A bound trail therefore ignores later edits to the live colony and to the proposal; an unbound legacy trail keeps reading live configuration. The predicate is read-only: `workspace: trace` never creates a worktree. Scripts travel with the rules: Nuc export carries the referenced scripts and import refuses a pack whose script is absent, a trail configuration candidate refuses a missing in-root script, an outside-root path is reported as a finding, and a trail export with `--include config` includes the captured files.

**Environment.** A condition receives `PASEKA_TRACE_ID`, `PASEKA_TASK_ID`, `PASEKA_BEE`, `PASEKA_COLONY_ROOT`, `PASEKA_CONFIG_ROOT`, `PASEKA_CONFIG_REF`, `PASEKA_CONFIG_REVISION`, `PASEKA_WORKSPACE`, `PASEKA_CONDITION_ID`, `PASEKA_CONDITION_DIR`, `PASEKA_EVENT_ID`, `PASEKA_EVENT_TYPE`, `PASEKA_EVENT_KIND`, `PASEKA_EVENT_AGENT_ID`, `PASEKA_EVENT_SEQ`, `PASEKA_EVENT_FILE` (full envelope JSON), and `PASEKA_EVENT_PAYLOAD_FILE` (payload JSON). Run-only variables (`PASEKA_AGENT_ID`, `PASEKA_RUN_DIR`, `PASEKA_RESULT_FILE`, `PASEKA_PROMPT_FILE`, `PASEKA_SYSTEM_FILE`, `PASEKA_SKILLS`) are absent by design. Payload fields are not projected into the environment; use `jq` against the event files.

**Decision record.** Every evaluation writes `.paseka/runs/<traceId>/conditions/<evaluationId>/` (`decision.json`, `event.json`, `payload.json`, `stdout.txt`, `stderr.txt`) and appends a compact entry to `conditions/index.ndjson` **before** the verdict is acted on. The record names the event, Bee, winning rule index, command and command hash, config ref/revision, workspace, timeout, exit code, verdict (`run` / `skip` / `error`), timeout/signal flags, duration, output tails, truncation, the applied `on_error`, and any execution error. A record that cannot be written is an error under `on_error`: a verdict nobody can read never becomes a silent skip. Output is capped at 64 KiB per stream with a truncation flag.

Task dispatches (`task.ready` and any other ledger-owned dispatch) reject a condition at load: a false verdict has no ledger state, and a filter must not become a task policy. Colonies without conditions keep their existing routing byte-for-byte.

**Doctor.** Load-time condition defects are errors, not warnings: an unknown key or malformed block, a missing/empty command, an invalid timeout, `on_error`, `workspace`, environment declaration, or `inherit_env`, and a condition on a task dispatch. `paseka doctor` warns for a missing, unreadable, or non-executable script; a script path outside the pinned configuration root; a condition on `verification.failed`, `verification.success`, or `task.completed`; a condition on a Bee that publishes a gate-like verification or code-proposal kind; and a wildcard rule whose condition would run on every event of a type. A safe ordinary direct reaction has no warning. Doctor also states that it does not validate script semantics, so a warning-free condition is not a guarantee that its predicate is correct.

**Reference example.** [`internal/runtime/testdata/subscription-conditions/`](../../internal/runtime/testdata/subscription-conditions/) is the worked version of this section and the acceptance fixture for the feature. Its `presenter` Bee subscribes directly to `code.proposal.isolated` with `workspace: trace`; `.paseka/conditions/diff-large.sh` sums the added and removed lines of the accumulated `git diff` in the trace worktree against `DIFF_BASE`. `MIN_DIFF_LINES` is fixture configuration in `presenter.yaml`, so changing the fixture threshold changes the verdict. The scenario asserts that a diff below the threshold records `skip`, leaves the presenter unrun, opens no presenter attempt or run directory, adds no honey beyond the guard's existing review, and leaves the guard review unchanged; a diff at or above it records `run` and dispatches the presenter. A decoy copy of the script committed inside the reviewed worktree is ignored because `$CONFIG_ROOT` resolves the real script from the trail snapshot.
