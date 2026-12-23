---
name: wrk-pipeline-publish-and-bump
description: >-
  Publish a depended-upon repo (merge-back, tag-next, push, sync, reinstall)
  and bump only in-context consumers to the new tag with a dep: commit, then
  merge those consumers back. Worktree removal (`wrk --done`) is a separate
  step the user must ask for. Use when this session's consumer(s) import the
  repo you are shipping. Triggers: publish and bump, dependent repo release,
  bump consumers, dep: module vA -> vB. Not for a repo nothing in context
  imports (plain merge-back is enough).
---

# Publish and bump

Ship a repo that **this session's consumer(s) import**: land it, publish its
next tag, then bump **only those in-context consumers** and merge them back.
Ends at merge-back; worktree removal is a separate, user-requested step (see
§3). Do not scan the wrk project registry for other importers.

## When to use

- The repo you finished is imported by a consumer already in this session
- That consumer needs the new tag in `go.mod` / `go.sum`
- User asks to publish a dependency and bump the consumer(s) in context, or a `dep:` bump commit

## When not to use

- Nothing in this session imports the repo → merge-back + push, no tag, no bump
- Only editing dependency source, not shipping → `edit-dependency-code`
- Do not use this skill to bump unrelated registered importers
- Full flag reference → `wrk --help`

## In-context consumers

Bump this set and nothing else:

1. The worktree being published (the dependency).
2. The checkout that `wrk --bring`'d it (parent of `./external/<dep>`), when this session edited that dep for that consumer.
3. Any other repo the user **named** in this conversation.

Never invent consumers from a project inventory. Never open a worktree for an importer that is not in the set above.

## 1. Publish and Bump

Publish the dependency first, then bump the in-context consumers that import it.
If a bumped consumer is itself imported **and** that importer is also in context,
publish the consumer before bumping that importer. Stop there.

### 1a. Publish the dependency

**cwd = that repo's worktree** (the one with the finished work).

```bash
# clean tree
wrk --merge-back --fetch --tag-next --push --sync --reinstall-local

# dirty tree: commit first, same land flags after
wrk --add-all --commit -m "<summary>" \
  --merge-back --fetch --tag-next --push --sync --reinstall-local
```

| Flag | Role |
|------|------|
| `--add-all --commit -m` | Dirty only; stage + commit with a real message |
| `--merge-back` | Land the branch onto main |
| `--fetch` | Require a fresh upstream before landing: refresh main from its upstream with a 60s budget; a failed fetch stops the land (without it the refresh is soft: 5s, warn and land) |
| `--tag-next` | Tag the landed tip with the next version |
| `--push` | Push main **and** the new tag, so consumers can resolve it |
| `--sync` | Fan main tip into other worktrees |
| `--reinstall-local` | Reinstall local bins from the landed tree |

Read the new tag (`vX.Y.Z`) from the output before bumping. Never bump a
consumer to a tag that is not yet pushed — `go get` would fail or resolve the
old version.

### 1b. Bump each in-context consumer

**cwd = that consumer's worktree** (this session's checkout, or `wrk <basename>`
only when the user named a consumer that has no worktree yet).

```bash
go get <module>@<new-tag>
go mod tidy
wrk --add-all --commit -m "dep: <module> vA -> vB"
```

- One commit per module: `dep: <module> vA -> vB` (old tag → new tag).
- `go mod tidy` is not optional: `go.sum` and indirect requirements must move
  with the requirement.
- Repeat only for in-context consumers; if no file changed after `go mod tidy`,
  that consumer was already on the tag — skip its commit.
- A consumer bump commit is regular work: land it in **2. Merge Back**.

## 2. Merge Back

**cwd = the repo whose branch carries the commits** — the dependency worktree
after 1a, or each in-context consumer worktree after 1b.

```bash
# consumer: nothing in context imports it, so no tag. Its dep:
# commit already exists, so the tree is clean — no --commit here.
wrk --merge-back --fetch --push --sync --reinstall-local

# dependency: publish its next tag as part of the land
wrk --merge-back --fetch --tag-next --push --sync --reinstall-local
```

`--merge-back` lands onto that repo's main; `--fetch` refreshes main from its
upstream before landing, `--push` publishes main (plus the tag when tagging),
and `--sync` fans the tip into its other worktrees. The worktree still exists
until cleanup. Do not merge-back a session worktree the user did not ask to
land.

## 3. Cleanup

**cwd = that repo's main checkout.** Only when the user's own message asks to
remove that worktree — never as a "finish the job" step after the publish line
above, and never in the same turn as merge-back/tag/push/reinstall. Leaving the
worktree in place is a valid end state; stop and report instead.

```bash
wrk --done <worktree-dir>     # from main: merge + remove that worktree
```

`--done` deletes the worktree directory immediately (auto-yes unless `--confirm`),
so running it from inside interrupts the caller — a shell gets a follow-up `cd`,
a running agent does not. Never run it inside the worktree it removes, and only
when the user explicitly allows.

Removes the worktree and branch; main is the source of truth after merge-back.
Worktrees created for in-context bumps stay in place unless the user asks to
remove them. Do not `--done` the session checkout.

Report: published tag, per in-context consumer old → new version, commit SHAs,
any in-context consumer that needed no change.

## Pitfalls

- Bumping consumers before the dependency tag exists **and** is pushed
- Bumping a repo that is not in this session
- `--tag-next` on a consumer with no dependents (it still merges back and pushes, but has nothing to tag)
- Landing without `--fetch` while main may be behind its upstream (use `--no-fetch` only when main is known current)
- Forgetting `go mod tidy`, leaving `go.sum` stale
- Bumping a consumer in its main checkout while a worktree holds the real branch
- `--done` before merge-back, dropping commits that only exist on the worktree
- Chaining Cleanup onto the publish line, or reading "publish / land / bump done" as permission to remove the worktree
