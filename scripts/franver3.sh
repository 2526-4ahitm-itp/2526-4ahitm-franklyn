#!/usr/bin/env bash
# recreates the version from flake.nix project-version
# dependencies:
# - bash, git, grep -E
# - coreutils (cat, cut)
set -euo pipefail

die() { printf 'version: error: %s\n' "$*" >&2; exit 1; }

for tool in git cat cut grep; do
  command -v "$tool" >/dev/null 2>&1 || die "missing tool: $tool"
done

[ -f VERSION ] || die "VERSION not found in $(pwd)"
[ -r VERSION ] || die "VERSION not readable"

project_version=$(cat VERSION; printf x)
project_version=${project_version%x}
project_version=${project_version%$'\n'}

[ -n "$project_version" ] || die "VERSION is empty"
printf '%s' "$project_version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' \
  || die "VERSION is not X.Y.Z or X.Y.Z-<pre>: '$project_version'"

git_err=$(git rev-parse --is-inside-work-tree 2>&1) || die "git: $git_err"
head=$(git rev-parse --verify -q HEAD) || die "repository has no HEAD commit"

case $project_version in
  *-dev*) ;;
  *)      printf '%s' "$project_version"; exit 0 ;;
esac

short=$(printf %s "$head" | cut -c1-7)
status=$(git status --porcelain --untracked-files=no --ignore-submodules=all) || die "git status failed"
# flake.nix: self.revCount only exists for a clean tree
if [ -n "$status" ]; then
  rev="$short-dirty"
  count_str="."
else
  rev="$short"
  count=$(git rev-list --count HEAD) || die "git rev-list failed"
  count_str=".$count."
fi

# flake.nix: builtins.getEnv "FRANKLYN_PR" (needs --impure)
pr=${FRANKLYN_PR:-}

if [ -z "$pr" ]; then
  printf '%s%sg%s' "$project_version" "$count_str" "$rev"
else
  printf '%s.pr%s%sg%s' "$project_version" "$pr" "$count_str" "$rev"
fi
