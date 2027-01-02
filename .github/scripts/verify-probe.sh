#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Checks a new probe revision before it gets traffic: it must refuse a caller
# without a token, be healthy, report the expected commit, and answer a check.
# ID_TOKEN holds the token.
#
# Usage: ID_TOKEN=... verify-probe.sh URL COMMIT REGION

set -euo pipefail

url="$1" commit="$2" region="$3"
tries="${TRIES:-12}" wait="${WAIT:-5}"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# expect DESCRIPTION STATUS JQ-CONDITION CURL-ARGUMENTS...: the condition is about
# the body, and may be empty. Tries again, because a new URL and a new instance
# need time.
expect() {
  local description="$1" want="$2" condition="$3" got="" try
  shift 3
  for ((try = 1; try <= tries; try++)); do
    : >"$work/body"
    got="$(curl --silent --output "$work/body" --max-time 60 --write-out '%{http_code}' "$@")" || true
    if [[ "$got" == "$want" ]] &&
      { [[ -z "$condition" ]] || jq --exit-status "$condition" "$work/body" >/dev/null; }; then
      echo "ok: $description"
      return 0
    fi
    if ((try < tries)); then sleep "$wait"; fi
  done
  echo "FAILED: $description: status $got, want $want, with this body:" >&2
  head -c 2000 "$work/body" >&2
  return 1
}

# The header goes through a file, so that the token is not in the process list.
header="$work/header"
echo "Authorization: Bearer $ID_TOKEN" >"$header"
with_token() { expect "$@" --header "@$header"; }

with_token "healthy, and runs $commit" 200 ".version == \"$commit\"" "$url/health"
expect "refuses a caller without a token" 403 "" "$url/health"
# A certificate that is read and trusted proves DNS, the network and the roots.
with_token "answers a check" 200 \
  "any(.endpoints[]; .status == \"ok\" and .validation.trusted) and
    .vantage.probe_version == \"$commit\" and .vantage.region == \"$region\"" \
  --header "Content-Type: application/json" \
  --data '{"hostname":"www.google.com","port":443,"protocol":"tls","request_id":"deploy"}' \
  "$url/v1/check"
