# TLSWatch public checker: plan

What is built, what comes next, and what is undecided.

## Status

Steps 1 to 3 are complete. Step 4, the probe service, is next. The checker page's design is chosen: [`visual-design.md`](visual-design.md). The probe library runs from the command line. `POST /v1/check` (probe) and `POST /api/check` (web) still return 501.

## Build order and acceptance

1. **Network test (passed 2026-12-28):** outbound IPv6 works from Cloud Run. See the [test record](ipv6-test.md).
2. **Probe library (built 2026-12-30):** with a command-line wrapper. It must read expired, untrusted, wrong-name, TLS 1.0 and client-certificate-required servers in a local test set, and return each DNS status from a local resolver.
3. **Findings (built 2026-12-31):** evaluated from the certificates as served, not from the shortened lists in the result. Each row of [Findings](outcomes.md#findings) passes one positive and one negative case, including an RSA and ECDSA pair. An older certificate is not reported when the only newer one is expired, not valid yet, untrusted or for another name. The names in a certificate follow the [order of names](spec.md#order-of-names). Tests cover a cut list, a covering name or wildcard that comes last in the certificate, a tie, upper case and IP addresses.
4. **Probe service:** deployed privately. The federated credentials binding is tested from a temporary Worker, because the addresses of previews are off. Unauthenticated calls and every blocked address range are refused. If the service sets a deadline on the context of `Check`, `Check` must return an error whenever that deadline cut the check short: today it can return a result if its own timers end first. The deploy and its [runbooks](runbooks/) exist, but wait for the [setup](runbooks/deploy-setup.md). The PR that builds `POST /v1/check` measures the memory of 20 checks at once against the limit in `probe-deploy.yml`, and changes `verify-probe.sh` and its test to expect a real result. A procedure to respond to alerts is still to be written in `docs/runbooks/`. One more is a routine for updating the trusted roots (`x509roots/fallback`): they change only when the module is updated and the probe redeployed, and nothing announces a new version. With an old list, a site that uses a new root would wrongly show as untrusted. The same routine compares the blocked address ranges with the IANA registries, and the reserved names with their sources.
5. **Checker page:** built to [`visual-design.md`](visual-design.md), which the owner picked from clickable mockups. This can start before steps 2 to 4 are done. The page is accepted when a test hostname with one outdated address shows `older_cert_served` for that address only. Each request creates one D1 record, including when the probe call fails. A message sent with or without a check is stored once, and a refused one is not stored. Go and TypeScript read the same test files. One lists hostnames, after conversion from a URL, as accepted, invalid or reserved; the web passes a reserved one on. The other holds one result for each row of [Findings](outcomes.md#findings): Go makes matching certificates and compares the code, cause, severity, addresses and order of the findings, and whether a newer certificate is named, and TypeScript the headline, band and entries. A finding with an unknown `code`, `cause` or `severity`, or an unknown `status` or `dns.status`, never shows green. A second check within 60 seconds calls the probe again if the first result was incomplete. Accessibility checks run in CI, in a real browser, on every state of the page:
   - **Keyboard:** Tab reaches every control with a visible focus ring, each one works, and focus is never lost, including during a check.
   - **Screen reader content:** the names, roles, headings and announcements that the browser passes on are as expected. The names in a closed list are not passed on.
   - **Zoom:** at 200% and 400%, nothing is cut off and the page does not scroll sideways.
   - **WCAG scan:** an automated scan for level A and AA, contrast included, finds nothing.
   - **Turnstile:** the bot check is tested on the deployed page, by keyboard and at each zoom level, because it is not in the mockup.
6. **Public release:** rate limits, the daily totals, automatic deletion, the privacy statement, the terms of use and the opt-out are verified first. The privacy statement says that a message sent from a result links to the record of that check, which includes the visitor's IP address. A message sent without a check stores no IP address.

## Open decisions

- [ ] Decide whether a new instance accepts checks only after its own IPv4 and IPv6 connections work (proposed). Otherwise an early check could report working hosts as timed out. The delay was measured with Cloud NAT and may differ without it. Blocks step 4.
- [ ] Set the time limit for the web's call to the probe. It must be longer than the probe's 15 seconds plus any start-up delay. Blocks step 5.
- [ ] Define how a site owner asks for an opt-out, how we confirm that the hostname is theirs, how it is removed, which names are too broad, such as `co.uk`, and what is stored and for how long. The privacy statement covers it. Blocks step 6.
- [ ] Set the retention period for request records and contacts (90 days proposed for request records).
- [ ] Define `POST /api/check` and the endpoint for contact messages: request fields, response, and the status code and message for refused, limited and failed requests. A request id sent with a message comes from the browser, so it proves nothing. Blocks step 5.
- [ ] Set the numbers for the per-visitor and per-hostname limits, the limits on messages and their length, the daily totals and the instance cap. Blocks step 6.
- [ ] Confirm the request record and contact fields marked proposed. Blocks step 5.
- [ ] Settle the launch email list: launch email only (proposed) or product news too; whether an address is confirmed by an emailed link before it is added (proposed), which needs a service that sends email; and how people unsubscribe. Blocks step 6.
- [ ] Keep strangers off the deployed page between steps 5 and 6, when checks work but the limits do not exist yet. Proposed: Cloudflare Access in front of it until the public release. Blocks step 5.
- [ ] Find how the checker reaches IPv6 without Cloud NAT. Sending all traffic through the network, as in the test, should leave IPv4 with no route to the internet. Sending only private ranges through it should restore IPv4, but Google's documentation does not say whether public IPv6 then works. Needs a test, on its own unmerged branch as before, after PR 27 merges. Blocks step 4.
- [ ] Find whether Google counts these checks as scanning. If it does, the checker [needs a dedicated address](https://docs.cloud.google.com/run/docs/configuring/static-outbound-ip), which conflicts with running it without one. Blocks step 6.

## Backlog

- **Certificate Transparency monitoring.**
- **About page:** rework the text. The current text is a draft.
- **Start page:** update the Let's Encrypt sentence when their default lifetime changes again.
- **One note when every address has its own certificate.** With three or more addresses that all serve different valid certificates, show one Information note, "Each address has its own certificate", instead of an "Older certificate" warning for all but the newest. Certificates that expire soon, have expired or have the wrong name are still flagged. Two addresses stay a warning, because either case is possible. Trade-off: a host that misses its own renewal goes unreported until its certificate expires soon. Revisit when testing shows how common different certificates across addresses are.
- **Post-quantum alignment.** Report whether each address negotiates a hybrid key exchange (X25519MLKEM768), and which algorithms its certificate uses. Scope is not settled.
  - A signature type that Go cannot verify would show as `trusted: false` on a valid certificate. It needs its own outcome, not "untrusted".
  - [test.openquantumsafe.org](https://test.openquantumsafe.org) has one port for each pair of signature and key exchange, listed in its `/assignments.json`. It tests ML-DSA server keys and post-quantum key exchange. The ports can change, so it suits a manual test, not CI. The probe allows only port 443 and does not trust that site's own CA, so the test needs a throwaway branch.
  - That CA signs with RSA. Testing an ML-DSA signature on the certificate itself needs one made with OpenSSL.
- **TLS version testing.** Report which TLS versions each address accepts, with one handshake for each version.
- **Mail server certificates.** Check the servers in a domain's MX records on port 25 with STARTTLS. With MTA-STS in enforce mode, an expired certificate blocks delivery. Google Cloud blocks outbound port 25 by default, so this needs another route.
- **Later application:** two or more regions, ports other than 443 (except 25), and fixed probe addresses. Details are set when that work starts.

Features the checker is already prepared for are listed under [Extension points](architecture.md#extension-points).
