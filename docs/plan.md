# TLSWatch public checker: plan

What is built, what comes next, and what is undecided.

## Status

Steps 1 and 2 are complete. Step 3, the findings, is next. The checker page's design is chosen: [`visual-design.md`](visual-design.md). The probe library runs from the command line. `POST /v1/check` (probe) and `POST /api/check` (web) still return 501, and results have no `ruleset_version` or `findings` until step 3.

## Build order and acceptance

1. **Network test (passed 2026-12-28):** outbound IPv6 works from Cloud Run. See the [test record](ipv6-test.md).
2. **Probe library (built 2026-12-30):** with a command-line wrapper. It must read expired, untrusted, wrong-name, TLS 1.0 and client-certificate-required servers in a local test set, and return each DNS status from a local resolver.
3. **Findings:** evaluated from the certificates as served, not from the shortened lists in the result. Each rule passes one positive and one negative case, including an RSA and ECDSA pair. An older certificate is not reported when the only newer one is expired, not valid yet, untrusted or for another name.
4. **Probe service:** deployed privately. The federated credentials binding is tested from a deployed preview. Unauthenticated calls and every blocked address range are refused. If the service sets a deadline on the context of `Check`, `Check` must return an error whenever that deadline cut the check short: today it can return a result if its own timers end first. Procedures to deploy, roll back and respond to alerts are written in `docs/runbooks/`, one file each.
5. **Checker page:** built to [`visual-design.md`](visual-design.md), which the owner picked from clickable mockups. This can start before steps 2 to 4 are done. The page is accepted when a test host with one outdated address shows `older_cert_served` for that address only. Each request creates one D1 record, including when the probe call fails. A message sent with or without a check is stored once, and a refused one is not stored. Accessibility checks run in CI, in a real browser, on every state of the page:
   - **Keyboard:** Tab reaches every control with a visible focus ring, each one works, and focus is never lost, including during a check.
   - **Screen reader content:** the names, roles, headings and announcements that the browser passes on are as expected.
   - **Zoom:** at 200% and 400%, nothing is cut off and the page does not scroll sideways.
   - **WCAG scan:** an automated scan for level A and AA, contrast included, finds nothing.
   - **Turnstile:** the bot check is tested on the deployed page, by keyboard and at each zoom level, because it is not in the mockup.
6. **Public release:** rate limits, the daily totals, automatic deletion, the privacy statement, the terms of use and the opt-out are verified first. The privacy statement says that a message sent from a result links to the record of that check, which includes the visitor's IP address. A message sent without a check stores no IP address.

## Open decisions

- [ ] Write `docs/outcomes.md`: one table of every outcome of a check, with its exact message and fix, including each failure reason. Blocks step 3.
- [ ] Handle the start-up delay. Proposed: an instance accepts checks only after its own IPv4 and IPv6 connections work, and the checker keeps one instance warm. The delay was measured with Cloud NAT and may differ without it.
- [ ] Set the retention period for request records and contacts (90 days proposed for request records).
- [ ] Define `POST /api/check` and the endpoint for contact messages: request fields, response, and the status code and message for refused, limited and failed requests. A request id sent with a message comes from the browser, so it proves nothing. Blocks step 5.
- [ ] Set the numbers for the per-visitor and per-hostname limits, the limits on messages and their length, the daily totals and the instance cap. Blocks step 6.
- [ ] Confirm the request record and contact fields marked proposed. Blocks step 5.
- [ ] Settle the launch email list: launch email only (proposed) or product news too; whether an address is confirmed by an emailed link before it is added (proposed), which needs a service that sends email; and how people unsubscribe. Blocks step 6.
- [ ] Define how a merge to `main` is deployed to Cloud Run and Cloudflare, and how it is rolled back. Blocks step 4.
- [ ] Find how the checker reaches IPv6 without Cloud NAT. Sending all traffic through the network, as in the test, should leave IPv4 with no route to the internet. Sending only private ranges through it should restore IPv4, but Google's documentation does not say whether public IPv6 then works. Needs a test, on its own unmerged branch as before, after PR 27 merges. Blocks step 4.
- [ ] Find whether Google counts these checks as scanning. If it does, the checker [needs a dedicated address](https://docs.cloud.google.com/run/docs/configuring/static-outbound-ip), which conflicts with running it without one. Blocks step 6.

## Backlog

- **Certificate Transparency monitoring.**
- **About page:** rework the text. The current text is a draft.
- **Start page:** update the Let's Encrypt sentence when their default lifetime changes again.
- **Later application:** two or more regions, ports other than 443 (except 25), and fixed probe addresses. Details are set when that work starts.

Features the checker is already prepared for are listed under [Extension points](architecture.md#extension-points).
