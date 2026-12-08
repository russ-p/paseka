# Marketplace — importable practice packs

> Practices from the reference colony, packed as [Nuc](nuc.md) documents and published with the
> documentation, so another colony can import one by URL, adapt it, and keep what fits. The packs
> live in [`docs/nucs/`](https://github.com/russ-p/paseka/tree/main/docs/nucs) and are served by
> this site, which is what makes the one-line import below work.

A **practice** here is a working bee from this colony — its YAML, prompt templates, partials, and
the skills it uses — not a library dependency and not platform code. The format, the conflict
policy, and the import mechanics are [Nuc's](nuc.md); this page is the catalog and the adoption
procedure. Import is per file with no merge, and colonies keep `.paseka/` in git — so an import is
a reviewable, revertible commit like any other colony change.

---

## 1. Catalog

| Pack | What you get | Depends on | Review after import | Import |
| ---- | ------------ | ---------- | ------------------- | ------ |
| [archivist](https://russ-p.github.io/paseka/nucs/archivist.nuc.yaml) | The read-only Archivist Bee: audits a finished trail offline (runs, tasks, verdicts, deferred work, merge lag) and drafts backlog entries, a chronicle, or one skill proposal into the trail comb | `jq`, `git`; manual launch only | `params.model` alias, `adapter` | `paseka nuc import https://russ-p.github.io/paseka/nucs/archivist.nuc.yaml` |
| [self-improving](https://russ-p.github.io/paseka/nucs/self-improving.nuc.yaml) | The Archivist **plus** the `retrospective` skill — one command resolves a finished trail's work completion and starts the analysis run that proposes a procedure from it | the same, plus `sh`; recent runtime (`--purpose analysis`) | the same | `paseka nuc import https://russ-p.github.io/paseka/nucs/self-improving.nuc.yaml` |
| [trail-guard](https://russ-p.github.io/paseka/nucs/trail-guard.nuc.yaml) | The closing-round reviewer: audits the accumulated change set as a whole, files cheap follow-up tasks that hold the merge gate, writes the follow-up artifact and the merge copy | the closing-phase runtime, and a [check gate](bee-config.md) on the builder role so proposal records carry a verdict | the same, plus the adapted wording (§4) | `paseka nuc import https://russ-p.github.io/paseka/nucs/trail-guard.nuc.yaml` |
| [handoff](https://russ-p.github.io/paseka/nucs/handoff.nuc.yaml) | The hand-off triage standing procedure: a Curator Bee tick that harvests deferred findings from finished trail combs (closing-round `next-steps.md`, archivist `audit.md`) into one `handoff.md` parking lot the Beekeeper reviews and drains by hand — promotion into the durable backlog stays human, and the tick never dispatches | `find`, `xargs`, `sha256sum`; a standing-cue runtime ([spec 028](../specs/028-standing-trails.md)); finished trails that write deferral artifacts (the `trail-guard` and `archivist` packs produce them) | `params.model` alias, `adapter`, the standing trace id `trail-handoff` | `paseka nuc import https://russ-p.github.io/paseka/nucs/handoff.nuc.yaml` |

The `self-improving` pack carries the notice-and-understand half of the
[self-improving loop](self-improving-colonies.md); the full loop — fork probes, comparison,
promote-or-refuse — is methodology and stays in that guide.

Every pack carries the `paseka-event-emit` skill (the exported roles resolve to it), so an
imported bee can publish its events the way this colony's bees do.

### What «review after import» means

Nothing in a pack is machine-specific except the model alias and the adapter, and both are one
line in the imported bee YAML:

- `params.model` names a **machine-local alias** (`thinker`, `reviewer`). Point it at an alias
  your home config (`~/.config/paseka/<slug>/model_aliases`) resolves, or at a concrete model id.
- `adapter` names what the source colony launched. Any supported adapter works; the prompt content
  does not depend on it.
- Import with `--dry-run -v` first: it lists every path the pack would create or skip and writes
  nothing ([conflict policy](nuc.md#4-conflict-policy)).

---

## 2. Adopting a practice (for the Hivewright)

A Hivewright Bee reaches this page through the agent documentation index, and this section is its
procedure. A Beekeeper can follow the same steps by hand.

1. **Match the problem, not the name.** Read each pack's «What you get» and ask which problem the
   Colony actually has: trails whose lessons evaporate (archivist), a loop to turn lessons into
   procedures (self-improving), merge gates that approve incoherent change sets (trail-guard), or
   deferred findings scattered across finished combs with no one place to review them (handoff).
   When no pack matches, say so — an import that solves no felt problem is noise in `.paseka/`.
2. **Dry-run, then import.** `paseka nuc import <url> --dry-run -v`, review the plan, then import
   without `--dry-run`. Existing files are skipped; nothing is merged field-by-field.
3. **Adapt the machine-local half.** Fix `params.model` and, if needed, `adapter` in the imported
   `bees/<role>.yaml`. Run `paseka doctor` — it validates the role, its skills, and its
   subscriptions with the same rules a dispatch uses.
4. **Prove it on one trail before keeping it.** Run the imported practice once on real work:
   a retrospective on one finished trail, or one closing round with the imported trail-guard.
   Read what it produced. A practice that produces noise here produces noise forever.
5. **Commit or drop.** Commit `.paseka/` (the pack is colony config now, and version control is
   the merge policy), or delete the imported files and say why the practice did not fit. Either
   answer is a result; an unreviewed import is not.

A pack is a starting point, not doctrine: after import, the prompt is the Colony's to edit, and
the next change to it is an ordinary colony change.

---

## 3. Maintenance

The packs are **generated**, not hand-maintained, wherever the source allows it:

```bash
sh scripts/gen-nucs.sh
```

regenerates the colony-native packs (`archivist`, `self-improving`) from the live colony and
validates every pack in `docs/nucs/` with `nuc import --dry-run`. Run it after changing any bee,
prompt, partial, cue, or skill a pack carries, and commit the regenerated files with their source.

### The adapted pack: trail-guard

`trail-guard.nuc.yaml` is exported once and then hand-maintained. The source colony's prompt names
its own gate (`scripts/checks.sh`) and its own scoped checks (the Queen Console `web/` half); the
pack deliberately carries wording that is true in any colony («the colony's check gate», «the
checks for an area the diff touches»). Re-exporting it means the same dance:

1. In `.paseka/prompts/trail-guard.md`, generalize the two repo-specific lines — the **Never
   re-run the mechanical gate** rule and the **Verification integrity** finding.
2. `paseka nuc export --bees trail-guard --name trail-guard --description "…" -o docs/nucs/trail-guard.nuc.yaml`
   (take the description from the current pack).
3. Revert the prompt lines. `scripts/gen-nucs.sh` refuses to regenerate this pack and only
   validates it — a silent regeneration would undo the adaptation.

### What is deliberately not here yet

- **Adaptation notes inside the pack files.** The Nuc `metadata` holds `name` and `description`
  only, so dependencies and review notes live in this page, not in the YAML.
- **Per-intent packs.** `archivist` carries all three intents in one pack; if imports start
  wanting just the auditor without the skill-proposal half, split it.
- **Signing and pinning.** A registry of packs, how a pack is signed, and how a version is pinned
  stay a separate decision, as the
  [idea note](../idea/self-improving-colony.md#what-this-note-does-not-decide) records. Today a
  pack is pinned the way any content import is: by committing it, and by git history.
