#!/usr/bin/env bash
# recreates the version from flake.nix project-version
# dependencies:
# - bash, git, grep -E
# - gnu coreutils (cat, cut, date -d, sed -E)
set -euo pipefail

die() { printf 'version: error: %s\n' "$*" >&2; exit 1; }

for tool in git cat cut date sed grep; do
  command -v "$tool" >/dev/null 2>&1 || die "missing tool: $tool"
done
date -u -d @0 +%Y >/dev/null 2>&1 || die "date is not GNU coreutils (no -d support)"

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
  *)      printf '%s\n' "$project_version"; exit 0 ;;
esac

short=$(printf %s "$head" | cut -c1-7)
status=$(git status --porcelain --untracked-files=no --ignore-submodules=all) || die "git status failed"
if [ -n "$status" ]; then
  rev="$short-dirty"
else
  rev="$short"
fi

ts=$(git show -s --format=%ct HEAD) || die "cannot read HEAD commit time"
last_modified_date=$(date -u -d "@$ts" +%Y%m%d%H%M%S) || die "cannot format commit time '$ts'"
date=$(printf %s "$last_modified_date" | sed -E 's/^(.{4})(.{2})(.{2}).*/\1-\2-\3/')

printf '%s.%s.g%s' "$project_version" "$date" "$rev"
