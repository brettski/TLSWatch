# Can a Worker call the private probe without a stored key?

Temporary. This folder is removed before the pull request is merged, and the result goes into `docs/`.

Every minute the Worker checks `www.google.com` through the probe and logs the result. It has no public address.

1. In `web/`: `npm ci`, then `npx wrangler deploy --config ../experiments/worker-sign-in/wrangler.jsonc`

   It prints `Issuer: https://oidc.cloudflare.com/accounts/ACCOUNT_ID/federated` and `Subject: worker:WORKER_ID`. The Worker logs `FAILED` until step 2 is done.
2. In Cloud Shell, on this branch: `infra/setup-google.sh PROJECT_ID ACCOUNT_ID WORKER_ID`

   The `gh variable set` commands that it prints are not needed again.
3. In `web/`: `npx wrangler tail tlswatch-sign-in-test`

   Google can take a few minutes to apply the access, and Cloudflare up to 15 to start the schedule. Keep a few `PASSED` lines: they hold the times and the number of IPv4 and IPv6 addresses read.
4. In `web/`: `npx wrangler delete --config ../experiments/worker-sign-in/wrangler.jsonc`

After step 4, Google still trusts the ID of the deleted Worker, which Cloudflare does not use again. Running the script with the ID of `tlswatch-web` replaces it.
