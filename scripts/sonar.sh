#!/usr/bin/env bash
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

# Not mise's own `.env` loading: it would override a value set in the environment. A carriage
# return or spaces around the value, as a Windows editor or a stray space leaves them, would reach
# the scanner as part of it.
value_in_env_file() {
  [ -f .env ] || return 0
  sed -n -E "s/^(export[[:space:]]+)?$1[[:space:]]*=//p" .env | tail -n 1 | tr -d '\r' |
    sed -E "s/^[[:space:]]+//; s/[[:space:]]+\$//; s/^\"(.*)\"\$/\\1/; s/^'(.*)'\$/\\1/"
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

# `gh pr view <branch>` would read an all-digit branch name as a pull request number.
if ! pull_request=$(gh pr list --head "$branch" --state open --json number,headRefName,baseRefName \
  --jq '.[] | "\(.number) \(.headRefName) \(.baseRefName)"'); then
  echo "Could not ask GitHub for the pull request of $branch: authenticate gh, or, at a push, skip this hook with SKIP=sonar." >&2
  exit 1
fi

mise run test

if [ -n "$pull_request" ]; then
  read -r number head base <<<"${pull_request%%$'\n'*}"
  sonar-scanner \
    "-Dsonar.pullrequest.key=$number" \
    "-Dsonar.pullrequest.branch=$head" \
    "-Dsonar.pullrequest.base=$base"
else
  sonar-scanner "-Dsonar.branch.name=$branch"
fi
