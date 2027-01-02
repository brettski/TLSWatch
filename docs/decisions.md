# TLSWatch decision log

What was decided or changed, when and why, newest first. The current design is in [`spec.md`](spec.md), [`architecture.md`](architecture.md) and [`plan.md`](plan.md). The entry format is in the [`pm` skill](../.claude/skills/pm/SKILL.md).

Entries dated before 2026-12-29 were added afterwards, from the design, pull requests and project notes. Where the day of a decision was not recorded, the date is the day it entered the repository.

### 2027-01-02: The web answers checks

**Type:** feature · **Decided by:** owner (build step 5); the details by Claude, accepted on merge

`POST /api/check` follows the [order of the steps](spec.md#abuse-controls), without the limits and the opt-out of step 6.

- **Table:** `web/migrations/` creates `requests`, with one row for each request.
- **Cache:** the newest completed check of the hostname. If that one is incomplete, the probe is called again.
- **Turnstile** has 5 seconds to answer, and D1 has 3 for each query.
- **Deploy check:** the web deploy stops unless a request without a sign-in ends at Cloudflare Access.
- **Tests** run in the Workers runtime with a local D1, through `@cloudflare/vitest-plugin`.

**Why:** only Access stands between strangers and the probe until the limits exist, and it is set by hand.
**Rejected:** checking the sign-in of Access in the Worker too, because it needs code that step 6 would remove.

### 2027-01-02: The page's logic and texts

**Type:** feature · **Decided by:** owner (build step 5); the details by Claude, accepted on merge

- `web/src/shared/` checks a result of the probe, and turns it into the band, the headline, the lines below it, the entries and the statuses of [`outcomes.md`](outcomes.md).
- `testdata/results.json` has one result for each row of the findings. Go checks that the probe gives those findings, TypeScript what the page says. A Go test fails if a code or cause has no case.
- **When no address is `ok`:** two gaps are closed. If every address is `not_tested`, the headline says that the fault is ours, even if there is also an unknown problem. A new last row covers anything else.
- **Small rules** that were missing: plural fixes, when a common name already holds the organization, and a certificate that the result leaves out.

**Why:** the two headlines for no `ok` address could both apply, and some results matched no row.

### 2027-01-02: Read the hostname from what a visitor types

**Type:** feature · **Decided by:** owner (build step 5); the details by Claude, accepted on merge

- `web/src/shared/hostname.ts` reduces a URL of any scheme to its hostname, converts an international name, and applies the probe's hostname rules. It leaves reserved names to the probe.
- The Go and TypeScript tests read the same cases from `testdata/hostnames.json`.
- Vitest runs the web tests, in CI too.

**Why:** the platform's own `URL` does the conversion, so no package is needed. Vitest is the test tool that Cloudflare supports for the Workers runtime, which the endpoint tests will need.

### 2027-01-02: The web signs in to the probe as its own account

**Type:** architecture · **Decided by:** Claude, accepted on merge

`infra/setup-google.sh` creates the service account `web-caller`, which may only call the probe. Given a Cloudflare account ID and a Worker ID, it lets that Worker act as the account, and removes the one named before.

**Why:** the federated credentials binding needs an account to call a private Cloud Run service. The ID of a Worker exists only after its first deploy, so the script takes it as an argument.
A [test](architecture.md#sign-in-test) from a temporary Worker passed, so the other two routes are not needed.
**Rejected:** reusing the deploy's account, which can also replace the probe; trusting every Worker of the Cloudflare account; the pool of GitHub Actions, because the two sign-ins have different rules.

### 2027-01-02: How the checker page calls the edge

**Type:** spec · **Decided by:** owner, on Claude's proposals

- **Web API:** [request, answer and errors](spec.md#web-api) of both endpoints. `/api/check` returns the probe's full result, and the page writes the texts.
- **Strangers:** Cloudflare Access on the whole Worker until the public release.
- **Time limit** for the call to the probe: 25 seconds.
- **What the page sends** (by Claude, accepted on merge): only the hostname of a pasted URL, because the rest can hold private values. Bodies are limited to 16 KiB, and the id of a check sent with a message is only a hint.
- **Request record:** the proposed fields are confirmed and the error code is added. The referring page and the delete-after date are dropped.
- **Database changes** are applied by hand, before the merge.
- **Contact form:** a message is required unless the launch box is ticked. No notification of new messages yet.

**Why:** these blocked step 5. The page shows the raw result anyway. Access covers every address of the Worker without login code. The request comes from our own page, so its referrer names only us. Cleanup can count from a record's time. Cloudflare lists D1 rights only for the whole account, which is more than a deploy token should have. An email address alone does not say what the person wants.

### 2027-01-02: Tools and cache for the checker page

**Type:** tooling · **Decided by:** Claude, accepted on merge

Wrangler stays for step 5, and esbuild bundles the browser code. The cache is the last complete result in D1. The CPU time is measured before a limit is set. `upload_source_maps` will be set, then checked on a real deploy.

**Why:** `cf` [still hands Workers built with esbuild to Wrangler](https://blog.cloudflare.com/cloudflare-cf-cli-launch/), which gets 18 months of maintenance after the `cf` beta. A cache in D1 needs no second store. A dry run of our deploy command wrote no source map.
**Rejected:** moving to `cf` now; reconsidered after the public release.

### 2027-01-02: The probe answers checks over HTTP

**Type:** feature · **Decided by:** owner; the details below by Claude, accepted on merge

`POST /v1/check` returns the [result](spec.md#result-format) that the command line prints.

- **A fault of the probe** gets HTTP 500 with the code `internal_error`. The cause is only in the log, because it can hold the hostname.
- **A request** may have 4 KiB, which fits the longest hostname and request id with every character escaped. Unknown fields are ignored, because the web and the probe are deployed in no fixed order.
- **The region** in a result comes from the variable `REGION`, which the deploy sets. Without it, the region is `local`.
- **A deploy** goes live only if the new revision reads a trusted certificate of `www.google.com`, and the result names its region.
- **The server's time limits** are 5 seconds to read a request and 25 to answer it. The old 10 and 20 could have cut off a check whose request arrived slowly.

**Why:** build step 4. The spec did not say what a caller gets when the probe fails.
**Rejected:** the region from Google's metadata server, which needs a request at each start.

### 2027-01-02: Limits on large handshakes

**Type:** fix · **Decided by:** Claude, accepted on merge

- The probe reads at most 160 KiB in a handshake.
- Only 8 handshakes at once, over all checks, may go beyond 6 KiB, and only 2 of one check. An address that fails because of the wait is tried up to twice more, and is then `not_tested`.
- Each chain is dropped once its address is evaluated.
- The instance has `GOMEMLIMIT=400MiB`, because Go does not know the limit of the instance.

**Why:** with 40 checks at once of hosts with large certificates, the probe exceeded its 512 MiB, took over 80 seconds, or reported healthy hosts as timed out. Certificates were parsed before their size was checked, and all chains were kept until the end of a check. Tests cover the limits, the wait and the release of the chain. The [measurements](architecture.md#probe) are not repeated in CI.
**Rejected:** more memory or fewer requests for each instance, which the owner had set; one limit for all handshakes, because a few stalled servers would hold up every check; no limit for each check, because one hostile host could then hold up the others.
**Trade-off:** when the probe is busy, hosts that send more than 6 KiB can wait, or be `not_tested`. Others are not affected. A check of such a site takes longer if some of its addresses stall. If several do, the total limit can leave others `not_tested`.

### 2027-01-02: The domain of the web is set by hand

**Type:** fix · **Decided by:** owner

`tlswatch.com` is connected in the Cloudflare dashboard, and `web/wrangler.jsonc` no longer names it. The `workers.dev` address stays off.

**Why:** the first deploy that named the domain went live but failed at the domain, with "The zone does not exist on your account" (code 10084), although the domain was already connected. The token of the deploy is limited to the Worker. No test can catch this before a deploy.
**Rejected:** a token that may change the domains of the zone.

### 2027-01-02: The web is served on tlswatch.com only

**Type:** architecture · **Decided by:** owner

`web/wrangler.jsonc` names the domain and turns the `workers.dev` address off. Connecting a domain stays manual, because the deploy's token is limited to the Worker ([Settings](architecture.md#settings)).

**Why:** the domain was connected in the dashboard, and settings belong in the repository. One address is enough.
**Rejected:** a token that may change the domains of the zone. If Cloudflare refuses the limited token even for an unchanged domain, the domain becomes a manual setting only.
**Superseded:** the domain in `wrangler.jsonc`, by 2027-01-02, The domain of the web is set by hand

### 2027-01-02: The health check reports the running version

**Type:** feature · **Decided by:** owner; the commit as the version and the details below by Claude, accepted on merge

`GET /health` of the probe returns the full hash of the commit it was built from. `vantage.probe_version` will hold the same value. It is there as a reference, and the deploy does not compare it (owner). The build starts the image once and compares it with the commit, because Go ignores a wrong name in the build flag without an error.

**Why:** the owner wants to verify at any time which version runs. The repository has no release numbers, and a commit names the exact code.
**Rejected:** the commit that Go records by itself, because the image is built from `probe/`, without the Git history; an environment variable on the service, which can differ from the code in the image; a deploy that stops if the new revision reports another commit (owner).

### 2027-01-02: No Google Cloud organization for the checker

**Type:** architecture · **Decided by:** owner

The probe's project stays outside an organization. Creating one and moving the project into it is part of the setup of the MVP ([backlog](plan.md#backlog)).

**Why:** one person with one project gains little from it. It [needs a Cloud Identity or Google Workspace account tied to a domain](https://docs.cloud.google.com/resource-manager/docs/creating-managing-organization), and a project can be moved into one later.
**Rejected:** an organization from the start.

### 2027-01-01: The checker runs without a network

**Type:** architecture · **Decided by:** owner

The checker's Cloud Run service has no network attached, for now: this is a proof of concept.

**Why:** in a test without Cloud NAT, all 24 IPv6 connections succeeded on eight instances, and none used the attached subnet ([test record](ipv6-test.md)). There is less to set up.
**Rejected:** a dual-stack subnet with only private ranges sent through it, which added nothing.

### 2027-01-01: A new instance does not test its own connections first

**Type:** architecture · **Decided by:** owner

A new checker instance accepts checks as soon as it listens.

**Why:** the wait was proposed for a delay of 7 to 37 seconds, measured with Cloud NAT. Without it, the first connections worked within 0.1 seconds.
**Rejected:** accepting checks only after the instance's own IPv4 and IPv6 connections work.

### 2027-01-01: The Google setup waits for new APIs

**Type:** fix · **Decided by:** Claude, accepted on merge

On a new project, `infra/setup-google.sh` stopped at the image repository with `SERVICE_DISABLED`, although it had just turned that API on. After the APIs are on, it now tries each step again for about 3 minutes, and looks on every try whether the thing already exists.

**Why:** Google needs up to a few minutes before a new API works everywhere. It had accepted the request and refused only the question whether it was done, so a plain second create would fail with `ALREADY_EXISTS`. No automatic test covers the script; it was run against a stand-in for `gcloud` that refuses commands at first, and one whose creates work but report an error.

### 2027-01-01: Service settings live in the repository (GitOps)

**Type:** process · **Decided by:** owner, with the values of Cloud Run; the exceptions and the values of the Worker by Claude, accepted on merge

Settings such as CPU and memory change by pull request, and each deploy applies them. [`architecture.md`](architecture.md#settings) says where each one is, and what is still set by hand.

- **Cloud Run:** second generation, 1 CPU, 512 MiB, 40 requests for each instance, a 30-second timeout, 0 to 2 instances, and no network. Google's defaults would allow 80 requests, 5 minutes and 100 instances. Session affinity is off and the startup probe is a TCP connection, as by default, but both are written out.
- **Second generation:** it runs a full Linux kernel in a microVM, and the first runs the gVisor sandbox (owner).
- **Who may call the probe** is set by `infra/setup-google.sh`, which replaces the whole list. The deploy account lacks the right, and `--no-allow-unauthenticated` would then only print a warning. The deploy stops if a call without a token is not refused.
- **Worker:** its `workers.dev` address is on. Addresses for single versions are off, because an old version would stay reachable after a fix.

**Why:** a change is reviewed, has a history and can be reverted, and nobody has to tune a service in a console.
**Rejected:** a service file in YAML, because applying it also sets the traffic, which the deploy moves only after its check; workflow inputs, which help when several services share a template; a deploy account that may change who can call the probe; 20 requests for each instance, which gains nothing by Google's documentation (owner).
**Superseded:** 2027-01-02, The web is served on tlswatch.com only (the `workers.dev` address)

### 2027-01-01: One build template for each part, called by its PR and deploy workflows

**Type:** tooling · **Decided by:** owner; the keyless sign-in, the check of a new revision and the details below on Claude's proposal

The probe and the web each have a build template, a pull request workflow and a deploy workflow. The template takes `isForDeploy`, which keeps the build as an artifact for the deploy job. How it works is in [Architecture](architecture.md#deployment).

- A merge goes live once the build passes, with no further approval (owner).
- Pull requests always run every check of both parts (owner). Only the deploys have path filters. The required checks for `main` become `probe / build` and `web / build`.
- The page may not know a new value of the probe for a while, because the two are no longer deployed in order (owner). It shows a general entry.
- The deploy jobs are skipped until the variable `DEPLOY_ENABLED` is set.
- The Worker is deployed with `--no-bundle`. In a dry run, the upload matched that of a normal deploy.
- The expected answer of `POST /v1/check` is 501 for now. The change that builds it must update that, or its own deploy stops before it gets traffic.

**Why:** path filters and templates are the standard way in GitHub Actions. Development is trunk-based, so merged code is ready to go live; if it is not, a test is missing. This is a small free checker, so a short time with a general entry is acceptable.
**Rejected:** one workflow that deploys the web before the probe and finds out with scripts what changed; the deploy tools of Cloudflare and Google, which are two more places to manage; an approval before each deploy.

### 2026-12-31: Record how long the probe took to answer

**Type:** data · **Decided by:** Claude, accepted on merge; the fields stay proposed until step 5

A request record also holds the wait for the probe and the cause of a failure ([fields](spec.md#request-records-and-contacts)).

**Why:** the owner decides about a warm instance from how often checks time out, and the records could not show it: `duration_ms` starts only once an instance runs, and a failed check had no cause.

### 2026-12-31: No instance is kept warm

**Type:** architecture · **Decided by:** owner

The probe scales to zero, also at the start of the public release. The owner decides again if the site times out too often.

**Why:** the delay is acceptable at first, and real use shows how bad it is.
**Rejected:** one instance kept warm.

### 2026-12-31: Where each rule lives

**Type:** architecture · **Decided by:** owner, including the shared texts; the details below by Claude, accepted on merge

The owner asked for a review of every rule in the probe and the web. None moves between them. [`architecture.md`](architecture.md#rules-and-where-they-live) states the split. The headline, the counts and the texts of findings go in `web/src/shared/`, not in the page.

- "Valid" needs an `ok` address with all three `validation` fields true, not only the absence of a finding.
- Days are counted from the time of the check, not from the visitor's clock.
- Limits in the page's texts are counted from the result, where it shows them.
- Go and TypeScript read the same files of test cases, instead of one sample result.
- The port allowlist will be the same for every caller, because the probe must not depend on who called it.
- The routine for the trusted roots also covers the blocked address ranges and the reserved names.
- Rules written in both `outcomes.md` and `visual-design.md` stay in `outcomes.md` only.

**Why:** a rule with two homes drifts apart. Alerts of the later application need the same counts and texts as the page.

### 2026-12-31: Order of the steps before a check

**Type:** spec · **Decided by:** Claude, accepted on merge

Syntax, bot check, visitor limit, opt-out, cache, hostname limit, daily total, probe ([spec](spec.md#abuse-controls)). If the opt-out cannot be read, the check is refused, like the bot check and the limits.

**Why:** the order was not defined, and it decides which message a visitor reads. A cached answer contacts no host, so it does not use up the hostname's limit or the daily total.

### 2026-12-31: Cache only complete results

**Type:** spec · **Decided by:** owner, on Claude's proposal

A result with an untested address or a failed DNS lookup is not cached.

**Why:** the page offers Try again for these, and the cache would return the same answer for 60 seconds.

### 2026-12-31: Stored results keep their findings

**Type:** spec · **Decided by:** owner, on Claude's proposal

Changed rules apply to new checks only. The spec had said that stored observations can be re-evaluated.

**Why:** trust cannot be evaluated again, because the full certificates are not stored.

### 2026-12-31: What an opt-out covers

**Type:** spec · **Decided by:** owner, on Claude's proposal; the D1 table by Claude, accepted on merge

The hostname and every name below it. The web enforces it. How to ask for one is an open decision.

**Why:** the scope was not defined.

### 2026-12-31: Values the page does not know

**Type:** spec · **Decided by:** owner, on Claude's proposal; the wording, and counting unknown information as a warning, by Claude, accepted on merge

The page shows a general entry and never a green band. When a value is added, the web is deployed before the probe.

**Superseded:** the deploy order, by 2027-01-01, One build template for each part, called by its PR and deploy workflows

**Why:** the two are deployed separately, so a new probe can send a finding that the page has no text for.

### 2026-12-31: Reserved names get their own error code

**Type:** spec · **Decided by:** owner

A reserved name, such as `nas.local`, is rejected with `reserved_hostname`, and any other name that cannot be checked with `invalid_hostname`.

**Why:** the page has a different message for each, but could not tell them apart.

### 2026-12-31: The findings are built

**Type:** feature · **Decided by:** owner (build step 3); the points below by Claude, accepted on merge

Each result now has `findings` and `ruleset_version`. All rules are in `probe/internal/check/findings.go`, and a test covers each row of [`outcomes.md`](outcomes.md#findings).

- If the findings cannot be evaluated, the whole check fails.
- Certificates are judged at the time in `started_at`, which is cut to the second. Before, the two could disagree in a certificate's last second.
- A host that sends the leaf twice counts as sending only the leaf.
- Only an `ok` address can show that a chain is complete elsewhere, as for every other comparison.
- A certificate date that JSON cannot hold is moved to the nearest one that it can. Before, that certificate was left out of the result. `TestCheckEncodesCertificateDates` covers it.

**Why:** a result without its findings would look like a pass.

### 2026-12-31: The fields of a finding

**Type:** spec · **Decided by:** owner, on Claude's proposal

A finding has a code, a severity and its addresses, and where they apply a cause, the certificate concerned, the newer certificate, and the name and end date of an expired intermediate ([format](spec.md#findings)). There is one finding for each problem and certificate. It holds no text for the page.

**Why:** the page can be reworded without deploying the probe, and each finding has the details of one certificate only.
**Rejected:** titles, meanings and fixes in the JSON; one finding with a list of certificates.

### 2026-12-31: `hostname` instead of `host` in the JSON

**Type:** spec · **Decided by:** owner

The request field and `target.host` become `hostname`, and the error code `invalid_host` becomes `invalid_hostname`. `schema_version` stays 1.0.

**Why:** the documents call the checked name a hostname, never a host. Nothing uses the service yet, so no version changes.

### 2026-12-31: Say "host", not "server"

**Type:** spec · **Decided by:** owner; the exceptions by Claude, accepted on merge

Every text on the page, and every document that describes what is checked, says "host" for whatever answers at an address. The checked name is a "hostname". The rule is in [`outcomes.md`](outcomes.md#problem-list-and-address-table). "Server" stays in:

- established terms: "name server", "mail server" and "server certificate";
- the footer link "Why we contacted your server", because "your host" can be read as the hosting company;
- our own servers, code, tests, the `tlswatch-security` skill and earlier entries in this log.

**Why:** "server" may be wrong. Every server is a host, but not every host is a server: a proxy, load balancer, firewall or other device can serve the certificate.

### 2026-12-31: Show the names on a certificate for the wrong name

**Type:** spec · **Decided by:** owner; the limits of 8 and 3 names, and how long names break, by Claude, accepted on merge

For "Wrong name" only, a second row under the address lists the names on its certificate. A short list shows in full. A long one shows 3 names, and the rest on request: "Show all 60 names", or "Show 100 of 140 names" if the probe left some out.

**Why:** the names show which certificate was installed by mistake. Up to 100 names would break the table, and someone using a screen reader would have to go through them all. The label says what opens, not how many names the certificate has.
**Rejected:** the names in a table column; always showing the full list.

### 2026-12-31: Keep the 100 names closest to the hostname

**Type:** spec · **Decided by:** owner; the definition of "closest" by Claude, accepted on merge

If a certificate has more than 100 names, the result keeps the 100 closest instead of the first 100: names that cover the hostname, then those with the most labels equal to its own, counted from the end. Every list of names uses this order. The probe changes in build step 3.

**Why:** the name that the visitor meant, or a wildcard that covers the hostname, could be among those left out.
**Rejected:** the first 100; measuring how similar the spelling is, which is harder to predict and test.

### 2026-12-31: The redirect line moves to the outcomes

**Type:** spec · **Decided by:** Claude, accepted on merge

[`outcomes.md`](outcomes.md#only-this-name-was-checked) now holds the wording of "Redirects are not followed" and when it shows. A name without `www.` is suggested only if at least two labels remain.

**Why:** `outcomes.md` is the one place for messages. For `www.com`, the old rule suggested `com`, which cannot be checked.

### 2026-12-31: Order of the facts below the headline

**Type:** spec · **Decided by:** Claude, accepted on merge

Facts about the site come first, then addresses that were not tested or were skipped, then a failed lookup.

**Why:** the order was not defined, and "2 more were not tested" reads correctly only after the others are mentioned.

### 2026-12-31: Redirects are not followed, and the result says so

**Type:** spec · **Decided by:** owner; when the line shows and which name it suggests by Claude, accepted on merge

The probe reads the certificate and sends no HTTP request, so it never sees a redirect. A small line under the verdict says that only the entered name was checked.

**Why:** a host that redirects needs a valid certificate of its own, because the browser checks it first. Following the redirect could hide that problem, and would let any site steer the probe to other hosts. Without the line, a visitor who checks `example.com` may assume that `www.example.com` is fine too.
**Rejected:** following redirects.

### 2026-12-31: One table of every outcome of a check

**Type:** spec · **Decided by:** owner; the exact wording by Claude, accepted on merge

[`outcomes.md`](outcomes.md) defines each finding, failure reason and refused check, with its message and fix. The findings leave `spec.md`. Each row becomes a test case.

**Why:** the parts were spread over the spec, the design and the mockup, which hid gaps. The code, the page and the tests now follow one source.

### 2026-12-31: Name an expired intermediate certificate

**Type:** spec · **Decided by:** owner; the condition by Claude, accepted on merge

If a chain is not trusted because an intermediate has expired, the page gives its name and end date. Only a certificate on the path from the leaf, with no current replacement served, is named.

**Why:** "not trusted" does not say what to fix. A server can also send an expired certificate that is not used, which must not be blamed.

### 2026-12-31: Failure messages for addresses

**Type:** spec · **Decided by:** owner; the grouping of the reasons by Claude, accepted on merge

- Each failure reason has its own message and fix, in seven groups. Where our own limits can be the cause, the message says so.
- "Check that the private key matches the certificate" is said only if the server sent a certificate.
- Addresses above the limit of 16 are named in the line below the headline, not as a finding.
- A URL pasted with another port is still checked on 443, and the page says so. A cached result shows its age.

**Why:** "no answer" gave the same advice to a server that is down and one with a wrong TLS setting.

### 2026-12-31: Two exceptions to the page rules

**Type:** spec · **Decided by:** owner, on Claude's proposals

- "Keep fixes short and general" (2026-12-29) says that a fix does not mention checking again. A failed DNS lookup is the exception, because checking again is the fix.
- "Close the gaps found in the page rules" (2026-12-31) says that the fault is ours if no address failed and some were not tested. If the others are not public, the band is amber and the page names both causes.

**Why:** a failed lookup may be temporary, and an address that is not public is a fault in the site's DNS.

### 2026-12-31: The full backlog is in `plan.md`

**Type:** process · **Decided by:** owner

Post-quantum alignment, TLS version testing, mail server certificates and "each address has its own certificate" are added. The last one is an idea that the owner wants to revisit with more data.

**Why:** the full list was kept outside the repository, where the owner could not read or edit it.

### 2026-12-31: A routine for updating the trusted roots

**Type:** process · **Decided by:** owner

Its runbook is written in build step 4.

**Why:** the roots are compiled into the probe, and nothing announces a new version of the list.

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

### 2026-12-31: About page, and footer links to it and to Contact

**Type:** spec · **Decided by:** owner

Every page links to About and Contact in the footer only. About describes the service, not who runs it. Its text is a draft.

**Why:** the start page keeps one job, running a check. About also tells server owners who find our checks in their logs what the service is.
**Rejected:** links in the body of the start page.

### 2026-12-31: Open the contact form without a check

**Type:** spec · **Decided by:** owner, including no IP address with a message; the bot check, the limits and the sending states by Claude, accepted on merge

The contact form also has its own page. Each message needs its own bot check and has its own limits. The visitor's IP address is not stored with it, and a refused message is not stored.

**Why:** someone with a question should not have to run a check first. Without a check, nothing else stops automated messages.

### 2026-12-31: Say on the start page that renewals come more often

**Type:** spec · **Decided by:** owner; the wording by Claude, accepted on merge

The start page gives shorter certificate lifetimes as a reason for the service, with a link to [Let's Encrypt's announcement](https://letsencrypt.org/2026/10/07/64-day-certs).

**Why:** shorter lifetimes mean more renewals, and each one has to reach every server.
**Rejected:** a figure for how much more often, because it depends on when each site renews.

### 2026-12-31: Show the total days of each certificate

**Type:** spec · **Decided by:** owner; the wording by Claude, accepted on merge

Each address line gives the days left out of the certificate's total days, beside the percent used: "69 of 90 days left".

**Why:** the days left and the percent did not say how long the certificate lasts, which is a more useful reference.

### 2026-12-31: Close the gaps found in the page rules

**Type:** spec · **Decided by:** owner, on Claude's proposals; the look of "Not public" and of information findings, how certificates from failed handshakes count, and the place of a partly failed DNS lookup, by Claude, accepted on merge

- A host with no readable address never shows a pass. If at least one address failed, that is critical. If none failed and some were not tested, the fault is ours.
- One kind of problem means one fix.
- A certificate is older only if the newer one is trusted, in date and covers the hostname.
- Different valid certificates are information: a green band, and no address needs attention.
- "Refused", "TLS failed" and "Not public" are statuses of their own, beside "No answer". "TLS failed" means that the handshake failed or timed out, even if the certificate was read.
- A certificate from a failed handshake gets the findings on dates, name and trust, but is not compared with others. An untested address gets no certificate finding.

**Why:** the old rule could advise installing a broken certificate over a good one. A server that answers but fails TLS needs a different fix from one that does not answer.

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

**Superseded:** the names of the checks, by 2027-01-01, One build template for each part, called by its PR and deploy workflows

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
**Superseded:** the IPv6 question, by 2027-01-01 "The checker runs without a network".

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
