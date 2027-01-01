<p align="center">
  <picture>
    <source media="(max-width: 600px)" srcset=".github/assets/banner-mobile.png">
    <img src=".github/assets/banner.png" alt="BusyPeople Desktop: all your workspaces in one app, for macOS, Windows and Linux">
  </picture>
</p>

# BusyPeople desktop

BusyPeople's desktop app for macOS, Windows and Linux, built with [Wails](https://v3.wails.io). It shows the pages of [`@busypeople/app`](https://github.com/busypeopleapp/web) and connects to any BusyPeople instance, hosted by BusyPeople or by you.

In beta. These links always give the latest version:

| Your computer | File |
| --- | --- |
| Mac (macOS 13 or later) | [Download for macOS](https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople.dmg) |
| Windows 10 or later (Intel, AMD) | [Download for Windows](https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople-setup.exe) |
| Linux, any distribution, updates itself | AppImage: [Intel, AMD](https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople-linux-amd64.AppImage) · [ARM](https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople-linux-arm64.AppImage) |
| Ubuntu, Debian | .deb: [Intel, AMD](https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople-linux-amd64.deb) · [ARM](https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople-linux-arm64.deb) |
| Fedora | .rpm: [Intel, AMD](https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople-linux-x86_64.rpm) · [ARM](https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople-linux-aarch64.rpm) |

[How to install the app](https://docs.busypeople.app/en/apps/desktop/). Every version is on the [releases page](https://github.com/busypeopleapp/desktop/releases). To get the next betas, turn on "Receive beta updates" in the menu of the app's icon, in the menu bar or the system tray.

On macOS, you can also install it with [Homebrew](https://brew.sh):

```sh
brew install --cask busypeopleapp/tap/desktop
```

### Opening the beta on macOS

The macOS app isn't notarized by Apple yet, so macOS blocks it the first time you open it. Once it's in your Applications folder, remove the mark macOS puts on downloaded files, then open it as usual (with Homebrew, do it after the install and after each `brew upgrade` of the app):

```sh
xattr -dr com.apple.quarantine /Applications/BusyPeople.app
```

This skips macOS's check of the app, so only do it with a file from the [releases page](https://github.com/busypeopleapp/desktop/releases). To make sure of it first, [check the file](RELEASING.md#check-a-releases-files). Without the terminal: try to open the app, then click "Open Anyway" in System Settings → Privacy & Security.

## How it works

- **Workspaces:** added by their address (`acme.busypeople.app`). The app reads the instance's configuration there (`/.well-known/busypeople.json`, served by the web app) to find its API, then the workspace (`internal/instance`). The list is kept in `BusyPeople/workspaces.json` in the user's configuration folder (`internal/workspaces`).
- **Sign-in through the system browser**, whatever the method, passkeys included (`internal/signin`): the app opens the workspace's `/app/authorize` page with a PKCE challenge; signed in there, the user clicks "Open BusyPeople", and the browser hands a one-time code back to the app at `busypeople://auth/callback` (or, for a development build, at a loopback server on `127.0.0.1`, which then sends the browser to the workspace's `/app/authorized` page). The app trades it with its verifier at `POST /sessions` for its own long session.
- **The session token stays in Go:** kept in the system's keychain (`internal/keychain`), added to the page's requests and removed from the answers (`internal/proxy`), refreshed at launch and every day (`internal/shell`).
- **The server's API:** the app calls it through the server's Go client, [`busypeople.tech/server/pkg/api`](https://github.com/busypeopleapp/server/tree/main/pkg/api) (`internal/apiclient`), which refuses a server whose API this version doesn't speak.
- **Translations:** the shell's texts are gettext catalogs in `frontend/locales`, on web's tooling; a workspace's pages come translated from web's packages.

[Our technical blog](https://blog.busypeople.app/en/) tells how BusyPeople is built, with its code.

## Repository layout

| Path                   | What                                                                 |
|------------------------|----------------------------------------------------------------------|
| `cmd/busypeople/`      | The app: its services, window and `busypeople://` links              |
| `cmd/githooks/`        | The git hooks (`commitmsg`, `precommit`)                             |
| `internal/`            | The app's Go packages (workspaces, sign-in, keychain, API, shell)    |
| `frontend/`            | The page (React, Vite), its catalogs (`locales/`) and scripts        |
| `build/`               | Wails' build and packaging files: identity, icons, plists, installers |
| `configs/`             | Tool configuration                                                   |
| `skills/`              | Guides for contributors and AI agents, per topic                     |

## Development

Needs Go 1.27, Node.js with pnpm, and the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).

```sh
make deps
make generate
make build
open bin/BusyPeople.app
```

`make help` lists the targets. Run `make lint` and `make test` before a pull request; [`CONTRIBUTING.md`](CONTRIBUTING.md) explains how a change gets in, and [`AGENTS.md`](AGENTS.md) the rules the code follows.

## Security

Report vulnerabilities privately, as the [security policy](SECURITY.md) explains.

## The next branch

`next` gathers the next release, and `main` only holds released code. Branch from `next` and open your pull request into it; only a hotfix starts from `main`. Merging into `next` releases nothing. See [CONTRIBUTING.md](CONTRIBUTING.md#releases) for releases, and the [`next-branch` skill](skills/next-branch/SKILL.md) for a summary, with the versions of our other packages each branch accepts.

## License

[MIT](LICENSE.md)
