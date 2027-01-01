# Deploy

A merge to `main` deploys by itself once `probe` and `web` pass: only the parts that changed, the web first.

- **A deploy failed:** the version before it still serves visitors. Fix the cause. The next merge, a revert included, deploys both parts. To deploy without a merge: `gh workflow run ci.yml`.
- **Do not rerun an old run:** it deploys that old commit.
- **Stop all deploys:** `gh variable set DEPLOY_ENABLED --body false`. Checks still run. After turning it on again, the next merge deploys both parts, or run `gh workflow run ci.yml`.
