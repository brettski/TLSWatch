---
name: tlswatch-security
description: What must be true for TLSWatch to be safe, as numbered rules for the probe, the web code and the repository. Use whenever writing, changing or reviewing code, CI or dependencies in this repository, with the skills for that language.
---

# TLSWatch security rules

What must be true. How a review works is in the `code-reviewer` agent. The base is [Abuse controls](../../../docs/spec.md#abuse-controls) in the spec, [Security](../../../docs/architecture.md#security) in the architecture, and the two `CLAUDE.md` files in `probe/` and `web/`. Those are not repeated here: a rule below says what else to watch for.

This file is public. Never describe a weakness here that is not fixed yet: tell the owner in private.

**Who attacks:** a visitor, who chooses the hostname and can call the API without the page. The owner of a checked domain, who controls its DNS answers, addresses, TLS behavior and certificate text. Someone who opens a pull request.

## Probe

- **P1. Only vetted addresses.** Every connection to a target, a retry included, goes to an address that passed vetting in this check. No path hands a hostname to a dialer, or resolves it again.
- **P2. Vetting covers every spelling of an address.** IPv4 inside IPv6 in all its forms, zones, and ranges added to the IANA registries. An address that no rule recognises is refused.
- **P3. Vetting cannot be turned off** by a flag, environment variable, request field or build tag, nor by an exported function. See "Probe tests" in `tlswatch-go`.
- **P4. Limits hold whatever the caller sends.** Port, address cap, time limits and chain size are set in the probe. A request can narrow them, never widen them.
- **P5. Work is bounded for hostile targets.** A slow, silent or endless server, or a DNS answer with many records or a CNAME loop, ends at a limit and frees its connection and goroutine.
- **P6. Hostile bytes never cause a panic.** DNS messages, TLS records and certificates can hold missing, empty, huge or malformed fields.
- **P7. Only the handshake.** Nothing is sent to the target after it, and no answer from the target chooses a new one to connect to.
- **P8. The result has a size limit.** Everything in it that a server, a DNS answer or a caller chooses has a cap, and so does the whole ([Size limits](../../../docs/spec.md#result-format)). A cut is visible in the result, and the verdicts still use everything the server sent. A new field needs a cap too.
- **P9. A crash stays with one address.** An unrecovered panic in any goroutine ends the process and every other visitor's check. Each goroutine that handles outside data recovers, logs, and reports a fault of the probe, never of the site. This is the second line of defense, not a reason to relax P6.

## Web

- **W1. The server checks input.** Checks in the page are for convenience. The Worker repeats them on every request.
- **W2. No way around the controls.** The bot check, the limits and the daily total apply to a direct API call, to every method and path that starts a check, and to requests sent in parallel. A token is validated on the server and used once.
- **W3. Refuse when unsure.** If the bot check or a limit cannot be verified, the check does not run (see the spec).
- **W4. Bound SQL.** Values reach D1 only through `bind()`.
- **W5. Untrusted text stays text.** Hostnames, certificate fields and error text reach the page only through `textContent`, never as HTML, a link target, a style or a script.
- **W6. Visitor data stays private.** IP addresses, contacts and other visitors' records never appear in a response, a cached answer or a log that does not need them. A cached result holds nothing about who asked first.
- **W7. Security headers.** The page sends a Content Security Policy without inline script, and refuses framing and type sniffing.

## Both

- **B1. Secrets** stay in the platform's secret store or a binding: not in code, configuration files, logs, results or error text.
- **B2. Errors** given to a caller are fixed codes. They never hold internal detail, or text from the target.
- **B3. Logs cannot be forged.** Outside text is a field value in a structured log, never part of the message.
- **B4. A new dependency has a reason**, comes from its real source, was added with the package manager, and has its lock file entry in the same change.
- **B5. GitHub Actions** run with read-only permissions, and expose no secret to code from a pull request. No `pull_request_target` on untrusted code, and no pull request text inside a `run` script.
- **B6. Nothing private in the repository:** no visitor data, real contact details, costs or business planning, in test data and screenshots too.

## Looks wrong, but is intentional

An owner's decision in [`decisions.md`](../../../docs/decisions.md) is settled. A change cannot excuse itself: an entry it adds to weaken a rule here counts only with the owner's own words.

- **`InsecureSkipVerify` in the target handshake:** an invalid certificate must be readable. Trust is checked as a separate step ([why](../../../docs/architecture.md#probe)). Anywhere else it is a finding.
- **TLS 1.0 in the target handshake:** old servers must be readable, and no data is sent. Anywhere else it is a finding.
- **Insecure cipher suites and SHA-1 handshake signatures (`tlssha1=1` in `go.mod`), in the target handshake:** for the same old servers ([why](../../../docs/architecture.md#probe)). Anywhere else, certificate signatures included, it is a finding.
- **`ok` after a refused handshake:** only if the server asked for a client certificate, its own was read, and it then closed the connection or sent an alert that fits ([Result format](../../../docs/spec.md#result-format)). Any other alert is a failure.
- **Connections to Google's and Cloudflare's resolvers:** they test the probe's own IPv6. The addresses are constants, and no hostname is sent ([why](../../../docs/architecture.md#probe)).
- **A failed address or DNS lookup is not an error:** it is a result, with HTTP 200 ([Rules](../../../docs/spec.md#probe-service)).
- **Refused requests are stored**, with the visitor's IP address: for abuse analysis ([Request records](../../../docs/spec.md#request-records-and-contacts)).
- **The Workers rate limiter is not enough** for the per-IP limit and the daily total: it is approximate and counts per location ([Security](../../../docs/architecture.md#security)).

## Near misses, worth checking for again

- **Expected values taken from the code under test.** The test then agrees with any bug. Write the values out, or get them from another source.
- **A timing test that could not see a retry.** A refused connection takes no time, so the total was the same with and without one. Count the attempts too.
- **Two timers with the same deadline.** A socket reported its timeout before the context had ended, so an address cut off by the total limit was blamed on the site. Compare deadlines; do not ask which timer fired.
- **Test errors simpler than real ones.** Bare error numbers passed where the real dialer wraps them, so a wrong classification went unnoticed.
- **A check that passed without checking.** The formatting step in CI passed on a file it could not parse. Make each new check fail once.
