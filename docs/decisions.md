# TLSWatch decision log

What was decided or changed, when and why, newest first. The current design is in [`spec.md`](spec.md), [`architecture.md`](architecture.md) and [`plan.md`](plan.md). The entry format is in the [`pm` skill](../.claude/skills/pm/SKILL.md).

Entries dated before 2026-12-29 were added afterwards, from the design, pull requests and project notes. Where the day of a decision was not recorded, the date is the day it entered the repository.

### 2026-12-31: Two security rules from the probe library, and a worktree for the reviewer

**Type:** process · **Decided by:** Claude, accepted on merge

`tlswatch-security` gains P8 (the result has a size limit) and P9 (a crash stays with one address), three more choices that only look wrong, and two near misses. The reviewer creates its own worktree unless the lead gave it one.

**Why:** the rules were held back until PR 29 fixed what they describe, because the skill is public. Started by name in a cloud session, the reviewer was in the shared checkout despite `isolation: worktree`, where its experiments could have mixed with other work.
**Rejected:** letting it detect whether it is in a shared checkout: the first version did so, and gave a wrong answer in a subdirectory.

### 2026-12-31: Pin GitHub Actions by commit hash

**Type:** tooling · **Decided by:** owner; the way to update by Claude, accepted on merge

Each action in `.github/workflows/` names a full commit hash, with its version in a comment. Updates are made by hand in a pull request, because "Protect `main` and stop Dependabot pull requests" (2026-12-24) still applies. Nothing announces a new version.

**Why:** a tag can be moved to other code, a commit hash cannot.
**Rejected:** Dependabot version updates, which open pull requests.

### 2026-12-31: Scan dependencies for known vulnerabilities

**Type:** tooling · **Decided by:** owner; the tools and the schedule by Claude, accepted on merge

`govulncheck` scans `probe/`, including the Go standard library, and `npm audit` scans `web/`, including development tools. Both run on pull requests, on `main` and every Monday, in their own workflow. GitHub does not require them for a merge. Claude fixes a failure or takes it to the owner first, as the `pm` skill says.

**Why:** an advisory can appear without a change here, so the scan needs a schedule, and a required check would block every merge until a fix exists.
**Rejected:** steps in the required `probe` and `web` jobs.

### 2026-12-31: Override `ws` in the web tools

**Type:** fix · **Decided by:** Claude, accepted on merge

The first `npm audit` run failed on four denial-of-service advisories in `ws` 8.23.1. The newest `wrangler` (4.177.0) pins that version, through `miniflare`. An npm override installs 8.23.4. Remove the override once `wrangler` brings 8.23.4 or later. `npm audit` now catches this.

**Why:** `wrangler` has no fixed release yet. `ws` is used only for local development and is not deployed.
**Rejected:** `npm audit fix --force`, which downgrades `wrangler` to 3.107.3.

### 2026-12-31: Refuse a check when the bot check or a limit cannot be verified

**Type:** spec · **Decided by:** owner, on Claude's proposal

The request is recorded, and the visitor sees "try again later".

**Why:** if it were allowed, an outage of either control would open the probe to unlimited use.

### 2026-12-31: Independent review before the owner's

**Type:** process · **Decided by:** owner; the wording by Claude, accepted on merge

The `code-reviewer` agent reviews each change that affects behavior, and only reports. Medium findings and higher block unless the owner accepts them. The `tlswatch-security` skill holds the security rules, for the author and the reviewer. The `pm` skill says when a review runs. The reviewer has no editing tools (owner): it breaks code for its experiments through Bash, in its own worktree.

**Why:** the author of a change does not see its own mistakes. A reviewer without the author's context does not share its assumptions.
**Rejected:** the reviewer fixing what it finds; reviewing a change with the rules that same change edits; starting at the `xhigh` effort level, unless `high` misses planted bugs.

### 2026-12-31: Which attempt is reported after a retry

**Type:** spec · **Decided by:** Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

