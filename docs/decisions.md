# TLSWatch decision log

What was decided or changed, when and why, newest first. The current design is in [`spec.md`](spec.md), [`architecture.md`](architecture.md) and [`plan.md`](plan.md). The entry format is in the [`pm` skill](../.claude/skills/pm/SKILL.md).

Entries dated before 2026-12-29 were added afterwards, from the design, pull requests and project notes. Where the day of a decision was not recorded, the date is the day it entered the repository.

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

### 2026-12-31: Close the gaps found in the page rules

**Type:** spec · **Decided by:** owner, on Claude's proposals; the look of "Not public" and of information findings, and the place of a partly failed DNS lookup, by Claude, accepted on merge

- A host with no readable address never shows a pass. If at least one address failed, that is critical. If none failed and some were not tested, the fault is ours.
- One kind of problem means one fix.
- A certificate is older only if the newer one is trusted, in date and covers the hostname.
- Different valid certificates are information: a green band, and no address needs attention.
- "Refused", "TLS failed" and "Not public" are statuses of their own, beside "No answer".

**Why:** the old rule could advise installing a broken certificate over a good one. A server that answers but fails TLS needs a different fix from one that does not answer.

### 2026-12-30: Flag an older certificate that also expires soon

**Type:** spec · **Decided by:** owner

A certificate with under 20% of its lifetime and under 30 days left is reported as expiring soon. If it is also older than the one on another address, its line shows both statuses, with one entry and one fix. If an older certificate does not expire soon, the fix adds "unless each server has its own on purpose". The lifetime bar is amber only when a certificate expires soon.

**Why:** an older certificate close to its end needs action now, while two healthy certificates with different dates may be deliberate. From outside, that looks the same as a missed server.
**Rejected:** treating a different issuer or list of names as deliberate, because both can change in a normal renewal.

### 2026-12-30: Check accessibility automatically

**Type:** process · **Decided by:** owner

Automated keyboard, screen reader content, zoom and WCAG checks are built with the page and run in CI. There is no manual test, and the site does not claim full WCAG conformance. The Check button stays focusable during a check.

**Why:** the owner has no way to test with a keyboard and screen reader by hand, and checks in CI also catch later changes. They cannot show how a real screen reader reads the page. Disabling the button made keyboard users lose their place.
**Rejected:** a manual keyboard and screen reader pass before the release.

### 2026-12-30: Expired and wrong-name certificates are never "older"

**Type:** spec · **Decided by:** owner

Expired and wrong name are separate conditions, and a certificate can have both. Neither is also reported as an older certificate. If another address already serves a valid newer certificate, the fix for an expired one is to install that.

**Why:** a certificate for another name is not an earlier version of the right one, and "expired" already covers the more serious problem.

### 2026-12-29: Show several problems at once

**Type:** spec · **Decided by:** owner; the links from the findings back to the table, the icon-only blocks and the color of "No answer" by Claude, accepted with the mockup

Each part of the result has one job. The verdict says how bad it is: it names a single kind of problem, and only counts addresses when there are several kinds. The findings say what to fix, one entry for each kind. The table says which server, shows every problem an address has, and links to the findings.

**Why:** the verdict could tell only one story, so a host with an older certificate, a wrong name and a server that does not answer was confusing.
**Rejected:** fixes in the table lines, because the same fix would repeat on every line.

### 2026-12-29: Keep fixes short and general

**Type:** spec · **Decided by:** owner

A fix says what to install or check, and nothing more. It does not mention a web service, reloading or checking again. "Older certificate" replaces the wording "possible incomplete deployment".

**Why:** a proxy may serve the certificate instead of a web service, and fewer words are easier to act on.

### 2026-12-29: Name the missing certificate in an incomplete chain

**Type:** spec · **Decided by:** owner; naming it only when a server sends just its own certificate by Claude, accepted on merge

The page names the certificate that a server fails to send and how to fix it. The name is the `issuer` already in the result, so the probe does not change.

**Why:** "not trusted" alone does not say what to install. When a server sends more than its own certificate, the cause may be something else, such as an expired intermediate, and the name could be wrong.
**Rejected:** fetching the missing certificate or offering it for download, because its address comes from the certificate, so strangers would choose what the probe requests; a summary of the certificates found, because each address line already shows the main details and the raw result has the rest.

### 2026-12-29: Page design: verdict band, one line per address

**Type:** spec · **Decided by:** owner; the detailed values by Claude, accepted on merge

The owner picked "Signal" from clickable mockups: the verdict fills a colored band, above one table with a line for each address. The lifetime bar in each line is scaled to its own certificate. [`visual-design.md`](visual-design.md) holds the colors, type, spacing and components.

**Why:** a line for each address is easier to read, even when several serve the same certificate.
**Rejected:** "Certificates", picked first and then dropped, because it showed a certificate once with its addresses below, and for its green; the same look with one line per address; "Timeline", whose shared time axis does not suit 1-year certificates beside short ones.

### 2026-12-29: Name the likely cause of an untrusted certificate

**Type:** spec · **Decided by:** Claude, accepted on merge

The page tells a self-signed certificate from an incomplete chain, using the certificates in the result. The finding stays `chain_untrusted`.

**Why:** the two need different fixes, and "not trusted" alone does not say what to do.

### 2026-12-29: Launch email checkbox on the contact form

**Type:** feature · **Decided by:** owner; unticked at first by Claude, accepted on merge

A visitor can ask to be emailed when TLSWatch monitoring launches.

**Why:** the owner wants an email list for the launch.

### 2026-12-29: No checkbox for storing contact details

**Type:** spec · **Decided by:** owner; the note beside the button by Claude, accepted on merge

Sending the contact form is enough. A note beside the button says what is stored. The spec had asked for stored consent.

**Why:** the owner said it does not need to be required, and an optional box would have no effect, because sending the form stores the details.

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
