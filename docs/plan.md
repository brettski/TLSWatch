# TLSWatch public checker: plan

What is built, what comes next, and what is undecided.

## Status

Steps 1 and 2 are complete. Step 3, the findings, is next. The probe library runs from the command line. `POST /v1/check` (probe) and `POST /api/check` (web) still return 501, and results have no `ruleset_version` or `findings` until step 3.

## Build order and acceptance

1. **Network test (passed 2026-12-28):** outbound IPv6 works from Cloud Run. See the [test record](ipv6-test.md).
2. **Probe library (built 2026-12-30):** with a command-line wrapper. It must read expired, untrusted, wrong-name, TLS 1.0 and client-certificate-required servers in a local test set, and return each DNS status from a local resolver.
3. **Findings:** evaluated from the certificates as served, not from the shortened lists in the result. Each rule passes one positive and one negative case, including an RSA and ECDSA pair.
4. **Probe service:** deployed privately. The federated credentials binding is tested from a deployed preview. Unauthenticated calls and every blocked address range are refused. If the service sets a deadline on the context of `Check`, `Check` must return an error whenever that deadline cut the check short: today it can return a result if its own timers end first. Procedures to deploy, roll back and respond to alerts are written in `docs/runbooks/`, one file each.
5. **Checker page:** design comes before code. Two or three clickable mockups show realistic results: all good, one outdated server, and a DNS failure. The owner picks one, and its colors, type and spacing are written up in `docs/visual-design.md`. This can start before steps 2 to 4 are done. The page is accepted when a test host with one outdated address shows `older_cert_served` for that address only. Each request creates one D1 record, including when the probe call fails.
6. **Public release:** rate limits, the daily total, automatic deletion, the privacy statement, the terms of use and the opt-out are verified first.

## Open decisions

- [ ] Handle the start-up delay. Proposed: an instance accepts checks only after its own IPv4 and IPv6 connections work, and the checker keeps one instance warm. The delay was measured with Cloud NAT and may differ without it.
- [ ] Set the retention period for request records and contacts (90 days proposed for request records).
- [ ] Define `POST /api/check`: request fields, response, and the status code and message for refused, limited and failed requests. Blocks step 5.
- [ ] Set the numbers for the per-visitor and per-hostname limits, the daily total and the instance cap. Blocks step 6.
- [ ] Confirm the request record and contact fields marked proposed. Blocks step 5.
- [ ] Define how a merge to `main` is deployed to Cloud Run and Cloudflare, and how it is rolled back. Blocks step 4.
- [ ] Find how the checker reaches IPv6 without Cloud NAT. Sending all traffic through the network, as in the test, should leave IPv4 with no route to the internet. Sending only private ranges through it should restore IPv4, but Google's documentation does not say whether public IPv6 then works. Needs a test, on its own unmerged branch as before, after PR 27 merges. Blocks step 4.
- [ ] Find whether Google counts these checks as scanning. If it does, the checker [needs a dedicated address](https://docs.cloud.google.com/run/docs/configuring/static-outbound-ip), which conflicts with running it without one. Blocks step 6.

## Backlog

- **Certificate Transparency monitoring.**
- **Later application:** two or more regions, ports other than 443 (except 25), and fixed probe addresses. Details are set when that work starts.

Features the checker is already prepared for are listed under [Extension points](architecture.md#extension-points).
