# Deploy

A merge to `main` deploys the part that it changes, once its build passes. The probe and the web are deployed separately.

- **Change a setting:** edit it in the file named under [Settings](../architecture.md#settings) and merge. The deploy applies it, except for `infra/setup-google.sh`: run that again. It replaces the list of who may deploy and call the probe. With a Worker ID, it also replaces the Worker that may call the probe. Other roles are only added, never removed.
- **Add, change or look up a domain of the web:** in the Cloudflare dashboard, in the Domains tab of the Worker `tlswatch-web`. Do not add it to `web/wrangler.jsonc`: the deploy would fail.
- **By hand:** `gh workflow run probe-deploy.yml` or `gh workflow run web-deploy.yml`. Each deploys the newest `main`.
- **See which version of the probe runs:** `gcloud run services proxy probe --region us-central1`, then `curl http://localhost:8080/health` in a second terminal. `version` is the commit. It needs the role Cloud Run Admin. The version changes only when the probe is deployed, so it can be older than `main`.
- **A deploy failed:** the version before it still serves visitors, unless the web's run shows `Uploaded tlswatch-web` before the error. Then the new version is live, and only its `workers.dev` address or schedules were not all set. Find the cause in the run. If it was outside the code, such as a missing role, rerun the failed job or deploy by hand. Otherwise merge a fix, which deploys.
- **Do not rerun an old run:** it deploys that old commit.
- **New finding or other value in the probe:** merge the web change first, if the page should have its text from the start.
- **Stop all deploys:** `gh variable set DEPLOY_ENABLED --body false`. The builds still run. After turning it on again, deploy both by hand.
