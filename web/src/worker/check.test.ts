// SPDX-License-Identifier: AGPL-3.0-only

import {
  applyD1Migrations,
  createExecutionContext,
  type D1Migration,
  reset,
} from "cloudflare:test";
import { env } from "cloudflare:workers";
import { afterEach, beforeEach, expect, type Mock, test, vi } from "vitest";
import cases from "../../../testdata/results.json";
import { handleCheck, type Services } from "./check";
import worker from "./index";
import { type RequestRecord, saveRecord } from "./records";
import type { Fetch } from "./turnstile";

declare global {
  namespace Cloudflare {
    interface Env {
      MIGRATIONS: D1Migration[];
    }
  }
}

const probeResult = (name: string) =>
  cases.find((c) => c.name === name)?.result ?? {};
const valid = probeResult("no findings");

const start = new Date("2027-01-10T15:00:00Z");

beforeEach(async () => {
  vi.useFakeTimers({ toFake: ["Date"], now: start });
  vi.spyOn(console, "error").mockReturnValue();
  await applyD1Migrations(env.DB, env.MIGRATIONS);
});

afterEach(async () => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  await reset();
});

const answering = (body: unknown, status = 200) =>
  vi.fn<Fetch>(async () => Response.json(body, { status }));

const failing = (name: string) =>
  vi.fn<Fetch>(async () => {
    throw new DOMException("made to fail", name);
  });

/** What was sent in the first call. */
async function sentTo(fetch: Mock<Fetch>): Promise<unknown> {
  const [url = "", init] = fetch.mock.calls[0] ?? [];
  return { url, body: await new Request(url, init).json() };
}

/** Passes the bot check, and has a probe that finds nothing wrong. */
function services({
  probeFetch = answering(valid),
  turnstileFetch = answering({ success: true }),
} = {}) {
  return {
    db: env.DB,
    probeUrl: "https://probe.example.com",
    probeFetch,
    turnstileSecret: "secret",
    turnstileFetch,
  } satisfies Services;
}

function checkRequest(
  body: unknown = { hostname: "www.example.com", turnstile_token: "token" },
  headers: Record<string, string> = {},
): Request {
  return new Request("https://tlswatch.com/api/check", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "CF-Connecting-IP": "203.0.113.9",
      "User-Agent": "test browser",
      ...headers,
    },
    body: typeof body === "string" ? body : JSON.stringify(body),
  });
}

async function check(
  request: Request,
  using: Services,
  id = "id-1",
): Promise<{ status: number; body: unknown }> {
  const response = await handleCheck(request, id, using);
  return { status: response.status, body: await response.json() };
}

async function records(): Promise<Record<string, unknown>[]> {
  const { results } = await env.DB.prepare(
    "SELECT * FROM requests ORDER BY received_at, request_id",
  ).all();
  return results;
}

test("answers with the probe's result and records the check", async () => {
  const used = services();
  const { status, body } = await check(
    checkRequest({
      hostname: "https://WWW.Example.com/path",
      turnstile_token: "token",
    }),
    used,
  );
  expect(status).toBe(200);
  expect(body).toEqual({
    request_id: "id-1",
    cached_seconds: null,
    result: { ...valid, request_id: "id-1" },
  });

  expect(await sentTo(used.probeFetch)).toEqual({
    url: "https://probe.example.com/v1/check",
    body: {
      hostname: "www.example.com",
      port: 443,
      protocol: "tls",
      request_id: "id-1",
    },
  });
  expect(await records()).toEqual([
    {
      request_id: "id-1",
      received_at: start.getTime(),
      finished_at: start.getTime(),
      visitor_ip: "203.0.113.9",
      hostname_sent: "https://WWW.Example.com/path",
      hostname: "www.example.com",
      outcome: "completed",
      error_code: null,
      probe_wait_ms: 0,
      failure_cause: null,
      original_request_id: null,
      country: null,
      browser: "test browser",
      result: JSON.stringify(valid),
    },
  ]);
});

test("records the country, and 512 characters of the browser", async () => {
  const request = new Request(
    checkRequest(undefined, { "User-Agent": "b".repeat(513) }),
    { cf: { country: "DE" } },
  );
  await check(request, services());
  expect(await records()).toMatchObject([
    { country: "DE", browser: "b".repeat(512) },
  ]);
});

test("has the record before it calls the probe", async () => {
  let during: unknown;
  await check(
    checkRequest(),
    services({
      probeFetch: vi.fn<Fetch>(async () => {
        during = await records();
        return Response.json(valid);
      }),
    }),
  );
  expect(during).toMatchObject([{ request_id: "id-1", outcome: null }]);
});

