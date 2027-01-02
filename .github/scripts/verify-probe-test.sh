#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Tests verify-probe.sh. Needs curl, jq and python3.

set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work="$(mktemp -d)"
server=""
trap '[[ -z "$server" ]] || kill "$server"; rm -rf "$work"' EXIT
failed=0

# same NAME WANT GOT
same() {
  if [[ "$3" == "$2" ]]; then
    echo "pass: $1"
  else
    echo "FAIL: $1: got '$3', want '$2'" >&2
    failed=1
  fi
}

cd "$work"

# A stand-in for Cloud Run: /MODE/health and /MODE/v1/check.
cat >server.py <<'PY'
import http.server
import json

seen = {}

class Handler(http.server.BaseHTTPRequestHandler):
    def answer(self):
        _, mode, path = self.path.split("/", 2)
        token = self.headers.get("Authorization") == "Bearer secret"
        seen[mode] = seen.get(mode, 0) + 1
        self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if mode == "slow" and seen[mode] < 3:
            status = 404
        elif not token and mode != "public":
            status = 403
        elif path == "health":
            status = 503 if mode == "unhealthy" else 200
        else:
            # Written out: the status that the probe's POST /v1/check has today.
            status = 501 if self.command == "POST" and mode != "broken" else 500
        self.send_response(status)
        self.end_headers()
        if path == "health":
            version = "old" if mode == "outdated" else "new"
            self.wfile.write(json.dumps({"status": "ok", "version": version}).encode())

    do_GET = do_POST = answer

    def log_message(self, *args):
        pass

httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
print(httpd.server_port, flush=True)
httpd.serve_forever()
PY
python3 server.py >port &
server=$!
for _ in {1..50}; do
  if [[ -s port ]]; then break; fi
  sleep 0.1
done

verify() {
  if NO_PROXY=127.0.0.1 no_proxy=127.0.0.1 TRIES=4 WAIT=0 ID_TOKEN="$2" \
    "$here/verify-probe.sh" "http://127.0.0.1:$(cat port)/$1" new >/dev/null 2>&1; then
    echo passes
  else
    echo fails
  fi
}

same "good revision" passes "$(verify good secret)"
same "revision that needs time" passes "$(verify slow secret)"
same "open to everyone" fails "$(verify public secret)"
same "unhealthy" fails "$(verify unhealthy secret)"
same "another commit" fails "$(verify outdated secret)"
same "check is broken" fails "$(verify broken secret)"
same "token refused" fails "$(verify good other)"

exit "$failed"
