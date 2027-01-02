# Web

For any work here, load the `workers-best-practices` and `tlswatch-web` skills. `tlswatch-web` wins where they differ. `workers-best-practices` is an unmodified third-party copy: do not edit it.

For anything a visitor sees, also load `interface-design` (unmodified third-party copy) and `tlswatch-design`, which wins.

## Commands

Run from `web/`.

- `npm ci`, `npm run typecheck`, `npm run dev`
- `npm run format`, `npm run format:check`, `npm run lint` (after `typecheck`, which generates the types it needs)
- `npm test`
- `npm run build`: dry run, deploys nothing.
- `npm run types` generates `worker-configuration.d.ts`. Rerun it after editing `wrangler.jsonc`; do not commit the file.

## Rules that are easy to break

- Treat certificate fields as untrusted text, in the page and in logs.
- Record every request, refused ones included, before calling the probe.
- Browsers never call the probe. Only the Worker does, and only the Worker writes to D1.