If both attempts or neither read a certificate, the retry is reported, unless it ended as `not_tested`. The code did this already, but the spec did not say it. The third review also found that no test protected this rule, a late address that answers in time, or the difference between a failed `connect` and a failed `socket` call. Those tests are added.

**Why:** the later attempt is the newer evidence, and `not_tested` says nothing about the address.

### 2026-12-31: Fixes from the recheck

**Type:** fix · **Decided by:** Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

- An address cut off by the 15-second limit while connecting was often `timeout`, not `not_tested`. The dialer and the context have separate timers that end at the same instant. The probe now compares the deadlines. `TestCheckStopsAtTotalLimit` catches it.
- A retry that read the certificate before the limit cut it off was discarded. `TestRetryAddsCertificate` catches it.
- Every error in creating a socket is `probe_error`.
- Two tests that failed at random no longer depend on a random key or a reused port.

**Why:** the first gave an answer about a site that the probe did not have.

### 2026-12-31: Fixes from the first independent review

**Type:** fix · **Decided by:** Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

- An intermediate that expired after an expired leaf still gave `trusted: true`, because the whole chain was verified at the leaf's end date. Only the leaf's dates are ignored now.
- A connection rejected with ICMPv6 "administratively prohibited" was `probe_error`. Linux reports it as `EACCES`. Known local errors are now listed, and every other system error is `unreachable`.
- After a request for a client certificate, any alert counted as `ok`. Only alerts that fit a missing client certificate do now.
- A retry that could not connect discarded the certificate read by the first attempt, a chain above 256 KiB was `handshake_error`, and a hostname with a Kelvin sign was accepted.

**Why:** each one gave a wrong answer about a site. `TestCheckReadsCertificate`, `TestCheckReportsFailure`, `TestConnectFailure`, `TestRetryKeepsCertificate` and `TestNormalizeHost` catch them. The review also found behavior that no test protected, such as SNI, the time limits and the JSON format. Those tests are added.

### 2026-12-31: Limit the size of a result

**Type:** fix · **Decided by:** owner; the last two limits by Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

At most 256 KiB for a result, 100 names for each certificate, 10 certificates for each address, 16 CNAME records in a row and 128 bytes for `request_id`. Claude added 128 KiB for all `certificates` entries and 256 characters for each text. The result shows what was left out, and the verdicts still use everything the server sent.

**Why:** 16 addresses with large certificates produced a result of 1.5 MB, which could inflate storage or exceed the row size D1 allows. `TestCheckLimitsResultSize` catches it.
**Rejected:** 20 certificates for each address, more than any normal site needs; failing an address whose chain is long but readable.

### 2026-12-31: A crash in one address does not stop the probe

**Type:** fix · **Decided by:** owner; the design by Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

A panic is recovered for each address and each lookup, logged, and reported as `probe_error` or a failed lookup.

**Why:** each address is checked in its own goroutine, where an unrecovered panic ends the whole process and every other visitor's check. No input that causes one is known. `TestCheckSurvivesPanic` catches it, and fuzz tests look for such inputs.

### 2026-12-31: Report how each certificate is signed

**Type:** spec · **Decided by:** owner; the format by Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

Each certificate has a `signature_algorithm`. An unrecognised signature or key algorithm is given as its object identifier.

**Why:** signatures with SHA-384, SHA-512 and post-quantum algorithms will become more common, and the result did not show them. Fingerprints stay SHA-256: they identify a certificate and do not depend on its signature.

### 2026-12-30: Certificate subject and issuer as objects

**Type:** spec · **Decided by:** owner; the field names and leaving out missing parts by Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

`subject` and `issuer` hold `common_name`, `organization` and `country`.

**Why:** the first checks of real sites showed issuers such as `YE1`, which does not tell a visitor that the issuer is Let's Encrypt.
**Rejected:** the common name alone, as one string.

### 2026-12-30: Retry an address once after a timeout

