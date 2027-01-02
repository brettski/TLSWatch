# TLSWatch

Public checker that shows the TLS certificate served by every IP address behind a hostname. `probe/` (Go) and `web/` (Cloudflare Worker) each have their own `CLAUDE.md`.

This repository is public. Never commit secrets, real visitor data, or business planning.

## Documents

Read the parts your task touches before changing behavior.

- `docs/spec.md`: what it does.
- `docs/outcomes.md`: every result of a check, with its severity, message and fix. Each row is a test case.
- `docs/architecture.md`: how it is built.
- `docs/plan.md`: status, build order, open decisions, backlog.
- `docs/decisions.md`: settled. Do not reopen without the owner.

## Rules

- Load the `pm` skill for every change, and before opening a pull request. It covers logging decisions and updating the documents.
- Trunk-based: work on a short-lived branch and open a pull request to `main`.
- GitOps: service settings live in the repository and change by pull request, never in a console. Exceptions: `docs/architecture.md#settings`.
- Never install a package by editing the package manifest. Use the package manager's command.
- Start each source file with `// SPDX-License-Identifier: AGPL-3.0-only`.
- Do not copy code from the `legacy` tag.

## Parallel agents

- One lead owns `docs/`, every `CLAUDE.md`, the branch and the pull request.
- A helper edits only the files it was assigned, and does not load `pm`. It reports decisions, open questions and test results to the lead.
- Helpers that edit at the same time each use a separate worktree.

## Replies

- Be very, very terse. Give the details, directly, and do not go on and on.
- Use emojis freely.
