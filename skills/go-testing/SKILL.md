---
name: go-testing
description: How the Go tests of the BusyPeople desktop app are written. Covers external test packages, testify, the fake instance of internal/testserver (sign-in codes, tokens, recorded requests), keeping the keychain and the browser out of tests, and the commitmsg golden files. Use when writing, fixing or reviewing any *_test.go file.
---

# Go testing

## Rules

- Tests use external test packages (`package xxx_test`), never internal (`package xxx`). No `export_test.go`: export what needs testing.
- Use `testify`: `require` for fatal checks, `assert` for non-fatal.
- Pass `t.Context()` where a context is needed.
- Never touch the real system from a test: no real keychain (give the services a fake `Keychain`), no browser (give `signin.New` a `browse` function that records the URL), no file outside `t.TempDir()` (`workspaces.Open(filepath.Join(t.TempDir(), "workspaces.json"))`), no window.

## The fake instance

`internal/testserver` is a BusyPeople instance over TLS, for the packages that call one (`instance`, `apiclient`, `proxy`, `signin`, `shell`):

- `testserver.New(t)` starts it, stopped at the test's end. `Client()` trusts its certificate and sends every host to it. Its workspace is `acme` (`WorkspaceURL()`) on the app domain `example.test`, its API on `api.example.test`.
- `AddCode(code, Challenge(verifier))` makes a sign-in code bound to a PKCE challenge, `AddToken` a session token, `RevokeToken` ends one, as signing out elsewhere does.
- `SetVersion` sets the version it tells (`0.0.0`, accepted by every client, by default), to test a server the app doesn't speak.
- `Requests` holds the API requests it received, to check the headers the app sent.

When a test needs another answer, add it to `testserver` rather than starting an `httptest` server in the test.

## Git hooks

`cmd/githooks/commitmsg` compares the rewritten messages with golden files (`testdata/<case>/message.golden`): after a deliberate change, update them with `go test ./cmd/githooks/commitmsg -update`, then read the diff.

## Running

- All: `make test` (`go test -race ./internal/... ./cmd/...`).
- One package: `go test -race ./internal/signin/...`
- One test: `go test -race -run TestSignIn ./internal/signin/...`
