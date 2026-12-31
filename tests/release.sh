#!/usr/bin/env bash
set -euo pipefail

script="$(cd "$(dirname "$0")/.." && pwd)/.github/scripts/release.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_AUTHOR_NAME=Test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=Test GIT_COMMITTER_EMAIL=test@example.invalid
git init -q --bare "$tmp/origin"
git init -q -b main "$tmp/work"
cd "$tmp/work"
git remote add origin "$tmp/origin"
git commit --allow-empty -qm bootstrap
bootstrap=$(git rev-parse HEAD)
printf 'v0.1.0\n' > VERSION
git add VERSION
git commit -qm initial
first=$(git rev-parse HEAD)
git tag v0.1.0
printf 'v0.1.1\n' > VERSION
git commit -qam release
export GITHUB_SHA=$(git rev-parse HEAD)
git push -q -u origin main --tags
export GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/main PREVIOUS_SHA="$first"
export GITHUB_OUTPUT="$tmp/output"
: > "$GITHUB_OUTPUT"
bash "$script" detect
grep -qx 'version=v0.1.1' "$GITHUB_OUTPUT"
# Initial addition of VERSION also counts as an explicit release request.
: > "$GITHUB_OUTPUT"
PREVIOUS_SHA="$bootstrap" bash "$script" detect
grep -qx 'version=v0.1.1' "$GITHUB_OUTPUT"

# Normal pushes and PRs do not request publication.
: > "$GITHUB_OUTPUT"
PREVIOUS_SHA="$GITHUB_SHA" bash "$script" detect
test ! -s "$GITHUB_OUTPUT"
GITHUB_EVENT_NAME=pull_request bash "$script" detect
test ! -s "$GITHUB_OUTPUT"

reject() {
  if "$@" >/dev/null 2>&1; then
    echo "Unexpected success: $*" >&2
    exit 1
  fi
}
export RELEASE_VERSION=v0.1.1
bash "$script" prepare
reject env RELEASE_VERSION=v0.1.0 bash "$script" prepare
reject env RELEASE_VERSION='v0.1.1;echo bad' bash "$script" prepare
reject env GITHUB_REF=refs/heads/feature bash "$script" prepare
reject env GITHUB_REF=refs/tags/v0.1.1 bash "$script" prepare

# Existing matching lightweight and annotated tags are accepted, not moved.
git tag v0.1.1
git tag -a v0.1.2 -m test
git push -q origin --tags
GITHUB_REF=refs/tags/v0.1.1 bash "$script" prepare
RELEASE_VERSION=v0.1.2 GITHUB_REF=refs/tags/v0.1.2 bash "$script" prepare
bash "$script" tag

# Mock only the tag creation API to test the exact requested ref and commit.
mkdir "$tmp/bin"
cat > "$tmp/bin/gh" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
[[ "$*" == "api --method POST repos/test/repo/git/refs -f ref=refs/tags/v0.1.3 -f sha=$GITHUB_SHA" ]]
git tag v0.1.3 "$GITHUB_SHA"
git push -q origin refs/tags/v0.1.3
MOCK
chmod +x "$tmp/bin/gh"
PATH="$tmp/bin:$PATH" GITHUB_REPOSITORY=test/repo RELEASE_VERSION=v0.1.3 bash "$script" tag
test "$(git ls-remote --tags origin refs/tags/v0.1.3 | cut -f1)" = "$GITHUB_SHA"

# A remote lookup failure must never create a tag.
git remote set-url origin "$tmp/missing"
reject bash "$script" prepare
echo "Release trigger and tag validation passed."
