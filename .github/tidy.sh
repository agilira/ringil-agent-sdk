#!/usr/bin/env bash
# tidy.sh REF: of the results CI keeps for REF, each group's newest copy
# alone stays. Every run leaves a copy, 4 GB in all, and GitHub keeps
# 10 GB for the whole repository.
set -euo pipefail
gh api --paginate "repos/$GITHUB_REPOSITORY/actions/caches?per_page=100&ref=$1" -q '.actions_caches[]' |
  jq -rs 'map(. + (.key | capture("^(?<group>(library|modules|cli [0-9]+|vet)-[A-Za-z]+)-")))
    | group_by(.group)[] | sort_by(.created_at) | .[:-1][] | "\(.id) \(.group)"' |
  while read -r id group; do
    gh api -X DELETE "repos/$GITHUB_REPOSITORY/actions/caches/$id" </dev/null >/dev/null && echo "$group: an older copy left out"
  done
