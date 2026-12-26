---
name: packaging
description: How the BusyPeople desktop app is built and packaged with Wails 3. Covers make build and the bundle, build/config.yml (name, identifier app.busypeople.desktop, version, the busypeople:// scheme), regenerating the plists and icons with wails3, the app icon and the DMG's images, the minimum macOS version, and what wails3 update build-assets overwrites. Use when changing anything under build/, the app's name, icon, version or URL scheme, or the installers.
---

# Packaging

## Building

- `make build` writes `bin/BusyPeople` and the macOS bundle `bin/BusyPeople.app` (`wails3 task darwin:build`, then `darwin:create:app:bundle`). The Taskfiles in `build/` build `./cmd/busypeople`, never the root. `make build` runs `make generate` and builds the page itself (`pnpm run build`) first: the Taskfile's `build:frontend` thinks the page is up to date from a checksum that misses `frontend/src`'s changes, and the app would embed an old `frontend/dist`. Never drop that step.
- Sign-in comes back through `busypeople://`, which only the bundle declares: try sign-in with the bundle. After moving or rebuilding it, macOS may still open an older copy: register the new one with `/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f bin/BusyPeople.app`.

## build/config.yml

The source of the app's identity: product name `BusyPeople`, identifier `app.busypeople.desktop` (also the single instance's id in `cmd/busypeople`), description, version, and `protocols` (the `busypeople` scheme, which becomes `CFBundleURLTypes`). After changing it, regenerate the per-system files with `wails3 update build-assets`, then check the diff:

- it recreates `build/ios/`, which this app doesn't ship: delete it;
- it rewrites `build/darwin/Info.plist` and `Info.dev.plist`: keep `LSMinimumSystemVersion` at `13.0.0`, matching `-mmacosx-version-min=13.0` in `build/darwin/Taskfile.yml`, and put back `NSCameraUsageDescription` and `NSMicrophoneUsageDescription`, which Wails' template doesn't have. Without them macOS refuses the camera and the microphone (calls, voice messages). Their French is in `build/darwin/fr.lproj/InfoPlist.strings`, copied into both bundles by `build/darwin/Taskfile.yml`: change both together.

## Icons

