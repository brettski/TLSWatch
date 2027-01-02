// SPDX-License-Identifier: AGPL-3.0-only

import { type CheckResult, parseResult } from "../shared/result";
import { parseJson, readText } from "./text";
import type { Fetch } from "./turnstile";

export type ProbeAnswer =
  | { status: "completed"; json: string; result: CheckResult }
  | { status: "refused"; code: "invalid_hostname" | "reserved_hostname" }
  | { status: "failed"; cause: "timeout" | "unreachable" | "error" };

// 15 seconds for the check, and 10 to sign in and to start an instance.
const timeoutMs = 25_000;
// The probe keeps a result under 256 KiB.
const maxBytes = 300 * 1024;

/** Runs one check. The fetch signs in to the probe. */
export async function callProbe(
  fetch: Fetch,
  probeUrl: string,
  hostname: string,
  requestId: string,
): Promise<ProbeAnswer> {
  let status: number;
  let json: string | null;
  try {
    const response = await fetch(`${probeUrl}/v1/check`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        hostname,
        port: 443,
        protocol: "tls",
        request_id: requestId,
      }),
      signal: AbortSignal.timeout(timeoutMs),
    });
    status = response.status;
    json = await readText(response.body, maxBytes);
  } catch (error) {
    const isTimeout = error instanceof Error && error.name === "TimeoutError";
    console.error({
      message: "probe did not answer",
      request_id: requestId,
      error: String(error),
    });
    return { status: "failed", cause: isTimeout ? "timeout" : "unreachable" };
  }
  const data = json === null ? undefined : parseJson(json);
  if (status === 200 && json !== null) {
    const result = parseResult(data);
    if (result !== null) {
      return { status: "completed", json, result };
    }
  }
  const code = status === 400 ? errorCode(data) : "";
  if (code === "invalid_hostname" || code === "reserved_hostname") {
    return { status: "refused", code };
  }
  console.error({
    message: "probe answered with an error",
    request_id: requestId,
    status,
    code,
  });
  return { status: "failed", cause: "error" };
}

function errorCode(data: unknown): string {
  return typeof data === "object" &&
    data !== null &&
    "error" in data &&
    typeof data.error === "string"
    ? data.error
    : "";
}
