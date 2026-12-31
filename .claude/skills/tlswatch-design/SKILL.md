---
name: tlswatch-design
description: TLSWatch's own rules for how the page looks and works. Use with the `interface-design` skill whenever designing, mocking up, building, styling or reviewing any TLSWatch page; these rules win where the two differ. Also load it before running /interface-design:design-review or /interface-design:design-deslop.
---

# TLSWatch design rules

Load `interface-design` as well: it covers the craft, and this file covers what TLSWatch needs. Order of precedence: `docs/spec.md`, `docs/outcomes.md`, `docs/visual-design.md` once it exists, this file, then `interface-design`. Code structure is in `tlswatch-web`.

**Who it is for:** someone who has just renewed a certificate, or been told that a site shows a warning. They want to know whether every host has the right certificate and, if not, which one does not.

## Where this differs from `interface-design`

- **Familiar and clear before unique.** Ignore its aim that no two interfaces look the same, and its swap and signature tests. A form should look like a form and a table like a table. Distinction comes from hierarchy, type and spacing.
- **No component or CSS libraries.** Use native HTML elements. If one cannot do the job, simplify the design first.
- **The saved design is `docs/visual-design.md`**, not `.interface-design/system.md`. Read it before any page work, and update it in the same pull request as a change. Do not offer to save; it is part of the work.
- **These rules also win over its two commands**, described under Review. Where they read `.interface-design/system.md`, use `docs/visual-design.md`. Where they ask for a component library, use native HTML. A familiar layout is not a finding, and neither is a border that is stronger to meet the contrast rules.
- **Keep its checkpoints and exploration out of replies.** Show the screen, with a few lines on the choices that matter.
- **Contrast beats subtlety.** Its quiet borders and muted text must still meet the contrast rules below.

## Rules

- **Verdict first.** The verdict sentence is the focal point of a result. Then findings, then the address table, then the raw result.
- **Status is never shown by color alone.** Pair it with a word, and an icon where it helps.
- **Failed, untested and blocked look different.** An untested address must never look like a failure or a pass.
- **The odd one out is easy to find.** When one address differs, the eye should land on it without reading every row.
- **Every state is designed:** empty form, checking, all good, a problem found, some addresses untested, hostname could not be checked, request refused, and our own failure. A check can take many seconds, so the checking state says what is happening.
- **Errors say what happened and what to do next**, in plain words, without blame or codes alone.
- **Plain words.** A visitor who does not know TLS understands the verdict. Technical detail sits below it.
- **Real content sets the layout.** Test with a long hostname, full IPv6 addresses, 16 addresses and a long issuer name. Nothing is cut off without a way to read it.

## Accessible, on any screen

- Meet [WCAG 2.2](https://www.w3.org/TR/WCAG22/) level AA. Text contrast is at least 4.5:1, or 3:1 for large text. Input borders, icons and focus rings are at least 3:1.
- Everything works with a keyboard, in a sensible order, with a visible focus ring.
- Every input has a visible label. The address table is a real `<table>` with headers. A screen reader announces the result when it arrives.
- The page works at 320 pixels wide without scrolling the page sideways, and at 200% zoom.
- Respect `prefers-reduced-motion`. Motion only explains a change.
- Load no fonts, scripts or images from other companies, except the Turnstile check: each one would receive the visitor's IP address.

## Review

1. **`/interface-design:design-review` first**, on each finished screen. It ranks the problems and gives a verdict, and changes nothing. Check the rules above in the same pass, because it does not know them.
2. **`/interface-design:design-deslop` second**, for small fixes in place, such as spacing, borders and missing hover states. It edits the code, and only what the branch changed. Anything that needs a rebuild goes back to step 1.

## Before showing a screen

Render it and look at it, at phone and desktop widths, in each state the change touches. Run the review and fix its blockers first, then show the owner screenshots or a working page, not a description. The owner decides how it looks.
