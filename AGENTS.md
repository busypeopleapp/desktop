# AGENTS.md

Guidance for AI coding agents working in this repository. The rules below always apply.

## Commands

| Task            | Command                                                                                                                   |
|-----------------|---------------------------------------------------------------------------------------------------------------------------|
| Dependencies    | `make deps` (the git hooks, the Go modules, then the frontend's packages with pnpm)                                        |
| Code generation | `make generate`: the frontend's bindings of the Go services (`frontend/bindings`) its compiled translations and the list of licenses the Licenses page shows (`frontend/src/generated`), gitignored |
| Translations    | `make update-locales`: extracts the frontend's texts into `frontend/locales` (needs gettext)                               |
| Lint            | `make lint` (generated files, licenses, go fmt, golangci-lint with `configs/golangci.yaml`, tidy modules, frontend ESLint and type-check) |
| Test            | `make test`, or `go test -race [-run TestName] ./internal/<pkg>/...`                                                      |
| Build           | `make build`: `bin/BusyPeople` and the macOS bundle `bin/BusyPeople.app`                                                  |
| Run             | `open bin/BusyPeople.app` (the bundle declares `busypeople://`; the bare binary signs in through a loopback server)       |
| Dev             | `make dev` (hot reload of the frontend)                                                                                   |

## Always-on rules

- **Workflow:** never commit or push on `main` or `next`; the hooks and GitHub refuse it. Work on a branch and open a pull request to `next` of `busypeopleapp/desktop` (the default branch, which gathers the next release; `main` only holds released code and takes hotfix pull requests from maintainers). Its checks must pass and a maintainer must approve it. Commit messages are one line, `type(scope1, scope2): subject` (scopes in `cmd/githooks/commitmsg`). Never create a tag: releases are made by the BusyPeople staff.
- **AI disclosure:** every commit you write ends with your `Co-Authored-By:` trailer, and every pull request description you write follows `.github/pull_request_template.md`, all its sections filled in, "AI assistance" included (`gh pr create` skips the template: pass it filled in with `--body-file`). Never remove a trailer or present your work as purely human (see the `ai-contributions` skill).
- **The session token never reaches the page:** Go keeps it in the keychain (`internal/keychain`), adds it to the page's requests (`internal/proxy`) and removes it from the answers. Never add a binding, event or log that carries a token (see the `wails-services` skill).
- **Generated files:** never edit or commit `frontend/bindings/` or `frontend/src/generated/`. Run `make generate` after changing a Go service's exported methods or types, or a catalog. Never add a `msgid` to a `.po` file by hand.
- **The server's API:** the app's own calls to it (sessions, workspaces) go through `internal/apiclient`, over the server's Go client `busypeople.tech/server/pkg/api`, never hand-written HTTP; keep `pkg/api` at the version of the oldest server the app supports.
- **Layout:** commands live in `cmd/<name>/` (the app is `cmd/busypeople`), never a `main.go` at the root; the built page is embedded by the `frontend` package. Never `go build` at the root: use `make build`, or `go vet ./...` to check it compiles.
- **Tests:** external test packages (`package xxx_test`); the fake instance for tests is `internal/testserver`.
- **Declaration order:** in each Go file, exported declarations come before unexported ones.
- **Shared code:** the pages come from the web app's packages (`@busypeople/*` on npmjs.com, sources in `busypeopleapp/web`); change them there, never copy them here. The frontend's tooling is web's too (`@busypeople/tsconfig`, `@busypeople/eslint-config`, its Prettier settings, its gettext tooling).
- **User-facing text:** always through `useI18N` of `@desktop/i18n`, with string literals only, translated in `frontend/locales/fr_FR` in the same change (see the `i18n` skill).
- **Frontend code:** web's rules apply: every `className` through `cn()` of `@busypeople/ui/lib/utils`, one class per argument; no relative imports (`@desktop/*`, `@bindings/*`); `typescript` is TS 6 and `tsc` is TS 7, never update `typescript` to 7.
- **Product name:** `BusyPeople` in every text.
- **Before finishing:** run `make lint` and `make test`.

## Skills

| Skill                                                  | Read it when                                                          |
|--------------------------------------------------------|-----------------------------------------------------------------------|
| [`project-layout`](skills/project-layout/SKILL.md)     | Finding where code lives, deciding where new code belongs             |
| [`wails-services`](skills/wails-services/SKILL.md)     | Changing what the page can call or receive, handling tokens or links  |
| [`go-testing`](skills/go-testing/SKILL.md)             | Writing or fixing Go tests                                            |
| [`i18n`](skills/i18n/SKILL.md)                         | Adding user-facing text or updating translations                      |
| [`packaging`](skills/packaging/SKILL.md)               | Changing `build/`: the name, icons, version, URL scheme or installers |
| [`ai-contributions`](skills/ai-contributions/SKILL.md) | Committing, or opening or describing a pull request                   |
| [`next-branch`](skills/next-branch/SKILL.md)           | Starting a branch or a hotfix, or requiring our other packages        |
