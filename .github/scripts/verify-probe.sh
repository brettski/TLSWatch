#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Checks a new probe revision before it gets traffic: it must refuse a caller
# without a token, be healthy, report the expected commit, and answer a check.
# ID_TOKEN holds the token.
#
# Usage: ID_TOKEN=... verify-probe.sh URL COMMIT

set -euo pipefail

url="$1" commit="$2"
tries="${TRIES:-12}" wait="${WAIT:-5}"

# POST /v1/check is not built yet. The change that builds it must put 200 here
# and in verify-probe-test.sh, and test the result: until then, its deploy stops
# before it gets traffic.
check_status=501

# expect DESCRIPTION STATUS CURL-ARGUMENTS...: tries again, because a new URL
# and a new instance need time.
expect() {
  local description="$1" want="$2" got="" try
  shift 2
  for ((try = 1; try <= tries; try++)); do
    got="$(curl --silent --output /dev/null --max-time 60 --write-out '%{http_code}' "$@")" || true
    if [[ "$got" == "$want" ]]; then
      echo "ok: $description"
      return 0
    fi
    if ((try < tries)); then sleep "$wait"; fi
  done
  echo "FAILED: $description: status $got, want $want" >&2
  return 1
}

# The header goes through a file, so that the token is not in the process list.
header="$(mktemp)"
trap 'rm -f "$header"' EXIT
echo "Authorization: Bearer $ID_TOKEN" >"$header"
with_token() { expect "$@" --header "@$header"; }

with_token "healthy" 200 "$url/health"
version="$(curl --silent --show-error --fail --retry 5 --retry-all-errors \
  --max-time 60 --header "@$header" "$url/health" | jq -r .version)"
if [[ "$version" != "$commit" ]]; then
  echo "FAILED: version: got '$version', want '$commit'" >&2
  exit 1
fi
echo "ok: runs $commit"
expect "refuses a caller without a token" 403 "$url/health"
with_token "answers a check" "$check_status" \
  --header "Content-Type: application/json" \
  --data '{"hostname":"www.google.com","port":443,"protocol":"tls","request_id":"deploy"}' \
  "$url/v1/check"