**Type:** spec · **Decided by:** owner ([PR 29](https://github.com/brettski/tlswatch/pull/29))

One retry, only after a timeout, once every address had its first attempt and within the 15-second limit.

**Why:** a lost packet would otherwise report a working server as down. A dead address makes the check about 5 seconds slower.
**Rejected:** no retry.

### 2026-12-30: Probe library and command-line wrapper

**Type:** feature · **Decided by:** owner; the design by Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

Build step 2. `internal/check` resolves a hostname, checks every address and returns the result in the spec's format. `cmd/check` prints it.

**Why:** the service and the command line must run the same check.

### 2026-12-30: When a failed handshake still counts as read

**Type:** spec · **Decided by:** Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

If the handshake fails after the certificate arrived, the address is `tls_failed`, with the certificate still reported. The exception is a server that only wanted a client certificate, which is `ok`. Each failure has a reason code.

**Why:** a server whose private key does not match its certificate would otherwise look healthy, though no browser can connect.
**Rejected:** `ok` whenever a certificate was read; passing on Go's error text, which can hold content chosen by the server.

### 2026-12-30: How the probe tests its own IPv6

**Type:** architecture · **Decided by:** Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

A check with IPv6 addresses also connects to Google's and Cloudflare's public resolvers. One answer, from them or from any IPv6 address of the site, proves that IPv6 works.

**Why:** the site must not be blamed for the probe's fault, and a local route alone does not prove a working connection.

### 2026-12-30: Go 1.26 and two modules from the Go project

**Type:** tooling · **Decided by:** Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

`golang.org/x/net` parses DNS messages, and `golang.org/x/crypto/x509roots/fallback` holds Mozilla's trusted roots. Both need Go 1.26, so the minimum rises from 1.25.

**Why:** the standard library cannot tell a missing name from one without addresses, and has no versioned root bundle.
**Rejected:** a hand-written DNS parser; the host's own roots, which differ between machines.

### 2026-12-30: Which hostnames the probe accepts

**Type:** spec · **Decided by:** Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

ASCII names only, with a fixed list of reserved domains. The caller converts international names.

**Why:** the browser's URL parser already converts them, so the probe needs no extra module.

### 2026-12-30: Tests replace the dialer, not the vetting

**Type:** process · **Decided by:** Claude, accepted on merge ([PR 29](https://github.com/brettski/tlswatch/pull/29))

Probe tests map public addresses to local servers. The `tlswatch-go` skill is updated.

**Why:** the address rules and port 443 stay in force in every test.
**Rejected:** replacing the vetting in tests, the skill's earlier rule.

### 2026-12-29: Design review commands

**Type:** tooling · **Decided by:** owner; the order of use by Claude, accepted on merge ([PR 27](https://github.com/brettski/tlswatch/pull/27))

The two commands of `interface-design` are added as unmodified copies. `/interface-design:design-review` judges a finished screen and changes nothing. `/interface-design:design-deslop` then makes small fixes in place. The `tlswatch-design` rules win over both.

**Why:** they find what makes a page look generated, such as flat hierarchy, identical cards and missing states.

### 2026-12-29: No frontend framework for the checker

**Type:** architecture · **Decided by:** owner

The page is plain HTML, CSS and browser TypeScript, built with Vite as a development tool only. Vite is added with the first page code. The later application may choose a framework.

**Why:** the page is one form, one result table and an optional contact form, and there is nothing to upgrade.
**Rejected:** Astro and React, which add cost without a benefit yet.

### 2026-12-29: Prettier and Oxlint in CI

**Type:** tooling · **Decided by:** owner; the choice of rules by Claude, accepted on merge ([PR 27](https://github.com/brettski/tlswatch/pull/27))

The `web` check fails on unformatted files and on any lint finding. Oxlint's type-aware rules enforce the type rules in the `tlswatch-web` skill, such as no `any` and no forgotten `await`. Prettier uses its defaults. Both cover `web/` only.

**Why:** the rules for TypeScript are enforced, not only written down. A forgotten `await` can silently lose a database write.
**Rejected:** ESLint, whose TypeScript plugin does not support TypeScript 7 yet.

### 2026-12-29: Design the page from mockups, with a design skill

**Type:** process · **Decided by:** owner; the detailed rules by Claude, accepted on merge ([PR 27](https://github.com/brettski/tlswatch/pull/27))

The `interface-design` skill is the base, as an unmodified copy. The `tlswatch-design` skill adds project rules and wins where the two differ: the verdict comes first, status is never shown by color alone, and the page meets WCAG 2.2 level AA. Before any page code, the owner picks one of two or three clickable mockups, and it becomes the standard in `docs/visual-design.md`.

**Why:** the page must look professionally designed, and judging real screens settles that better than a skill alone.
**Rejected:** `high-end-visual-design`, made for showy agency sites and kept by its author only for older projects; its replacement, Taste Skill 2.6, too large for one page.

### 2026-12-29: TypeScript skills for Claude

**Type:** tooling · **Decided by:** owner; the choice of skills by Claude, accepted on merge ([PR 27](https://github.com/brettski/tlswatch/pull/27))

Cloudflare's `workers-best-practices` skill covers the platform, as an unmodified copy. The `tlswatch-web` skill adds project rules and wins where the two differ.

**Why:** the code must be easy to change in six months, with low coupling, no unneeded parts, and tests that each catch a real regression.

### 2026-12-29: Structure of the web code

**Type:** architecture · **Decided by:** Claude, accepted on merge ([PR 27](https://github.com/brettski/tlswatch/pull/27))

`web/src` has three folders. `worker` and `page` may import `shared`, never each other. There are no runtime dependencies, and incoming data is checked by our own functions. Tests will use Vitest, with Cloudflare's `@cloudflare/vitest-plugin` for the Worker.

**Why:** the page and the Worker can change separately, and there is little to upgrade.
**Rejected:** Zod, which `workers-best-practices` mentions, while the data to check is small.

### 2026-12-29: CI must pass before a merge

**Type:** tooling · **Decided by:** owner

The ruleset for `main` requires the `probe` and `web` checks. Both jobs run on every pull request. Do not add path filters to the workflow: a required check that never starts blocks the merge.

**Why:** until now the checks ran but did not block a merge.

### 2026-12-29: Lean `CLAUDE.md`, ready for parallel agents

**Type:** process · **Decided by:** owner; the layout and rules by Claude, accepted on merge

The root file holds only what every request needs. Commands and rules for one part move to `probe/CLAUDE.md` and `web/CLAUDE.md`, which load when Claude opens a file there. With parallel agents, one lead owns the documents and the pull request. New agent worktrees start from the current branch (`.claude/settings.json`).

**Why:** every agent loads the root file, so its length is paid for once per agent. By default a worktree starts from `main`, without the branch's work.
**Rejected:** keeping the settled decisions in `CLAUDE.md`, because the documents already hold them.

### 2026-12-29: Split `design.md` into three documents

**Type:** process · **Decided by:** owner

`spec.md` states what the checker does, `architecture.md` how it is built, and `plan.md` the status, build order, open decisions and backlog. Test records get their own file. Runbooks go in `docs/runbooks/`, one file per procedure, from build step 4. Older entries here that name `design.md` now point to the new files.

**Why:** one file held everything about the application and was overloaded.
**Rejected:** one long file.

### 2026-12-29: Report DNS failures as results

**Type:** spec · **Decided by:** Claude, at the owner's request; DNS behavior confirmed by the owner

A missing name, a name without addresses and a failed lookup each get their own `dns.status` and finding, with HTTP 200. If one of the two lookups fails, the addresses found are still checked. A rejected hostname or port gets HTTP 400.

**Why:** each case needs different advice for the visitor, and only a failed lookup is worth retrying.
**Rejected:** one general DNS error, which hides the cause.

### 2026-12-29: No fixed address or Cloud NAT for the checker

**Type:** architecture · **Decided by:** owner

The free checker runs without them. Both come with the later application.

**Why:** cost.
**Unresolved:** IPv6 without Cloud NAT is untested, and Google asks for a dedicated address for scanning. Both are open decisions in `plan.md`.

### 2026-12-29: Roadmap items for later

**Type:** spec · **Decided by:** owner

Certificate Transparency monitoring is on the roadmap. The later application needs two or more regions, ports other than 443 (except 25) and fixed probe addresses. Neither is specified yet.

**Why:** details are set when that work starts.

### 2026-12-29: Ask where a change belongs when a pull request is open

**Type:** process · **Decided by:** owner

If it is unclear whether a change goes in the open pull request or a new one, Claude asks before writing it.

**Why:** the `pm` skill was first opened as a separate pull request while related work was still open in PR 27.

### 2026-12-29: Keep a decision log and a project manager skill

**Type:** process · **Decided by:** owner

Every architecture, data and spec decision, feature and fix is logged here. All project documents live in `docs/`. The `pm` skill maintains both and checks that the specification is complete.

**Why:** the documents should tell the story of the application, which git history alone does not.

### 2026-12-29: Trunk-based development

**Type:** process · **Decided by:** owner

Short-lived branches merge into `main` through pull requests. There are no other long-lived branches.

**Why:** the project is too small for more process.
**Rejected:** Agile and Scrum.

### 2026-12-28: Go skills for Claude

**Type:** tooling · **Decided by:** owner ([PR 27](https://github.com/brettski/tlswatch/pull/27))

The `go` skill from spf13/go-skills is the base, as an unmodified copy. The `tlswatch-go` skill adds project rules and wins where the two differ.

**Why:** Go code must be idiomatic, and each test must catch a real regression.
**Rejected:** samber/cc-skills-golang.

### 2026-12-28: One concern per Go file

**Type:** process · **Decided by:** owner ([PR 27](https://github.com/brettski/tlswatch/pull/27))

Files are named for their concern and split by concern, never by line count. No `types.go` or `helpers.go`. The rule is in the `tlswatch-go` skill.

**Why:** the `go` skill covers how to divide packages, but not files within a package.

### 2026-12-28: Go package layout and parallel checks

**Type:** architecture · **Decided by:** Claude, accepted on merge ([PR 27](https://github.com/brettski/tlswatch/pull/27))

Commands go in `cmd/<name>/` and other packages in `internal/<name>/`. Checks of several addresses do not share an `errgroup.WithContext`.

**Why:** the module is public, so packages outside `internal/` could be imported by others. A shared context cancels the remaining checks when one address fails.
**Rejected:** the `go` skill's advice on both points.

### 2026-12-28: Stricter Go checks in CI

**Type:** tooling · **Decided by:** owner ([PR 27](https://github.com/brettski/tlswatch/pull/27))

CI also runs `staticcheck`, pinned and started with `go run` so that `go.mod` gains no dependency. The formatting step now fails when a file cannot be parsed.

**Why:** the rules for Go code are enforced, not only written down.

### 2026-12-28: Install packages only with the package manager

**Type:** process · **Decided by:** owner ([PR 27](https://github.com/brettski/tlswatch/pull/27))

Never install a package by editing `go.mod` or `package.json`.

**Why:** not recorded.

### 2026-12-28: Keep `CLAUDE.md` and replies terse

**Type:** process · **Decided by:** owner ([PR 27](https://github.com/brettski/tlswatch/pull/27))

Do not expand the wording of `CLAUDE.md` for clarity alone. Claude's replies are very terse.

**Why:** `CLAUDE.md` stays short to preserve tokens. The reason for terse replies is not recorded.

### 2026-12-28: Cloud Run confirmed for IPv6

**Type:** architecture · **Decided by:** test result ([PR 26](https://github.com/brettski/tlswatch/pull/26))

Build step 1 passed: all 21 outbound IPv6 connections succeeded. The IPv4 source address is fixed, and the IPv6 source is always inside one /64 range.

**Why:** the checker must test IPv6 addresses, and Google's documentation did not settle whether Cloud Run could.

### 2026-12-28: Keep the IPv6 test script off `main`

**Type:** process · **Decided by:** owner ([PR 25](https://github.com/brettski/tlswatch/pull/25), closed)

The script stays on its unmerged branch. Only the result is in `ipv6-test.md`.

**Why:** not recorded.

### 2026-12-24: Protect `main` and stop Dependabot pull requests

**Type:** tooling · **Decided by:** owner

The default branch is renamed from `master` to `main`, and can be neither deleted nor force-pushed. Dependabot no longer opens pull requests, and its old ones are closed.

**Why:** not recorded.

### 2026-12-24: Replace the legacy application

**Type:** architecture · **Decided by:** owner ([PR 23](https://github.com/brettski/tlswatch/pull/23))

The 2016 to 2021 Node.js code is kept at the `legacy` tag, and none of it is reused.

**Why:** the owner judged none of it usable.

### 2026-12-24: Record every request

**Type:** data · **Decided by:** owner

Refused requests are recorded too. One request id links the record, the probe call, the probe logs and the result.

**Why:** troubleshooting and abuse analysis.

### 2026-12-23: Go for the probe

**Type:** architecture · **Decided by:** owner

**Why:** in a local comparison, only Go returned the chain exactly as served and allowed trust to be checked separately from expiry.
**Rejected:** Node.js. Known gaps in Go: servers limited to DHE key exchange, and certificates with a negative serial number.

### 2026-12-23: Cloudflare Worker for the page and edge

**Type:** architecture · **Decided by:** owner

The Worker holds the page and all public-facing controls. Browsers never call the probe.

**Why:** not recorded.
**Rejected:** a Worker as the probe. Its TCP sockets block Cloudflare addresses and cannot disable certificate verification.

### 2026-12-23: Cloudflare D1 for storage

**Type:** data · **Decided by:** owner

D1 holds the request records, the probe results and the contact form entries. Only the Worker writes. The probe stores nothing and holds no Cloudflare credentials.

**Why:** cost was a main factor.
**Rejected:** Firestore, the earlier choice.

### 2026-12-23: Order of page-to-probe authentication

**Type:** architecture · **Decided by:** owner

First the Cloudflare federated credentials binding, then a service account key, then HMAC-signed requests.

**Why:** the binding stores no key. HMAC is last because Cloud Run must then accept public traffic, and the probe needs authentication code.

### 2026-12-23: No sign-up before a check

**Type:** spec · **Decided by:** owner

A Turnstile check and limits per visitor IP and per hostname control use. The contact form is optional.

**Why:** not recorded.

### 2026-12-23: Publish a privacy statement and terms of use

**Type:** spec · **Decided by:** owner; the timing by Claude, accepted on merge ([PR 23](https://github.com/brettski/tlswatch/pull/23))

Both are verified before the public release.

**Why:** the checker stores visitor IP addresses and contact details.

### 2026-12-23: Show TLS version and cipher without a grade

**Type:** spec · **Decided by:** owner

The checker shows the negotiated values and draws no finding from them.

**Why:** not recorded.

### 2026-12-23: Public repository under AGPL-3.0

**Type:** process · **Decided by:** owner

**Why:** anyone who runs a modified version as a service must share the changes.

### 2026-12-22: Google Cloud Run for the probe

**Type:** architecture · **Decided by:** owner

Outbound IPv4 uses one fixed address through Cloud NAT.

**Why:** it gives a fixed address, permits authorized scanning from it, and the owner knows the platform.
**Superseded:** the fixed address, for the checker only, by 2026-12-29 "No fixed address or Cloud NAT for the checker".
**Rejected:** Cloudflare Containers, which offer no fixed outbound address on standard plans; Fly.io, whose acceptable use policy prohibits network scanning.

### 2026-12-22: One probe for the checker and any later application

**Type:** architecture · **Decided by:** owner

The probe does not know who called it. Rules that need history or an expected certificate stay outside it.

**Why:** later features extend the probe and do not replace it.

### 2026-12-22: IPv6 is required

**Type:** spec · **Decided by:** owner

The probe checks IPv6 addresses as well as IPv4. This was a condition for choosing its host.

**Why:** not recorded.

### 2026-12-22: Port 443 and one region for the checker

**Type:** spec · **Decided by:** owner

**Why:** not recorded.
