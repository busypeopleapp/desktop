# Releasing the desktop app

How to build, sign and publish the BusyPeople desktop app so that it installs on macOS, Windows and Linux and updates itself. The same steps work for BusyPeople's own releases and for anyone who ships their own build: a fork, or a company that wants its own signed app.

## How it works

A release is a version tag: `v1.2.3`, or `v1.3.0-beta.1` for a beta. Pushing it runs `.github/workflows/publish.yml`, which first checks that the tag is on `main` (or on `next`, for a beta) and that the app only depends on releases of BusyPeople's packages, then:

1. builds each system's files with `build/release.sh`, on a runner of that system, and signs them once you've set up signing;
2. creates the tag's GitHub release with every file and their signed checksums (a beta is marked as a prerelease):

   | System | Installers | What the app updates from |
   | --- | --- | --- |
   | macOS (Intel and Apple silicon in one app) | `BusyPeople-1.2.3.dmg` | `BusyPeople-darwin-universal.zip` |
   | Windows (x64) | `BusyPeople-1.2.3-setup.exe`, installed for the user only | `BusyPeople-windows-amd64.exe` |
   | Linux (x64 and arm64) | `BusyPeople-1.2.3-linux-amd64.deb`, `BusyPeople-1.2.3-linux-x86_64.rpm` and their arm64 counterparts | `BusyPeople-linux-amd64.AppImage`, `BusyPeople-linux-arm64.AppImage` |

3. writes the update manifests, `stable.json` and `beta.json`, signed with your updates key, and puts them on a release named `updates` that is replaced each time: a beta only changes `beta.json`, a stable release changes both, so people on the beta channel get it too;
4. copies the installers to that same `updates` release, under names without a version: `BusyPeople.dmg`, `BusyPeople-setup.exe`, `BusyPeople-linux-amd64.deb`, `BusyPeople-linux-x86_64.rpm`, their arm64 counterparts, and the AppImages. A link to one, such as `https://github.com/busypeopleapp/desktop/releases/download/updates/BusyPeople-setup.exe`, always gives the latest version: betas until the first stable version, then stable versions only. The documentation and the website link to them: never rename them.

Installed apps read the manifest of their channel at start and every six hours. They download the new version in the background, check its signature against the public key built into them, then offer to restart. People choose the beta channel in the menu bar's menu.

The apps read the manifests of the repository that built them: a fork's apps update from the fork's releases, never from BusyPeople's, and the other way round.

## Set it up once

### The updates key (required)

Every update is signed, and the app installs only what is signed with the key it was built with. A release fails without this key.

1. On a trusted computer, make the key pair: `wails3 updater genkey -out updates.key`. It writes `updates.key` (private) and `updates.key.pub` (public).
2. Commit the public half as `build/updates.pub`.
3. Store the private half in your password manager and as the `UPDATES_PRIVATE_KEY` secret (see "Where secrets go"), then delete the file.

> [!WARNING]
> Keep this key for the app's whole life. Installed apps only accept updates signed with it: if you lose it or change it, they stop updating, and their users have to reinstall by hand.

### Where secrets go

Create an environment named `release` in the repository's settings (Settings → Environments), with its deployment branches and tags limited to the version tags (`v*`). The workflow's jobs that sign run in it, so its secrets can't reach pull requests or branches.

### Signing (optional, but expected by users)

Each system's signing turns on as soon as its secrets exist; until then, the files are built unsigned, and the run's log says so. Unsigned apps work, but macOS and Windows warn people before they open them.

