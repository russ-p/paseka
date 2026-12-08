# Paseka documentation

Docs are grouped by immersion depth. Feature specs under `specs/` are **not** published on the site; see [Specs index](plans/specs-index.md).

## New here?

Follow the shortest path from the model to a running colony:

1. [Principles](idea/principles.md) — understand choreography and Flight Trail identity.
2. [Colony layout](guide/colony-layout.md) — initialize project and machine-local config.
3. [Bee config](guide/bee-config.md) and [prompt templates](guide/prompt-templates.md) — configure roles.
4. [CLI first-time setup](guide/cli.md#first-time-setup) — start NATS, run diagnostics, and dispatch work.

## Idea & principles

| Document | Description |
| -------- | ----------- |
| [Principles](idea/principles.md) | Choreography model, contracts, honey, HITL, colony vs machine |
| [Glossary](idea/glossary.md) | Bee-language vocabulary and domain terms |
| [Brief (RU)](idea/brief.md) | Historic product brief (concept, EDA, stack, HITL) |
| [Self-improving colonies](idea/self-improving-colony.md) | Idea note: what a colony could learn from its own trails, and the line between platform capabilities and the methodology that uses them |

## Using Paseka

| Document | Description |
| -------- | ----------- |
| [Start here — Colony layout](guide/colony-layout.md) | `.paseka/` vs machine-local config, slug, local NATS, `paseka init` |
| [Bee config](guide/bee-config.md) | Bee role YAML schema, adapters, routing fields |
| [Prompt templates](guide/prompt-templates.md) | `.paseka/prompts/`, `text/template`, partials |
| [CLI](guide/cli.md) | Queen Shell (`paseka`) command reference and troubleshooting |
| [Interactive sessions](guide/interactive-sessions.md) | HITL `bee chat`, SessionAdapter, Ghostty |
| [Queen Console](guide/queen-console.md) | Local web UI operator tour, reviews, sessions, system and Git |
| [Forage Cues](guide/cues.md) | Named ingress shortcuts (`.paseka/cues/`); optional Standing Trail identity; CLI, Console, Telegram; timers/webhooks call `cue run` |
| [Colony skills](guide/skills.md) | Agent Skills store (`.paseka/skills/`): layout, `SKILL.md` rules, references, budgets, and the `paseka skills` command group |
| [Self-improving colonies in practice](guide/self-improving-colonies.md) | The applied loop: notice a trail, understand it, probe a change in a fork, and promote or refuse it |
| [Use cases: the reference colony](guide/use-cases.md) | Four worked flows from this repo's own colony: hotfix cycle, full feature (grilling, breakdown, closing), the refactor Standing Trail, and skill proposals |
| [Telegram gateway](guide/telegram-gateway.md) | Setup and run `paseka gate telegram` |
| [Nuc packs](guide/nuc.md) | Export/import portable bee + prompt packs |
| [Marketplace](guide/marketplace.md) | Importable practice packs from the reference colony: catalog, adaptation steps, import by URL |
| [Homelab deployment](guide/homelab-deployment.md) | Server/apiary container, Queen Console, reuse NATS |
| [Pull-request delivery](guide/pull-request-delivery.md) | Isolated trails as origin PRs (`defaults.delivery`, forge script, reconcile) |

## Reference

| Document | Description |
| -------- | ----------- |
| [Bee routing](reference/bee-routing.md) | `subscribes` / `publishes`, Reactor, task vs direct dispatch |
| [Event contracts](reference/event-contracts.md) | `SIGNAL`, `INSIGHT`, `MUTATION`, `VERIFICATION` kinds and authoring rules |
| [Insight kinds](reference/insight-kinds.md) | `INSIGHT` taxonomy and `{{.Insights}}` projection |
| [Task ledger](reference/task-ledger.md) | `traceId` → `taskId` → `agentId`, task lifecycle |
| [Adapter launch resolution](reference/adapter-launch-resolution.md) | Bee → OS process: config layers, params, command, env |

## Architecture

| Document | Description |
| -------- | ----------- |
| [Overview](architecture/overview.md) | Adapters, run IPC, worktrees, package layout |
| [Queen Console design system](architecture/queen-console-design-system.md) | UI contract for the Svelte console: themes, component inventory, status colors, hard rules |
| [Hive Runtime map](architecture/paseka-runtime.html) | Interactive Archify diagram (generated in docs CI) |

## Plans

| Document | Description |
| -------- | ----------- |
| [Changelog](plans/changelog.md) | Shipped features with links to specs and canonical docs |
| [Specs index](plans/specs-index.md) | Short map of `docs/specs/` (bodies stay in the repo only) |
| [Backlog](plans/backlog.md) | Deferred follow-ups of shipped work and implementation assumptions |
| [Backlog ideas](plans/backlog-ideas.md) | Deferred product and platform ideas |
| [Backlog bugs](plans/backlog-bugs.md) | Known defects deferred to fix later |
| [UI migration backlog](plans/ui-migration-backlog.md) | Deferred Console redesign decisions: dead links, unbuilt transitions, placeheld sections |

Russian index: [README-RU.md](README-RU.md).

Agent index: [llms.txt](llms.txt) (full corpus: [llms-full.txt](https://russ-p.github.io/paseka/llms-full.txt), generated by `scripts/gen-llms-full.sh`).

Contributors and coding agents: [AGENTS.md](https://github.com/russ-p/paseka/blob/main/AGENTS.md).
