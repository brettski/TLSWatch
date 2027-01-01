# Roll back

If both go back, do the probe first, so that the page still knows every value that the probe sends.

**Probe**

1. `gcloud run revisions list --service probe --region us-central1`
2. `gcloud run services update-traffic probe --region us-central1 --to-revisions REVISION=100`

Never pick the oldest revision, `probe-00001-...`: it is the placeholder from the setup.

**Web,** in `web/`

1. `npx wrangler versions list`. The message of each version is its commit.
2. `npx wrangler rollback VERSION_ID`

It does not undo changes to D1. Cloudflare [refuses it](https://developers.cloudflare.com/workers/versions-and-deployments/rollbacks/) across a change to a Durable Object class.

**Then revert the commit on `main`.** Otherwise the next deploy of that part brings the fault back.
