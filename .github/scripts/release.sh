#!/usr/bin/env bash
set -euo pipefail

fail() { echo "$*" >&2; exit 1; }

validate_version() {
  [[ "$1" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] ||
    fail "Release version must be vMAJOR.MINOR.PATCH."
}

check_tag() {
  local ref="refs/tags/$RELEASE_VERSION" listing existing peeled
  # A failed lookup must not be mistaken for a missing tag.
  listing=$(git ls-remote --tags origin "$ref" "$ref^{}") || fail "Unable to read remote tags."
  existing=$(awk -v ref="$ref" '$2 == ref {print $1}' <<< "$listing")
  peeled=$(awk -v ref="$ref^{}" '$2 == ref {print $1}' <<< "$listing")
  if [[ -n "$existing" ]]; then
    [[ "${peeled:-$existing}" == "$GITHUB_SHA" ]] ||
      fail "Tag $RELEASE_VERSION already points to a different commit."
    return 0
  fi
  return 1
}

prepare() {
  validate_version "$RELEASE_VERSION"
  [[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" ]] || fail "Unexpected checkout."
  case "$GITHUB_REF" in
    refs/heads/main) ;;
    "refs/tags/$RELEASE_VERSION") ;;
    *) fail "Releases must target main or the requested version tag." ;;
  esac
  git merge-base --is-ancestor "$GITHUB_SHA" refs/remotes/origin/main ||
    fail "Release commit must be in main history."
  if check_tag; then
    :
  elif [[ "$GITHUB_REF" == refs/tags/* ]]; then
    fail "Release tag is missing."
  fi
}

case "${1:-}" in
  detect)
    version=$(cat VERSION)
    validate_version "$version"
    if [[ "$GITHUB_EVENT_NAME" == push && "$GITHUB_REF" == refs/heads/main ]]; then
      git cat-file -e "$PREVIOUS_SHA^{commit}" || fail "Previous main commit is unavailable."
      previous=$(git show "$PREVIOUS_SHA:VERSION" 2>/dev/null || true)
      if [[ "$version" != "$previous" ]]; then
        printf 'version=%s\n' "$version" >> "$GITHUB_OUTPUT"
      fi
    fi
    ;;
  prepare)
    prepare
    ;;
  tag)
    prepare
    if ! check_tag; then
      gh api --method POST "repos/$GITHUB_REPOSITORY/git/refs" \
        -f "ref=refs/tags/$RELEASE_VERSION" -f "sha=$GITHUB_SHA" >/dev/null
      check_tag || fail "Created tag could not be verified."
    fi
    ;;
  *) fail "Usage: release.sh detect|prepare|tag" ;;
esac
