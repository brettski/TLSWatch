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

Run it on the sections a change touches, and on all of `spec.md` and `architecture.md` before each build step starts or when asked. Together they are complete when they state:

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

## Trunk-based development

- `main` is the only long-lived branch, and is always releasable. No develop or release branches.
- Branch from the latest `main`, keep to one subject, and merge through a pull request within a day or two. Merged branches are deleted.
- Before opening a pull request, check the open ones. If one is open and it is unclear where a change belongs, ask the owner before writing it.
- Split larger work into steps that each leave `main` working. Merge unfinished features unreachable, not half-working.
- CI must pass before a merge. The vulnerability scans are not required: fix a failure, or take it to the owner, before the merge. If `main` breaks, fixing or reverting it comes first.
- Report any open branch or pull request older than two days.

## Pull request checklist

- [ ] `docs/decisions.md` has an entry for each decision, feature and fix in the diff.
- [ ] `docs/spec.md` and `docs/architecture.md` match the change, and settled items have left "Open decisions" in `docs/plan.md`.
- [ ] A finished build step is marked in `docs/plan.md`, and its status is current.
- [ ] A new rule for Claude is in the `CLAUDE.md` of the directory it applies to, and in the root file only if every request needs it.
- [ ] No open pull request already covers this subject, and this one covers only one.

## Status report

When asked for status, read the documents, the open pull requests and recent `main` history, then give: the current build step, what merged since the last report, open decisions and what each blocks, and stale branches. Keep it to a few lines.
