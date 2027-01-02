# TLSWatch check outcomes

Every outcome of a check: when it applies, how serious it is, and what the visitor reads. This is the only place that defines them. The code, the page and the tests follow it, and each row is at least one test case.

How a check runs and the format of its result are in [`spec.md`](spec.md). Icons and colors are in [`visual-design.md`](visual-design.md).

## Order of evaluation

1. **Request:** refused or rejected? Stop (see [Checks that did not run](#checks-that-did-not-run)).
2. **DNS:** no address found? One DNS finding, then stop.
3. **Each address:** failed (`connect_failed`, `timeout` or `tls_failed`), `blocked`, `not_tested` or `ok`.
4. **Each certificate read,** including one from a failed handshake: dates, name and trust. A `not_tested` address gets no certificate finding.
5. **Certificates compared** with each other: only those from `ok` addresses, because a host whose handshake fails has not shown that its certificate works.
6. **Headline and band color.**

The probe does steps 2 to 5 and gives each finding its code, cause, severity and place in the order. The web counts, merges and words them, and does not decide any of these again, except for [values it does not know](#values-the-page-does-not-know). Findings come from one result alone. Rules that need history or an expected certificate belong outside the probe. TLS version and cipher produce no finding or grade.

A **valid** certificate below is trusted, in date and covers the hostname.

## Band color

The most severe finding sets it. If addresses were found and none is `ok`, the table in [No address could be checked](#no-address-could-be-checked) sets it instead.

| Result | Band |
| --- | --- |
| A Critical finding | Red |
| Otherwise, a Warning finding | Amber |
| Otherwise, at least one address is `ok` | Green |
| The check did not run | Neutral |

## Headline

`<count>` stands for the addresses concerned: "The only address", "Both addresses" or "All 4 addresses" if it is every address, and "1 of 4 addresses" otherwise. The verb follows it. The total leaves out addresses that were not tested or were skipped. If there are any of those, or a DNS lookup failed, "Both" and "All 4" become "All addresses we checked", and "The only address" becomes "The only address we checked".

| When, first match | Headline |
| --- | --- |
| No address was found | See [DNS](#dns) |
| No address is `ok` | See [No address could be checked](#no-address-could-be-checked). This wins over a count, however many kinds of problem there are |
| Two or more kinds of problem | "5 of 15 addresses need attention." The two rows for `cert_expired` are two kinds, because their fixes differ |
| One kind of problem | The headline of its row below |
| `leaf_differs`, and no address needs attention | The headline of its row below |
| Otherwise | "All 4 addresses serve the same valid certificate." With one address: "The only address serves a valid certificate." |

- **One kind of problem** means one Critical or Warning row below, with two exceptions: `dns_partial` and the incomplete chain. `dns_partial` is not a kind, because it belongs to no address, so it is ignored when choosing the headline. The two rows for an incomplete chain have the same fix, so they are one kind: if both apply, the entry takes its title and headline from the likely one.
- **One row for each code:** an address matches the most specific row of a code. For `chain_untrusted`, it is the first that matches.
- **Needs attention:** an address with at least one Critical or Warning finding. It counts once, however many it has. An address that failed or is not public counts, because visitors may be sent to it.

**The line below the headline** adds facts, not fixes, and is left out if none applies. It always includes those that apply, in this order:

| When | Text |
| --- | --- |
| One or more addresses need attention. Leaving out those not tested, there is at least one other, and all the others are `ok` with the same leaf | "The other 3 serve the same valid certificate." With one other: "The other address serves a valid certificate." |
| No address needs attention, at least one is `ok`, and all of those serve the same leaf | "It is valid until 20 March 2027.", then "Nothing to fix." if there is no Warning or Critical finding |
| No address needs attention, and `leaf_differs` applies | "None of them expires soon.", then "Nothing to fix." if there is no Warning or Critical finding |
| Some addresses are `not_tested`, and another is not | "2 more were not tested, because our IPv6 connection is down. The fault is ours, not the site's." The cause is the `reason`: `ipv6_unavailable` as shown, `time_limit` "the check ran out of time", `probe_error` "our checker had an error". With several causes: "because of a problem on our side" |
| `addresses_skipped` is above 0 | "4 were skipped, because we check at most 16." This is no finding |
| `dns.status` is `partial` | "The IPv6 lookup failed, so some addresses may be missing." |

### Only this name was checked

If at least one address is `ok`, a small line in the band says: "We checked shop.example.com only. Redirects are not followed, so check other names separately." It can suggest one name:

| The checked name | The line says |
| --- | --- |
| Has two labels, and the first is not `www`, such as `example.com` | "check other names, such as www.example.com, separately." |
| Starts with `www.`, and at least two labels follow, such as `www.example.com` | "check other names, such as example.com, separately." |
| Any other, such as `shop.example.com` or `www.com` | "check other names separately." |

## Problem list and address table

- **One entry for each kind,** with its addresses, what it means and the fix, stated once. An address with several problems is in each of their entries.
- **Order:** `all_endpoints_failed`, the Critical rows of [Certificates](#certificates), `older_cert_served`, `cert_expiring_soon`, `endpoint_failed`, `endpoint_blocked`, `dns_partial`, `leaf_differs`. Within one code, the order of its rows.
- **Address table:** a line shows every status that applies, in the same order. Without any, it shows "Not tested" for a `not_tested` address, and "Valid" only for an `ok` address whose three `validation` fields are all true. Anything else is handled as a [value the page does not know](#values-the-page-does-not-know).
- **Fixes** are as short as possible. They do not assume a web service, because a proxy or load balancer may serve the certificate, and do not say to reload or to check again, unless checking again is the fix. When an entry has several addresses, its fix is in the plural: "this host" becomes "these hosts", and "its address" becomes "their addresses".
- **Days,** the percent used and the lifetime bar are counted from `started_at`, not from the visitor's clock. Days are rounded up.
- **Our limits** in the text of a result, such as "at most 16" and "100 names", are counted from the result, because the probe sets them. Only the 100 KiB for a chain is written into the text.
- **Different certificates in one entry:** what it means is given once for each certificate. A headline that gives days uses the earliest.

**Words:** a "host" is whatever answers at an address: a server, proxy, load balancer, firewall or other device. Every text on the page says "host", not "server", except in "name server", "server certificate" and "Why we contacted your server". The checked name is always a "hostname", never a "host".

Text from a certificate, such as a name, is untrusted. A part that is missing is left out, and so is a sentence that needs a certificate which the result leaves out.

### Values the page does not know

The probe and the web are deployed separately, so a result can hold a value that the page has no text for ([which ones](spec.md#result-format)). An unknown problem never looks like a pass: the band is never green.

- **What counts as unknown:** a finding with an unknown `code` or `cause`; an address that has no finding and is neither "Valid" nor "Not tested"; and an unknown `dns.status` without an unknown finding beside it.
- **An unknown `severity`,** of any finding, counts as Warning. A known code keeps its own entry.
- **Severity of an unknown problem:** Critical if the finding says so. Otherwise Warning, even if the finding says Information. An address or `dns.status` without a finding counts as one in every rule here.
- **Entry:** all of them share one entry, "Other problem", in the place of the first and with the highest severity. It counts as one kind of problem. What it means: "Our checker found something that this page has no text for." Fix: "See the raw result."
- **Addresses:** those concerned get the status "Other problem" and need attention.
- **Headline:** "`<count>` has a problem that this page cannot explain yet." Without addresses, it is not a kind, like `dns_partial`. If no address needs attention, the headline is then "Our checker found a problem that this page cannot explain yet."
- **No address found:** "www.example.com could not be checked, because of a problem that this page cannot explain yet."
- **An unknown `reason`** of a `not_tested` address is no problem of the site: the line below the headline says "because of a problem on our side".

### Names on the certificate

The second row of an address with the status "Wrong name". `names` and `names_omitted` are in the [result](spec.md#result-format).

| The certificate has | The row shows |
| --- | --- |
| No name | There is no second row |
| 1 to 8 names | "Names on this certificate:", then all of them |
| More, and `names_omitted` is 0 | "Names on this certificate include:", then the first 3, then the control "Show all 60 names" |
| More, and `names_omitted` is above 0 | The same, with the control "Show 100 of 140 names" |

The control opens a list of every name in the result, the first 3 included, so that it is complete. The line above it does not change, and the control then reads "Hide names". If `names_omitted` is above 0, the list ends with "40 more are not listed, because we keep 100 names of each certificate." For screen readers, the control also names the address: "on the certificate of 203.0.113.161".

## Findings

### Certificates

All are Critical, except `cert_expiring_soon`.

| Code, `cause`, entry title | When | Status | Headline | What it means | Fix |
| --- | --- | --- | --- | --- | --- |
| `cert_expired`, "Expired" | The leaf is past its end date | Expired | `<count>` serves an expired certificate. | It expired 4 days ago, on 6 January 2027. Browsers show visitors a security warning. | Install a current certificate. |
| `cert_expired`, "Expired", replaced elsewhere | As above, and an `ok` address serves a valid certificate that starts later | Expired | As above | As above, then: Another address serves a new, valid certificate. | Install the new certificate on this host. |
| `cert_not_yet_valid`, "Not valid yet" | The leaf's start date is in the future | Not valid yet | `<count>` serves a certificate that is not valid yet. | It starts on 12 January 2027. Until then, browsers show visitors a security warning. | Install a certificate that is already valid. |
| `name_mismatch`, "Wrong name" | The leaf does not cover the hostname | Wrong name | `<count>` serves a certificate for a different name. | It covers www.example.com and example.com, not billing.example.com. Browsers show visitors a security warning. | Install a certificate that includes billing.example.com. |
| `chain_untrusted`, `self_signed`, "Self-signed certificate" | Untrusted, and the leaf's issuer is itself | Not trusted | `<count>` serves a self-signed certificate. | No certificate authority vouches for it. Browsers show visitors a security warning. | Install a certificate from a certificate authority. |
| `chain_untrusted`, `incomplete`, "Incomplete chain" | Untrusted, the host sends only the leaf, and an `ok` address with the same leaf is trusted | Not trusted | `<count>` serves an incomplete chain. | The host does not send "Example CA R3". Some browsers, and many apps and scripts, refuse to connect. | Install the full chain file from your certificate provider (often named fullchain.pem). |
| `chain_untrusted`, `likely_incomplete`, "Likely incomplete chain" | Untrusted, the host sends only the leaf, and no `ok` address with it is trusted | Not trusted | `<count>` serves a certificate that is not trusted. | The missing certificate is likely "Example CA R3". If that is a private authority, only devices set up to trust it will connect. | As above |
| `chain_untrusted`, `expired_intermediate`, "Expired intermediate" | Untrusted, and a certificate on the leaf's path has expired (see below) | Not trusted | `<count>` serves a chain with an expired certificate. | The intermediate certificate "Example CA R3" expired on 6 January 2027. | Install the current full chain file. |
| `chain_untrusted`, `other`, "Not trusted" | Untrusted, any other case | Not trusted | `<count>` serves a certificate that is not trusted. | We could not link it to a public authority that is trusted for websites. If it is from a private authority, only devices set up to trust it will connect. | Install a server certificate from a public certificate authority, with its full chain file. |
| `cert_expiring_soon`, "Expires soon" (Warning) | The leaf is in date, with under 20% of its lifetime and under 30 days left | Expires soon | `<count>` serves a certificate that expires soon. | It is still valid for 26 days, until 5 February 2027. | Renew the certificate. |

- **Several apply:** each condition is separate. A certificate that is expired and for the wrong name gets both findings. `chain_untrusted` has one cause, the first row that matches.
- **"Sends only the leaf"** includes a host that sends the leaf twice.
- **Names in "Wrong name":** the three [closest to the hostname](spec.md#order-of-names), then "and 12 more", which counts every other name on the certificate. The address table lists them too (see [Names on the certificate](#names-on-the-certificate)). A certificate without names: "It lists no hostname."
- **The missing certificate** is the leaf's `issuer` (organization and common name, or only the common name if it starts with the organization). If neither is there: "The host does not send the certificate that issued this one." Nothing is downloaded, and no download is offered.
- **The cause of an untrusted chain** is decided from the full certificates, because the names in the result are shortened.
- **Expired intermediate:** start at the leaf and follow each issuer to the served certificate with that subject, never visiting one twice. The one to name is the first that has expired, is not self-signed, and has no served replacement with the same subject that is in date. An expired certificate off this path did not break the trust, so it is ignored.
- **Limits of `cert_expiring_soon`:** both must hold. Exactly 20% or exactly 30 days left is not reported. Let's Encrypt recommends [renewing with a third of the lifetime left](https://letsencrypt.org/docs/integration-guide/), so a share of a third or more would flag healthy sites, and 20% leaves a margin. Without the 30-day limit, a 365-day certificate would be reported 73 days before it ends.

### Certificates compared

| Code, entry title | When | Severity | Status | Headline | What it means | Fix |
| --- | --- | --- | --- | --- | --- | --- |
| `older_cert_served`, "Older certificate" | The leaf starts earlier, by any amount, than a valid leaf of the same key type (RSA or ECDSA, whatever the size) on another address | Warning | Older certificate | `<count>` serves an older certificate. | It was issued on 2 December 2026, the new one on 20 December 2026. | Install the new certificate on this host, unless each host has its own on purpose. |
| `older_cert_served` with `cert_expiring_soon`, "Older certificate, expires soon" | Both apply to the same address | Warning | Older certificate, and Expires soon | `<count>` serves an older certificate that expires in 9 days. | It was issued on 21 October 2026, the new one on 20 December 2026. It expires on 19 January 2027. | Install the new certificate on this host. |
| `leaf_differs`, "Different certificates" | `ok` addresses serve two or more different valid leaves, leaving out those that are `older_cert_served` | Information | Valid | The 4 addresses serve 2 different valid certificates. | Some sites do this on purpose, such as an RSA and ECDSA pair, to support older devices. | None |

- An expired certificate, or one for another name, is never also `older_cert_served`: "expired" covers the more serious problem, and a certificate for another name is not an earlier version of the right one.
- The newer certificate must be valid, so the page never advises installing a broken one.
- The issuer and the list of names play no part, because both can change in a normal renewal.
- "Unless each host has its own on purpose" is there because, from outside, that looks the same as a missed host. The page does not guess why an older certificate is still served.
- An older certificate that expires soon is one entry and one kind of problem, because one fix solves both. If some older certificates expire soon and others do not, they are two kinds. The headline gives the days left of the earliest. If the result leaves one of these certificates out, it ends with "that expires soon".
- `leaf_differs` appears under "Good to know". Its addresses do not need attention.

### Addresses

A failed address is `endpoint_failed` (Warning) if another address is `ok`, and `all_endpoints_failed` (Critical) if none is. Both have one entry for each row here.

| Entry title | `cause` | `reason` | Status | Headline | What it means | Fix |
| --- | --- | --- | --- | --- | --- | --- |
| "No answer" | `no_answer` | `connect_timeout`, `unreachable` | No answer | `<count>` does not answer. | No connection on port 443. Visitors sent there may see the site fail. | Check the host and its firewall, or remove its address from DNS. |
| "Refused" | `refused` | `connection_refused`, `connection_reset` | Refused | `<count>` refuses the connection. | The host refuses connections on port 443. | Check that something is listening on port 443. |
| "No TLS on port 443" | `not_tls` | `not_tls` | TLS failed | `<count>` does not complete a secure connection. | Port 443 answers, but not with TLS. | Turn on TLS for port 443. |
| "Unreadable certificate" | `certificate_unreadable` | `certificate_unreadable`, `chain_too_large` | TLS failed | As above | The host sends a certificate that we could not read, or more than 100 KiB of certificates, which is our limit. | Replace the certificate or chain file. |
| "TLS failed after the certificate" | `failed_after_certificate` | `alert_<name>` or `handshake_error`, and a certificate was read | TLS failed | As above | The host sends its certificate, but the secure connection then fails. | Check that the private key matches the certificate. |
| "TLS failed, cause unknown" | `unknown` | `handshake_error`, and no certificate was read | TLS failed | As above | We could not complete the TLS handshake. The cause can be the host, or a limit of our checker, such as a very large key. | Check the host's TLS settings and the size of its key. |
| "TLS failed" | `handshake_failed` | `handshake_timeout`, `connection_closed`, or `alert_<name>` without a certificate | TLS failed | As above | The host accepts the connection on port 443, but does not complete the TLS handshake. | Check the host's TLS settings. |

`connection_reset` is a reset while connecting. A reset during the handshake is `connection_closed`.

| Code, entry title | When | Severity | Status | Headline | What it means | Fix |
| --- | --- | --- | --- | --- | --- | --- |
| `endpoint_blocked`, "Not public" | The address is `blocked` | Warning | Not public | `<count>` is not public. | It is a private or reserved address, so visitors on the internet cannot reach it. | Remove the address from public DNS, unless the name is for internal use. |
| No finding | The address is `not_tested` | None | Not tested | See [Headline](#headline) | | |

### No address could be checked

These headlines apply when addresses were found and none is `ok`. The page never shows a pass, and this band color wins over the general rule. An address with the status "Other problem" counts as failed here. The entries for the addresses, and for any certificate read, still follow.

| When, first match | Headline | Band |
| --- | --- | --- |
| Every address is `not_tested`, and none has the status "Other problem". An unknown problem that belongs to no address changes nothing here | www.example.com could not be checked. The fault is ours, not the site's. | Neutral |
| There is an unknown problem, and no address has the status "No answer", "Refused" or "TLS failed" | down.example.com could not be checked, because of a problem that this page cannot explain yet. | Red for a Critical finding, otherwise Amber |
| At least one failed, and all that failed have the status "No answer" | down.example.com could not be checked, because no address answered. | Red |
| The same, with "Refused" | down.example.com could not be checked, because every connection was refused. | Red |
| The same, with "TLS failed" | down.example.com could not be checked, because no secure connection could be completed. | Red |
| Addresses failed in different ways | down.example.com could not be checked, because every connection failed. | Red |
| None failed, and every address is `blocked` | vpn.example.com could not be checked, because it has no public address. | Amber |
| None failed, some are `blocked` and some `not_tested` | vpn.example.com could not be checked. Some addresses are not public, and we could not test the others. | Amber |
| Anything else | down.example.com could not be checked, because of a problem that this page cannot explain yet. | As in the second row |

If any address is `not_tested` and none failed, the page offers Try again.

### DNS

| Code, entry title | When | Severity | Headline | What it means | Fix |
| --- | --- | --- | --- | --- | --- |
| `dns_name_not_found`, "Name not found" | `dns.status` is `name_not_found` | Critical | shpo.example.com could not be checked, because the name does not exist. | DNS has no record of it, so there is no host to connect to. | Check the spelling. If the name is new, wait a few minutes. |
| `dns_no_addresses`, "No address" | `no_addresses` | Critical | www.example.com could not be checked, because the name has no address. | The name exists in DNS, but has no A or AAAA record. | Add an A or AAAA record. |
| `dns_lookup_failed`, "DNS lookup failed" | `lookup_failed` | Warning | www.example.com could not be checked, because DNS did not answer. | The fault may be temporary, or not the site's. | Check again. If it repeats, check the domain's name servers. |
| `dns_partial`, "DNS lookup partly failed" | `partial` | Warning | None of its own: see [Headline](#headline) | The IPv6 lookup failed, so some addresses may be missing. | As above |

`dns_partial` has an entry without addresses. It names the lookup that failed, and does not change the count of addresses.

## Checks that did not run

There is no result and no finding. The status codes are under [`POST /api/check`](spec.md#post-apicheck).

| When | What the visitor reads | Shown |
| --- | --- | --- |
| Not a full hostname, or an IP address (`invalid_hostname`) | Enter a full hostname, such as www.example.com. IP addresses and single words cannot be checked. | Under the field |
| A [reserved name](spec.md#hostnames), such as `nas.local` (`reserved_hostname`) | This name is reserved or works only inside a private network. Enter a public hostname. | Under the field |
| Over the limit for the visitor | This check did not run. Too many checks came from your network. Wait a few minutes, then try again. | Band |
| Over the limit for the hostname | This check did not run. This hostname was checked too often. Wait a few minutes, then try again. | Band |
| Over the daily total | This check did not run. The checker has reached its limit for today. Try again tomorrow. | Band |
| The bot check failed | This check did not run. We could not confirm that you are a person. Try again. | Band |
| The bot check, a limit or the opt-out could not be verified | This check did not run. The fault is ours, not your site's. Try again later. | Band |
| The hostname has opted out | This check did not run. The owner of this hostname asked us not to check it. | Band |
| The probe did not answer, or rejected our own call (`invalid_request`, `port_not_allowed`) | This check did not run. The fault is ours, not your site's. Try again in a minute. | Band |
| The browser got no answer from us | This check did not run. Your browser could not reach TLSWatch. Check your connection, then try again. | Band |

Two messages do not stop a check:

- **A pasted URL with a port other than 443:** the check runs, and the page says "Only port 443 is checked."
- **A cached result:** the page gives its age beside the time of the check, such as "Checked 40 seconds ago".

## Messages that were not sent

Shown above Send. What was typed stays. The codes are under [`POST /api/contact`](spec.md#post-apicontact).

| When | What the visitor reads |
| --- | --- |
| `invalid_email` | Your message was not sent. Enter a full email address, such as name@example.com. |
| No message, and the launch box is not ticked | Your message was not sent. Write a message, or tick the box for the launch email. |
| A name or message over its limit | Your message was not sent. Shorten it to 2,000 characters. For a name: "Shorten the name to 100 characters." |
| `bot_check_failed` | Your message was not sent. We could not confirm that you are a person. Try again. |
| `visitor_limit` | Your message was not sent. Too many messages came from your network. Wait a few minutes, then try again. |
| `daily_limit` | Your message was not sent. We have reached our limit for today. Try again tomorrow. |
| No answer from us | We could not confirm that your message was sent. Check your connection, then try again. |
| Anything else | Your message was not sent. The fault is ours. Try again later. |

## When checking again can help

Before anything is fixed, a new check can give a different answer for `dns_lookup_failed`, `dns_partial`, a name that was just added, "No answer", `handshake_timeout`, `connection_closed` and `not_tested`. `cert_not_yet_valid` ends by itself on the start date. For every other finding, it cannot. A repeat within 60 seconds shows the cached result, unless that result was [not cached](spec.md#abuse-controls).
