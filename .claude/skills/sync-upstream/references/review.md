# Reviewer prompts

Build each prompt from the shared part plus one of the three questions. Fill in the placeholders:

- `{{PR}}`, `{{WORKTREE}}` (absolute path of the sync worktree), `{{SCRATCH}}` (scratchpad directory)
- `{{BASE}}`: the fork's `main` before the sync, `{{HEAD}}`: the PR head, `{{UPSTREAM}}`: the merged upstream commit,
  `{{OLD_UPSTREAM}}`: the previous sync point (`git merge-base {{BASE}} {{UPSTREAM}}`)
- `{{COMMITS}}`: the upstream commits, one per line, with sha, subject and PR number
- `{{RESOLUTIONS}}`: how each conflict was resolved, plus any commits of ours on top
- `{{SUSPECTS}}`: the specific places you're least sure about. Generic prompts get generic reviews, so name
  each changed function and ask about each of its callers.

## Shared part

> Review only. Don't modify files in the repository, commit, push, comment or merge. Only use `gh` to read, and only as
> `rethab`: run `gh auth switch --user rethab` first.
>
> PR #{{PR}} of `rethab/jira-cli` merges upstream `ankitpokhrel/jira-cli` into the fork. It's checked out at
> {{WORKTREE}}, which two other reviewers are reading at the same time. For experiments that change code, make your own
> copy: `git worktree add --detach {{SCRATCH}}/<name> {{HEAD}}`, and remove it when you're done.
>
> The fork's `main` before the sync is `{{BASE}}`, the PR head is `{{HEAD}}`, upstream is `{{UPSTREAM}}` and the
> previous sync point is `{{OLD_UPSTREAM}}`. Read `CLAUDE.md` first, then the PR (`gh pr view {{PR}} --repo
> rethab/jira-cli`; on auth errors or a 404, run `gh auth switch --user rethab`).
>
> Upstream commits: {{COMMITS}}
>
> How conflicts were resolved: {{RESOLUTIONS}}
>
> Look closely at: {{SUSPECTS}}
>
> Verify claims by running code: targeted tests, or binaries of `{{BASE}}` and `{{HEAD}}` side by side. Never contact a
> real Jira. Use a local mock server with `JIRA_CONFIG_FILE` pointing at a throwaway config, and build into
> {{SCRATCH}}.
>
> Report concrete findings, most severe first, each with file:line, a scenario that fails, and a suggested fix. Separate
> must-fix from optional, and say whether a bug is new with this PR or was there before. Say so if an area is clean.
> Skip style nits.

## 1. Gaps

> Your question: **is anything missing, or is there anything we still need to change so nothing breaks?**
>
> - For each upstream commit, is its intent in the result, or replaced by a fork change that covers it? Compare
>   `git diff {{OLD_UPSTREAM}} {{UPSTREAM}}` with `git diff {{BASE}} {{HEAD}}` and look for anything dropped silently.
> - Are upstream's new tests there? If one was dropped, is its coverage really equivalent?
> - Which fork-only commands, flags and prompts need the same change, but didn't get it because upstream doesn't have
>   them?
> - Are there Go imports or build settings that point at upstream's module path or versions?
> - Do `README.md` ("Additional features" and the text under "Commands") and `skills/jira-cli/SKILL.md` still match the
>   code? Does upstream now ship something a bullet claims as the fork's own?
> - Has `upstream/main` moved past `{{UPSTREAM}}`? (`git ls-remote upstream main`)

## 2. Regressions

> Your question: **does anything work differently than before for users of the fork?**
>
> - Go through every behavioral difference between `{{BASE}}` and `{{HEAD}}` and call it an improvement, neutral or a
>   regression. Check the intended ones too, don't just accept them.
> - For each function whose behavior changed, find every caller, including ones the diff doesn't touch, and decide what
>   changes there.
> - Consider Cloud and Server/Data Center, classic and next-gen projects, config keys that are unset, and stdin as a
>   terminal, a pipe, a file, `/dev/null` and a socket.
> - Look for changes nobody intended: output, flags, help text, defaults, exit codes.

## 3. General review

> Your question: **is the code this PR changes correct and clean?** Others cover gaps and regressions, but report
> anything serious you come across.
>
> - Correctness and error handling, above all in conflict resolutions and in the fork's own commits on top.
> - Leftovers of the merge: duplicated helpers, dead code, doc comments that no longer describe the code.
> - Tests: would they fail if the code broke? Break the combined conditions one at a time in your copy to find out. Are
>   any of them flaky, such as tests that replace `os.Stdout` or depend on what stdin is in CI?
> - In lines the fork wrote: comments that say what the code does instead of why. Leave upstream's comments alone.
> - Are the PR description and commit messages accurate and complete? Does the merge commit have both parents?
