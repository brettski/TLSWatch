// SPDX-License-Identifier: AGPL-3.0-only

/** One request to check a hostname. The fields are in docs/spec.md. */
export interface RequestRecord {
  requestId: string;
  receivedAt: number;
  finishedAt: number | null;
  visitorIp: string | null;
  hostnameSent: string | null;
  hostname: string | null;
  outcome: "completed" | "cached" | "refused" | "limited" | "failed" | null;
  errorCode: string | null;
  probeWaitMs: number | null;
  failureCause: "timeout" | "unreachable" | "error" | "internal" | null;
  /** The check that a cached answer came from, which holds the result. */
  originalRequestId: string | null;
  country: string | null;
  browser: string | null;
  result: string | null;
}

/**
 * Adds a record, or completes the one saved before the probe was called. A
 * failed write is logged and never stops the check.
 */
export async function saveRecord(
  db: D1Database,
  record: RequestRecord,
): Promise<void> {
  try {
    await db
      .prepare(
        `INSERT INTO requests (
           request_id, received_at, finished_at, visitor_ip, hostname_sent,
           hostname, outcome, error_code, probe_wait_ms, failure_cause,
           original_request_id, country, browser, result
         ) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14)
         ON CONFLICT (request_id) DO UPDATE SET
           finished_at = ?3, outcome = ?7, error_code = ?8, probe_wait_ms = ?9,
           failure_cause = ?10, result = ?14`,
      )
      .bind(
        record.requestId,
        record.receivedAt,
        record.finishedAt,
        record.visitorIp,
        record.hostnameSent,
        record.hostname,
        record.outcome,
        record.errorCode,
        record.probeWaitMs,
        record.failureCause,
        record.originalRequestId,
        record.country,
        record.browser,
        record.result,
      )
      .run();
  } catch (error) {
    console.error({
      message: "record not saved",
      request_id: record.requestId,
      error: String(error),
    });
  }
}

export interface StoredResult {
  requestId: string;
  finishedAt: number;
  json: string;
}

/**
 * Returns the newest completed check of a hostname that finished after a time,
 * or null. If D1 cannot be read, there is none.
 */
export async function findResult(
  db: D1Database,
  hostname: string,
  after: number,
): Promise<StoredResult | null> {
  try {
    const row = await db
      .prepare(
        `SELECT request_id, finished_at, result FROM requests
         WHERE outcome = 'completed' AND hostname = ? AND finished_at > ?
         ORDER BY finished_at DESC LIMIT 1`,
      )
      .bind(hostname, after)
      .first<{ request_id: string; finished_at: number; result: string }>();
    return (
      row && {
        requestId: row.request_id,
        finishedAt: row.finished_at,
        json: row.result,
      }
    );
  } catch (error) {
    console.error({ message: "cache not read", error: String(error) });
    return null;
  }
}
