# precommit

Git `pre-commit` hook that runs required linters based on which files are staged.

## Checks

1. **Branch** — refuses commits on `main` and `next`: every change goes through a pull request.
2. **Generated files** — rejects any added, copied, modified or renamed file under `frontend/bindings/` (the Wails bindings of the Go services) or `frontend/src/generated/` (the compiled translations, the list of licenses). They are gitignored and rebuilt by `make generate`; this catches a `git add -f`. Removing one from the index is allowed. `make lint` runs the same check (`check-generated`) on tracked files, for commits made with `--no-verify`.
3. **Selective linting** — determines which linters to run based on changed file paths and runs them via `make`.

## Linter mapping

| Glob pattern                                       | Linter target   |
|----------------------------------------------------|-----------------|
| `cmd/**`, `internal/**`, `go.mod`                  | `go-lint`       |
| `frontend/**`                                      | `frontend-lint` |
| `go.mod`, `go.sum`                                 | `license-check` |
| `frontend/package.json`, `frontend/pnpm-lock.yaml` | `license-check` |
| `cmd/licences/**`, `internal/licences/**`          | `license-check` |
| `frontend/scripts/**`                              | `license-check` |

Linters are run in parallel using `make -j`.

## Installation

```bash
make install-hooks
```

`make deps` runs it too. This sets `core.hooksPath` to `.git-templates/hooks`, so git runs the hooks from the repository and changes to them apply without reinstalling.

The same directory holds a `pre-push` shell hook that refuses pushes to `main` and `next`, and release tags not named `vX.Y.Z` (`vX.Y.Z-beta.N` for a beta). GitHub protects the branches as well; the hook only fails earlier.