| System | What you need | Secrets and variables |
| --- | --- | --- |
| macOS | An [Apple Developer Program](https://developer.apple.com/programs/) membership; a "Developer ID Application" certificate, exported as a `.p12`; an App Store Connect API key (`.p8`) for notarization | Secrets `APPLE_CERTIFICATE_P12` (the `.p12`, base64), `APPLE_CERTIFICATE_PASSWORD`, `APPLE_SIGNING_IDENTITY` (the certificate's name, `Developer ID Application: Name (TEAMID)`), `APPLE_NOTARY_KEY_P8` (the `.p8`, base64), `APPLE_NOTARY_KEY_ID`, `APPLE_NOTARY_ISSUER` |
| Windows | An [Azure Artifact Signing](https://learn.microsoft.com/azure/artifact-signing/) account with a certificate profile; an app registration with a federated credential for GitHub (entity type "Environment", name `release`) and the "Artifact Signing Certificate Profile Signer" role on the profile. No password is stored: GitHub signs in to Azure with OIDC | Variables `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, `AZURE_SUBSCRIPTION_ID`, `AZURE_SIGNING_ENDPOINT` (`https://<region>.codesigning.azure.net`), `AZURE_SIGNING_ACCOUNT`, `AZURE_SIGNING_PROFILE` |
| Linux | A GPG key for signing: best a signing subkey alone, without its primary key (see "The Linux signing key") | Secrets `GPG_SIGNING_KEY` (armored), `GPG_PASSPHRASE`: the `.rpm` is signed, and `checksums.txt`, which covers every system's files. A `.deb` isn't signed itself: APT checks the signature of the repository it comes from |

#### The Linux signing key

Give the release only the signing subkey, and keep the primary key offline: if the secret leaks, you revoke the subkey and make another, and the key people trust stays the same. Export it with `gpg --armor --export-secret-subkeys '<subkey fingerprint>!'` (the `!` keeps the other subkeys out), and store the result as `GPG_SIGNING_KEY`, its passphrase as `GPG_PASSPHRASE`.

`build/release.sh` signs with a copy of the key without its passphrase, made with `gpg` in a temporary folder and deleted once the packages are made: nfpm, which makes the `.rpm`, can't unlock a subkey whose primary key is missing ("signing key is encrypted"). The build stops if the key can't sign, for example because the passphrase is wrong.

People check the signatures with the public key in `build/signing.pub.asc`, and the build refuses to sign with a key that isn't in it. After any change of key or subkey, export it again and commit it: `gpg --armor --export-options export-minimal --export <primary key fingerprint> > build/signing.pub.asc`. A fork that signs puts its own there.

To check a package's signature, on a system with `rpm` (Fedora, for example):

```sh
sudo rpmkeys --import build/signing.pub.asc
rpmkeys --checksig -v BusyPeople-1.2.3-linux-x86_64.rpm
```

Each line must end with `OK`, and one must name the signing subkey's fingerprint. An unsigned package shows its signatures as `NOTFOUND`, though its digests are `OK`.

### Before your first release, if you ship your own build

- **Name and identity:** give your build its own name and identifiers, so that it never mistakes itself for BusyPeople's app on a computer that has both. They're in `build/config.yml` (name, bundle identifier, URL scheme); the `packaging` skill (`skills/packaging/SKILL.md`) lists every place to change and how to regenerate the files that come from it.
- **Your own keys:** an updates key of your own, and your own signing certificates. Never reuse someone else's.
- **Report a problem:** the Help menu's "Report a problem" opens the new issue page of the repository that built the app (the workflow sets `REPORT_URL`). Building elsewhere, set `REPORT_URL` yourself; without it, it opens BusyPeople's.
- **Linux runners:** the arm64 build uses GitHub's `ubuntu-24.04-arm` runner, which may be billed on private repositories. To skip arm64, remove it from the `linux` job's matrix.
- **Private repositories:** apps can't download from the releases of a private repository without signing in to GitHub, so they can't update. Publish from a public repository, or host the files elsewhere (see "Without GitHub").

## Make a release

1. Check that `next` is green and has everything the release should ship, and that the app depends on releases only of BusyPeople's packages: `.github/scripts/check-dependencies.sh release`.
2. Run the `Release` workflow, which moves `main` to `next` and tags it: `gh workflow run release.yml -f version=v1.2.3`. For a beta (`v1.3.0-beta.1`), it tags `next` and leaves `main` where it is. Either way, it refuses while `main` has a hotfix `next` lacks. For a hotfix merged into `main`, add `-f from=main`: `main` is merged back into `next` once tagged.
3. Follow the "Publish" run, which the tag starts, in the repository's Actions tab.
4. When it succeeds, edit the release's notes if the generated ones need it. Installed apps pick the version up within six hours, or at their next start.

The `Release` workflow writes to the repository as a GitHub App (*Contents* and *Workflows*: write), which the rules of the branches and of the `v*` tags let through: its client ID is the variable `RELEASE_BOT_CLIENT_ID`, its private key the secret `RELEASE_BOT_PRIVATE_KEY`. A fork without one tags a commit of its `main` by hand: `git tag v1.2.3 && git push origin v1.2.3`.

Keep that private key in an environment named `release-bot`, limited to the branches `next` and `main`, not in a secret of the repository or the organization: a workflow changed on any other branch could read it there.

A release that went wrong is fixed with a new version, never by changing a published one: installed apps may already have it.

### Homebrew

There is nothing to do for Homebrew at a release. BusyPeople's [tap](https://github.com/busypeopleapp/homebrew-tap) looks at this repository's releases every hour and moves its cask, `desktop`, to the new version by itself: betas until the first stable version, then stable versions only.

It relies on the following. Before changing any of it here, change the tap too, or its updates or people's installs break:

- the tags, `v<version>`, and the name of the macOS installer in their release, `BusyPeople-<version>.dmg`;
- the attestation of that file, made by `.github/workflows/publish.yml` from the tag: the tap refuses a file without it, or made by another workflow;
- the app in it, `BusyPeople.app`, its version (`CFBundleShortVersionString`, the release's) and its bundle identifier, `app.busypeople.desktop`.

## Check a release's files

On a public repository, each file has an attestation that the repository's workflow built it. The [GitHub CLI](https://cli.github.com) checks it:

```sh
gh attestation verify BusyPeople-1.2.3-setup.exe --repo busypeopleapp/desktop
```

Without it, check the signature of `checksums.txt` with the public key, `build/signing.pub.asc`, then the files you downloaded against it:

```sh
gpg --import signing.pub.asc
gpg --verify checksums.txt.asc checksums.txt
sha256sum --ignore-missing -c checksums.txt
```

`gpg` must say `Good signature` and show the primary key's fingerprint, `704F 9F52 8724 A6DC EF9E 1635 D7BD 9652 A5F8 29CE` for BusyPeople's releases. It also warns that the key is not certified: it only means that you haven't marked it as trusted yourself.

## Build on your own computer

`build/release.sh` is what the workflow runs; you can run it yourself to check a build or to release without GitHub Actions. It writes its files to `dist/` and publishes nothing.

```sh
build/release.sh darwin 1.2.3     # on a Mac: needs Xcode's command line tools
build/release.sh linux 1.2.3      # on Linux, for this computer's architecture
build/release.sh windows 1.2.3    # on Linux or a Mac, with makensis (NSIS)
build/release.sh manifest 1.2.3 https://example.com/releases/1.2.3
build/release.sh checksums 1.2.3  # once every file is in dist/
```

The header of `build/release.sh` lists every environment variable it reads. The signing ones match the table above, but take files instead of secrets: `APPLE_NOTARY_KEY` is the `.p8`'s path, `GPG_KEY_FILE` the GPG key's (with its passphrase in `GPG_PASSPHRASE`; to try another key than the published one, `GPG_PUBLIC_KEY` is its public key's), `UPDATES_PRIVATE_KEY` the updates key's. To try it without your real key, make a throwaway pair and point `UPDATES_PUBLIC_KEY` at its `.pub`: the resulting apps only accept updates signed with that throwaway key.

After a macOS run, `make build` rebuilds the everyday development app.

## Without GitHub

The apps only need two things reachable over HTTPS, with no sign-in: the manifests, and the files they list. To host them anywhere else:

1. Build with `UPDATES_URL` set to where your manifests will be, `{{channel}}` standing for `stable` or `beta`, for example `UPDATES_URL='https://downloads.example.com/updates/{{channel}}.json' build/release.sh darwin 1.2.3`. Without it, the apps read BusyPeople's manifests, which only list BusyPeople's own builds.
2. Upload the files of `dist/` (all but the `.json`) to a folder of their own, such as `https://downloads.example.com/releases/1.2.3/`.
3. Write the manifests for that folder: `UPDATES_PRIVATE_KEY=updates.key build/release.sh manifest 1.2.3 https://downloads.example.com/releases/1.2.3`.
4. Upload `dist/stable.json` and `dist/beta.json` to the `UPDATES_URL` address last, once the files they point to are online.

## Not covered yet

- An APT and RPM repository, so that people who installed the `.deb` or `.rpm` get updates through their system. Until then, they download each new package from the release.
- Windows on ARM.
