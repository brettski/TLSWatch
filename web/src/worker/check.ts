// SPDX-License-Identifier: AGPL-3.0-only

// POST /api/check. The request, the answers and the order of the steps are in
// docs/spec.md.

import { readHostname } from "../shared/hostname";
import { type CheckResult, parseResult } from "../shared/result";
import { callProbe } from "./probe";
import { findResult, type RequestRecord, saveRecord } from "./records";
import { type ErrorCode, errorResponse, jsonResponse } from "./responses";
import { parseJson, readText } from "./text";
import { checkToken, type Fetch } from "./turnstile";

export interface Services {
  db: D1Database;
  probeUrl: string;
  /** Signs in to the probe. */
  probeFetch: Fetch;
  turnstileSecret: string;
  turnstileFetch: Fetch;
}

const maxBodyBytes = 16_384;
const maxFieldLength = 2_048;
const cacheMs = 60_000;

type Answer =
  | { status: "new"; json: string; probeWaitMs: number }
  | { status: "cached"; json: string; finishedAt: number; originalId: string }
  | { status: "refused"; code: ErrorCode; probeWaitMs?: number }
  | {
      status: "failed";
      code: ErrorCode;
      cause: RequestRecord["failureCause"];
      probeWaitMs?: number;
    };

export async function handleCheck(
  request: Request,
  requestId: string,
  services: Services,
): Promise<Response> {
  const record: RequestRecord = {
    requestId,
    receivedAt: Date.now(),
    finishedAt: null,
    visitorIp: request.headers.get("CF-Connecting-IP"),
    hostnameSent: null,
    hostname: null,
    outcome: null,
    errorCode: null,
    probeWaitMs: null,
    failureCause: null,
    originalRequestId: null,
    country:
      typeof request.cf?.country === "string" ? request.cf.country : null,
    browser: request.headers.get("User-Agent")?.slice(0, 512) ?? null,
    result: null,
  };
  let answer: Answer;
  try {
    answer = await answerCheck(request, record, services);
  } catch (error) {
    console.error({
      message: "check failed",
      request_id: requestId,
      error: String(error),
    });
    answer = { status: "failed", code: "internal_error", cause: "internal" };
  }
  const now = Date.now();
  await saveRecord(services.db, finish(record, answer, now));
  return respond(answer, requestId, now);
}

/** Follows the steps, and fills in the hostname of the record on the way. */
async function answerCheck(
  request: Request,
  record: RequestRecord,
  services: Services,
): Promise<Answer> {
  const fields = await readFields(request);
  if (fields === null) {
    return { status: "refused", code: "invalid_request" };
  }
  record.hostnameSent = fields.hostname.slice(0, 256);
  const input =
    fields.hostname.length > maxFieldLength
      ? null
      : readHostname(fields.hostname);
  if (input?.status !== "ok") {
    return { status: "refused", code: "invalid_hostname" };
  }
  const { hostname } = input;
  record.hostname = hostname;

  const botCheck = await checkToken(
    services.turnstileFetch,
    services.turnstileSecret,
    fields.token,
    record.visitorIp,
    record.requestId,
  );
  if (botCheck !== "passed") {
    return {
      status: "refused",
      code: botCheck === "failed" ? "bot_check_failed" : "control_unavailable",
    };
  }

  const stored = await findResult(
    services.db,
    hostname,
    Date.now() - cacheMs,
    record.requestId,
  );
  if (stored !== null && isComplete(parseResult(parseJson(stored.json)))) {
    return {
      status: "cached",
      json: stored.json,
      finishedAt: stored.finishedAt,
      originalId: stored.requestId,
    };
  }

  // Saved first, so that a check that is cut off leaves a record too.
  await saveRecord(services.db, record);
  const start = Date.now();
  const answer = await callProbe(
    services.probeFetch,
    services.probeUrl,
    hostname,
    record.requestId,
  );
  const probeWaitMs = Date.now() - start;
  switch (answer.status) {
    case "completed":
      return { status: "new", json: answer.json, probeWaitMs };
    case "refused":
      return { status: "refused", code: answer.code, probeWaitMs };
    case "failed":
      return {
        status: "failed",
        code: "probe_failed",
        cause: answer.cause,
        probeWaitMs,
      };
    default:
      return answer satisfies never;
  }
}

async function readFields(
  request: Request,
): Promise<{ hostname: string; token: string } | null> {
  const type = request.headers.get("Content-Type")?.split(";")[0]?.trim();
  if (type?.toLowerCase() !== "application/json") {
    return null;
  }
  const body = await readText(request.body, maxBodyBytes);
  const data = body === null ? undefined : parseJson(body);
  if (
    typeof data !== "object" ||
    data === null ||
    !("hostname" in data) ||
    typeof data.hostname !== "string" ||
    !("turnstile_token" in data) ||
    typeof data.turnstile_token !== "string" ||
    data.turnstile_token === "" ||
    data.turnstile_token.length > maxFieldLength
  ) {
    return null;
  }
  return { hostname: data.hostname, token: data.turnstile_token };
}

/** Whether a new check would likely give the same answer. */
function isComplete(result: CheckResult | null): boolean {
  return (
    result !== null &&
    (result.dns.status === "ok" ||
      result.dns.status === "name_not_found" ||
      result.dns.status === "no_addresses") &&
    result.endpoints.every((endpoint) => endpoint.status !== "not_tested")
  );
}

function finish(
  record: RequestRecord,
  answer: Answer,
  now: number,
): RequestRecord {
  const finished = { ...record, finishedAt: now };
  switch (answer.status) {
    case "new":
      return {
        ...finished,
        outcome: "completed",
        probeWaitMs: answer.probeWaitMs,
        result: answer.json,
      };
    case "cached":
      return {
        ...finished,
        outcome: "cached",
        originalRequestId: answer.originalId,
      };
    case "refused":
      return {
        ...finished,
        outcome: "refused",
        errorCode: answer.code,
        probeWaitMs: answer.probeWaitMs ?? null,
      };
    case "failed":
      return {
        ...finished,
        outcome: "failed",
        errorCode: answer.code,
        failureCause: answer.cause,
        probeWaitMs: answer.probeWaitMs ?? null,
      };
    default:
      return answer satisfies never;
  }
}

function respond(answer: Answer, requestId: string, now: number): Response {
  switch (answer.status) {
    case "new":
    case "cached": {
      // Replaces the id, so that nobody sees the one of another visitor's check.
      const result: unknown = parseJson(answer.json);
      return jsonResponse(200, {
        request_id: requestId,
        cached_seconds:
          answer.status === "cached"
            ? Math.floor((now - answer.finishedAt) / 1000)
            : null,
        result: Object.assign({}, result, { request_id: requestId }),
      });
    }
    case "refused":
    case "failed":
      return errorResponse(answer.code, requestId);
    default:
      return answer satisfies never;
  }
}
