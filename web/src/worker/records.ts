// SPDX-License-Identifier: AGPL-3.0-only

// A stalled database must not keep the visitor waiting.
const timeoutMs = 3_000;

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
 * write that fails or takes too long is logged and never stops the check. An
 * unfinished record that arrives late never replaces a finished one.
 */
export async function saveRecord(
  db: D1Database,
  record: RequestRecord,
): Promise<void> {
  try {
    const query = db
      .prepare(
        `INSERT INTO requests (
           request_id, received_at, finished_at, visitor_ip, hostname_sent,
           hostname, outcome, error_code, probe_wait_ms, failure_cause,
           original_request_id, country, browser, result
         ) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14)
         ON CONFLICT (request_id) DO UPDATE SET
           finished_at = ?3, outcome = ?7, error_code = ?8, probe_wait_ms = ?9,
           failure_cause = ?10, result = ?14
         WHERE ?7 IS NOT NULL`,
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
    await inTime(query);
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
 * or null. If D1 cannot be read in time, there is none.
 */
export async function findResult(
  db: D1Database,
  hostname: string,
  after: number,
  requestId: string,
): Promise<StoredResult | null> {
  try {
    const query = db
      .prepare(
        `SELECT request_id, finished_at, result FROM requests
         WHERE outcome = 'completed' AND hostname = ? AND finished_at > ?
         ORDER BY finished_at DESC LIMIT 1`,
      )
      .bind(hostname, after)
      .first<{ request_id: string; finished_at: number; result: string }>();
    const row = await inTime(query);
    return (
      row && {
        requestId: row.request_id,
        finishedAt: row.finished_at,
        json: row.result,
      }
    );
  } catch (error) {
    console.error({
      message: "cache not read",
      request_id: requestId,
      error: String(error),
    });
    return null;
  }
}

async function inTime<T>(query: Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(() => {
      reject(new Error("no answer from D1 in time"));
    }, timeoutMs);
  });
  try {
    return await Promise.race([query, timeout]);
  } finally {
    clearTimeout(timer);
  }
}
