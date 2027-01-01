#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Prints the commit of the previous run on main, if that run deployed what it
# had to. Otherwise prints an empty line, because what is live is then unknown:
# the run failed, or deploys were off. Uses gh and the variables of a CI run.

set -euo pipefail

# A fork's branch can be called main too, so runs for pull requests are left out.
run="$(gh api "repos/$GITHUB_REPOSITORY/actions/workflows/ci.yml/runs?branch=main&per_page=100" |
  jq -r --argjson current "$GITHUB_RUN_NUMBER" '
    [.workflow_runs[]
      | select(.event == "push" or .event == "workflow_dispatch")
      | select(.run_number < $current)]
    | max_by(.run_number)
    | select(.conclusion == "success")
    | "\(.id) \(.head_sha)"')"

commit=""
if [[ -n "$run" ]]; then
  # With deploys off, the run succeeds but this job is skipped.
  changes="$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/${run% *}/jobs?per_page=100" |
    jq -r '.jobs[] | select(.name == "changes") | .conclusion')"
  if [[ "$changes" == success ]]; then commit="${run#* }"; fi
fi
echo "$commit"
