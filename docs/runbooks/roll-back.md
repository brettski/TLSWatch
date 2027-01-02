# Roll back

**Probe**

1. `gcloud run revisions list --service probe --region us-central1`
2. `gcloud run services update-traffic probe --region us-central1 --to-revisions REVISION=100`

Pick one that passed: in `probe-r<run>-<attempt>`, the `deploy` job of that run and attempt must have succeeded. `gh run view <run> --attempt <attempt> --json headSha,jobs` shows it, with the commit. A revision that failed its check is in the list too, and so is the placeholder from the setup, `probe-00001-...`.

The revision brings back its own CPU, memory, concurrency and timeout. The number of instances (`--min`, `--max`) belongs to the service and does not go back: the revert does that.

**Web,** in `web/`

1. `npx wrangler versions list`. The message of each version is its commit.
2. `npx wrangler rollback VERSION_ID`

It does not undo changes to D1. Cloudflare [refuses it](https://developers.cloudflare.com/workers/versions-and-deployments/rollbacks/) across a change to a Durable Object class.

**Then revert the commit on `main`.** Otherwise the next deploy of that part brings the fault back.
