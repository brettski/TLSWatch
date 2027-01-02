// SPDX-License-Identifier: AGPL-3.0-only

import { cloudflareTest, readD1Migrations } from "@cloudflare/vitest-plugin";
import { defineConfig } from "vitest/config";

// Every test runs in the Workers runtime, with an empty local database.
export default defineConfig({
  plugins: [
    cloudflareTest(async () => ({
      remoteBindings: false,
      wrangler: { configPath: "./wrangler.jsonc" },
      miniflare: {
        bindings: {
          MIGRATIONS: await readD1Migrations("./migrations"),
          TURNSTILE_SECRET: "test",
        },
      },
    })),
  ],
});
