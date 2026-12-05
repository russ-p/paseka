# Colony layout and configuration

Start here for where colony config lives, how `.paseka/` relates to machine-local state, and what `paseka init` creates.

For adapters, run directories, worktrees, and package layout see [Architecture overview](../architecture/overview.md).

## 1. Colony-centric model

| Concept | Location | Role |
| ------- | -------- | ---- |
| **Colony** | Git repo root | Source of truth for code, history, and shareable hive config |
| **Apiary** | Developer machine | Hosts Hive Runtime, NATS, and local adapter credentials |
| **Bee** | Config + runtime | A role (Scout, Guard, Builder…) bound to an **adapter** that drives an external agent |

The runtime never owns LLM logic. It launches external tools through
**adapters** — the **Cursor Agent CLI** (`agent`), the **Pi CLI** (`pi`),
**Claude Code**, **OpenCode**, and declared **script** commands — reads their
output, and publishes results to the NATS bus as contract events.

To run the apiary on a separate always-on host (containerized toolbelt + Queen Console, reuse an existing NATS), see [Homelab deployment](homelab-deployment.md).

---

## 2. Two-tier configuration

### Project-local: `.paseka/` (in repo)

Version-controlled colony definition. Safe to commit; no secrets.

```
.paseka/
├── colony.yaml          # colony manifest: bees, routes, defaults
├── profiles/            # optional committed config overlays (not created by init)
│   └── pi.yaml          # shareable recipe: adapter remap, params, model_aliases
├── bees/                # per-bee adapter bindings and non-secret params
│   ├── scout.yaml
│   └── builder.yaml
├── skills/              # colony skill store (committed); see skills.md
│   └── paseka-release/
│       └── SKILL.md
├── skills.index.json    # committed enabled/disabled ledger, beside the store
├── prompts/             # prompt templates (committed); see §2.1
│   ├── _partials/       # shared snippets (JSON contract, tone, etc.)
│   ├── scout.md
│   └── builder.md
├── cues/                # Forage Cue ingress shortcuts (committed); see [cues](cues.md)
│   ├── feature.yaml
│   └── hotfix.yaml
├── conditions/          # subscription condition scripts (committed); see bee-config §12
│   └── diff-large.sh
├── .gitignore           # ignores worktrees/, runs/, cache/, *.local.yaml
├── runs/                # gitignored — per-agent file IPC, trail records, and retained configuration
│   └── <traceId>/
│       ├── trail-events.ndjson   # the trail's own record — every domain event the colony published for it
│       ├── rejected-events.ndjson # bus events the runtime stopped retrying, with the handler's error
│       ├── origin.json           # where the trail came from, recorded once (cue invocation, manual, fork)
│       ├── work.json             # accepted work revision and the current completion, readable offline
│       ├── metrics.json          # replaceable trail metrics projection (`inspect metrics --write`, runtime)
│       ├── fork.json             # fork lineage, when the trail is an experiment
│       ├── cue-invocations/      # one durable record per validated cue invocation
│       │   └── <invocationId>.json
│       ├── analysis/             # one durable admission per configured same-trail analysis dispatch
│       │   └── <admissionId>.json
│       ├── completions/          # immutable evidence per work-completion episode
│       │   └── <completionId>/
│       │       ├── completion.json   # checkpoint: identity, revision, result/metrics refs, base/revision
│       │       ├── result.json       # accepted task set, checks, retained artifact refs
│       │       ├── patch.diff        # final code diff, when the result was code
│       │       └── metrics.json      # frozen TrailMetrics snapshot for this completion
│       ├── <agentId>/
│       │   ├── prompt.txt
│       │   ├── system.txt   # optional — rendered system_template
│       │   ├── summary.md
│       │   ├── meta.json
│       │   └── status.json
│       ├── tasks/
│       │   └── <taskId>/
│       │       ├── task.md
│       │       └── runs.ndjson
│       ├── proposals/           # proposal patches — runtime-owned code history (not a comb)
│       │   ├── <agentId>.patch  # the diff the collector returned at finalization
│       │   └── <agentId>.json   # sidecar metadata + publication state
│       ├── config/              # immutable trail configuration (runtime-owned)
│       │   ├── manifest.json    # initial/active ConfigRef, revision, policy, history, pending action
│       │   └── snapshots/
│       │       └── <snapshot>/  # complete inputs, resolved settings, and inventory
│       │                        # names are short ordinals (0001, 0002); manifest.json
│       │                        # maps each ConfigRef to its path
│       └── fork-requests/       # pending and decided fork requests (not a trail)
│           └── <requestId>.json
└── worktrees/           # gitignored — isolated mutation workspaces
    └── <traceId>/
```

