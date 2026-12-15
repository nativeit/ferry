#!/usr/bin/env bash
# Semantic versioning from git tags and Conventional Commits.
#
#   scripts/version.sh current        latest stable tag (or v0.0.0)
#   scripts/version.sh describe       version string for builds (git describe)
#   scripts/version.sh bump           major|minor|patch|none since the latest stable tag
#   scripts/version.sh next           next stable version, e.g. v0.3.0
#   scripts/version.sh next-rc        next release candidate, e.g. v0.3.0-rc.2
#   scripts/version.sh notes          release notes (commits since the latest stable tag)
#
# Bump rules (since the latest stable tag):
#   "BREAKING CHANGE" in a body, or "type!:" in a subject  -> major (minor while < v1.0.0)
#   "feat:" / "feat(scope):"                               -> minor
#   anything else                                          -> patch
set -euo pipefail

stable_re='^v[0-9]+\.[0-9]+\.[0-9]+$'

current() {
  local t
  t=$(git tag --list 'v*' --sort=-v:refname | grep -E "$stable_re" | head -n1 || true)
  echo "${t:-v0.0.0}"
}

range() {
  local cur; cur=$(current)
  if git rev-parse -q --verify "refs/tags/$cur" >/dev/null; then echo "$cur..HEAD"; else echo "HEAD"; fi
}

bump() {
  local r subjects bodies
  r=$(range)
  subjects=$(git log --format='%s' "$r" 2>/dev/null || true)
  bodies=$(git log --format='%b' "$r" 2>/dev/null || true)
  if [ -z "$subjects" ]; then echo none; return; fi
  if grep -qE '^[a-z]+(\([^)]*\))?!:' <<<"$subjects" || grep -q 'BREAKING CHANGE' <<<"$bodies"; then
    echo major
  elif grep -qE '^feat(\([^)]*\))?:' <<<"$subjects"; then
    echo minor
  else
    echo patch
  fi
}

next() {
  local cur b major minor patch
  cur=$(current); b=$(bump)
  IFS=. read -r major minor patch <<<"${cur#v}"
  case "$b" in
    major) if [ "$major" -eq 0 ]; then minor=$((minor + 1)); patch=0; else major=$((major + 1)); minor=0; patch=0; fi ;;
    minor) minor=$((minor + 1)); patch=0 ;;
    patch) patch=$((patch + 1)) ;;
    none)  echo "$cur"; return ;;
  esac
  echo "v${major}.${minor}.${patch}"
}

next_rc() {
  local base n
  base=$(next)
  n=$(git tag --list "${base}-rc.*" | sed -E 's/.*-rc\.([0-9]+)$/\1/' | sort -n | tail -n1)
  echo "${base}-rc.$(( ${n:-0} + 1 ))"
}

notes() {
  local r; r=$(range)
  echo "## Changes since $(current)"
  echo
  git log --format='- %s (%h)' --no-merges "$r"
}

describe() {
  git describe --tags --always --dirty --match 'v*' 2>/dev/null || echo "v0.0.0-dev"
}

case "${1:-}" in
  current) current ;;
  describe) describe ;;
  bump) bump ;;
  next) next ;;
  next-rc) next_rc ;;
  notes) notes ;;
  *) sed -n '2,15p' "$0"; exit 2 ;;
esac
