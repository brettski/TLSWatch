# Set up the deploys

Once, before the first deploy. Until the last step, the deploy jobs are skipped. How deploys work is in [Architecture](../architecture.md#deployment).

**1. Google Cloud**

1. Create a project for the probe alone, with billing.
2. In Cloud Shell, in a clone of `main`: `infra/setup-google.sh PROJECT_ID`
3. Run the three `gh variable set` commands that it prints.

**2. GitHub**

1. Settings > Environments: create `production`. Under "Deployment branches and tags", choose selected branches and add only `main`. Do this before any secret is added.
2. Settings > Actions > General: require approval for all external contributors.

**3. Cloudflare**

1. In `web/`: `npm ci`, `npx wrangler login`, then `npx wrangler deploy`. GitHub Actions cannot create the Worker, because its token is limited to one that exists. Then connect `tlswatch.com` in the dashboard, in the Domains tab of the Worker. This puts the page online.
2. Create an [API token](https://developers.cloudflare.com/workers/authorization/workers/) with the Editor role on the single Worker `tlswatch-web`, and nothing else. Give it an end date.
3. Store it in the environment, not the repository: `gh secret set CLOUDFLARE_API_TOKEN --env production`
4. `gh variable set CLOUDFLARE_ACCOUNT_ID --body ACCOUNT_ID`

**4. Let a Worker call the probe**

Not needed until the web calls the probe. Only one Worker has access: the one named last.

1. Deploy the Worker with its `federated_credentials` binding. Wrangler prints the account ID in `Issuer` and the Worker ID in `Subject`.
2. In Cloud Shell: `infra/setup-google.sh PROJECT_ID ACCOUNT_ID WORKER_ID`

**5. Turn on**

1. `gh variable set DEPLOY_ENABLED --body true`
2. `gh workflow run web-deploy.yml` and `gh workflow run probe-deploy.yml`

**Check:** both `deploy` jobs are green, https://tlswatch.com shows the page, and the Cloud Run service sends all traffic to a revision named `probe-r...`.

**If a deploy reports that the probe accepts a caller without a token:** run step 2 of Google Cloud again. It makes the service private.

**When the token expires:** repeat steps 2 and 3 of Cloudflare.
