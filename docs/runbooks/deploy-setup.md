# Set up the deploys

Once, before the first deploy. Until step 4, the deploy jobs are skipped. How deploys work is in [Architecture](../architecture.md#deployment).

Each step starts with where to do it. **Computer** is a terminal in your clone of `main`, with `gh` signed in. **Cloud Shell** is the terminal in the Google Cloud console, also in a clone of `main`.

**1. Google Cloud**

1. **Google Cloud console:** create a project for the probe alone, with billing.
2. **Cloud Shell:** `infra/setup-google.sh PROJECT_ID`
3. **Computer:** run the three `gh variable set` commands that it prints.

**2. GitHub**

1. **Repository on GitHub,** Settings > Environments: create `production`. Under "Deployment branches and tags", choose selected branches and add only `main`. Do this before any secret is added.
2. **Repository on GitHub,** Settings > Actions > General: require approval for all external contributors.

**3. Cloudflare**

1. **Computer, in `web/`:** `npm ci`, then `npx wrangler login`.
2. **Computer, in `web/`:** `npx wrangler d1 create tlswatch`. Answer no if it offers to change the configuration, and put the ID that it prints in `web/wrangler.jsonc`. Merge that before step 4, which deploys `main`.
3. **Computer, in `web/`:** `npx wrangler d1 migrations apply tlswatch --remote`
4. **Cloudflare dashboard,** Turnstile: create a widget for the hostname `tlswatch.com`. Keep its site key for the page: it is public.
5. **Computer, in `web/`:** give the Worker the secret key of the widget.
   - **The Worker exists:** `npx wrangler secret put TURNSTILE_SECRET`, then paste the key.
   - **It does not:** put `TURNSTILE_SECRET=KEY` in a file outside the repository, run `npx wrangler deploy --secrets-file FILE`, and delete the file. GitHub Actions cannot create the Worker, because its token is limited to one that exists.
6. **Cloudflare dashboard,** Domains tab of the Worker: connect `tlswatch.com`. This puts the page online.
7. **Cloudflare dashboard,** Workers & Pages > `tlswatch-web` > Access: protect the Worker, for all traffic. Then limit the policy to your own email address: edit the application in Zero Trust. The web deploy fails until this is done.
8. **Cloudflare dashboard:** create an [API token](https://developers.cloudflare.com/workers/authorization/workers/) with the Editor role on the single Worker `tlswatch-web`, and nothing else. Give it an end date.
9. **Computer:** store it in the environment, not the repository: `gh secret set CLOUDFLARE_API_TOKEN --env production`
10. **Computer:** `gh variable set CLOUDFLARE_ACCOUNT_ID --body ACCOUNT_ID`

**4. Turn on**

1. **Computer:** `gh variable set DEPLOY_ENABLED --body true`
2. **Computer:** `gh workflow run web-deploy.yml` and `gh workflow run probe-deploy.yml`

**Check:** both `deploy` jobs are green, a private browser window on https://tlswatch.com shows a sign-in page, which refuses another email address, and the Cloud Run service sends all traffic to a revision named `probe-r...`.

**5. Let a Worker call the probe**

Until this is done, every check fails with `probe_failed`. Only one Worker has access: the one named last.

1. **Repository on GitHub,** Actions: open the web deploy that added the `federated_credentials` binding. Its `wrangler deploy` step prints two IDs: `Issuer: https://oidc.cloudflare.com/accounts/ACCOUNT_ID/federated` and `Subject: worker:WORKER_ID`.
2. **Cloud Shell:** `infra/setup-google.sh PROJECT_ID ACCOUNT_ID WORKER_ID`

**If a deploy reports that the probe accepts a caller without a token:** run step 2 of Google Cloud again. It makes the service private.

**When the token expires:** repeat steps 8 and 9 of Cloudflare.