- The app icon is `build/appicon.png` (1024 px: the BusyPeople logo on a rounded light tile) and `build/appicon.icon` (macOS's Icon Composer format, with the logo as `Assets/busypeople.svg`).
- After changing them, regenerate the icons of every system from the `build/` directory:

  ```sh
  wails3 generate icons -input appicon.png -macfilename darwin/icons.icns \
      -windowsfilename windows/icon.ico -iconcomposerinput appicon.icon -macassetdir darwin
  ```

- The DMG uses `build/darwin/dmg-background.png` (540×380: the app at 28 % of the width, Applications at 72 %, an arrow between) and the disk icon `dmg-file-icon.png` / `.icns`. Keep the text in English and the product name `BusyPeople`.

- The menu bar's icon is `cmd/busypeople/assets/tray-template.png` (44×44, the logo about 32 px high, black and transparency: macOS shows template icons white or black to suit the bar, and stretches them to its height) and, on Windows and Linux, `tray.png` (64×64, in colour). Both come from `Assets/busypeople.svg`, every layer filled; regenerate them with ImageMagick from the repository's root:

  ```sh
  svg=build/appicon.icon/Assets/busypeople.svg; out=cmd/busypeople/assets
  sed -E 's/fill="#[0-9A-Fa-f]+"/fill="#000"/g' "$svg" > /tmp/tray.svg
  magick -density 1200 /tmp/tray.svg -background white -flatten -resize x32 -colorspace Gray -negate \
      -alpha off -background black -gravity center -extent 44x44 /tmp/tray-mask.png
  magick -size 44x44 xc:black \( /tmp/tray-mask.png -alpha off \) -compose CopyOpacity -composite \
      -strip PNG32:"$out/tray-template.png"
  magick -background none -density 1200 "$svg" -resize x52 -gravity center -extent 64x64 -strip "$out/tray.png"
  ```

## Texts

Every text a person reads (the plists' `CFBundleGetInfoString`, Windows' `info.json`, Linux's `.desktop` and `nfpm.yaml`) names the product `BusyPeople` and uses the description of `build/config.yml`.

## Updates

The app updates itself through Wails' updater (`internal/updates`), from one signed manifest per channel (`stable.json`, `beta.json`) on the desktop repository's rolling `updates` release.

- **Only release builds update.** The version and the public key the releases are signed for are set at build time: `-ldflags "-X main.version=1.2.3 -X main.updateKey=<base64>"`, the key being the middle line of the `.pub` that `wails3 updater genkey` writes (base64 of its DER). Without either (`make build`, `make dev`: version `dev`), updates are off and the menu has none.
- **Signatures are mandatory.** With a key compiled in, Wails' updater rejects any artifact not signed for it, whatever the manifest says. The private key lives only in the release job's secrets; never commit it, never log it.
- **Publishing:** `wails3 updater manifest -version <v> -channel <stable|beta> -key <private key> -url-prefix <release URL> -output <channel>.json <artifacts>` signs the artifacts and writes the manifest; `wails3 updater verify` checks it against the public key. Artifacts are named `BusyPeople-<os>-<arch>.<ext>` so the platform is inferred: on macOS a `.zip` of the `.app` made with `ditto -c -k --norsrc --noextattr --noacl --keepParent`: without those flags `ditto` stores the files' extended attributes as `._*` files, which Wails' updater extracts into the bundle, breaking its code seal, so the update is rolled back, on Windows the `.exe`, on Linux the AppImage.
- **A rolled-back install is skipped.** Before restarting, the app writes the install under way (`updates.json`, beside `preferences.json`). Back on the old version at the next start, Wails restored it: that version isn't offered again by the automatic checks, only when the user chooses "Check for updates…". A newer one is offered as usual.
- **The beta manifest** must point to the newest of the betas and the stable releases: someone on beta also gets a stable release that is newer.
- **Trying an update locally:** build two versions with a test key, write their manifest with a `-url-prefix` on a local server, and start the older with `BUSYPEOPLE_UPDATES_URL=http://127.0.0.1:<port>/{{channel}}.json` (`open --env ...`); the signature is checked all the same.

## Releases

A version tag (`v1.2.3`, `v1.3.0-beta.1`) runs `.github/workflows/publish.yml`. Every system's files come from `build/release.sh` (`darwin`, `windows`, `linux`, then `manifest` and `checksums`), the same on a computer and in CI, into `dist/` (gitignored).

- **Don't build releases through Wails' Taskfile tasks:** their `go build` has no `-X main.version` nor `-X main.updateKey`, and packaging tasks such as `linux:create:appimage` build again as a dependency. `release.sh` builds itself and calls only the tasks that package an existing binary (`darwin:create:app:bundle`, `darwin:create:dmg`, `linux:generate:dotdesktop`), or the tools directly.
- **Where the apps update from** is the build's (`UPDATES_URL` → `-X main.updatesURL`, `{{channel}}` for the channel): the workflow sets its own repository's rolling `updates` release, so a fork's apps follow the fork; without it, `updates.ManifestURL` (BusyPeople's). `RELEASING.md` is the guide for anyone releasing, BusyPeople or a fork, GitHub or another host.
- **Where the Help menu reports a problem** is the build's too (`REPORT_URL` → `-X main.reportURL`): the workflow sets its own repository's new issue; without it, BusyPeople's.
- **The developer console** (Window menu, ⌘⌥I; F12 in WebView2 on Windows) needs Wails' `devtools` tag in a production build: `make build` (`EXTRA_TAGS=devtools`) and `release.sh` (`-tags production,devtools`) pass it, and the windows set `DevToolsEnabled` (Linux asks for it). Without the tag, the item does nothing. The session token never reaches the page, so the console can't show it.
- **The version** is stamped where it shows, without changing the repository's files: the bundle's `Info.plist` (PlistBuddy), the `.exe`'s resource (`wails3 generate syso` from a copy of `info.json`), the installer (`makensis -DINFO_PRODUCTVERSION`), nfpm (a copy of `nfpm.yaml`). Windows takes numbers only: a beta's is its base version.
- **The files:** macOS universal (`BusyPeople-darwin-universal.zip`, no arch: every Mac); Windows amd64 (`BusyPeople-windows-amd64.exe`, and a per-user installer so updates need no administrator); Linux amd64 and arm64, built natively (AppImage, `.deb`, `.rpm`). Only the AppImage updates itself on Linux (`updatesOn` checks `APPIMAGE`).
- **The third-party licenses** (`THIRD_PARTY_LICENSES.txt`, in the built page) are in every package: the bundle's `Resources`, the Windows app's folder, `/usr/share/doc` on Linux. The Help menu opens the workspace's Licenses page or, when none is shown (signing in), the copy in the binary: an update replaces only the `.exe` on Windows, so the installer's copy may be older. The AppImage also brings the build machine's GTK and WebKitGTK, many under the LGPL: `appimage_licenses` packs it again with their licenses and where their sources are (`build/linux/appimage/system-licenses.sh`), and the release fails if one has none.
- **Homebrew:** nothing here pushes the cask. The tap (`busypeopleapp/homebrew-tap`, cask `desktop`) reads the releases by itself, and relies on the `.dmg`'s name, the tags, `publish.yml`'s attestations, `BusyPeople.app` and its identifier: never change one without the tap (`RELEASING.md`, "Homebrew").
- **Signing** runs when its variables exist and is skipped until then (see `release.sh`'s header and `RELEASING.md`): Developer ID, hardened runtime with `build/darwin/entitlements.plist` (camera, microphone) and notarization on macOS; Azure Artifact Signing through `jsign` for the `.exe` and the installer; GPG for the `.rpm` and `checksums.txt`, which covers every file but the manifests. The GPG key must be in `build/signing.pub.asc`, the published one, or the build stops.
- **The Windows resource** (`.syso`: icon, manifest, version) goes in `cmd/busypeople/`, the package built, or Go ignores it; it is gitignored.
