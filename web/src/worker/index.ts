// SPDX-License-Identifier: AGPL-3.0-only

import { handleCheck } from "./check";
import { errorResponse } from "./responses";

export default {
  async fetch(request, env, ctx): Promise<Response> {
    const { pathname } = new URL(request.url);
    if (!pathname.startsWith("/api/")) {
      return env.ASSETS.fetch(request);
    }

    const requestId = crypto.randomUUID();
    if (pathname !== "/api/check") {
      return errorResponse("not_found", requestId);
    }
    if (request.method !== "POST") {
      return errorResponse("method_not_allowed", requestId, { Allow: "POST" });
    }
    const response = handleCheck(request, requestId, {
      db: env.DB,
      probeUrl: env.PROBE_URL,
      probeFetch: (url, init) => env.PROBE.fetch(url, init),
      turnstileSecret: env.TURNSTILE_SECRET,
      turnstileFetch: (url, init) => fetch(url, init),
    });
    // Completes the record even if the visitor leaves before the answer.
    ctx.waitUntil(response);
    return response;
  },
} satisfies ExportedHandler<Env>;
