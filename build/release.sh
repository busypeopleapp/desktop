#!/usr/bin/env bash
# Makes BusyPeople's release files, as the publish workflow does
# (.github/workflows/publish.yml), so a release can be made again on a
# computer. Files go to dist/; nothing is published.
#
#   build/release.sh darwin   <version>         macOS: universal .app, as a .zip (updates) and a .dmg
#   build/release.sh windows  <version>         Windows amd64, cross-built: the .exe (updates) and its installer
#   build/release.sh linux    <version>         Linux, this computer's architecture: AppImage (updates), .deb, .rpm
#   build/release.sh manifest <version> <url>   dist/<channel>.json, the updates' signed manifests, for the
#                                               files in dist/ published at <url>/<file>
#   build/release.sh checksums <version>        dist/checksums.txt, the SHA-256 of the files in dist/ but the
#                                               manifests (which have their own signature), and its GPG signature
#
# The version is the tag's, without its v (1.2.3, 1.3.0-beta.1). The app
# checks the updates' signatures against build/updates.pub (the public key
# of `wails3 updater genkey`), compiled in; UPDATES_PUBLIC_KEY names
# another file, to try a release with a test key. UPDATES_URL is where the
# app reads the manifests, {{channel}} standing for stable or beta
# (https://example.com/updates/{{channel}}.json); BusyPeople's without it
# (internal/updates, ManifestURL). REPORT_URL is where the Help menu
# reports a problem, BusyPeople's repository's issues without it. Builds
# keep the developer console (Window menu): the devtools tag.
#
# Signing, each only when its variables are set:
#   macOS    APPLE_SIGNING_IDENTITY ("Developer ID Application: ..."), in a keychain
#            the build can use; notarization with APPLE_NOTARY_KEY (the .p8's path),
#            APPLE_NOTARY_KEY_ID and APPLE_NOTARY_ISSUER
#   Windows  AZURE_SIGNING_ENDPOINT (https://<region>.codesigning.azure.net),
#            AZURE_SIGNING_ACCOUNT, AZURE_SIGNING_PROFILE, AZURE_SIGNING_TOKEN (an access
#            token for https://codesigning.azure.net) and JSIGN (jsign's .jar)
#   Linux    GPG_KEY_FILE (the signing subkey, armored) and GPG_PASSPHRASE, with gpg: the
#            .rpm is signed (the APT repository's metadata, not the .deb, is what APT checks),
#            and checksums.txt, for every system's files. The key must be in build/signing.pub.asc,
#            the public key people check with; GPG_PUBLIC_KEY names another file, to try a test key
#   Updates  UPDATES_PRIVATE_KEY (the private key's path), for `manifest`: required
set -euo pipefail

cd "$(dirname "$0")/.."
ROOT=$(pwd)
DIST=$ROOT/dist
APP=BusyPeople

die() {
	echo "release: $*" >&2
	exit 1
}

usage() {
	sed -n '2,35p' "$0" | sed 's/^# \{0,1\}//'
	exit 2
}

