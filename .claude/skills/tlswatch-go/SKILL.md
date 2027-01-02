---
name: tlswatch-go
description: TLSWatch's own Go rules for layout, files, dependencies, concurrency and tests. Use with the `go` skill whenever writing, reviewing, testing or refactoring Go code in this repository; these rules win where the two differ.
---

# TLSWatch Go rules

Load the `go` skill as well: it is the base, and this file adds only what is specific to TLSWatch. Order of precedence: `docs/spec.md`, `docs/outcomes.md`, `docs/architecture.md` and the `CLAUDE.md` files, then this file, then the `go` skill. The sibling skills that `go` mentions (`cobra-viper`, `afero`, `go-release` and others) are not installed; ignore those references.

If none of these answers a question, follow [Effective Go](https://go.dev/doc/effective_go), the [Go code review comments](https://go.dev/wiki/CodeReviewComments) and the standard library's own style. Do not invent a local convention.

## Where this differs from the `go` skill

- **Layout:** follow the official [server project layout](https://go.dev/doc/modules/layout#server-project). Commands go in `cmd/<name>/`, and all other packages in `internal/<name>/`, one level deep. The `go` skill rejects `internal/` in applications, but this module is public, so any package outside `internal/` could be imported by others.
- **`cmd/` stays thin:** flags, environment, wiring and HTTP handling. Check logic lives in a package that the service and the command-line wrapper both use.
- **Dependencies:** standard library first. A new module needs a reason in the pull request. In tests, `go-cmp` is acceptable when comparing nested results; assertion and mocking libraries are not.
- **Concurrent checks:** do not use `errgroup.WithContext` across addresses. It cancels the others on the first error, and one failed address must not fail the check. Record each outcome in that address's result.

## Files within a package

- One concern per file, named for it: `resolve.go`, `handshake.go`, `findings.go`.
- Keep a type with its methods, and tests in the matching `_test.go`.
- Split by concern, never by line count.
- No `types.go` or `helpers.go`.

## Tests

A test exists to catch a specific regression. Before writing one, state the behavior it protects or the failure it would catch. If there is no answer, do not write it.

- **Test behavior, not implementation.** Call the exported API or the HTTP handler, and check results that a caller can see. A refactor that keeps behavior must not break tests.
- **Do not test** trivial code, the standard library, or a constant against itself. Coverage shows where to look for gaps; it is never a target.
- **A bug fix starts with a test that fails** for the reported reason, then the fix.
- **See each new test fail** once, by breaking the code it protects, before relying on it.
- **Cover the failure paths.** For this product, a wrong answer about a broken endpoint is the worst defect.
- **Never weaken, skip or delete a test to get a pass.** If the behavior changed on purpose, say so in the pull request.
- **Failure messages** give the input, the result and the expected value: `Check(%q) = %v, want %v`.

### Probe tests

- Use real TLS handshakes against local servers on loopback, not a faked `tls.Conn`. The minimum set is in "Build order and acceptance", step 2, of `docs/plan.md`.
- Generate certificates in the test. Do not commit keys.
- Pass the current time into validation, so that expiry tests do not depend on the date.
- Files of test cases shared with the web (see step 5 in `docs/plan.md`) hold results, not encoded certificates or keys. Generate those, and compare fingerprints by the labels that stand for them in the file.
- No test may use public DNS or the internet. Supply the resolver.
- The probe refuses loopback addresses, so tests replace the unexported `dial` function, which maps public addresses to local servers. Vetting stays on in every test. Never add a flag, environment variable or request field that turns it off.
- Test the real vetting rules separately, with one case for each blocked range, including IPv4 embedded in IPv6.
- Use `testing/synctest` for timeouts and other time-based logic. It cannot wait on real sockets, so keep it apart from the handshake tests.

## Before each commit

Run these from `probe/`. CI runs the same checks and fails on any finding.

```sh
gofmt -d .
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...
go test -race ./...
```

Fix the cause of a finding. A `//lint:ignore` comment needs the check name and a reason.
