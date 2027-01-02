// SPDX-License-Identifier: AGPL-3.0-only

import { parseJson, readText } from "./text";

export type BotCheck = "passed" | "failed" | "unavailable";

/** The global fetch, or a fake one in tests. */
export type Fetch = (url: string, init: RequestInit) => Promise<Response>;

const url = "https://challenges.cloudflare.com/turnstile/v0/siteverify";
const timeoutMs = 5_000;

/** Asks Cloudflare whether a token is genuine. Each token works once. */
export async function checkToken(
  fetch: Fetch,
  secret: string,
  token: string,
  visitorIp: string | null,
  requestId: string,
): Promise<BotCheck> {
  let text: string | null;
  try {
    const response = await fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        secret,
        response: token,
        remoteip: visitorIp ?? undefined,
      }),
      signal: AbortSignal.timeout(timeoutMs),
    });
    text = await readText(response.body, 16_384);
  } catch (error) {
    console.error({
      message: "turnstile failed",
      request_id: requestId,
      error: String(error),
    });
    return "unavailable";
  }
  const answer = text === null ? undefined : parseJson(text);
  if (typeof answer !== "object" || answer === null) {
    return "unavailable";
  }
  if ("success" in answer && answer.success === true) {
    return "passed";
  }
  const codes: unknown = "error-codes" in answer ? answer["error-codes"] : [];
  const isVisitors =
    Array.isArray(codes) &&
    codes.length > 0 &&
    codes.every(
      (code) =>
        code === "invalid-input-response" || code === "timeout-or-duplicate",
    );
  if (isVisitors) {
    return "failed";
  }
  // Such as a wrong secret. It must not look like the visitor's fault.
  console.error({
    message: "turnstile refused our request",
    request_id: requestId,
    codes,
  });
  return "unavailable";
}