const long = "a".repeat(2_049);

test.each([
  ["a body that is not JSON", "{", {}],
  ["another content type", undefined, { "Content-Type": "text/plain" }],
  ["a list", [], {}],
  ["no token", { hostname: "www.example.com" }, {}],
  ["an empty token", { hostname: "www.example.com", turnstile_token: "" }, {}],
  ["a long token", { hostname: "a.com", turnstile_token: long }, {}],
  ["no hostname", { turnstile_token: "token" }, {}],
  ["a hostname that is no text", { hostname: 1, turnstile_token: "t" }, {}],
  ["a body over 16 KiB", `${bodyOf(16_384)} `, {}],
])("refuses %s, and records it", async (_, body, headers) => {
  const used = services();
  expect(await check(checkRequest(body, headers), used)).toEqual({
    status: 400,
    body: { error: "invalid_request", request_id: "id-1" },
  });
  expect(used.turnstileFetch).not.toHaveBeenCalled();
  expect(await records()).toMatchObject([
    { outcome: "refused", error_code: "invalid_request", hostname_sent: null },
  ]);
});

/** A body of exactly this many bytes. */
function bodyOf(bytes: number): string {
  const fields = { hostname: "a.com", turnstile_token: "t", more: "" };
  const padding = bytes - JSON.stringify(fields).length;
  return JSON.stringify({ ...fields, more: "a".repeat(padding) });
}

test.each([
  ["a body of 16 KiB", bodyOf(16_384)],
  [
    "fields of 2,048 characters",
    {
      hostname: "https://a.com/".padEnd(2_048, "a"),
      turnstile_token: "t".repeat(2_048),
    },
  ],
])("accepts %s", async (_, body) => {
  expect((await check(checkRequest(body), services())).status).toBe(200);
});

test.each(["192.0.2.1", `${long}.com`])(
  "refuses the hostname %s before the bot check",
  async (hostname) => {
    const used = services();
    const request = checkRequest({ hostname, turnstile_token: "token" });
    expect(await check(request, used)).toEqual({
      status: 400,
      body: { error: "invalid_hostname", request_id: "id-1" },
    });
    expect(used.turnstileFetch).not.toHaveBeenCalled();
    expect(await records()).toMatchObject([
      {
        outcome: "refused",
        error_code: "invalid_hostname",
        hostname_sent: hostname.slice(0, 256),
      },
    ]);
  },
);

test("sends the token, the secret and the visitor's address to Turnstile", async () => {
  const used = services();
  await check(checkRequest(), used);
  expect(await sentTo(used.turnstileFetch)).toEqual({
    url: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
    body: { secret: "secret", response: "token", remoteip: "203.0.113.9" },
  });
});

const refusal = (...codes: string[]) =>
  answering({ success: false, "error-codes": codes });

test.each([
  ["a false token", refusal("invalid-input-response"), 403, "bot_check_failed"],
  ["a used token", refusal("timeout-or-duplicate"), 403, "bot_check_failed"],
  [
    "a wrong secret",
    refusal("invalid-input-secret"),
    503,
    "control_unavailable",
  ],
  ["no reason", refusal(), 503, "control_unavailable"],
  ["no answer", failing("TimeoutError"), 503, "control_unavailable"],
  [
    "an answer that is not JSON",
    vi.fn<Fetch>(async () => new Response("<html>")),
    503,
    "control_unavailable",
  ],
])(
  "does not check after Turnstile gave %s",
  async (_, turnstileFetch, status, error) => {
    const used = services({ turnstileFetch });
    expect(await check(checkRequest(), used)).toEqual({
      status,
      body: { error, request_id: "id-1" },
    });
    expect(used.probeFetch).not.toHaveBeenCalled();
    expect(await records()).toMatchObject([
      { outcome: "refused", error_code: error },
    ]);
  },
);

test.each([
  ["no answer in time", failing("TimeoutError"), "timeout"],
  ["no connection", failing("NetworkError"), "unreachable"],
  ["an error", answering({ error: "internal_error" }, 500), "error"],
  [
    "a refusal of our call",
    answering({ error: "invalid_request" }, 400),
    "error",
  ],
  ["an error with a result", answering(valid, 500), "error"],
  ["something that is no result", answering({}), "error"],
  [
    "more than 300 KiB",
    answering({ ...valid, more: "a".repeat(300 * 1024) }),
    "error",
  ],
  [
    "another major version",
    answering({ ...valid, schema_version: "2.0" }),
    "error",
  ],
])("fails after the probe gave %s", async (_, probeFetch, cause) => {
  expect(await check(checkRequest(), services({ probeFetch }))).toEqual({
    status: 503,
    body: { error: "probe_failed", request_id: "id-1" },
  });
  expect(await records()).toMatchObject([
    {
      outcome: "failed",
      error_code: "probe_failed",
      failure_cause: cause,
      probe_wait_ms: 0,
      result: null,
    },
  ]);
});

