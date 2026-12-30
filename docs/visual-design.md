# TLSWatch visual design

How the checker page looks: colors, type, spacing and components. What the page shows is in [`spec.md`](spec.md#public-checker). The rules behind it, such as contrast and accessibility, are in the [`tlswatch-design` skill](../.claude/skills/tlswatch-design/SKILL.md).

![The result page for one outdated server, with made-up data](images/checker-outdated-server.png)

**Idea:** addresses are grouped under the certificate they serve. One card means that every address agrees. A second card is the problem, and it comes first.

## Colors

One light theme. Color states meaning: petrol is the page itself, and green, amber and red are statuses only.

| Name | Value | Use |
| --- | --- | --- |
| `deep` | `#073b48` | Page header |
| `petrol` | `#0c5566` | Main button on light areas, seal and lifetime bar of a valid certificate |
| `ice` | `#bfe6ee` | Check button, on the header |
| `ground` | `#e6eff1` | Page background |
| `paper` | `#ffffff` | Cards and inputs |
| `ink` | `#10262e` | Text |
| `soft` | `#48606a` | Secondary text and labels |
| `line` | `#c9d7db` | Dividers inside cards |
| `edge` | `#64808a` | Input borders, and the dashed border of the "No certificate read" card |
| `good` | `#17663f` | Valid |
| `warn` | `#9a4a00`, on `#fff0dc` | Older certificate, warning findings |
| `bad` | `#a62019`, on `#fbe4e2` | Expired, failed, critical findings |

Hint text on the header is `#c5dbe0`.

## Type

| Font | Use |
| --- | --- |
| Source Serif 4, 600 | Verdict, section headings, certificate names |
| Public Sans, 400 and 600 to 650 | Everything else |
| Source Code Pro, 400 and 600 | Addresses, fingerprints, the hostname field, raw result |

All three use the SIL Open Font License and are served from our own site.

| Text | Size | Line height |
| --- | --- | --- |
| Start page question | 36 to 58 px | 1.04 |
| Verdict | 29 to 42 px | 1.1 |
| Certificate name | 27 px, 21 on a phone | 1.15 |
| Section heading | 25 px | 1.2 |
| Verdict detail, finding title | 18 px | 1.55, 1.35 |
| Body | 16 px | 1.55 |
| Table cells | 15 px | 1.55 |
| Hints, form labels, footer | 14 px | 1.55 |
| Table headers, fact labels, severity | 13 px, the smallest size | 1.55 |

Large serif text is tightened by 0.01 to 0.018 em. Figures in facts use tabular numbers.

## Layout

- One column, at most 1000 px wide, with at least 20 px at each side.
- Order: header with the hostname form, verdict, findings, certificates, time and region of the check, raw result, contact form.
- Space between sections is 36 to 44 px, and 64 px before the contact form. Cards have 26 px of padding, 18 on a phone, and 16 px between them.
- Corners are 8 px on cards and 6 px on inputs and buttons. No shadows: white on `ground` separates the cards.
- Controls are at least 44 px tall. Buttons and inputs are 48 px, and 58 on the start page.
- Below 700 px, table rows become two-line blocks and the headers are hidden from view, not from screen readers.

## Components

**Verdict.** A 40 px status icon beside one sentence, with the hostname above and one or two plain sentences below.

**Finding.** A white card: title, severity word, addresses, what it means, then the next step in bold.

**Certificate card.** The seal, a name, and "Served by 3 of 4 addresses". Then the facts: issued, expires, lifetime used with a bar, issuer and short fingerprint. Then a table of its addresses: address, status, and TLS version with cipher.

- Names are "Older", "New", "Valid" and "Expired certificate". "New" appears only beside an older one.
- When valid certificates differ for another reason, such as an RSA and ECDSA pair, each is "Valid certificate" with its key type.
- Cards with a problem come first.
- Addresses without a certificate go last, in a dashed card with no fill named "No certificate read", with the reason in place of the connection.

**Seal.** A line drawing generated from the certificate's fingerprint, so the same certificate always has the same seal. It is decoration that helps the eye. Two certificates can look alike, so it is hidden from screen readers and never the only sign of a difference.

- Take the first three bytes of the fingerprint as `n0`, `n1` and `n2`. Then `k = 4 + n0 mod 8`, `m = k × (2 + n1 mod 2)` and `a = 0.2 + (n2 mod 60) / 400`.
- Draw seven closed curves in one color, for `j` from 0 to 6, with `o = 2πj / 7k` and `r(t) = 47 × (0.92 − a + a cos k(t + o) + 0.08 cos m(t − o))`, in a 100-unit box with lines 0.7 wide.
- It is 112 px across, and 72 on a phone.

**Status.** Always an icon with its own shape and a word.

| Status | Icon | Color |
| --- | --- | --- |
| Valid | Check in a circle | `good` |
| Older certificate | Exclamation mark in a triangle | `warn` |
| Expired | Exclamation mark in an octagon | `bad` |
| No answer | Cross in a circle | `bad` |
| Not tested | Dash in a dashed circle | `soft` |

**Contact form.** Email, name, message, the launch checkbox, then Send with a note beside it on what is stored.

## States

| State | What shows |
| --- | --- |
| Start | A question as the heading, a larger form, and four seals with one that differs |
| Checking | The hostname, a moving bar, what is happening, and the seconds so far |
| Mistyped hostname | A message under the field that says what to type |
| Host could not be checked | The reason as the verdict, the next step, then the lookups or addresses |
| Check refused, or our own failure | A neutral icon, whose fault it is, and Try again |

The checking bar stands still under `prefers-reduced-motion`. Buttons change color on hover, shrink slightly when pressed, and show a 3 px focus ring, white on the header.