`config/` and `fork.json` are runtime records, not operator-editable overrides: an
ordinary trail keeps its initial, active, and previously applied snapshots until
the whole trail is purged, and a fork keeps its own source and candidate copies.
`fork-requests/` belongs to the source trail and holds requests that have no
runnable trail yet. See [CLI — `paseka trail`](cli.md#paseka-trail).

The provenance files sit at the trail root so worktree-only cleanup cannot erase
them. `origin.json` is written once, before the first ingress event, and a later
cue never replaces it; `cue-invocations/` holds each invocation's durable
identity and the events it owns, so a retried publish replays rather than mints.
`work.json` and `metrics.json` are replaceable projections for offline reads;
`completions/<completionId>/` is immutable, and a historical completion's
`resultRef`/`metricsRef` always point there, never at the replaceable
`metrics.json`. `paseka purge --runs` removes all of it with the trail.

**`colony.yaml`** — colony identity, default branch, bee registry, optional **sectors** (module/subfolder workspace scopes), NATS subject prefixes (optional overrides), colony-wide defaults including per-trace honey reserve (`defaults.energy_budget`, default `12`), optional **`defaults.delivery`** (`local_merge` or `pull_request`; see [pull-request delivery](pull-request-delivery.md)), optional **`defaults.skills`** / **`defaults.skills_delivery`** (the colony skill default and its delivery mode — see [colony skills](skills.md)), optional **`model_aliases`** (stable names → vendor model ids for `params.model`; see [spec 019](../specs/019-model-aliases.md)), optional **`auto_invites`** (HITL choreography that publishes `session.invite` when bus events match — see [bee routing](../reference/bee-routing.md)), and the optional **`closing`** / **`merge`** policy blocks (trail wrap-up rounds and merge-gate copy — see [spec 045](../specs/045-trail-closing-phase.md)). Do **not** put `profile:` here — a sticky overlay belongs only in home `config.yaml`.

```yaml
defaults:
  prompt_template: default.md
  system_template: default-system.md   # optional colony-wide role context
  energy_budget: 12
  default_bee: builder                 # task role when task.bee is omitted
  # delivery: pull_request             # isolated trails land as origin PRs; default is local_merge
  # skills:                            # roles inherit this unless they declare their own
  #   - paseka-release
  # skills_delivery: path              # path (default) or command
model_aliases:
  small: composer-2.5
  medium: cursor-grok-4.6-medium
  high: cursor-grok-4.6-high-fast
```

Each `traceId` shares one **Honey Reserve** (`energyToken`): every adapter dispatch (`task.ready` and direct routing) consumes one token. When the reserve is empty, tasks move to `blocked` with summary `Honey reserve exhausted`. Beekeepers can top up a live tick via `paseka energy add --trace <id> --amount <n>`. Per-cue **initial** reserve overrides on fresh trails; standing cues then replace remaining each tick from `standing.stipend`: [Forage Cues](cues.md) § Honey.

Example sectors for monorepos or git-submodule layouts:

```yaml
sectors:
  frontend:
    path: frontend
  backend-users:
    path: backend/users
```

A **sector** is a named path inside the colony. Tasks may optionally set `sector`; bees may declare a default `sector` in `bees/*.yaml`. Runtime resolves the adapter workspace as `colonyRoot/<sector.path>` or `.paseka/worktrees/<traceId>/<sector.path>` when `worktree: true`. The colony root remains the audit boundary for `.paseka/runs/`.

**`bees/*.yaml`** — one file per role: binds the bee to an adapter, prompt template(s), optional `command` / `post_exec`, sector/worktree, and routing rules. Full schema, examples, and variable substitution: [bee config](bee-config.md). Event routing (`subscribes` / `publishes`): [bee routing](../reference/bee-routing.md). Project-local overrides that must not be committed live in `*.local.yaml` (gitignored).

**`conditions/*`** — subscription condition scripts: committed, trusted colony code referenced from a direct `subscribes[]` rule (see [bee config §12](bee-config.md#12-subscription-conditions)). Reference them through `$CONFIG_ROOT/.paseka/conditions/…`; a path outside the configuration root is a `doctor` finding and is not portable. `.paseka/conditions/` and every other script a bee references under the configuration root are captured into the trail's immutable configuration snapshot, so a bound trail keeps the rule it started with. Nuc export carries the referenced scripts in `spec.conditions` and import refuses a bee whose script did not travel; a trail export with `--include config` shows the captured files.

### 2.1 Prompt templates

Templates live in **`.paseka/prompts/`** — version-controlled, one colony, shareable across machines. Each bee may reference one or two templates from its `bees/<role>.yaml`:

| Field | Artifact | Role |
| ----- | -------- | ---- |
| `system_template` (optional) | `system.txt` | Standing role context — injected by the adapter, not the first chat turn |
| `prompt_template` | `prompt.txt` | User/task turn for AFK runs; optional kickoff for interactive chat |

When `system_template` is unset, behavior matches the previous single-template model (full prompt as positional argv only). Full variable list, partials, and override precedence: [prompt templates](prompt-templates.md). Bee YAML schema: [bee config](bee-config.md).

**Bee config → templates:**

```yaml
# .paseka/bees/builder.yaml
role: builder
adapter: cursor
system_template: builder-system.md   # optional — role / standing instructions
prompt_template: builder.md          # user/task turn
worktree: true
```

**Rendering:** Go `text/template` at dispatch time. Runtime builds a **PromptContext** from bus event + colony state, writes `prompt.txt` (and `system.txt` when `system_template` is set) under `.paseka/runs/<traceId>/<agentId>/`, then passes rendered strings to the adapter.

Colony-wide fallbacks when a bee omits a field: `defaults.prompt_template` and optional `defaults.system_template` in `colony.yaml`.

Do **not** store prompts in `~/.config/paseka/` — they belong to the colony and should ride with the repo. Home config only holds secrets and runtime state.

**Bee Language vs technical:** UI/docs may say «Scout Bee»; templates can use bee tone for HITL readability. Bus payloads and JSON partials stay technical (`SIGNAL`, `traceId`, etc.) — see [glossary](../idea/glossary.md).

### Machine-local: `~/.config/paseka/<project-slug>/`

Per-colony state on this machine. Not committed.

```
~/.config/paseka/<project-slug>/
├── config.yaml                 # secrets refs, NATS URL, adapter env (overridable via PASEKA_NATS_URL)
│                               # optional model_aliases — overlays colony.yaml keys on this machine
│                               # optional profile: <name> — sticky overlay for this machine only
│                               # optional forge.command — argv for PR hosting (tea/gh script; not a bee adapter)
├── profiles/<name>/            # optional machine-local overlay for that name
│   ├── config.yaml             # nats + model_aliases only
│   └── adapters/*.yaml         # binary / api_key_env overlays
├── state.json                  # runtime: active worktrees, last traceId, hive status
├── telegram.yaml               # optional: Telegram Human Gateway (not created by init)
├── telegram-notify-state.json  # optional: gate notify dedup (runtime)
├── adapters/                   # adapter-specific local overrides
│   ├── cursor.yaml             # CLI binary path, API key env
│   ├── pi.yaml                 # Pi CLI binary path, API key env
│   ├── claude.yaml             # Claude Code CLI binary, optional API key env
│   └── opencode.yaml           # OpenCode binary + version/v1_binary/v2_binary/detect_timeout
```

Telegram bot tokens and allowlists stay machine-local — see [Telegram gateway](telegram-gateway.md).

Common environment overrides:

| Variable | Purpose |
| -------- | ------- |
| `PASEKA_NATS_URL` | Overrides machine-local `nats.url` for CLI, runtime, Console, and gateways |
| `PASEKA_PROFILE` | Selects a config profile when `--profile` / `--no-profile` are omitted |
| `CURSOR_API_KEY` | Cursor Agent CLI authentication when not using `agent login` |
| Adapter `api_key_env` target | Vendor key named by `adapters/<adapter>.yaml`, for example `GEMINI_API_KEY` |
| `PASEKA_TRACE_ID`, `PASEKA_AGENT_ID`, `PASEKA_TASK_ID` | Injected into declared script adapter processes |

**Split rule:**

| Kind | Project `.paseka/` | Home `~/.config/paseka/<slug>/` |
| ---- | ------------------ | ------------------------------- |
| Bee roles & adapter choice | yes | — |
| Config profile recipes | yes (`.paseka/profiles/<name>.yaml`) | yes (`profiles/<name>/`, sticky `profile:`) |
| Model alias map (`model_aliases`) | yes (base) | yes (overlay same keys) |
| Prompt templates (shareable) | yes | — |
| API keys, tokens | — | yes (or env var refs) |
| NATS connection override | — | yes |
| Isolated trail delivery (`defaults.delivery`) | yes | — |
| Forge CLI argv (`forge.command`) | — | yes (tokens stay in `tea`/`gh` login) |
| Active worktrees registry | pointer only | authoritative state |
| Published PR identity | — | `state.json` `pullRequests[]` |
| Active agent runs registry | pointer only | optional mirror in `state.json` |
| Event replay cache | — | yes |

A **profile** is an optional named overlay for the whole Queen Shell process (`paseka --profile pi`, `PASEKA_PROFILE`, or sticky `profile:` in home `config.yaml`). `--no-profile` ignores sticky. Unknown names fail closed and list what exists on both layers. `paseka init` does not create profiles; Nuc does not pack `.paseka/profiles/`. Global `adapter:` replaces LLM bees without `command:`; `script` and custom argv stay committed unless `bees.<role>.adapter` is set. A colony or home profile may also override the skill default, a role's skill list, and `skills_delivery` (`skills`, `bees.<role>.skills`, `skills_delivery`), with home profile > colony profile > committed — see [colony skills](skills.md). Details: [Bee config](bee-config.md), [CLI](cli.md).

---

## 3. Project slug

Stable identifier for the home config directory.

1. If `origin` remote exists → canonical slug from host/path (e.g. `github.com-acme-api` → `acme-api`, or full `github-com-acme-api`).
2. Else → sanitized directory name of repo root (e.g. `paseka`).
3. Collision on same machine → suffix with short hash of absolute repo path.

Stored in `.paseka/colony.yaml` as `slug` after first `paseka init` so later commands resolve the same home path.

---

## 4. `paseka init`

Run from inside a git repository (or at repo root).

```
paseka init [--adapter cursor|pi|opencode|opencodev1|opencodev2]
  │
  ├─► resolve git root (fail if not a repo)
  ├─► compute / persist project slug
  ├─► create .paseka/colony.yaml (defaults)
  ├─► create .paseka/prompts/ with starter templates (scout, builder, hivewright)
  ├─► create .paseka/bees/ with starter bees (scout, builder, hivewright) for the selected adapter
  ├─► create .paseka/cues/ with starter cues (feature, hotfix) when missing
  ├─► create .paseka/.gitignore (worktrees/, runs/, *.local.yaml, cache/)
  ├─► create ~/.config/paseka/<slug>/config.yaml
  ├─► create ~/.config/paseka/<slug>/state.json (empty)
  ├─► create adapter config stubs (cursor, pi, claude, opencode)
  └─► print next steps (adapter-specific auth / CLI setup, then `paseka run`)
```

`--adapter` selects which LLM adapter the starter bees use (`cursor` by
default; `pi`, `opencode`, `opencodev1`, and `opencodev2` are supported scaffold
choices). Unknown adapter names fall back to `cursor`. Claude and script adapters
can be selected later in individual bee YAML.

`opencode` scaffolds version-agnostic bees with `adapter: opencode` and the one
machine-local `adapters/opencode.yaml`. `opencodev1` / `opencodev2` scaffold the
same colony with the pinned name in every starter bee, so the major is explicit.
In all three cases the adapter file documents the optional `version`,
`v1_binary`, `v2_binary`, and `detect_timeout` keys as commented hints, and the
printed next steps name the matching install command
(`npm install -g opencode-ai@1` or `@2`).

`paseka init` is idempotent: existing files are preserved; missing pieces are added.

---

## 5. First local run

The choreographic runtime requires NATS with JetStream. The repository
`docker-compose.yml` starts both NATS and a browser UI:

```bash
docker compose up -d
curl http://127.0.0.1:8222/jsz
# Optional NATS UI: http://127.0.0.1:31311
```

Ports are `4222` for NATS clients, `8222` for NATS monitoring, and `31311`
for the optional UI. Data is persisted in Docker volumes.

Then initialize and verify the colony:

```bash
paseka init
agent login                    # Cursor default
paseka doctor
paseka run
```

For Pi or OpenCode, pass the corresponding `--adapter` during init and
authenticate that CLI. OpenCode users who need a specific major can scaffold with
`--adapter opencodev1` or `--adapter opencodev2`; the plain `opencode` scaffold
detects the installed major at run time. `paseka bee run` and `paseka bee chat`
can launch one-off work without the reactor; commands that publish or project
choreography events still need NATS. See the
[CLI NATS dependency matrix](cli.md#nats-dependency).
