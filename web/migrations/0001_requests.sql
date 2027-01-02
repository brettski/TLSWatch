-- SPDX-License-Identifier: AGPL-3.0-only

-- One row for each POST /api/check. The fields are in docs/spec.md, under
-- "Request records and contacts". Times are in milliseconds since 1970.
CREATE TABLE requests (
  request_id TEXT PRIMARY KEY,
  received_at INTEGER NOT NULL,
  finished_at INTEGER,
  visitor_ip TEXT,
  hostname_sent TEXT,
  hostname TEXT,
  outcome TEXT,
  error_code TEXT,
  probe_wait_ms INTEGER,
  failure_cause TEXT,
  original_request_id TEXT,
  country TEXT,
  browser TEXT,
  result TEXT
) STRICT;

-- For the cache.
CREATE INDEX requests_by_hostname ON requests (hostname, finished_at)
WHERE outcome = 'completed';
