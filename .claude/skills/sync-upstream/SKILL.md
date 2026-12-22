---
name: sync-upstream
description: Merge new commits from upstream (ankitpokhrel/jira-cli) into this fork and ship them. Use this whenever the user wants to sync with, merge from, pull in or catch up with upstream, asks what's new upstream or whether the fork is behind, or mentions GitHub showing "N commits behind". Use it even for a single upstream commit, because cherry-picking or squashing it leaves the fork showing as behind. Not for opening an issue or PR upstream, or for a release without a sync.
---

# sync-upstream: bring upstream's commits into the fork

The goal is that `main` contains upstream's commits themselves, so GitHub shows the fork as only ahead, never behind,
and that fork users lose nothing along the way.

That's why a sync is always a **real merge commit** with `upstream/main` as a parent, and the PR is merged with a merge
commit too. Cherry-picks, squashes and rebases bring in the same code under new SHAs, so the "behind" count stays and
the next sync hits the same conflicts again. It's the one exception to this repo's squash-merge habit.

Do the merge yourself. The only agents are the reviewers in step 5, who should see the result fresh.

Earlier syncs are good references for how overlaps were handled and how the PR reads: #96 and #120
(`gh pr view 120 --repo rethab/jira-cli`).

## Ground rules

- Never act on GitHub as anyone but `rethab`. The machine is also logged in to a work account, and it's often the
  active one. Put the account check from "GitHub account" in `CLAUDE.md` in front of every `gh` call that changes
  something, including the merge in step 6 and the release notes in step 7. For reads, run
  `gh auth switch --user rethab` first.
- The user works against a private Jira instance. Run `.claude/skills/api-gap/scripts/leak-check.sh` (called
  `leak-check.sh` below) before anything goes out: `branch` before a push, `text <file>` before posting a PR body,
  release notes or an issue, `pr <N>` before merging. On a hit, check where it comes from: upstream's own commits can
  contain a harmless made-up Atlassian hostname. Fix anything that's ours before it goes out. If it's already on GitHub,
  stop and tell the user.
- Never test against the real Jira. Use a small local mock server and point `JIRA_CONFIG_FILE` at a throwaway config.
  Set it only on the command that runs the binary: `leak-check.sh` reads its private terms from the same variable, so
  with the throwaway config it reports clean without checking the real ones.
- Never rebase, amend or force-push the sync branch once it's pushed. Add commits on top.
- Stage explicit paths, never `git add -A` or `git add .` at the repo root.

## 1. See what's new

```sh
git fetch --multiple origin upstream
git rev-list --left-right --count origin/main...upstream/main     # ahead / behind
git log --reverse --format='%h %ad %an %s' --date=short origin/main..upstream/main
git merge-tree --write-tree --name-only origin/main upstream/main # conflicts, without touching anything
```

Behind 0 means there's nothing to do: say so and stop.

Look for an unfinished sync too: `gh pr list --repo rethab/jira-cli --state open --search "Merge upstream changes
in:title"`. If there is one, continue it from the step it's at instead of starting another.

Read every new commit (`git show <sha>`) and the fork's version of the same code, then sort each one:

| Kind | What to do |
|---|---|
| New to us | Take it, and extend it to fork-only code that needs it too |
| We already fixed it differently | Compare both. Keep ours if it does more, but take any case, guard or test ours lacks |
| Upstream adopted our fix | Take upstream's wording and tests, so the difference goes away and stops conflicting |
| Both changed the same rule | Combine the conditions, and keep both sides' tests |
| CI, Docker, Makefile, dependencies | Keep ours (actions are pinned by SHA). Take only what's newer or missing. New workflow files merge without a conflict, so check those too |

Give the user the result in a few lines: what they gain, what they already have. If they only asked what's new, stop
here. Otherwise carry on without waiting.

## 2. Merge on a branch

Use a worktree, so the user's checkout stays as it is:

```sh
U=$(git rev-parse --short upstream/main)
git worktree add .claude/worktrees/sync-$U -b sync-upstream-$U origin/main
cd .claude/worktrees/sync-$U
```

Then merge in a separate call. A merge with conflicts exits 1, and a `cd` in a failed call doesn't carry over:

```sh
git merge --no-ff --no-commit upstream/main
```

Everything up to the merge of the PR runs in this worktree. Check with `git branch --show-current` before verifying,
committing or running `leak-check.sh branch`: in the main checkout they all pass without looking at the sync.

`git config rerere.enabled` is on, so git may fill in a resolution from an earlier sync. Check it like any other. In
this merge `--ours` is the fork and `--theirs` is upstream.

While resolving:

- **Imports:** the fork's module path is `github.com/rethab/jira-cli`. New upstream files bring in the old one, even
  where nothing conflicts. `git grep -n 'ankitpokhrel/jira-cli/' -- '*.go'` must only show intentional links.
- **`go.mod`:** keep ours, take a newer upstream version where there is one, then run `go mod tidy`. The fork is on
  glamour v2, so don't let v1 back in.
- **Keep the diff to upstream small.** Every line that differs without a reason is a conflict in a later sync. Don't
  reword upstream's comments or refactor upstream's code.

**Code that merges cleanly is where the bugs are.** Git can't tell that upstream changed what a function *means* while
the fork calls it somewhere else. For example, narrowing `StdinHasData` to pipes and files merges without a conflict, but
breaks every fork command that uses it to decide whether to prompt. So for each function, flag, default or config key
whose behavior upstream changed, `git grep` all its callers in the merged tree and check each one,
fork-only commands above all.

## 3. Verify and commit

Stage the resolved files first (lint fails on unmerged ones), then:

