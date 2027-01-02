# TLSWatch public checker: architecture

How the checker is built, and why. What it does is in [`spec.md`](spec.md).

## Components

The probe is a separate service that takes a target and returns a structured result. It does not know who called it or why.

```mermaid
flowchart TD
    V[Visitor] --> E["Checker page and edge<br/>Cloudflare Worker"]
    E --> D[("Cloudflare D1<br/>one record per request")]
    E --> P["Probe service<br/>Go on Google Cloud Run"]
    A["Later application"] -.-> P
    P --> T["Target endpoints<br/>one TLS handshake per address"]
```

- **Probe:** one container image, private to authorised callers, with no fixed outbound address and no Cloud NAT for the checker. The later application adds both.
- **Edge:** holds the page and all public-facing controls. Browsers never call the probe directly.
- **Caller access:** Cloud Run accepts a [Google-signed ID token](https://docs.cloud.google.com/run/docs/authenticating/service-to-service) from a service account with the invoker role. Three routes are ranked below.

## Page-to-probe authentication

In order of preference:

1. **Cloudflare federated credentials binding.** It [attaches the ID token with no stored key](https://developers.cloudflare.com/workers/configuration/federated-credentials/google-cloud/). It works only with the standard Cloud Run URL. It has been in [open beta since 2026-12-16](https://blog.cloudflare.com/oidc-workers-bindings/) and [works here](#sign-in-test).
   - **Who is trusted:** one Worker, by its ID, and only its deployed version, not its previews. It acts as the service account `web-caller`, whose only right is to call the probe. `infra/setup-google.sh` sets this, and replaces the Worker that was named before.
2. **Service account key.** The key is stored as a Cloudflare secret and exchanged for ID tokens. It needs restricted access and regular rotation.
3. **HMAC-signed requests.** The page signs the timestamp, a one-time value and the request body with a shared secret, and the probe verifies them. The secret is never sent, and old or repeated requests are refused. Cloud Run must then accept public traffic, so strangers' requests reach the probe and are billed before it rejects them.

Routes 1 and 2 need no authentication code in the probe. Route 3 does, so it is used only if both others fail.

### Sign-in test

On 2027-01-02 a [temporary Worker](https://github.com/brettski/tlswatch/tree/b255387b0773ef9a6448f1204037220c899a7311/experiments/worker-sign-in) called the deployed probe through route 1, with no stored key. The probe read `www.google.com` on 8 of 8 IPv4 and 8 of 8 IPv6 addresses. The call took 959 ms, of which the check took 43 ms. This is one run: how the other 916 ms divide between sign-in, network and the start of an instance was not measured.

## Probe

- **Language:** the probe is written in Go, version 1.26 or later, whose standard library exposes the [negotiated version, cipher and key exchange](https://pkg.go.dev/crypto/tls). In a local comparison on 2026-12-23 (Go 1.27.5, Node.js 26.15.1), only Go returned the chain exactly as served and allowed trust to be checked separately from expiry. Go could not read a host limited to DHE key exchange, or a certificate with a negative serial number.
- **Verification is separate from the handshake.** The handshake skips verification, so that an invalid certificate can still be read. The probe then checks trust, hostname and dates itself.
- **Minimum TLS version:** Go accepts [TLS 1.2 or later by default](https://pkg.go.dev/crypto/tls), so the probe lowers its minimum to TLS 1.0. It also offers the cipher suites Go considers insecure, and `go.mod` allows SHA-1 handshake signatures (`tlssha1=1`), which some old hosts need.
- **Trusted roots:** Mozilla's roots, compiled in from the Go project's [`x509roots`](https://pkg.go.dev/golang.org/x/crypto/x509roots/fallback/bundle) module. `root_bundle` is that module's date. An update of the module updates the roots.
- **DNS:** Go's `net` package reports a missing name and a name without addresses as the same error, so the probe must read the DNS response itself. It asks the resolvers in `/etc/resolv.conf` over UDP, then TCP for a long answer, and parses with the Go project's [`dnsmessage`](https://pkg.go.dev/golang.org/x/net/dns/dnsmessage) package.
- **Own IPv6 connectivity:** in each check with IPv6 addresses, the probe also opens a TCP connection to two public resolvers, Google's and Cloudflare's. If neither answers and no IPv6 address of the site does, the failed ones become `not_tested`. No hostname is sent.
- **Code:** `internal/check` holds the check itself, with every rule that decides a finding in `findings.go`. `cmd/check` runs it from the command line, and `cmd/probe` serves it over HTTP.
- **Version:** the Dockerfile writes the commit into the binary, because the image is built without the Git history that Go would read it from.
- **Time:** `cmd/probe` sets no deadline of its own: `Check` limits itself to 15 seconds. It stops when the caller disconnects.
- **Memory and CPU:** a parsed certificate can take 70 times its size in memory. The connection therefore counts what a server sends ([limits](spec.md#abuse-controls)), and only 8 handshakes in the process may be large at once, 2 for each check. Each address is evaluated as soon as its certificate is read, and the chain is then dropped.
- **Measured locally on 2027-01-02,** with one CPU, `GOMEMLIMIT` at 400 MiB, 40 checks at once of hosts with 16 addresses, and another certificate on each connection. The instance has 512 MiB. A healthy host with a small chain, checked at the same time, was always `ok`.

  | Certificates | Peak |
  | --- | --- |
  | 99 KB of ordinary names | 106 MiB |
  | 99 KB of empty URIs, the worst content found | 163 MiB |
  | The same, and the server stalls after it | 185 MiB |
  | 5.6 KB of empty URIs, just below the size that waits, and the server stalls | 318 MiB |
  | A mix: 5 checks with 155 KB and 35 with 5.5 KB, all stalling | 397 MiB |

- **Logs:** one line for each check, with its request id, duration and outcome. The hostname appears only when the probe has a fault.
- **URL paths:** none may end in `z`, such as `/healthz`, because [Cloud Run reserves some of them](https://docs.cloud.google.com/run/docs/known-issues).

**Known limits**

- One handshake sees one certificate. Several hosts behind one IP address may differ, and a single check can miss that.
- One region sees one view of DNS and anycast networks. A second region would reduce this limit.

## Rules and where they live

| The rule | Place |
| --- | --- |
| States a fact about a host, or concludes something from one result | Probe |
| Limits which addresses and ports are contacted, and for how long | Probe, for every caller |
| Depends on who asks, how often, or what is stored, such as an opt-out. The later application needs its own | `web/src/worker/` |
| Counts, merges or words the conclusions | `web/src/shared/` |
| Decides how it looks | `web/src/page/` |
| Needs history, several regions or a customer's preference | Later application |

**New values:** the two are deployed separately, in no fixed order, so the probe can send a finding or another value before the page has a text for it. The page then shows a [general entry](outcomes.md#values-the-page-does-not-know). To avoid that, merge the web change first.

## Web code

`web/src/worker/` holds the API endpoints, `web/src/page/` the browser code, and `web/src/shared/` the result types and pure logic: the hostname syntax, the headline, the count and merging of findings, and their titles, meanings and fixes. The later application's alerts can then use the same logic and texts as the page. The first two may import `shared`, never each other, and there are no runtime dependencies. `web/src/page/` does not exist yet. Go and TypeScript read the same cases from `testdata/`: `hostnames.json`, and `results.json` with one result for each row of [Findings](outcomes.md#findings) and what the page says about it. There is no frontend framework: the page is plain HTML, CSS and browser TypeScript.

## Network

- **Checker:** no network is attached. Cloud Run's own connection reaches IPv4 and IPv6. No Google page was found that documents the IPv6 part, so it could change without notice. The probe would then report IPv6 addresses as `not_tested`, not as failures (see "Own IPv6 connectivity" under [Probe](#probe)).
- **Later application:** fixed addresses need Cloud NAT and a dual-stack subnet with external IPv6, with all traffic sent through it. The Cloud Run service agent needs the [Compute Public IP Admin role](https://docs.cloud.google.com/run/docs/configuring/vpc-dual-stack-subnet) before a service can use the subnet.
- **Source addresses:** the checker's are Google's and change between instances. With Cloud NAT, a site owner can allow one IPv4 address and one IPv6 /64 range. Each instance has a different IPv6 address inside that range, so there is no single fixed one.
- **Start-up delay:** without a network, a new instance reached the internet within 0.1 seconds of its program starting, so it accepts checks as soon as it listens. With Cloud NAT it took 7 to 37 seconds, which can exceed the 15-second limit for a whole check, so the later application must handle that delay.

Measurements are in the [IPv6 test record](ipv6-test.md).

## Deployment

GitHub Actions checks, builds and deploys the probe and the web, each on its own. Procedures: [set up](runbooks/deploy-setup.md), [deploy](runbooks/deploy.md), [roll back](runbooks/roll-back.md).

| Workflow in `.github/workflows/` | Runs on | Does |
| --- | --- | --- |
| `probe-build.yml`, `web-build.yml` | A call from the others | Every check and the build. With `isForDeploy`, keeps the result as an artifact for 7 days |
| `probe-pr.yml`, `web-pr.yml` | Every pull request | Calls the build. Both always run in full, whatever changed |
| `probe-deploy.yml`, `web-deploy.yml` | A push to `main` that changes that part, or by hand | Calls the build with `isForDeploy`, then deploys that artifact |

- **Artifacts:** the probe's container image, and the built Worker with its static files. What was checked is what goes live.
- **One deploy at a time** for each part. If one fails, the version before it keeps serving. One exception: Wrangler sets the `workers.dev` address and schedules of the web after the new version is live, so a failure there leaves the new version serving.
- **Probe:** a new revision starts without traffic. It gets all traffic only after it refuses a caller without a token, reports that it is healthy and answers a check. The check must read at least one trusted certificate of `www.google.com`, and name the region.
- **Sign-in to Google:** [Workload Identity Federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines), with no stored key. It accepts only this repository, by its numeric ID, on `main`, in the `production` environment, for a push or a run started by hand. The account can deploy and call this one service, push images, and nothing else.
- **Sign-in to Cloudflare:** a stored API token that can change only this one Worker, readable only by jobs on `main`. No sign-in without a stored token was found for `wrangler`.
- **Pull requests** run the checks. They get no secrets and cannot deploy.
- **Database changes** are files in the repository, applied by hand before the merge, because Cloudflare lists [D1 rights](https://developers.cloudflare.com/fundamentals/api/reference/permissions/) only for the whole account, and the deploy token should not reach every database of the account. It can still change the Worker, and so what the Worker does with its own database. They may only add, because a rollback of the web does not undo them.
- **Scaling:** no instance is kept warm, so the first check after a quiet period also waits for a new instance.

### Settings

Settings live in the repository and change by pull request. Each deploy applies them again, so a change made in a console is lost.

| Settings of | File |
| --- | --- |
| The Cloud Run service, each value with its reason | `.github/workflows/probe-deploy.yml` |
| The Worker: bindings, variables, logs, and the `workers.dev` and version addresses, both off | `web/wrangler.jsonc` |
| The Google project: accounts, roles, sign-in, image repository | `infra/setup-google.sh`, run by hand |

Cloud Run uses its second generation environment: a full Linux kernel in a microVM, and the only one in which outbound IPv4 and IPv6 were tested, with no network attached. Google [suggests the first](https://docs.cloud.google.com/run/docs/configuring/execution-environments) for a service that starts from zero, because it starts faster, so test it if cold starts are too slow. A setting that the deploy does not name keeps its value, so add it there before using it.

**Set by hand,** because the deploy must not have the rights for it, or has no command for it:

- **Secrets:** the Cloudflare token and the Turnstile secret.
- **Google:** the project, its billing, and running the setup script. The deployer cannot change who may call the probe, but each deploy stops if a call without a token is not refused. Running the script again makes the service private and removes every caller it does not name.
- **Cloudflare:** the account, the first deploy of the Worker, and its domain, `tlswatch.com`, because the token of the deploy may not set it. No deploy notices a domain that was added or removed by hand.
- **GitHub:** the ruleset, the `production` environment, the approval of outside contributors, and the variables, `DEPLOY_ENABLED` included.
- **Cloudflare Access and database changes.**
- **Rollback:** done by hand because it is urgent, then followed by a revert.

## Storage

The edge writes to Cloudflare D1. It already knows the visitor and receives the full probe result, so the probe stores nothing.

- **Write path:** the edge saves the request before it calls the probe, then adds the result to the same record. It finishes the record even if the visitor leaves. A request that is refused or answered from the cache is saved once, at the end. A failed or timed-out check therefore still leaves a record. A write that fails, or takes over 3 seconds, is logged and not waited for.
- **Cache:** the last complete result for the hostname in D1, if it finished under 60 seconds ago. Only a record with the outcome `completed` counts, never one that was itself a cached answer. If it cannot be read in 3 seconds, the check goes to the probe. There is no second store.
- **Access:** the edge reaches D1 through a binding in its configuration, with no stored key. The probe holds no Cloudflare credentials.
- **Tables:** contacts and opted-out hostnames are each kept in a table separate from request records.
- **Capacity:** a completed check writes at least two rows, and indexes add more. Estimated record sizes, before index overhead, are 0.5 KB for a refused request, 3 to 7 KB for a check of 2 to 8 addresses, and 17 KB at the 16-address limit. The probe limits a result to [256 KiB](spec.md#result-format), well under the 2 MB that D1 allows for a row. An alert on daily usage precedes the [D1 plan limits](https://developers.cloudflare.com/d1/platform/limits/).
- **Deletion:** D1's documentation shows no automatic expiry, so a scheduled job deletes records older than the retention period. Deleted rows stay recoverable through D1's [point-in-time recovery](https://developers.cloudflare.com/d1/platform/limits/) for 7 days on the free plan and 30 on the paid plan.

## Security

Target safety is enforced in the probe, and volume is limited at the edge. Only the probe can refuse private addresses, because the edge never resolves a hostname. The edge repeats the hostname syntax, because it needs the normalised name for its limits, cache, opt-outs and records, and one shared file of test cases, `testdata/hostnames.json`, keeps the two equal.

- **Until the public release,** [Cloudflare Access](https://developers.cloudflare.com/workers/configuration/cloudflare-access/) covers the whole Worker and admits only the owner, because the limits do not exist yet. It is set before the first version that can run checks goes live, and each web deploy stops if a request without a sign-in is not sent to Access.
- **DNS rebinding:** the probe connects to the address it vetted and never resolves the name a second time.
- **Server-side limits:** the port allowlist, address cap and time limits are enforced on the server.
- **A crash stays with one address:** the probe recovers a panic in each address and each lookup, logs it with the hostname and address, and reports `probe_error` or a failed lookup. A panic while evaluating the findings fails the whole check, because a result without them would look like a pass. Otherwise one malicious host could end every check in progress. Fuzz tests cover the DNS and certificate parsing.
- **Certificate fields** are untrusted text, in the page and in logs.
- **Bot check:** Cloudflare Turnstile. Its widget works only on our hostname. An error that is not about the token, such as a wrong secret, counts as "could not be verified". Tokens [last 5 minutes, are single-use and must be validated on the server](https://developers.cloudflare.com/turnstile/get-started/server-side-validation/).
- **Counters:** the Workers rate limiter is [approximate, counts per location, and is not recommended with IP addresses as keys](https://developers.cloudflare.com/workers/runtime-apis/bindings/rate-limit/). The per-IP limits and daily totals, for checks and for messages, therefore need a strict counter, such as a Durable Object.
- **Time limit:** the edge waits 25 seconds for the probe: 15 for the check, and 10 for the sign-in and a cold start. Cloud Run ends a request at 30.
- **Cost ceiling:** the daily total and a Cloud Run instance cap.
- **Scanning rules:** Google directs [authorised scanning to a dedicated IP](https://docs.cloud.google.com/run/docs/configuring/static-outbound-ip) and warns that it may throttle or suspend a workload that scans from the shared address pool. The checker has no dedicated address. One hostname, one port and one handshake per address limit the exposure, but whether Google treats this as scanning is not known (see [Open decisions](plan.md#open-decisions)).

## Extension points

These are constraints on the checker's design, so that later features extend the probe and do not replace it. They are not commitments.

| Possible feature | Prepared in the checker | Would be added |
| --- | --- | --- |
| Scheduled checks | Same `/v1/check` call; `request_id` links result to job | Scheduler and queue, outside the probe |
| History | Versioned, storable result | Storage, outside the probe |
| More regions | `vantage.region` in every result | Same image, subnet and NAT address per region |
| Other ports | `port` field and allowlist | Wider allowlist, the same for every caller. The checker still sends 443 |
| Several hosts behind one IP | One entry per address | Repeated handshakes per address |
| TLS version testing | Optional result fields allowed | One handshake per version tested |
| Post-quantum alignment | `key_exchange`, `key_algorithm` and `signature_algorithm` recorded | Rules and display |
| STARTTLS services | `protocol` field | STARTTLS handshakes |
| Certificate Transparency monitoring | Certificate fingerprints in every result | Log monitoring, outside the probe |
