---
name: next-branch
description: How the branches next and main work in this repository. Covers branching from next and opening pull requests into it, what a merge does, hotfixes from main, how a release moves main, and which versions of BusyPeople's other packages and modules each branch accepts. Use when starting a branch, choosing a pull request's base, preparing a hotfix or a release, or adding or changing a dependency on a @busypeople package or a busypeople.tech module.
---

# The next branch

`next`, the default branch, gathers the next release. `main` only holds released code. Nobody commits or pushes to either: every change is a pull request. The details are in [`CONTRIBUTING.md`](../../CONTRIBUTING.md) ("Review and merge", "Releases").

| To                      | Branch from | Pull request into |
|-------------------------|-------------|-------------------|
| Change anything         | `next`      | `next`            |
| Fix the current release | `main`      | `main`            |

```sh
git fetch upstream
git switch -c my-change --no-track upstream/next
```

(`origin` instead of `upstream` in a clone of the project itself.)

## What a merge does

A pull request lands on `next` as one squashed commit. Nothing is built or released. To try one before it's merged, its checks keep the builds of each system for a week.

## Releases and hotfixes

Maintainers only: never create a tag or run these on your own.

- **Release:** the `Release` workflow moves `main` to `next` and tags it, which builds and publishes the app ([`RELEASING.md`](../../RELEASING.md#make-a-release)).
- **Beta:** the same with a version like `v1.3.0-beta.1`. It tags `next` and leaves `main` where it is.
- **Hotfix:** merged into `main`, then released from `main`. The workflow merges `main` back into `next`, as a merge commit. While `next` lacks a commit of `main`, it can't be released.

## Dependencies on our other repositories

`.github/scripts/check-dependencies.sh` checks them on each pull request, and again at each release:

| Version                                         | Into `next` | Into `main`, releases |
|-------------------------------------------------|-------------|-----------------------|
| A release: `v1.2.3` in Go, `1.2.3` with npm     | yes         | yes                   |
| A commit of `next`: Go's version of a commit    | yes         | no                    |
| A commit of `next`: `1.2.4-staging.g…` with npm | yes         | no                    |
| `^1.2.3`, `latest`, `file:`, `link:`, git, URL  | no          | no                    |
| `replace` by a folder outside the repository    | no          | no                    |

So before a release, move each dependency on a commit to the release that contains it. To try a local copy of another repository, use a `replace` or a `link:` without committing it.