```sh
go build ./... && go vet ./... && go mod tidy -diff
make lint    # `make ci` is these two; run them in parallel
make test
```

The fork's lint is stricter than upstream's, so upstream code can fail it (`noctx` and `gocyclo` did). Make the
smallest fix that passes.

Upstream's tests can also pass here without testing anything, because the fork's rules differ. Where you combined
logic, break each condition in turn and check that a test fails.

Commit the merge as `Merge upstream changes up to <sha>`, with a body that says how the overlaps were resolved and why.
Resolutions, and fixes the build needs, belong in the merge commit. Everything else goes in separate commits on top.

## 4. Docs, push and PR

**README.** For each upstream commit, check whether it now ships something listed under "Additional features". The
bullets link upstream issues, so look up what the upstream PR closes:

```sh
gh pr view <N> --repo ankitpokhrel/jira-cli --json closingIssuesReferences -q '.closingIssuesReferences[].number'
```

Search by topic too, since not every PR links its issue. If upstream covers a bullet completely, remove it and its
link entry. If it covers part of one, trim it. Then check that the prose under "Commands" and `skills/jira-cli/SKILL.md`
(upstream's skill for agents, which we extend slightly) still describe what the merged code does.

**PR.** Check that `git rev-list --count HEAD..upstream/main` is 0, run the leak check, and push. Create the PR with
`--repo rethab/jira-cli --base main` and the title `Merge upstream changes up to <sha>`. Start the body with:

```markdown
> [!IMPORTANT]
> Merge this PR with **Create a merge commit**, not squash or rebase. The merge commit has `upstream/main` as its second parent, and that's what makes upstream's commits reachable from `main`. A squash would bring the same changes in, but GitHub would still show the fork as behind upstream.
```

Then describe what users get from upstream, where the fork's version was kept and why, and any fix of our own on top.
Write upstream references as `ankitpokhrel/jira-cli#N`, because a bare `#N` links to a PR of the fork. The release notes
are written from this body later, so describe behavior, not files.

**CI.** Watch it with `gh pr checks <N> --repo rethab/jira-cli --watch` in the background, starting about
30 seconds after a push, or it may find no checks yet. CodeQL also flags upstream
code. Its findings are at
`gh api "repos/rethab/jira-cli/code-scanning/alerts?ref=refs/pull/<N>/merge&state=open"`. Fix them, don't dismiss them.

## 5. Review

Start three `general-purpose` agents in parallel with `model: "opus"`, using the prompts in `references/review.md`: one
for gaps, one for regressions, one general. They only report. Don't skip them because CI passed: a sync can
have real problems that CI doesn't catch.

The exception is a sync that changes nothing for users. If `git diff origin/main...HEAD` shows only tests, comments or
docs, skip the agents, read the diff yourself, and say in your report that you did.

Check each finding against the code, then fix the real ones as new commits. That includes bugs upstream has too, if the
sync brought them in. Mention older bugs in the report instead of fixing them here. For behavior changes, run the old
and new binaries against the mock server. Push (after the leak check), bring the PR body up to date, and wait for green.

If you fixed a bug that upstream still has, suggest reporting it, and post only after the user agrees. First search
upstream's issues for it, and reproduce it on builds of `upstream/main` and of the commit before the one that introduced
it, not on the fork. Keep the issue minimal: the reproduction, the commit that introduced it, and a link to our fix as
`rethab/jira-cli@<full sha>`. `ankitpokhrel/jira-cli#1072` is a good example.

## 6. Ask, then merge

Report the PR link, what users gain, what the review found, and the version you'd release (see step 7). Then
ask whether to merge and release. Skip the question if the user already asked for the merge or release, and do only as
much as they asked for.

Right before merging, fetch upstream again. If it moved, the fork would be behind again right away. So merge the new
commits into the same branch and PR: triage, merge, verify and check the README as before, review what they change,
update the sha in the PR title and the body, and wait for green. Then:

```sh
leak-check.sh pr <N> && \
  gh auth switch --user rethab && [ "$(gh api user --jq .login)" = rethab ] && \
  gh pr merge <N> --repo rethab/jira-cli --merge --match-head-commit <full sha of the reviewed head> \
  --subject "<PR title> (#<N>)" --body-file <file with the PR body>
git fetch --multiple origin upstream
git rev-list --count origin/main..upstream/main    # must be 0
```

If GitHub refuses the merge commit, the repo setting "Allow merge commits" is off. Ask the user to turn it on; don't
squash instead. If the PR conflicts with a newer `main`, merge `origin/main` into the branch, verify again and wait for
green. GitHub doesn't require any check here, so it won't stop you from merging a red PR.

## 7. Release

Follow "Releases" in `CLAUDE.md`, including step 4: GitHub's generated notes show the whole sync as one line, so
rewrite them from the PR body. `v3.19.3` is a good example (`gh release view v3.19.3 --repo rethab/jira-cli`).

Use the full merge commit sha: `gh run list --commit` prints nothing for a short one, which looks like nothing failed.

`git log --first-parent <last tag>..origin/main` shows everything that goes out, which may be more than the sync. Pick the
version by what's new to fork users: an upstream `feat:` that the fork already had doesn't count as a feature. If
nothing in there changes the binary, suggest not releasing.

## 8. Clean up and report

From the main checkout, remove what this sync created, and nothing else: the worktree, and the local branch once it's
contained in `origin/main`. GitHub deletes the remote branch on merge, so only check that it's gone. Other
worktrees belong to other sessions. Fast-forward the user's local `main` if it's checked out and clean.

Finish with the merge commit, ahead/behind, the release link, what the review changed, and anything left open. If you
stopped early, say where and what state things are in.
