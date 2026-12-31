# TLSWatch visual design

How the checker page looks: colors, type, spacing and components. What the page shows is in [`spec.md`](spec.md#public-checker), and its messages are in [`outcomes.md`](outcomes.md). The rules behind it, such as contrast and accessibility, are in the [`tlswatch-design` skill](../.claude/skills/tlswatch-design/SKILL.md).

![The result page for one outdated server, with made-up data](images/checker-outdated-server.png)

**Idea:** the answer fills a colored band with one large sentence. Below it the page is plain black on white, and every address has its own line.

## Colors

One light theme. Color means status and nothing else.

| Name | Value | Use |
| --- | --- | --- |
| `ink` | `#14171a` | Text, buttons, lifetime bar, blocks for problem addresses in the band |
| `soft` | `#4d555c` | Secondary text and labels |
| `line` | `#d5d9dc` | Dividers, empty part of the lifetime bar |
| `edge` | `#737c84` | Input borders |
| `paper` | `#ffffff` | Page background |
| `wash` | `#f3f5f6` | Contact section, raw result |
| `good` | `#0a6b41` | Band when at least one address is `ok` and there is no warning or critical finding, "Valid" |
| `warn` | `#ffc02e`, always with `ink` text | Band for a warning, warning label |
| `warn-text` | `#7a4b00`, bar `#a86400`, row `#fff3d1` | Warning statuses and their icons in the findings |
| `bad` | `#b3231b`, row `#fbe6e4` | Band for a critical finding, critical statuses and their icons in the findings |
| `neutral` | `#3d4750` | Band while checking, when the check did not run or no address was tested because of our own fault, and on the start page |
| `focus` | `#1457d9` | Focus ring outside the band. Inside it, the ring takes the text color |

Text on `good`, `bad` and `neutral` is white.

## Type

| Font | Use |
| --- | --- |
| Archivo, 400 to 800 | Everything except the below. The verdict and the start page question are weight 800 at 88% width |
| Source Code Pro, 400 and 600 | Addresses, fingerprints, the hostname field, raw result |

Both use the SIL Open Font License and are served from our own site.

| Text | Size | Line height |
| --- | --- | --- |
| Start page question | 36 to 64 px | 1.02 |
| Verdict | 32 to 56 px | 1.04 |
| Section heading | 24 px | 1.2 |
| Verdict detail | 19 px | 1.45 |
| Finding title | 18 px | 1.35 |
| Body | 16 px | 1.5 |
| Table cells | 15 px | 1.5 |
| Second lines in cells, hints, form labels, footer | 14 px | 1.5 |
| Table headers, severity | 13 px, the smallest size | 1.5 |

Large text is tightened by 0.012 to 0.025 em. Dates and numbers in the table use tabular figures.

## Layout

- Content is at most 1160 px wide, with at least 20 px at each side. The band and the contact section run the full width.
- Order: name and hostname form, verdict band, findings, addresses, time and region of the check, raw result, contact form.
- The band has 56 px of padding above and below, 36 on a phone. Sections are 48 px apart, 36 on a phone.
- Corners are 4 px. There are no cards and no shadows: lines and space separate things.
- Controls are at least 44 px tall. Buttons and inputs are 48 px, and 60 on the start page.
- Below 1000 px, each table row becomes a block with a label above each value. The table headers are hidden from view, not from screen readers.

## Components

**Verdict band.** The hostname, one large sentence, then the facts that apply in plain sentences, if any. Then one block per address: a problem address is a black block, a good one an outlined check, an untested one a dashed outline. A black block also shows its IP, unless there are two or more kinds of problem. The blocks are hidden from screen readers, because the table says the same. Last, at 14 px, the line that says only this name was checked.

**Finding.** Under the heading "What to fix", or "What to fix, worst first" if there are several. On the left, the status icon, a short title, the severity word, the number of addresses and the addresses. On the right, what it means and, in bold, the fix. The verdict's detail is not repeated. An older certificate that expires soon is one entry, titled "Older certificate, expires soon".

![Several problems at once, with made-up data](images/checker-several-problems.png)

An information finding, such as different valid certificates, comes last under its own heading, "Good to know". It has an "i" in a circle and the word "Information", both in `soft`. Its addresses keep the status "Valid".

**Links.** A status in the table is underlined and jumps to its finding. An address in a finding jumps to its line. The target gets the focus ring.

**Address table.** One line for each address, even when several serve the same certificate. Lines with a problem come first and are tinted.

| Column | Content |
| --- | --- |
| Address | The IP |
| Status | Icon and word |
| Lifetime | Days left of the total and percent used, the bar, start and end dates |
| Certificate | Issuer and short fingerprint, then what is wrong with it, if anything. Also shown when the handshake failed, if a certificate was read |
| Connection | TLS version and cipher |

**Names on the certificate.** For "Wrong name", a second row under the address's line, from the Status column to the right edge, at 14 px. It has the same tint and no line above it. On a phone, it is the last part of the block. It starts with "Names on this certificate:" in bold, or "Names on this certificate include:" if the list is folded, then the names with commas between them. Which names show, and when the list is folded, is in the [spec](spec.md#public-checker).

![A certificate with 60 names, folded, with made-up data](images/checker-certificate-names.png)

- **Folded list:** a native `<details>`. Its control has an arrow and underlined text, and reads "Hide names" when open. While it is closed, screen readers skip the names. The names are a list and take no focus, so one press of Tab leaves an open list.
- **Long names:** a name that does not fit on the line starts a new one. If it is still too long, it breaks after a dot. Only a part between dots that is over 30 characters may break inside. The same applies to names in a finding.

**Days.** "69 of 90 days left", then "24% used". A certificate that expired or has not started shows the total beside the percent: "Expired 4 days ago", then "100% of 90 days", or "Starts in 2 days", then "0% of 90 days". Days are rounded up. If both parts do not fit on one line, the second wraps below the first.

**Lifetime bar.** At most 290 px wide, less on a narrow screen, and scaled to its own certificate: the left end is the start date, the right end is the end date, and the filled part is the time used. That part is `ink`, amber (`#a86400`) only if the certificate expires soon, and `bad` if it has expired. It works for any lifetime. Bars are not on a shared time axis, so their lengths cannot be compared between lines.

**Status.** Always an icon with its own shape and a word. If several apply, the table shows each on its own line, in the [order of the findings](outcomes.md#problem-list-and-address-table).

| Status | Icon | Color |
| --- | --- | --- |
| Expired | Exclamation mark in an octagon | `bad` |
| Not valid yet | Exclamation mark in an octagon | `bad` |
| Wrong name | Exclamation mark in an octagon | `bad` |
| Not trusted | Exclamation mark in an octagon | `bad` |
| Older certificate | Exclamation mark in a triangle | `warn-text` |
| Expires soon | Exclamation mark in a triangle | `warn-text` |
| No answer | Cross in a circle | `warn-text`, or `bad` if no address is `ok` |
| Refused | Cross in a circle | As above |
| TLS failed | Cross in a circle | As above |
| Not public | Slash in a circle | `warn-text` |
| Not tested | Dash in a dashed circle | `soft` |
| Valid | Check in a circle | `good` |

**Contact form.** Email, name, message, the launch checkbox, then Send with a note beside it on what is stored. Below a result, the text beside the form begins "Ask about this result". On the contact page it begins "Ask a question", and the heading is the page's title.

**Footer.** One line on what the checker does, then the links, in `soft` at 14 px. They are text links, so the 44 px height for controls does not apply, but each is at least 24 px tall.

## States

| State | What shows |
| --- | --- |
| Start | A question as the heading, a larger form, and why the service exists, in a neutral band: four short points in four columns, two below 1100 px and one below 640 px. The link is white and underlined |
| Checking | The hostname, a moving bar, what is happening, and the seconds so far. The Check button turns gray and reads "Checking…", but keeps focus |
| Mistyped hostname | A message under the field that says what to type |
| Host could not be checked | The reason as the verdict, the next step, then the lookups or addresses |
| About, What we store, Terms of use, Why we contacted your server | The small hostname form in the header, the title at the size of a verdict, then each part under a line: its heading on the left, the text on the right. No band |
| Contact page | The small hostname form in the header, then the contact form. No band |
| Message not sent | Above Send, in `bad`: that it was not sent, why, and what to do. What was typed stays |
| Sending a message | The Send button turns gray and reads "Sending…", but keeps focus |
| Message sent | A confirmation replaces the form, takes the focus and is announced |
| Check refused, or our own failure | A neutral band, what happened, and Try again |

The checking bar stands still under `prefers-reduced-motion`. Buttons change color on hover, shrink slightly when pressed, and show a 3 px focus ring.
