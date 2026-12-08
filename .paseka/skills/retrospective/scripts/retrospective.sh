#!/bin/sh
# retrospective.sh — one command to start a read-only retrospective on a
# finished flight trail.
#
#   sh retrospective.sh trace-abc123
#   sh retrospective.sh trace-abc123 --intent chronicle
#   sh retrospective.sh trace-abc123 --intent task --body "…"
#
# Resolves the trail's work completion, then launches the Archivist as an
# analysis run (--purpose analysis --analysis-of <completionId>): its honey,
# tokens, failures, and notes land in byPurpose.analysis on the original trail
# and never reopen the work revision, hold the completion, or block the merge.
# A trail with no work completion is refused — there is nothing to analyze.
set -eu

usage() {
  cat <<'USAGE'
usage: retrospective.sh <traceId> [--intent skill|task|chronicle] [--body "..."]
                        [--root COLONY_ROOT]

  <traceId>      the finished flight trail to study
  --intent       archivist intent (default: skill)
  --body         task body (default follows the intent)
  --root         colony root (default: git checkout holding this script, or
                 PASEKA_COLONY_ROOT)
USAGE
}

BIN=${PASEKA_BIN:-paseka}
TRACE=
INTENT=skill
BODY=
ROOT=${PASEKA_COLONY_ROOT:-}

while [ $# -gt 0 ]; do
  case "$1" in
    --intent) INTENT=${2:-}; shift 2 ;;
    --body) BODY=${2:-}; shift 2 ;;
    --root) ROOT=${2:-}; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    -*) echo "retrospective.sh: unknown argument: $1" >&2; usage >&2; exit 2 ;;
    *) if [ -n "$TRACE" ]; then
         echo "retrospective.sh: trace id given twice: $1" >&2; exit 2
       fi
       TRACE=$1; shift ;;
  esac
done

[ -n "$TRACE" ] || { echo "retrospective.sh: no trace id" >&2; usage >&2; exit 2; }
case "$INTENT" in
  skill|task|chronicle) ;;
  *) echo "retrospective.sh: --intent must be skill, task, or chronicle" >&2; exit 2 ;;
esac

command -v "$BIN" >/dev/null 2>&1 || { echo "retrospective.sh: $BIN not found; set PASEKA_BIN" >&2; exit 2; }
command -v jq >/dev/null 2>&1 || { echo "retrospective.sh: jq is required" >&2; exit 2; }

# Resolve the colony root: an explicit --root wins, then the environment,
# then the git checkout the script lives in (worktree or primary), then the
# directory walk skills/<name>/scripts → colony. The git common dir is
# authoritative: from a worktree or a frozen config copy it resolves to the
# primary checkout, which is the colony that owns the runs.
if [ -z "$ROOT" ]; then
  here=$(cd "$(dirname "$0")" && pwd)
  if command -v git >/dev/null 2>&1 \
     && common=$(cd "$here" && git rev-parse --path-format=absolute --git-common-dir 2>/dev/null); then
    ROOT=$(dirname "$common")
  fi
  if ! [ -f "$ROOT/.paseka/colony.yaml" ]; then
    ROOT=$(dirname "$(dirname "$here")")
  fi
  [ -f "$ROOT/.paseka/colony.yaml" ] \
    || { echo "retrospective.sh: cannot resolve the colony root; pass --root" >&2; exit 2; }
fi
[ -f "$ROOT/.paseka/colony.yaml" ] \
  || { echo "retrospective.sh: not a colony root: $ROOT" >&2; exit 2; }

METRICS=$("$BIN" -C "$ROOT" inspect metrics --trace "$TRACE" --json 2>/dev/null) || {
  echo "retrospective.sh: cannot read trail $TRACE — check the trace id" >&2
  exit 1
}
COMPLETION=$(printf '%s' "$METRICS" | jq -r '.work.completion.completionId // empty')
[ -n "$COMPLETION" ] || {
  echo "retrospective.sh: $TRACE has no work completion — nothing to analyze" >&2
  echo "a failed, running, or record-damaged trail cannot be studied; see the SKILL.md" >&2
  exit 1
}

if [ -z "$BODY" ]; then
  case "$INTENT" in
    skill) BODY="Propose at most one reusable procedure from this trail." ;;
    task) BODY="Audit this finished trail and draft what should be remembered." ;;
    chronicle) BODY="Chronicle this trail: find the patterns worth keeping." ;;
  esac
fi

printf 'retrospective: trail %s · completion %s · intent %s\n' "$TRACE" "$COMPLETION" "$INTENT"
if ! "$BIN" -C "$ROOT" bee run archivist --trace "$TRACE" \
     --purpose analysis --analysis-of "$COMPLETION" \
     --intent "$INTENT" --body "$BODY"; then
  echo "retrospective.sh: analysis run failed; a failed analysis is an analysis failure, not a failure of the work" >&2
  exit 1
fi

case "$INTENT" in
  skill) printf 'decide the proposal: %s -C %s skills proposals --trace %s\n' "$BIN" "$ROOT" "$TRACE" ;;
  *) printf 'read the audit: %s/.paseka/runs/%s/artifacts/\n' "$ROOT" "$TRACE" ;;
esac
