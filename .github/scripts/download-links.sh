#!/usr/bin/env bash
# Prints the table of a release's downloads, one link for each system, for
# its notes: nobody has to find their file in the release's assets.
#
#   .github/scripts/download-links.sh <release url> [version]
#
# The release's URL is https://github.com/<repository>/releases/download/<tag>.
# With a version, the links are to that version's files. Without one, they are
# to the copies on the `updates` release, whose names never change.
set -euo pipefail

url=${1:?the URL of the release\'s files}
name=BusyPeople${2:+-$2}

cat <<EOF
## Download

| Your computer | File |
| --- | --- |
| Mac (macOS 13 or later) | [Download for macOS]($url/$name.dmg) |
| Windows 10 or later (Intel, AMD) | [Download for Windows]($url/$name-setup.exe) |
| Linux, any distribution, updates itself | AppImage: [Intel, AMD]($url/BusyPeople-linux-amd64.AppImage) · [ARM]($url/BusyPeople-linux-arm64.AppImage) |
| Ubuntu, Debian | .deb: [Intel, AMD]($url/$name-linux-amd64.deb) · [ARM]($url/$name-linux-arm64.deb) |
| Fedora | .rpm: [Intel, AMD]($url/$name-linux-x86_64.rpm) · [ARM]($url/$name-linux-aarch64.rpm) |

[How to install the app](https://docs.busypeople.app/en/apps/desktop/)
EOF
