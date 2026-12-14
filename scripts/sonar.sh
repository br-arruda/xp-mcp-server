#!/usr/bin/env bash
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

# Not mise's own `.env` loading: it would override a value set in the environment.
value_in_env_file() {
  [ -f .env ] || return 0
  sed -n -E "s/^(export[[:space:]]+)?$1=//p" .env | tail -n 1 |
    sed -E "s/^\"(.*)\"\$/\\1/; s/^'(.*)'\$/\\1/"
}

missing=()
for name in SONAR_TOKEN SONAR_HOST_URL; do
  if [ -z "${!name:-}" ]; then
    value=$(value_in_env_file "$name")
    if [ -z "$value" ]; then
      missing+=("$name")
      continue
    fi
    export "$name=$value"
  fi
done
if [ ${#missing[@]} -gt 0 ]; then
  for name in "${missing[@]}"; do
    echo "$name is not set: export it, or add the line $name=<value> to .env at the root of the repository." >&2
  done
  exit 1
fi

for command in sonar-scanner gh; do
  if ! command -v "$command" >/dev/null; then
    echo "$command is not on the PATH: install it, or, at a push, skip this hook with SKIP=sonar." >&2
    exit 1
  fi
done

branch=$(git symbolic-ref --short -q HEAD) || {
  echo "HEAD is detached: check out the branch to analyse." >&2
  exit 1
}

# The scanner reads the working tree, so it must hold exactly the commit being analysed.
if ! git diff --quiet HEAD --; then
  echo "Tracked files have uncommitted changes: commit or stash them before the analysis." >&2
  exit 1
fi
# pre-commit leaves out the pushed commit when every commit of a new branch is already on a remote,
# and then gives only the local branch.
pushed=${PRE_COMMIT_TO_REF:-${PRE_COMMIT_LOCAL_BRANCH:-}}
if [ -n "$pushed" ] && [ "$(git rev-parse --verify -q "$pushed^{commit}")" != "$(git rev-parse HEAD)" ]; then
  echo "The push sends $pushed, not HEAD: check out the branch you push before pushing it, or skip this hook with SKIP=sonar." >&2
  exit 1
fi

errors=$(mktemp)
trap 'rm -f "$errors"' EXIT
# `gh pr view` also returns the merged and closed pull requests of the branch.
if pull_request=$(gh pr view "$branch" --json state,number,headRefName,baseRefName \
  --template '{{.state}} {{.number}} {{.headRefName}} {{.baseRefName}}' 2>"$errors"); then
  read -r state number head base <<<"$pull_request"
  [ "$state" = OPEN ] || pull_request=""
elif grep -q '^no pull requests found' "$errors"; then
  pull_request=""
else
  cat "$errors" >&2
  echo "Could not ask GitHub for the pull request of $branch; fix gh, or, at a push, skip this hook with SKIP=sonar." >&2
  exit 1
fi

mise run test

if [ -n "$pull_request" ]; then
  sonar-scanner \
    "-Dsonar.pullrequest.key=$number" \
    "-Dsonar.pullrequest.branch=$head" \
    "-Dsonar.pullrequest.base=$base"
else
  sonar-scanner "-Dsonar.branch.name=$branch"
fi
