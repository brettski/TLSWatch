// SPDX-License-Identifier: AGPL-3.0-only

const PROBE_URL = "https://probe-660407824124.us-central1.run.app/v1/check";

// A public name with IPv4 and IPv6 addresses, so that one check shows the sign-in
// and the probe's own IPv6.
const CHECK = {
  hostname: "www.google.com",
  port: 443,
  protocol: "tls",
  request_id: "worker-sign-in",
};

type Result = {
  vantage: { region: string };
  duration_ms: number;
  endpoints: { ip: string; status: string; reason?: string }[];
};

export default {
  async scheduled(_event, env) {
    const started = Date.now();
    try {
      const response = await env.PROBE.fetch(PROBE_URL, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(CHECK),
        signal: AbortSignal.timeout(30_000),
      });
      const call_ms = Date.now() - started;
      if (!response.ok) {
        const body = (await response.text()).slice(0, 500);
        console.error("FAILED", { http: response.status, call_ms, body });
        return;
      }
      const result: Result = await response.json();
      const count = (isIPv6: boolean) => {
        const family = result.endpoints.filter(
          ({ ip }) => ip.includes(":") === isIPv6,
        );
        const ok = family.filter(({ status }) => status === "ok").length;
        return `${ok} of ${family.length} ok`;
      };
      const passed = result.endpoints.some(
        ({ ip, status }) => ip.includes(":") && status === "ok",
      );
      console.log(passed ? "PASSED" : "SIGNED IN, BUT NO IPV6", {
        region: result.vantage.region,
        ipv4: count(false),
        ipv6: count(true),
        call_ms,
        check_ms: result.duration_ms,
      });
    } catch (error) {
      // A refused sign-in is thrown, and its message starts with a code.
      console.error("FAILED", String(error));
    }
  },
} satisfies ExportedHandler<Env>;
