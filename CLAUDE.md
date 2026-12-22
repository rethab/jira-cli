# CLAUDE.md

This repository is a fork of [ankitpokhrel/jira-cli](https://github.com/ankitpokhrel/jira-cli). It carries fixes and
features that upstream hasn't merged, and publishes its own releases.

## GitHub account

This section is for the maintainer, `rethab`: it applies when `gh auth status` lists that account, and always in
maintainer skills such as `api-gap`. Contributors use their own account and can skip it.

Only ever act on GitHub as `rethab`. The maintainer's machines are logged in to other accounts too, and the active `gh`
account is machine-wide, so another session can change it at any time. A wrong account doesn't always fail: on a
public repository, a comment or an issue simply appears under the wrong name.

Check the account in the same command as every `gh` call that changes something (PR, comment, issue, merge, release),
so the call doesn't run as anyone else:

```sh
gh auth switch --user rethab && [ "$(gh api user --jq .login)" = rethab ] && gh pr create ...
```

If the check fails, stop and tell the user. Never fall back to another account. Agents started by a skill
follow the same rule. `git` itself doesn't need it.

## Pull requests

Open PRs against this fork, never against upstream. `gh` can default to the parent repository of a fork, so always
pass `--repo rethab/jira-cli --base main` to `gh pr create`.

## Releases

Every merge to `main` publishes a `snapshot-*` prerelease and a `jira-cli-snapshot` cask. A real release is cut by
pushing a `v*` tag, which runs `.github/workflows/release.yml`: GoReleaser builds the archives, creates the GitHub
release, and pushes the `jira-cli` cask to `rethab/homebrew-jira-cli`; the workflow then attests provenance. The same
tag also triggers `.github/workflows/docker.yml`, which publishes `ghcr.io/rethab/jira-cli:X.Y.Z`.

1. Make sure every workflow on the `main` commit you want to release is green (`gh run list --repo rethab/jira-cli
   --branch main --commit <sha>`).
2. Tag that commit and push the tag:
   ```sh
   git tag -a vX.Y.Z <sha> -m vX.Y.Z
   git push origin vX.Y.Z
   ```
3. Watch the Release and Docker workflows (`gh run watch <id> --repo rethab/jira-cli --exit-status`), then check the
   release page and the tap commit.
4. If the release contains an upstream-sync PR, rewrite its notes (`gh release edit vX.Y.Z --repo rethab/jira-cli
   --notes-file <file>`). GitHub generates one line per PR merged into this repo, so the sync shows up as a single
   "Merge upstream changes" line and the upstream changes in it aren't listed. Replace that line with the
   user-visible changes from the sync PR's description, linking the upstream PRs as `ankitpokhrel/jira-cli#N`, and
   keep the other PR lines and the "Full Changelog" link.

The fork versions independently of upstream, starting at v3.0.0, so upstream's v1.x tags never collide with ours. Bump
the minor version for new features and the patch version for fixes only.

## README: "Additional features"

`README.md` has an "About this fork" section with an "Additional features" list. It is how users tell this fork apart
from upstream, so keep it accurate.

When a change adds a user-facing feature that upstream doesn't have (a new command, flag, or visible behavior), the
same PR must:

- Add a bullet to "Additional features" under the group it belongs to: **New commands**, **New flags** (on an
  existing command), or **Behavior** (anything visible without a new command or flag). Keep it to one line, or two at
  most: the command or flag, then a few words on what it does. The details belong under "Commands", not here. If an
  existing bullet covers the same command, extend that one instead.
- If an upstream issue or PR asks for the feature, end the bullet with `[#N]` and add
  `[#N]: https://github.com/ankitpokhrel/jira-cli/issues/N` (or `/pull/N`) to the link list at the end of the
  section, sorted by number.
- Document the usage in the matching section under "Commands", like any other feature.

Bug fixes, dependency bumps, and CI changes don't get a bullet. If upstream ships a listed feature and we pick it up,
remove the bullet and its link entry.
