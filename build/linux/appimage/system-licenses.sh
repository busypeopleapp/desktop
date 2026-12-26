#!/usr/bin/env bash
# Writes the licenses of the system's libraries an AppImage brings (GTK,
# WebKitGTK...), in usr/share/doc/BusyPeople/SYSTEM_LIBRARIES.txt of its
# folder: each package, its version and where its sources are, its copyright
# file, then the full texts those only name. Runs on the Debian or Ubuntu the
# AppImage was built on, whose packages the libraries come from.
#
#   build/linux/appimage/system-licenses.sh <AppDir>
set -euo pipefail

appdir=$1
app=$appdir/usr/bin/BusyPeople
out=$appdir/usr/share/doc/BusyPeople/SYSTEM_LIBRARIES.txt

die() {
	echo "system-licenses: $*" >&2
	exit 1
}

command -v readelf >/dev/null || die "needs readelf (binutils)"

# shellcheck disable=SC1091
case $(. /etc/os-release && echo "$ID") in
ubuntu) sources='https://launchpad.net/ubuntu/+source/%s/%s' ;;
debian) sources='https://sources.debian.org/src/%s/%s/' ;;
*) die "needs Debian or Ubuntu" ;;
esac

# The build ID of an ELF file, which stays the same in the AppImage's copy.
build_id() {
	readelf --notes "$1" 2>/dev/null | awk '/Build ID:/ { print $3 }' || true
}

# The packages of every library and program but the app: those that have a
# file of the same name and build ID. The name alone isn't enough: a browser
# installed on the same system brings its own copies of some libraries.
packages=$(
	find "$appdir" -type f ! -path "$app" | while read -r file; do
		[[ $(head -c 4 "$file" | tr -d '\0') == $'\x7fELF' ]] || continue
		name=$(basename "$file")
		id=$(build_id "$file")
		[[ -n $id ]] || die "no build ID in $name"
		found=$(
			dpkg-query -S "*/$name" 2>/dev/null | grep -v '^diversion' | while IFS= read -r line; do
				path=/${line#*: /}
				[[ $(basename "$path") == "$name" && $(build_id "$path") == "$id" ]] || continue
				echo "${line%%: /*}" | tr ',' '\n' | cut -d: -f1 | tr -d ' '
			done || true
		)
		[[ -n $found ]] || die "no package has $name"
		echo "$found"
	done | sort -u
)
[[ -n $packages ]] || die "no library in $appdir"

mkdir -p "$(dirname "$out")"
{
	cat <<-'TEXT'


		SYSTEM LIBRARIES OF THE APPIMAGE

		This AppImage also contains libraries of the Linux distribution it was
		built on, changed only to find each other inside the AppImage. Each
		keeps its own license, below. Many are under the GNU LGPL: you may
		replace them with your own versions (extract the AppImage with
		--appimage-extract, change the files in usr/lib, and start AppRun). The
		complete source code of each, at the version used, is at the address
		given with it.

	TEXT
	for package in $packages; do
		read -r source version < <(dpkg-query -W -f '${source:Package} ${source:Version}\n' "$package" | head -1)
		# shellcheck disable=SC2059 # the format is one of the two above
		printf "%s %s\n  $sources\n" "$package" "$version" "$source" "$version"
	done
	for package in $packages; do
		copyright=/usr/share/doc/$package/copyright
		[[ -f $copyright ]] || die "no copyright file for $package"
		printf '\n\n================================================================\n%s\n\n' "$package"
		cat "$copyright"
	done
	# The licenses the copyright files point to instead of quoting.
	for license in /usr/share/common-licenses/*; do
		[[ -L $license ]] && continue
		printf '\n\n================================================================\n%s\n\n' "$license"
		cat "$license"
	done
} >"$out"
