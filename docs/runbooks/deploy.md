# Deploy

A merge to `main` deploys by itself once `probe` and `web` pass: only the parts that changed, the web first.

- **A deploy failed:** the version before it still serves visitors. Fix the cause, then run `gh workflow run ci.yml`, which deploys all of `main` again. Do this before the next merge: a later merge deploys only what it changes itself.
- **Do not rerun an old run:** it deploys that old commit.
- **Stop all deploys:** `gh variable set DEPLOY_ENABLED --body false`. Checks still run. After turning it on again, run `gh workflow run ci.yml`.
