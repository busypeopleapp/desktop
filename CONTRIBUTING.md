# Contributing

Thanks for helping with the BusyPeople desktop app. This guide covers setting up the project, the rules every change follows, and how a change gets merged.

By contributing, you agree that your contributions are licensed under the project's [MIT License](LICENSE.md).

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md). To report a security vulnerability, don't open an issue: follow the [security policy](SECURITY.md).

## Set up

You need:

- Go, at the version in [`go.mod`](go.mod) (the `go` line)
- Node.js, at the version in [`frontend/.nvmrc`](frontend/.nvmrc), with pnpm (the version in `frontend/package.json`'s `packageManager`, which `pnpm` picks itself)
- The Wails CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- GNU gettext (`msginit`, `msgmerge`), only to update translations (`brew install gettext`)
- A BusyPeople workspace to sign in to: one hosted by BusyPeople, on your own server, or running locally from [`busypeopleapp/server`](https://github.com/busypeopleapp/server) and [`busypeopleapp/web`](https://github.com/busypeopleapp/web)
- [`gh`](https://cli.github.com), the GitHub CLI, to open pull requests from the terminal (optional)

Clone the project, then:

```sh
make deps       # the git hooks, the Go modules and the frontend's packages
make generate   # the frontend's bindings of the Go services, its compiled translations
make build      # bin/BusyPeople and the macOS bundle bin/BusyPeople.app
open bin/BusyPeople.app
```

Sign-in comes back to the app through `busypeople://`, which only the bundle declares: run the bundle, not the bare binary, to try it. `make dev` runs the app with the frontend's hot reload; it signs in through a loopback server instead.

### Generated code

The frontend's bindings of the Go services (`frontend/bindings/`) and its compiled translations (`frontend/src/generated/`) are not in git. `make generate` rebuilds them: run it after cloning and after changing a Go service's exported methods or types. Never edit or commit generated files; the hooks and CI reject them.

## Make a change

Two branches are protected: nobody commits or pushes to them directly.

- `next`, the default branch, gathers the changes of the next release: every pull request targets it;
- `main` holds released code only. A release moves it to the released commit of `next`; the only pull requests into `main` are hotfixes of the last release, made by maintainers.

Every change goes through a pull request to `next`, from a branch.

```sh
git fetch origin
git switch -c my-change --no-track origin/next
# ... edit, then check ...
make lint && make test
git commit -m "feat: add the thing"
git push -u origin my-change
gh pr create
```

Before opening the pull request:

- `make lint` and `make test` pass.
- You tried the change in the app (`make build`, then `open bin/BusyPeople.app`), and say on which systems in the pull request.
- READMEs are up to date with the behavior they document.
- If you added or changed texts: `make update-locales`, then complete the French translations in `frontend/locales/fr_FR/` (see the [`i18n` skill](skills/i18n/SKILL.md)).

The code rules (the session token never reaches the page, tests in external packages, declaration order, the layout, shared pages from web's packages…) are in [`AGENTS.md`](AGENTS.md), with details per topic in [`skills/`](skills/). They apply to humans and AI agents alike.

The workspace's pages come from web's packages (`@busypeople/*` on npmjs.com). To change one, change it in [`busypeopleapp/web`](https://github.com/busypeopleapp/web), never by copying it here.

## AI-assisted contributions

You may use AI tools (coding agents, assistants, code completion) to contribute: we use them ourselves and welcome what they help you build. We only ask that you say so.

- **Say it in the pull request.** Tick the matching box of the pull request template and name the tool and model.
- **Keep the attribution in your commits.** Keep the `Co-Authored-By:` trailer your tool adds (Claude Code, for example, adds `Co-Authored-By: Claude <noreply@anthropic.com>`), or add one yourself. The `commit-msg` hook keeps trailers.
- **You stay the author.** Read, understand and test every line before you open the pull request, and be ready to explain it in review. Only submit what you have the right to contribute under this project's MIT license: generated code must not copy code under another license.

Why: AI-written code fails in its own ways (plausible but wrong API calls, invented functions or options, missed edge cases, changes broader than asked), so knowing where it is tells the reviewer where to look harder. It also keeps the project's history honest, in the spirit of the transparency the EU AI Act asks for AI-generated content. A pull request whose AI assistance is obvious but undisclosed may be closed.

## Commit messages

Messages follow [Conventional Commits](https://www.conventionalcommits.org/): `type(scope1, scope2): description`, for example `fix(foundation): keep the session after a failed refresh`.

You don't need to get the scopes right: the `commit-msg` hook sets them from the files you staged, adding missing ones and removing unneeded ones, and tells you what it changed. The allowed scopes and the path mapping are in the [`commitmsg` README](cmd/githooks/commitmsg/README.md). A message that isn't a conventional commit, or names an unknown scope, is refused.

## Git hooks

`make deps` (or `make install-hooks`) points git at the hooks in [`.git-templates/hooks`](.git-templates/hooks). They refuse:

- commits and pushes on `main` and `next`;
- generated files;
- release tags not named `vX.Y.Z`, or `vX.Y.Z-beta.N` for a beta;

and lint what you staged: Go code with `make go-lint`, the frontend with `make frontend-lint`, and dependency licenses with `make license-check` when `go.mod`, `go.sum` or the frontend's packages change. Details in the [`precommit` README](cmd/githooks/precommit/README.md).

## Review and merge

A pull request is merged by a maintainer, once a maintainer approved it and its checks succeed: `make lint`, the Go tests on macOS and Linux, and the app built for macOS, Linux and Windows (`.github/workflows/checks.yml`). Its builds, unsigned, are kept a week in the run's artifacts. It lands on `next` as one squashed commit, titled after the pull request: give it a conventional commit title (`feat(foundation): ...`).

## Releases

Releases are the responsibility of the BusyPeople staff. Contributors don't make them: don't create tags or change a version in a pull request. Your change ships with the next release after it's merged.

Maintainers release `next` with the `Release` workflow, as [`RELEASING.md`](RELEASING.md#make-a-release) explains. A hotfix of the last release starts from `main`: branch from it (`git switch -c hotfix/my-fix --no-track origin/main`), open a pull request to `main`, merge it, then release from `main`. The workflow then merges `main` back into `next` itself.

If that merge conflicts, the `Release` run fails after the release is out, and lists the files in conflict. An organization admin, whom the protection of `next` lets through, then merges by hand (`--no-verify` skips the hook that refuses pushes to `next`):

```sh
git fetch origin
git switch -c merge-main --no-track origin/next
git merge --no-ff --no-commit origin/main
# ... resolve the conflicts, git add them, then ...
git commit -m "chore: merge v1.2.4 back into next"
git push --no-verify origin HEAD:next
```

It must stay a merge commit: squashed, it would stop `main` from moving to `next` at the next release. If the run failed for another reason once the tag was made, run it again with the same inputs: it only merges.

## Dependencies and third-party code

- Our own packages and modules (`@busypeople/*`, `busypeople.tech/*`) are used at an exact published version: a release, or a commit of their `next` branch, which a release of the app refuses. See the [`next-branch` skill](skills/next-branch/SKILL.md).
- New dependencies must pass `make license-check`: permissive (MIT, BSD, Apache-2.0...) and reciprocal (MPL-2.0) licenses are fine; GPL, AGPL and unlicensed packages are not. The rules are web's (`@busypeople/githooks`), for npm packages and Go modules, on every system. Each must also come with its license's text, which the app's Licenses page shows: when a package ships none, add it to `ADDED_TEXTS` in `frontend/scripts/licenses.ts`. The same goes for anything new that the installers contain.
- The frontend's tooling is web's: [`@busypeople/tsconfig`](https://www.npmjs.com/package/@busypeople/tsconfig), [`@busypeople/eslint-config`](https://www.npmjs.com/package/@busypeople/eslint-config) and its Prettier settings. Change them in web.
