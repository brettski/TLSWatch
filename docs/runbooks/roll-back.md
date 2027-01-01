# Roll back

If both go back, do the probe first, so that the page still knows every value that the probe sends.

**Probe**

1. `gcloud run revisions list --service probe --region us-central1`
2. `gcloud run services update-traffic probe --region us-central1 --to-revisions REVISION=100`

Pick one that passed: the number in `probe-r<run>-<attempt>` is a run, and its `deploy-probe` job must be green (`gh run view <run>`, which also shows the commit). A revision that failed its check is in the list too, and so is the placeholder from the setup, `probe-00001-...`.

**Web,** in `web/`

1. `npx wrangler versions list`. The message of each version is its commit.
2. `npx wrangler rollback VERSION_ID`

It does not undo changes to D1. Cloudflare [refuses it](https://developers.cloudflare.com/workers/versions-and-deployments/rollbacks/) across a change to a Durable Object class.

**Then revert the commit on `main`.** Otherwise the next deploy of that part brings the fault back.
