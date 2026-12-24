---
name: wails-services
description: How the page talks to Go in the BusyPeople desktop app, and what must never cross. Covers the Wails service of internal/shell, its generated bindings (make generate, frontend/bindings), events, //wails:ignore for methods the page must not call, the session token staying in Go (keychain, requests, answers, logs), and the busypeople:// links. Use when adding or changing a method, event or type the page sees, when handling a token or a URL from outside, or when reviewing such a change.
---

# Wails services

## The token never reaches the page

The session token is the user's account. Go keeps it in the system's keychain (`internal/keychain`), adds it to the page's requests (`internal/proxy`) and removes `session.token` from the answers. So:

- No method, event, type or error that the page sees carries a token, a sign-in code or a PKCE verifier. Check the generated bindings (`frontend/bindings/`) after a change: a field there is readable by any script in the page.
- No log line carries one either, nor a full URL with a query (codes travel in queries).
- A page's request goes through `Shell.Request`, which sends it only to the workspace's API (`proxy.ErrBadPath` otherwise) and drops the headers a page must not set (`Authorization`, `Cookie`, the client and workspace headers).

## Services and bindings

- The page calls the methods of `internal/shell`'s `Shell`, registered in `cmd/busypeople`. Its exported methods and the types they use become TypeScript in `frontend/bindings/`: run `make generate` after changing them, never edit or commit the bindings.
- A method the page must not call (lifecycle, refresh) is exported for Go but marked `//wails:ignore`.
- Go tells the page about a change with an event (`workspaces:changed`, `workspace:signed-out`): name it `<subject>:<what happened>`, carry ids, never secrets.
- The realtime sockets' frames reach the page as events (`realtime:message`, `internal/realtime`): what the server sends to the page anyway. The socket's address holds a single-use ticket: never log it.
- Return plain errors: the page receives their message. Map the ones a person reads to translated texts in the page (`describe` in `shell.tsx`).

## Links from outside

`busypeople://` links reach the app from any web page or program (`ApplicationLaunchedWithUrl`, and a second instance's arguments). Treat them as untrusted: `signin.Flows.HandleURL` accepts only `busypeople://auth/callback` with the state of a sign-in in progress (compared in constant time) and ignores the rest. A new kind of link gets the same care: parse it, check it against what the app expects, and do nothing otherwise.
