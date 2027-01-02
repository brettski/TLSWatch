// SPDX-License-Identifier: AGPL-3.0-only

import { applyD1Migrations, type D1Migration, reset } from "cloudflare:test";
import { env, exports } from "cloudflare:workers";
import { afterEach, beforeEach, expect, type Mock, test, vi } from "vitest";
import cases from "../../../testdata/results.json";
import { handleCheck, type Services } from "./check";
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
  [
    "a body over 16 KiB",
    { hostname: "a.com", turnstile_token: "t", more: "a".repeat(16_384) },
    {},
  ],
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

test("passes on that the probe refused a reserved name", async () => {
  const probeFetch = answering({ error: "reserved_hostname" }, 400);
  expect(await check(checkRequest(), services({ probeFetch }))).toEqual({
    status: 400,
    body: { error: "reserved_hostname", request_id: "id-1" },
  });
  expect(await records()).toMatchObject([
    { outcome: "refused", error_code: "reserved_hostname" },
  ]);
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

test("caches that a name does not exist", async () => {
  const probeFetch = answering(probeResult("dns_name_not_found"));
  await check(checkRequest(), services({ probeFetch }), "id-1");
  await check(checkRequest(), services({ probeFetch }), "id-2");
  expect(probeFetch).toHaveBeenCalledTimes(1);
});

test("still answers if the database fails", async () => {
  await env.DB.exec("DROP TABLE requests");
  const { status } = await check(checkRequest(), services());
  expect(status).toBe(200);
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
});

test.each([
  ["GET", "/api/check", 405, "method_not_allowed"],
  ["POST", "/api/other", 404, "not_found"],
])("answers %s %s with %i", async (method, path, status, error) => {
  const response = await exports.default.fetch(
    new Request(`https://tlswatch.com${path}`, { method }),
  );
  expect(response.status).toBe(status);
  expect(response.headers.get("Cache-Control")).toBe("no-store");
  const body = await response.json<Record<string, unknown>>();
  expect(body.error).toBe(error);
  expect(body.request_id).toMatch(/^[0-9a-f-]{36}$/);
});
