---
name: marketplace
description: Add or update practice packs in the Nuc marketplace (docs/nucs/, cataloged by docs/guide/marketplace.md). Use when exporting a new bee/practice pack, refreshing packs after a carried bee, prompt, cue, or skill changed, deciding whether a practice is portable, or when the user mentions marketplace, practice packs, docs/nucs, or gen-nucs.
---

# Nuc marketplace

Maintain the marketplace: importable practice packs under `docs/nucs/`, cataloged by [docs/guide/marketplace.md](../../../docs/guide/marketplace.md), regenerated and validated by `scripts/gen-nucs.sh`. Packs are [Nuc](../../../docs/guide/nuc.md) documents — no platform code is involved; a marketplace entry is a pack file plus a catalog row.

Related skills: [changelog](../changelog/SKILL.md) for the ship entry, [backlog](../backlog/SKILL.md) for what does not fit, [documentation](../documentation/SKILL.md) for doc wiring.

## When to use

- Adding a new pack to the marketplace
- Refreshing packs after a carried bee, prompt, partial, cue, or skill changed
- Judging whether a colony practice is exportable at all

## What a pack is

One pack = `paseka nuc export` output under `docs/nucs/<name>.nuc.yaml`, published by the docs site, importable by URL:

```bash
paseka nuc import https://russ-p.github.io/paseka/nucs/<name>.nuc.yaml
```

| Rides in the pack | Stays behind |
| ----------------- | ------------ |
| bee YAML, its prompt templates | `params.model` **aliases** (machine-local) — always a catalog «Review after import» note |
| every `_partials/*.md` (shared, no dependency graph — expect ~100 KiB packs; repo-specific examples inside partials travel too, accepted design) | adapter credentials, home config |
| cues named by `--cues` or all cues | `colony.yaml` |
| condition scripts the bees reference | `{{.ColonyRoot}}/scripts/…` — a nuc **cannot** carry colony-root scripts via prompts |
| skills the roles resolve to, plus `--skills` extras (a skill's `scripts/` travel) | pack dependencies/adaptation notes — `metadata` holds `name` + `description` only |

The URL works because mkdocs copies `docs/nucs/` as static files — nothing extra to wire per pack.

## Two kinds of packs

| Kind | Kept fresh by | When |
| ---- | ------------- | --- |
| **colony-native** | `scripts/gen-nucs.sh` regenerates it from the live colony | the source wording is true in any colony |
| **adapted** | hand-maintained; the script only proves it exists and validates it | the live prompt names this colony's specifics (gate path, scoped checks) and the pack must carry generic wording instead |

Adapted-pack re-export is a deliberate dance, not a script run:

1. Generalize the repo-specific prompt lines in `.paseka/prompts/<role>.md`.
2. `paseka nuc export --bees <role> --name <name> --description "<the current pack's>" -o docs/nucs/<name>.nuc.yaml`.
3. Revert the prompt lines — byte-identical; prove with an empty `git diff` on the prompt.

`trail-guard` is the live example (its gate wording and `web/` scoping are repo-specific).

## Workflow: adding a pack

1. **Portability pass.** Read the bee's prompt(s) for things that are false in another colony: gate command paths, repo-area examples, `{{.ColonyRoot}}/scripts/…` references. Choose per finding: generalize the live wording (only when strictly better for this colony too), or plan the adapted-pack dance. A practice that needs a script must carry it **inside a skill** — `paseka nuc export --skills` packs a skill's `scripts/`, and the prompt then references the skill's path, not the colony's `scripts/`.
2. **Check the launch mechanics before inventing a wrapper.** Cues cannot express `--purpose analysis` (no `purpose` field on cues — it exists only on direct-dispatch subscriptions and `paseka bee run`); a task cue on a finished trail would reopen work attention. A one-command recipe around `bee run` flags lives in a skill script (see `retrospective`).
3. **Export.** `--name` is kebab-case and equals the filename. `--description` doubles as the catalog one-liner: state what the practice does, its hard dependencies, and «review params.model after import». Keep it ASCII-friendly; it lands in single-quoted YAML (an apostrophe becomes doubled).
4. **Wire `scripts/gen-nucs.sh`** — add the export line for a colony-native pack, or the `[ -f … ] ||` refusal block for an adapted one. The script's validation loop covers the new pack automatically.
5. **Catalog row in `docs/guide/marketplace.md`** — all four columns: What you get / Depends on (binaries **and** platform features like the closing phase or a check gate) / Review after import / the import URL.
6. **Record and defer.** Changelog entry ([changelog](../changelog/SKILL.md)); whatever did not travel cleanly goes to [backlog-ideas](../../../docs/plans/backlog-ideas.md) under the «Nuc marketplace» theme — not into the pack file.
7. **Validate** (all of it, in this order):

```bash
sh scripts/gen-nucs.sh          # regenerates colony-native packs; dry-run-imports EVERY pack
./paseka skills validate        # when a skill is carried or referenced
./paseka doctor
mkdocs build --strict           # confirm site/nucs/ holds the file and no link broke
```

`nuc import --dry-run` against the **source** colony is the validation trick: every path reads «skipped», but the full pack rule set (bee structure, prompts, skills) still runs — a broken pack fails without a scratch colony.

## Refreshing existing packs

After changing any bee, prompt, partial, cue, or skill a pack carries: run `sh scripts/gen-nucs.sh` and commit the regenerated `docs/nucs/` files together with their source. Never hand-edit a generated pack — the next regen overwrites it. An adapted pack needs its dance (§ Two kinds of packs).

## Checklist

```
- [ ] Portability pass done; colony-native vs adapted decided
- [ ] Scripts travel inside a skill, never {{.ColonyRoot}}/scripts references
- [ ] Export: --name equals filename; --description doubles as catalog copy
- [ ] gen-nucs.sh wired (regenerate, or refuse-and-validate for adapted)
- [ ] Catalog row complete incl. the import URL
- [ ] sh scripts/gen-nucs.sh passes (every pack validated)
- [ ] paseka doctor clean; skills validate when a skill is involved
- [ ] mkdocs build --strict passes; pack visible in site/nucs/
- [ ] Changelog entry added; leftovers → backlog-ideas «Nuc marketplace»
```

## Anti-patterns

- Hand-editing a generated pack file instead of regenerating from the colony
- Letting `gen-nucs.sh` regenerate an adapted pack — it would silently undo the generic wording
- Pointing an exported prompt at `{{.ColonyRoot}}/scripts/…` and assuming the script travels
- Duplicating dependency notes into the pack `metadata` (format holds name + description; notes live in the catalog — extending the format is a backlog idea)
- Adding per-pack lines to `llms.txt` — the marketplace page is already indexed; catalog rows need no wiring
- Shipping a pack without `--dry-run` import passing
- Running `sh scripts/gen-llms-full.sh` under dash — it uses `pipefail`; invoke it with bash (and remember `docs/llms-full.txt` is gitignored: regenerated, never committed)
