# Set up the deploys

Once, before the first deploy. Until the last step, the deploy jobs are skipped. How deploys work is in [Architecture](../architecture.md#deployment).

Each step starts with where to do it. **Computer** is a terminal in your clone of `main`, with `gh` signed in. **Cloud Shell** is the terminal in the Google Cloud console, also in a clone of `main`.

**1. Google Cloud**

1. **Google Cloud console:** create a project for the probe alone, with billing.
2. **Cloud Shell:** `infra/setup-google.sh PROJECT_ID`
3. **Computer:** run the three `gh variable set` commands that it prints.

**2. GitHub**

1. **Repository on GitHub,** Settings > Environments: create `production`. Under "Deployment branches and tags", choose selected branches and add only `main`. Do this before any secret is added.
2. **Repository on GitHub,** Settings > Actions > General: require approval for all external contributors.

**3. Cloudflare**

1. **Computer, in `web/`:** `npm ci`, `npx wrangler login`, then `npx wrangler deploy`. GitHub Actions cannot create the Worker, because its token is limited to one that exists.
2. **Cloudflare dashboard,** Domains tab of the Worker: connect `tlswatch.com`. This puts the page online.
3. **Cloudflare dashboard:** create an [API token](https://developers.cloudflare.com/workers/authorization/workers/) with the Editor role on the single Worker `tlswatch-web`, and nothing else. Give it an end date.
4. **Computer:** store it in the environment, not the repository: `gh secret set CLOUDFLARE_API_TOKEN --env production`
5. **Computer:** `gh variable set CLOUDFLARE_ACCOUNT_ID --body ACCOUNT_ID`

**4. Let a Worker call the probe**

Not needed until the web calls the probe. Only one Worker has access: the one named last.

1. **Repository on GitHub,** Actions: open the web deploy that added the `federated_credentials` binding. Its `wrangler deploy` step prints two IDs: `Issuer: https://oidc.cloudflare.com/accounts/ACCOUNT_ID/federated` and `Subject: worker:WORKER_ID`.
2. **Cloud Shell:** `infra/setup-google.sh PROJECT_ID ACCOUNT_ID WORKER_ID`

**5. Turn on**

1. **Computer:** `gh variable set DEPLOY_ENABLED --body true`
2. **Computer:** `gh workflow run web-deploy.yml` and `gh workflow run probe-deploy.yml`

**Check:** both `deploy` jobs are green, https://tlswatch.com shows the page, and the Cloud Run service sends all traffic to a revision named `probe-r...`.

**If a deploy reports that the probe accepts a caller without a token:** run step 2 of Google Cloud again. It makes the service private.

**When the token expires:** repeat steps 3 and 4 of Cloudflare.