# version checks the version: semver, without a v.
version() {
	[[ $1 =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || die "not a version: $1 (1.2.3, 1.3.0-beta.1)"
}

# update_key is the updates' public key as the app takes it: base64 of its
# DER, the middle line of the .pub.
update_key() {
	local file=${UPDATES_PUBLIC_KEY:-build/updates.pub}
	[[ -f $file ]] || die "no $file: make the updates' key first (wails3 updater genkey), see the packaging skill"
	sed -n '/BEGIN PUBLIC KEY/,/END PUBLIC KEY/p' "$file" | grep -v -- '-----' | tr -d '\n'
}

# page builds the page the app embeds, every time (see make build).
page() {
	make generate >/dev/null
	(cd frontend && pnpm run build >/dev/null)
}

# gobuild builds the app for GOOS/GOARCH (environment) at $1, with the
# version and the updates' key.
gobuild() {
	local out=$1 flags="-w -s -X main.version=$VERSION -X main.updateKey=$KEY"
	[[ -n ${UPDATES_URL:-} ]] && flags="$flags -X main.updatesURL=$UPDATES_URL"
	[[ -n ${REPORT_URL:-} ]] && flags="$flags -X main.reportURL=$REPORT_URL"
	[[ ${GOOS:-} == windows ]] && flags="$flags -H windowsgui"
	go build -tags production,devtools -trimpath -buildvcs=false -ldflags="$flags" -o "$out" ./cmd/busypeople
}

# zip_app zips a .app for the updates: without extended attributes, which
# ditto would store as ._ files that break the bundle's seal once unzipped.
zip_app() {
	rm -f "$2"
	ditto -c -k --norsrc --noextattr --noacl --keepParent "$1" "$2"
}

darwin() {
	export CGO_ENABLED=1 CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0 \
		MACOSX_DEPLOYMENT_TARGET=13.0
	page
	mkdir -p bin
	GOARCH=arm64 gobuild bin/$APP-arm64
	GOARCH=amd64 gobuild bin/$APP-amd64
	lipo -create -output bin/$APP bin/$APP-arm64 bin/$APP-amd64
	rm bin/$APP-arm64 bin/$APP-amd64
	wails3 task darwin:create:app:bundle >/dev/null

	local bundle=bin/$APP.app plist=bin/$APP.app/Contents/Info.plist
	/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString $VERSION" "$plist"
	/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $VERSION" "$plist"

	if [[ -n ${APPLE_SIGNING_IDENTITY:-} ]]; then
		codesign --force --deep --timestamp --options runtime \
			--entitlements build/darwin/entitlements.plist --sign "$APPLE_SIGNING_IDENTITY" "$bundle"
		codesign --verify --deep --strict "$bundle"
		if [[ -n ${APPLE_NOTARY_KEY:-} ]]; then
			zip_app "$bundle" bin/notarize.zip
			notarize bin/notarize.zip
			rm bin/notarize.zip
			xcrun stapler staple "$bundle"
		fi
	else
		echo "release: macOS not signed (no APPLE_SIGNING_IDENTITY): ad-hoc only" >&2
		codesign --force --deep --sign - "$bundle"
	fi

	mkdir -p "$DIST"
	zip_app "$bundle" "$DIST/$APP-darwin-universal.zip"
	rm -f bin/$APP.dmg
	wails3 task darwin:create:dmg >/dev/null
	if [[ -n ${APPLE_SIGNING_IDENTITY:-} ]]; then
		codesign --force --timestamp --sign "$APPLE_SIGNING_IDENTITY" bin/$APP.dmg
		if [[ -n ${APPLE_NOTARY_KEY:-} ]]; then
			notarize bin/$APP.dmg
			xcrun stapler staple bin/$APP.dmg
		fi
	fi
	mv bin/$APP.dmg "$DIST/$APP-$VERSION.dmg"
	# go build won't write over a universal binary: leave bin/ to make build.
	rm -rf bin/$APP bin/$APP.app
}

# notarize sends a file to Apple's notary service and waits for it.
notarize() {
	xcrun notarytool submit "$1" --wait \
		--key "$APPLE_NOTARY_KEY" --key-id "$APPLE_NOTARY_KEY_ID" --issuer "$APPLE_NOTARY_ISSUER"
}

windows() {
	export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
	page
	# The icon, the manifest and the version, in the .exe.
	local info
	info=$(mktemp)
	sed -E "s/\"0\.0\.1\"/\"$NUMERIC\"/g" build/windows/info.json >"$info"
	wails3 generate syso -arch amd64 -icon build/windows/icon.ico -manifest build/windows/wails.exe.manifest \
		-info "$info" -out cmd/busypeople/wails_windows_amd64.syso
	rm "$info"
	trap 'rm -f cmd/busypeople/wails_windows_amd64.syso' EXIT
	mkdir -p bin
	gobuild bin/$APP.exe
	sign_windows bin/$APP.exe

	# The installer, per user (%LOCALAPPDATA%\Programs): the updates replace
	# the .exe without asking for an administrator.
	(cd build/windows/nsis &&
		wails3 generate webview2bootstrapper -dir . >/dev/null &&
		makensis -V2 -DWAILS_INSTALL_SCOPE=user -DREQUEST_EXECUTION_LEVEL=user \
			-DINFO_PRODUCTVERSION="$NUMERIC" -DARG_WAILS_AMD64_BINARY="$ROOT/bin/$APP.exe" project.nsi)
	sign_windows bin/$APP-amd64-installer.exe

	mkdir -p "$DIST"
	cp bin/$APP.exe "$DIST/$APP-windows-amd64.exe"
	mv bin/$APP-amd64-installer.exe "$DIST/$APP-$VERSION-setup.exe"
}

# sign_windows signs a Windows file with Azure Artifact Signing, if set up.
sign_windows() {
	if [[ -z ${AZURE_SIGNING_TOKEN:-} ]]; then
		echo "release: $1 not signed (no AZURE_SIGNING_TOKEN)" >&2
		return
	fi
	# jsign reads the token from the environment: the list of processes shows
	# the arguments.
	export AZURE_SIGNING_TOKEN
	java -jar "$JSIGN" --storetype TRUSTEDSIGNING --keystore "${AZURE_SIGNING_ENDPOINT#https://}" \
		--storepass env:AZURE_SIGNING_TOKEN --alias "$AZURE_SIGNING_ACCOUNT/$AZURE_SIGNING_PROFILE" \
		--tsaurl http://timestamp.acs.microsoft.com --tsmode RFC3161 "$1"
}

linux() {
	local arch
	case $(uname -m) in
	x86_64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) die "unknown architecture: $(uname -m)" ;;
	esac
	export GOOS=linux GOARCH=$arch CGO_ENABLED=1
	page
	mkdir -p bin "$DIST"
	gobuild bin/$APP
	wails3 task linux:generate:dotdesktop >/dev/null

	# AppImage: the one that updates itself. Wails' task would build the app
	# again, without the version: its steps, on this build.
	rm -f bin/*.AppImage
	(cd build/linux/appimage &&
		cp "$ROOT/bin/$APP" $APP && cp ../../appicon.png $APP.png &&
		wails3 generate appimage -binary $APP -icon $APP.png -desktopfile ../$APP.desktop \
			-outputdir "$ROOT/bin" -builddir "$ROOT/build/linux/appimage/build" >/dev/null &&
		rm -rf $APP $APP.png build)
	mv "$(ls bin/*.AppImage | head -1)" "$DIST/$APP-linux-$arch.AppImage"
	appimage_licenses "$DIST/$APP-linux-$arch.AppImage"

	# .deb and .rpm, from a copy of nfpm's settings with the version, and the
	# signing key for the .rpm.
	local config keys
	config=$(mktemp --suffix=.yaml)
	sed -E "s/^version: .*/version: \"$VERSION\"/" build/linux/nfpm/nfpm.yaml >"$config"
	if [[ -n ${GPG_KEY_FILE:-} ]]; then
		keys=$(mktemp -d)
		# shellcheck disable=SC2064 # keys is gone when the trap runs
		trap "rm -rf '$keys'" EXIT
		signing_key "$keys/signing.asc"
		printf 'rpm:\n  signature:\n    key_file: %s\n' "$keys/signing.asc" >>"$config"
	else
		echo "release: .rpm not signed (no GPG_KEY_FILE)" >&2
	fi
	rm -f bin/*.deb bin/*.rpm
	wails3 tool package -name $APP -format deb -config "$config" -out bin >/dev/null
	wails3 tool package -name $APP -format rpm -config "$config" -out bin >/dev/null
	rm "$config"
	[[ -z ${keys:-} ]] || rm -rf "$keys"
	local rpmarch=x86_64
	[[ $arch == arm64 ]] && rpmarch=aarch64
	mv bin/*.deb "$DIST/$APP-$VERSION-linux-$arch.deb"
	mv bin/*.rpm "$DIST/$APP-$VERSION-linux-$rpmarch.rpm"
}

# appimage_licenses adds the licenses to an AppImage: ours, and those of the
# system's libraries, known only once linuxdeploy copied them. Wails packs
# the AppImage itself: it is unpacked, then packed again after the same
# runtime.
appimage_licenses() (
	image=$1
	dir=$(mktemp -d)
	trap 'rm -rf "$dir"' EXIT
	(cd "$dir" && "$image" --appimage-extract >/dev/null)
	build/linux/appimage/system-licenses.sh "$dir/squashfs-root"
	cp frontend/dist/THIRD_PARTY_LICENSES.txt "$dir/squashfs-root/usr/share/doc/BusyPeople/"
	# Unpacked, the folders are for their owner only: for everyone again.
	chmod -R u=rwX,go=rX "$dir/squashfs-root"
	head -c "$("$image" --appimage-offset)" "$image" >"$dir/image"
	mksquashfs "$dir/squashfs-root" "$dir/files" -root-owned -noappend -comp zstd -quiet -no-progress
	cat "$dir/files" >>"$dir/image"
	chmod 755 "$dir/image"
	mv "$dir/image" "$image"
)

# signing_key writes GPG_KEY_FILE's signing key at $1, without its
# passphrase: nfpm can't unlock a subkey whose primary key is not in the
# file ("signing key is encrypted"). A key that is not in the public key we
# publish is refused: nobody could check its signatures. It runs in a
# subshell, with a keyring of its own that it removes.
signing_key() (
	umask 077
	GNUPGHOME=$(mktemp -d)
	export GNUPGHOME
	trap 'gpgconf --kill all; rm -rf "$GNUPGHOME"' EXIT

	gpg --batch --quiet --pinentry-mode loopback --passphrase '' --import "$GPG_KEY_FILE"
	local primary key export=--export-secret-subkeys
	primary=$(gpg --batch --list-secret-keys --with-colons | awk -F: '/^fpr/ && !n++ { print $10 }')
	# The last key that signs and whose secret part is there (+): a subkey,
	# or the primary key when no subkey signs.
	key=$(gpg --batch --list-secret-keys --with-colons | awk -F: '
		/^(sec|ssb)/ { sign = $12 ~ /s/ && $15 == "+" }
		/^fpr/ { if (sign) found = $10; sign = 0 }
		END { print found }')
	[[ -n $key ]] || die "GPG_KEY_FILE has no signing key"
	local public=${GPG_PUBLIC_KEY:-build/signing.pub.asc} published
	[[ -f $public ]] || die "no $public: export the signing key's public key, see RELEASING.md"
	published=$(gpg --batch --show-keys --with-colons "$public" | awk -F: '/^fpr/ { print $10 }')
	grep -qxF "$key" <<<"$published" || die "the signing key $key is not in $public: export the public key again"
	[[ $key != "$primary" ]] || export=--export-secret-keys

	# The old passphrase, then the new one, empty, and its confirmation.
	# Without the primary key, gpg says it fails once it has changed the
	# subkeys: the signature below tells whether it worked.
	if [[ -n ${GPG_PASSPHRASE:-} ]]; then
		printf '%s\n\n\n' "$GPG_PASSPHRASE" |
			gpg --batch --quiet --no-tty --pinentry-mode loopback --command-fd 0 --passwd "$primary" 2>/dev/null || true
	fi
	gpgconf --kill gpg-agent
	echo test | gpg --batch --quiet --pinentry-mode error --local-user "$key!" --detach-sign >/dev/null ||
		die "the signing key can't sign: check GPG_KEY_FILE and GPG_PASSPHRASE"
	gpg --batch --quiet --pinentry-mode error --armor "$export" "$key!" >"$1"
)

# checksums writes the SHA-256 of the files in dist/ in checksums.txt, and
# signs it: the signature covers every file, through its checksum.
checksums() (
	cd "$DIST" 2>/dev/null || die "no dist/: build the files first"
	rm -f checksums.txt checksums.txt.asc
	local files=() file sum=(sha256sum)
	command -v sha256sum >/dev/null || sum=(shasum -a 256)
	for file in *; do
		[[ -f $file && $file != *.json ]] && files+=("$file")
	done
	((${#files[@]})) || die "no files in dist/"
	"${sum[@]}" "${files[@]}" >checksums.txt
	if [[ -z ${GPG_KEY_FILE:-} ]]; then
		echo "release: checksums.txt not signed (no GPG_KEY_FILE)" >&2
		return
	fi
	local keys
	keys=$(mktemp -d)
	export GNUPGHOME=$keys/gnupg
	trap 'gpgconf --kill all; rm -rf "$keys"' EXIT
	mkdir -m 700 "$GNUPGHOME"
	(cd "$ROOT" && signing_key "$keys/signing.asc")
	# It is the only secret key there.
	gpg --batch --quiet --import "$keys/signing.asc"
	gpg --batch --quiet --pinentry-mode error --digest-algo SHA256 \
		--armor --detach-sign --output checksums.txt.asc checksums.txt
)

# manifest writes the channels' manifests for the updates' files in dist/:
# a beta writes beta.json only; a stable release both, for those on beta
# get it too (it is newer than their last beta).
manifest() {
	local url=${1%/} files=() file
	[[ -n $url ]] || die "manifest needs the files' URL"
	[[ -f ${UPDATES_PRIVATE_KEY:-} ]] || die "manifest needs UPDATES_PRIVATE_KEY"
	for file in "$DIST"/$APP-darwin-universal.zip "$DIST"/$APP-windows-*.exe "$DIST"/$APP-linux-*.AppImage; do
		[[ -f $file ]] && files+=("$file")
	done
	((${#files[@]})) || die "no updates' files in dist/"
	local channels=(beta)
	[[ $VERSION == *-* ]] || channels=(stable beta)
	for channel in "${channels[@]}"; do
		wails3 updater manifest -version "$VERSION" -channel "$channel" -name "$APP $VERSION" \
			-key "$UPDATES_PRIVATE_KEY" -url-prefix "$url/" -output "$DIST/$channel.json" "${files[@]}"
		if [[ -f ${UPDATES_PUBLIC_KEY:-build/updates.pub} ]]; then
			wails3 updater verify -manifest "$DIST/$channel.json" -dir "$DIST" \
				-publickey "${UPDATES_PUBLIC_KEY:-build/updates.pub}"
		fi
	done
}

[[ $# -ge 2 ]] || usage
TARGET=$1 VERSION=$2
version "$VERSION"
# Windows' version numbers are numbers only: 1.3.0 for 1.3.0-beta.1.
NUMERIC=${VERSION%%-*}

case $TARGET in
darwin | windows | linux)
	KEY=$(update_key)
	"$TARGET"
	echo "release: $TARGET $VERSION in dist/:" && ls -1 "$DIST"
	;;
manifest) manifest "${3:-}" ;;
checksums) checksums ;;
*) usage ;;
esac