test("accepts a result of 300 KiB", async () => {
  const size = JSON.stringify({ ...valid, more: "" }).length;
  const more = "a".repeat(300 * 1024 - size);
  const probeFetch = answering({ ...valid, more });
  const { status } = await check(checkRequest(), services({ probeFetch }));
  expect(status).toBe(200);
});

test.each(["reserved_hostname", "invalid_hostname"])(
  "passes on that the probe refused with %s",
  async (error) => {
    const probeFetch = vi.fn<Fetch>(async () => {
      vi.setSystemTime(start.getTime() + 700);
      return Response.json({ error }, { status: 400 });
    });
    expect(await check(checkRequest(), services({ probeFetch }))).toEqual({
      status: 400,
      body: { error, request_id: "id-1" },
    });
    expect(await records()).toMatchObject([
      { outcome: "refused", error_code: error, probe_wait_ms: 700 },
    ]);
  },
);

/** Never answers, and fails only when the caller's time limit ends. */
const silent = () =>
  vi.fn<Fetch>(
    (_, init) =>
      new Promise((_resolve, reject) => {
        const { signal } = init;
        signal?.addEventListener("abort", () => {
          reject(signal.reason);
        });
      }),
  );

test.each([
  ["Turnstile", 5_000, { turnstileFetch: silent() }, "control_unavailable"],
  ["the probe", 25_000, { probeFetch: silent() }, "probe_failed"],
])("waits for %s for %i ms", async (_, limit, silentService, error) => {
  // Real limits cannot be made shorter, so only the expected one ends.
  vi.spyOn(AbortSignal, "timeout").mockImplementation((ms) => {
    const controller = new AbortController();
    if (ms === limit) {
      setTimeout(() => {
        controller.abort(new DOMException("too late", "TimeoutError"));
      }, 10);
    }
    return controller.signal;
  });
  const { body } = await check(checkRequest(), services(silentService));
  expect(body).toMatchObject({ error });
});

test("answers from the cache for 60 seconds, counted from the first check", async () => {
  const used = services();
  await check(checkRequest(), used, "id-1");

  vi.setSystemTime(start.getTime() + 40_500);
  expect(await check(checkRequest(), used, "id-2")).toEqual({
    status: 200,
    body: {
      request_id: "id-2",
      cached_seconds: 40,
      result: { ...valid, request_id: "id-2" },
    },
  });
  expect(used.probeFetch).toHaveBeenCalledTimes(1);
  expect((await records())[1]).toMatchObject({
    outcome: "cached",
    original_request_id: "id-1",
    result: null,
  });

  vi.setSystemTime(start.getTime() + 59_999);
  expect((await check(checkRequest(), used, "id-3")).body).toMatchObject({
    cached_seconds: 59,
  });

  vi.setSystemTime(start.getTime() + 60_000);
  await check(checkRequest(), used, "id-4");
  expect(used.probeFetch).toHaveBeenCalledTimes(2);
});

test("keeps the cache apart for each hostname, and needs a bot check for it", async () => {
  const used = services();
  await check(checkRequest(), used, "id-1");
  await check(
    checkRequest({ hostname: "example.com", turnstile_token: "token" }),
    used,
    "id-2",
  );
  expect(used.probeFetch).toHaveBeenCalledTimes(2);

  const { status } = await check(
    checkRequest(),
    { ...used, turnstileFetch: refusal("timeout-or-duplicate") },
    "id-3",
  );
  expect(status).toBe(403);
});

test.each([
  "every address not tested",
  "dns_partial",
  "dns_lookup_failed",
  "unknown dns.status",
])("calls the probe again after the result %j", async (name) => {
  const used = services({ probeFetch: answering(probeResult(name)) });
  await check(checkRequest(), used, "id-1");
  await check(checkRequest(), used, "id-2");
  expect(used.probeFetch).toHaveBeenCalledTimes(2);
});

test.each(["dns_name_not_found", "dns_no_addresses"])(
  "caches the result %j",
  async (name) => {
    const probeFetch = answering(probeResult(name));
    await check(checkRequest(), services({ probeFetch }), "id-1");
    await check(checkRequest(), services({ probeFetch }), "id-2");
    expect(probeFetch).toHaveBeenCalledTimes(1);
  },
);

