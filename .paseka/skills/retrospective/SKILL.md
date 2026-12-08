---
name: retrospective
description: Launch a read-only retrospective on one finished flight trail. Use when a trail was rebuilt twice or more, gate-rejected, or an outlier for its class and the Beekeeper wants an audit, a chronicle, or one reusable-procedure proposal from it; the script resolves the trail's work completion and starts the Archivist as an analysis run.
metadata:
  source: hand
---

# Retrospective on one finished trail

The output of a retrospective is not a fix. It is a **lesson candidate** — a
situation (`cue`), a rule (`lesson`), and identifiers (`evidence`) — and the
decision to promote or refuse it stays with the Beekeeper. This procedure is
only the notice-and-understand half of
[the loop](https://russ-p.github.io/paseka/guide/self-improving-colonies/);
the probe-and-decide half (fork, compare, promote) is documented there.

## When one trail is worth a retrospective

Study a trail when a **pattern** is visible, not merely because it was
expensive. The cheap signals, in rough order:

- the same task was rebuilt twice or more (`tasks[].retries >= 2`);
- the mechanical gate rejected a run (`runs.checksFailed`, `checks.log`);
- verification failed repeatedly;
- work honey is an outlier for the trail's class.

Do **not** run this on: a trail whose failures were all superseded (healed
history, not an open problem), a trail with a `record error` (repair or discard
the evidence first), or a trail whose closing round is still running. One
retrospective per trail; a retrospective after every flight trains the
Beekeeper to ignore retrospectives.

## Run it

```bash
SKILL_DIR=<the directory holding this SKILL.md>
sh "$SKILL_DIR/scripts/retrospective.sh" <traceId> [--intent skill|task|chronicle] [--body "..."]
```

The script resolves the trail's work completion, refuses a trail that has none
(failed, running, or never certified — nothing to analyze), and launches:

```bash
paseka bee run archivist --trace <traceId> \
  --purpose analysis --analysis-of <completionId> \
  --intent <intent> --body <body>
```

The run is an **analysis run**: its honey, tokens, failures, and notes land in
`byPurpose.analysis` on the original trail. It does not reopen the work
revision, hold the completion, or block merge or PR publication. A failed
analysis is an analysis failure, not a retroactive failure of the work.

## Which intent

| Intent | The Archivist does | Default body |
| ------ | ----------------- | ------------ |
| `skill` (default) | proposes **at most one** reusable procedure — recurring, procedural, not already written down — into the trail comb, publishes one `INSIGHT/skill.proposed` | "Propose at most one reusable procedure from this trail." |
| `task` | audits the trail and writes backlog-ready findings drafts (`audit.md` in the comb), publishes one `INSIGHT/context.note` | "Audit this finished trail and draft what should be remembered." |
| `chronicle` | chronicles the trail as a whole and writes what should survive into the archive, publishes one `INSIGHT/context.note` | "Chronicle this trail: find the patterns worth keeping." |

A trail that offers no procedure says so and fails its completion contract
rather than fabricating one. That failure is the truthful result ("no entry"),
not a broken colony.

## After the run

- `skill` intent → decide as a human:
  `paseka skills proposals --trace <traceId>`, then
  `paseka skills approve <trail>/<name>` or `paseka skills reject … --reason "…"`.
  Approval installs into the store; activation is a separate, reviewed edit of
  the role's `skills:` list.
- `task` / `chronicle` intents → read `audit.md` under the trail's comb
  (`.paseka/runs/<traceId>/artifacts/`) and paste what earns it into the
  colony's backlog by hand; nothing rewrites a hand-maintained file on its own.

## Boundaries

- One trail per invocation; pass the trace id explicitly — never a copied
  example's.
- The procedure never edits `.paseka/skills/` or any backlog file; it only
  launches the analysis run.
- Evidence or it did not happen: a candidate without identifiers
  (run ids, task ids, event kinds, numbers) is an impression, not a lesson.
