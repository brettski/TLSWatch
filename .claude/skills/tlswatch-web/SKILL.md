---
name: tlswatch-web
description: TLSWatch's own TypeScript rules for structure, coupling, types, errors and tests in web/. Use with the `workers-best-practices` skill whenever writing, reviewing, testing or refactoring the page or the Worker; these rules win where the two differ.
---

# TLSWatch web rules

The goal is code that is easy to change in six months. Load `workers-best-practices` as well: it covers the Cloudflare platform, and this file covers how our code is written. Order of precedence: `docs/spec.md`, `docs/outcomes.md`, `docs/architecture.md` and the `CLAUDE.md` files, then this file, then `workers-best-practices`. The sibling skills it mentions (`durable-objects`, `cf-cli`, `wrangler`) are not installed; ignore those references.

The owner knows JavaScript well and TypeScript less. Prefer plain code over clever types, and explain a type feature in the pull request the first time it is used.

## Where this differs from `workers-best-practices`

- **No runtime dependencies and no frontend framework:** the page is plain HTML, CSS and browser TypeScript. No Zod either: check incoming data with small functions. A new package of any kind needs a reason in the pull request.
- **No `nodejs_compat`** until something needs it.
- **Request records are awaited**, not passed to `ctx.waitUntil()`: the record is written before the probe is called. Catch and log a failed write; it never blocks the visitor.
- **No Queues, Workflows or Hyperdrive** unless the architecture calls for them.

## Structure

| Folder | Holds | May import |
| --- | --- | --- |
| `src/worker/` | API endpoints. One file for each outside system: probe, D1, limits, Turnstile | `shared` |
| `src/page/` | Browser code | `shared` |
| `src/shared/` | Result types and pure logic: hostname syntax, headline, counts, merging, and the texts of findings. No network, database or DOM | nothing |

- The page and the Worker run in different environments, so each has its own `tsconfig`. Browser globals must not compile in the Worker, nor Worker bindings in the page.
- One concern per file, named for it. Split by concern, never by line count. No `utils.ts`, `helpers.ts` or `types.ts`, and no `index.ts` that only re-exports.
- Use named exports. The Worker's entry point is the exception, because Cloudflare requires a default export.

## Low coupling, and only what is needed

- Write plain functions. Use a class only when the platform requires one or there is state to protect.
- Keep decisions separate from input and output: a function that decides takes data and returns data. Endpoints fetch, call it, and store.
- Pass in what a function needs, and no more: the D1 binding, not all of `env`. No globals and no injection framework.
- Only the file for an outside system knows its details. SQL stays in the D1 file, and the probe's URL and authentication in the probe file.
- No interface, option, wrapper or setting until a second real use exists. Repeating a few lines is better than a wrong abstraction.

## Types

- **Types do not exist at runtime.** Data from visitors, the probe, Turnstile or D1 can have any shape. Read it as `unknown` and check it once, where it enters. Inside, trust the type.
- **Follow the spec's versioning** when checking probe results: ignore unknown fields, and reject an unknown major version. An unknown value, such as a new `code`, is not an error: turn it into a case of its own where the result enters ([what the page then shows](../../../docs/outcomes.md#values-the-page-does-not-know)).
- **Do not decide again what the probe decided.** Use its severity, its `cause` and its order, except for values the page does not know. Never group `reason`, sort names, or compare certificate dates with a limit.
- **No `any`, no `!`, and no `as`** to silence an error. Each one turns the compiler off at that spot. `as const` is fine.
- **Model outcomes as separate cases** with a shared `status` field, not as one object full of optional fields. End a `switch` over them so that a new case fails to compile:

  ```ts
  type Lookup =
    | { status: "ok"; addresses: string[] }
    | { status: "failed"; reason: string };

  function describe(lookup: Lookup): string {
    switch (lookup.status) {
      case "ok":
        return `${lookup.addresses.length} addresses`;
      case "failed":
        return lookup.reason;
      default:
        // Compiles only while every case above is handled.
        return lookup satisfies never;
    }
  }
  ```

- **Write types on exported functions**, and let TypeScript infer them inside. Use string unions, not `enum`.

## Errors and safety

- An expected outcome, such as a timeout or a refused request, is a returned case. Throw only for bugs and broken setup, and catch once, at the endpoint.
- Never ignore a promise: `await` it, return it, or pass it to `ctx.waitUntil()`.
- Every outgoing request has a time limit, such as `AbortSignal.timeout()`.
- Build SQL with `prepare().bind()`, never by joining strings.
- Show certificate text and hostnames with `textContent`, never `innerHTML`, and never put them in a link's `href`.

## Tests

The rules are the same as for Go. A test exists to catch a specific regression: before writing one, state the behavior it protects. If there is no answer, do not write it.

- **Test behavior, not implementation:** call the exported function or the endpoint. A refactor that keeps behavior must not break tests.
- **Do not test** trivial code, the platform, or what the compiler already proves. Coverage is never a target.
- **A bug fix starts with a test that fails** for the reported reason. See every new test fail once.
- **Never weaken, skip or delete a test to get a pass.**
- **Pure logic** gets plain tests with data in and data out. Most tests belong here.
- **Endpoints** run in the real Workers runtime with a local D1. Use a fake only for the probe and Turnstile, passed in as an argument. Cover their failures: timeout, error status and malformed body.
- **Shared test files** are read by both the Go and the TypeScript tests, so that the two cannot drift apart: hostnames, and one probe result for each row of the findings in `docs/outcomes.md` (see step 5 in `docs/plan.md`). Write the expected values by hand, never from the output of the code.
- No test may use the internet.

## Before each commit

Run these from `web/`, in this order. CI runs the same checks and fails on any finding.

```sh
npm run format
npm run typecheck
npm run lint
npm test
npm run build
```

Prettier's defaults are final: do not add style options. Fix the cause of a lint finding. An `oxlint-disable-next-line` comment needs the rule name and a reason.