test("still answers if the database fails, and logs it", async () => {
  await env.DB.exec("DROP TABLE requests");
  const log = vi.spyOn(console, "error").mockReturnValue();
  const { status } = await check(checkRequest(), services());
  expect(status).toBe(200);
  expect(log).toHaveBeenCalledWith(
    expect.objectContaining({
      message: "record not saved",
      request_id: "id-1",
    }),
  );
});

test("still answers if the database never does", async () => {
  vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
  const query = env.DB.prepare("SELECT 1");
  const never = new Promise<never>(() => {});
  vi.spyOn(query, "bind").mockReturnValue(query);
  vi.spyOn(query, "run").mockReturnValue(never);
  vi.spyOn(query, "first").mockReturnValue(never);
  vi.spyOn(env.DB, "prepare").mockReturnValue(query);

  const answer = check(checkRequest(), services());
  const settled = vi.fn();
  void answer.then(settled);
  // The cache, and the record before and after the probe: 3 seconds each.
  await vi.advanceTimersByTimeAsync(8_999);
  expect(settled).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(1);
  expect((await answer).status).toBe(200);
});

test("keeps a finished record when the first write arrives late", async () => {
  const unfinished: RequestRecord = {
    requestId: "id-1",
    receivedAt: 1,
    finishedAt: null,
    visitorIp: null,
    hostnameSent: null,
    hostname: null,
    outcome: null,
    errorCode: null,
    probeWaitMs: null,
    failureCause: null,
    originalRequestId: null,
    country: null,
    browser: null,
    result: null,
  };
  await saveRecord(env.DB, {
    ...unfinished,
    finishedAt: 2,
    outcome: "completed",
    result: "{}",
  });
  await saveRecord(env.DB, unfinished);
  expect(await records()).toMatchObject([
    { finished_at: 2, outcome: "completed", result: "{}" },
  ]);
});

test("reports a fault of its own without details", async () => {
  const broken: Services = {
    ...services(),
    get probeUrl(): string {
      throw new Error("private detail");
    },
  };
  expect(await check(checkRequest(), broken)).toEqual({
    status: 500,
    body: { error: "internal_error", request_id: "id-1" },
  });
  expect(await records()).toMatchObject([
    {
      outcome: "failed",
      error_code: "internal_error",
      failure_cause: "internal",
    },
  ]);
});

/** Calls the Worker as Cloudflare does, with a probe that it can sign in to. */
function callWorker(request: Request, probeFetch = answering(valid)) {
  const ctx = createExecutionContext();
  const waitUntil = vi.spyOn(ctx, "waitUntil");
  const response = worker.fetch(
    new Request<unknown, IncomingRequestCfProperties>(request),
    { ...env, PROBE: { ...env.PROBE, fetch: probeFetch } },
    ctx,
  );
  return { response, waitUntil };
}

test("connects the check to the secret, the probe and the database", async () => {
  const turnstileFetch = answering({ success: true });
  vi.stubGlobal("fetch", turnstileFetch);
  const probeFetch = answering(valid);
  const { response, waitUntil } = callWorker(checkRequest(), probeFetch);
  expect((await response).status).toBe(200);

  expect(await sentTo(turnstileFetch)).toMatchObject({
    body: { secret: env.TURNSTILE_SECRET },
  });
  expect(await sentTo(probeFetch)).toMatchObject({
    url: `${env.PROBE_URL}/v1/check`,
  });
  // Without it, the record stays open when a visitor leaves early.
  expect(waitUntil).toHaveBeenCalledTimes(1);
  expect(await waitUntil.mock.calls[0]?.[0]).toBe(await response);
  expect(await records()).toMatchObject([{ outcome: "completed" }]);
});

test.each([
  ["GET", "/api/check", 405, "method_not_allowed", "POST"],
  ["POST", "/api/other", 404, "not_found", null],
])("answers %s %s with %i", async (method, path, status, error, allow) => {
  const response = await callWorker(
    new Request(`https://tlswatch.com${path}`, { method }),
  ).response;
  expect(response.status).toBe(status);
  expect(response.headers.get("Allow")).toBe(allow);
  expect(response.headers.get("Cache-Control")).toBe("no-store");
  expect(response.headers.get("X-Content-Type-Options")).toBe("nosniff");
  const body = await response.json<Record<string, unknown>>();
  expect(body.error).toBe(error);
  expect(body.request_id).toMatch(/^[0-9a-f-]{36}$/);
});
