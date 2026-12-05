#!/bin/sh
# Reference subscription condition for an optional presenter Bee.
#
# The runtime runs this from the trace worktree (condition.workspace: trace)
# and resolves the script from the trail's pinned configuration tree
# ($CONFIG_ROOT), never from the proposal under review.
#
# Exit 0 runs the reaction, exit 1 skips it, and exit 2 or above is an error.
# The threshold and comparison base are colony configuration in the presenter's
# condition block, so changing the fixture changes the verdict.
set -eu

threshold="${MIN_DIFF_LINES:?MIN_DIFF_LINES must be set by the subscription condition}"
base="${DIFF_BASE:-main}"
workspace="${PASEKA_WORKSPACE:-$PWD}"

if ! merge_base=$(git merge-base HEAD "$base" 2>/dev/null); then
  echo "diff-large: cannot resolve a merge base with $base" >&2
  exit 2
fi

lines=$(git diff --numstat "$merge_base" -- . | awk '{ added += $1; removed += $2 } END { print added + removed }')
echo "diff-large: ${lines} changed lines (threshold ${threshold}) in ${workspace}"

if [ "$lines" -ge "$threshold" ]; then
  exit 0
fi
exit 1
