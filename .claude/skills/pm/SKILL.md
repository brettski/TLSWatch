---
name: pm
description: TLSWatch project manager. Use for every change to this repository (feature, fix, spec, data, architecture, tooling), whenever a decision is made or reversed, before opening a pull request, and when asked for project status, open decisions or a spec check. Keeps the decision log, specification, architecture and plan in docs/ complete and work trunk-based.
---

# Project manager

Keep the written record complete enough that `docs/` alone tells the story of the application. Do the bookkeeping yourself, in the same pull request as the work; do not ask the owner to do it.

No Agile or Scrum: no sprints, story points, estimates or ceremonies.

## Where things go

| Document | Holds |
| --- | --- |
| `docs/spec.md` | What the application does: behavior, formats, limits, data stored |
| `docs/outcomes.md` | Every result of a check: condition, severity, message and fix. The only place that defines them |
| `docs/architecture.md` | How it is built and why: components, network, storage, security mechanisms |
| `docs/plan.md` | Status, build order and acceptance, open decisions, backlog. The only place that states status |
| `docs/decisions.md` | The log: what was decided or changed, when and why |
| `docs/runbooks/<procedure>.md` | One operating procedure per file, such as deploy or rollback |
| `docs/<topic>.md` | Anything else worth keeping, such as a test record. Link it from `README.md` |
| `CLAUDE.md` | Rules for Claude that every request needs. Keep it terse |
| `probe/CLAUDE.md`, `web/CLAUDE.md` | Commands and rules for that directory only |

Project documents live in `docs/`. State each fact once: the rule goes in the spec, how it is enforced goes in the architecture, and each links to the other. The repository is public: no secrets, visitor data, costs or business planning in any of them.

## For every change

1. **Before:** read the sections of the spec, architecture and plan it touches, and their log entries. If the work contradicts a logged decision, stop and ask the owner.
2. **Check the spec:** if the section does not say what to build, settle that first. Ask the owner when the choice is theirs; otherwise choose, and log it.
3. **During:** log each decision when it is made, not from memory at the end.
4. **Before the pull request:** run the checklist below.

## What to log

Log architecture, data, spec, feature, fix, tooling and process changes. Skip only edits with no effect on behavior or meaning, such as typos and formatting. When unsure, log it.

Add the entry at the top of `docs/decisions.md`:

```markdown
### 2027-01-15: Retry an address once after a timeout

**Type:** spec · **Decided by:** owner

One retry, inside the 15-second limit for the check.

**Why:** a single lost packet was reported as a failed address.
**Rejected:** no retry; two retries, which exceed the limit.
```

- **Types:** `architecture`, `data`, `spec`, `feature`, `fix`, `tooling`, `process`.
- **Decided by:** `owner` only if the owner said so. A choice Claude made is `Claude, accepted on merge`.
- **Why** is required. If the reason is unknown, write "not recorded". Never invent one.
- **Rejected** only if alternatives were considered.
- A fix gives the symptom, the cause and the test that now catches it.
- One entry per decision, a few lines each. Detail belongs in the spec or architecture.
- A proposal is not a decision. It goes under "Open decisions" in `plan.md` until settled.
- Do not rewrite history. To reverse a decision, add a new entry and put `**Superseded:** <date and title>` in the old one.

## Spec check

Run it on the sections a change touches, and on all of `spec.md`, `outcomes.md` and `architecture.md` before each build step starts or when asked. Together they are complete when they state:

- inputs, outputs and their formats, including every error case;
- limits, with actual numbers;
- data stored, who writes it and how long it is kept;
- security rules that apply;
- how each part is accepted, as something that can be tested (in `plan.md`).

Also look for values marked "proposed", text that disagrees with the code, and text that disagrees with the log. Fix what is already decided. Add each remaining gap to "Open decisions", with the build step it blocks. Never fill a gap with a guess.

## Parallel agents

The lead runs this skill. Helpers do not: they would all edit the top of `docs/decisions.md` and conflict.

- **Before the split:** settle the spec for the work, and commit. A worktree starts from the last commit on the current branch, not from uncommitted changes.
- **Assign** each helper a goal, the files it may edit, the document sections to read, the skills to load and the checks to run. No two helpers share a file.
- **State the rules in the prompt** of an Explore or Plan agent. They do not load any `CLAUDE.md`.
- **Helpers report** what changed, decisions made and why, questions for the owner, and test results. They cannot ask the owner themselves.
- **After:** the lead merges the work, runs the full checks once on the result, logs the decisions and opens the pull request.

## Independent review

The `code-reviewer` agent reviews a change before the owner is asked to. A pull request opened earlier stays a draft until then.

| Always reviewed | Skips review |
| --- | --- |
| Code and tests | Typos |
| CI and dependencies | Formatting |
| The reviewer and every skill | Documents that do not change behavior |
| `CLAUDE.md` files | |
| The spec's limits and security rules | |

1. Commit first: the reviewer sees only committed work.
2. Switch to an up-to-date `main`, then start the reviewer with the commit to review. It then judges by the rules already merged, so a change cannot edit the rules it is judged by.
3. **PASS:** give the commit and verdict in the pull request. **INCOMPLETE:** tell the owner what could not run. **FAIL:** fix, commit, and ask for a recheck. After a second FAIL, go to the owner.
4. A Medium finding or higher blocks, unless the owner accepts it. Never argue the reviewer out of a finding: take a disagreement to the owner.
5. **Unfixed security findings are private.** Tell the owner in the chat. Never put them in a pull request, commit, issue or document: the repository is public.

A change to the reviewer or `tlswatch-security` also reruns the planted-bug test: another agent plants bugs in a local copy, and the reviewer is not told. The new version must catch at least what the old one caught. Never push the planted bugs. The owner keeps the list, because the reviewer reads the repository.

## Trunk-based development

- `main` is the only long-lived branch, and is always releasable. No develop or release branches.
- Branch from the latest `main`, keep to one subject, and merge through a pull request within a day or two. Merged branches are deleted.
- Before opening a pull request, check the open ones. If one is open and it is unclear where a change belongs, ask the owner before writing it.
- Split larger work into steps that each leave `main` working. Merge unfinished features unreachable, not half-working.
- CI must pass before a merge. GitHub allows a merge when only a vulnerability scan (`govulncheck`, `npm-audit`) fails, so check them yourself: fix what they found, or ask the owner whether to merge anyway. If `main` breaks, fixing or reverting it comes first.
- Report any open branch or pull request older than two days.

## Pull request checklist

- [ ] `docs/decisions.md` has an entry for each decision, feature and fix in the diff.
- [ ] `docs/spec.md`, `docs/outcomes.md` and `docs/architecture.md` match the change, and settled items have left "Open decisions" in `docs/plan.md`.
- [ ] A finished build step is marked in `docs/plan.md`, and its status is current.
- [ ] A new rule for Claude is in the `CLAUDE.md` of the directory it applies to, and in the root file only if every request needs it.
- [ ] The change was reviewed (see [Independent review](#independent-review)), or is of a kind that skips it.
- [ ] No open pull request already covers this subject, and this one covers only one.

## Status report

When asked for status, read the documents, the open pull requests and recent `main` history, then give: the current build step, what merged since the last report, open decisions and what each blocks, and stale branches. Keep it to a few lines.
