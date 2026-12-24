#!/usr/bin/env bash
# Releases the checked out commit of FROM (next or main) as VERSION: see
# .github/workflows/release.yml, which runs it.
#
# needs: a checkout of FROM with the whole history and the tags, GH_TOKEN
# (the release bot's token), BOT (its name), GITHUB_REPOSITORY,
# GITHUB_SERVER_URL
set -euo pipefail

commit=$(git rev-parse HEAD)
tagged=$(git rev-parse -q --verify "refs/tags/${VERSION}^{commit}") || tagged=''
# Run again after a hotfix was tagged but not merged back, only the merge is
# left to do.
if [ -n "$tagged" ] && { [ "$FROM" != main ] || [ "$tagged" != "$commit" ]; }; then
	echo "${VERSION} is already tagged"
	exit 1
fi

# A release of next, beta or not, has every hotfix of main.
if [ "$FROM" = next ] && ! git merge-base --is-ancestor origin/main HEAD; then
	echo "main has commits next lacks (a hotfix?): merge main into next first"
	exit 1
fi
# Never forced: main must be able to fast-forward to next. It moves before
# the tag, as the publish workflow refuses a tag that is not on main. A beta
# (v1.3.0-beta.1) leaves main alone: it's tagged on next.
if [ "$FROM" = next ] && [[ $VERSION != *-* ]]; then
	if ! gh api -X PATCH "repos/${GITHUB_REPOSITORY}/git/refs/heads/main" \
		-f sha="$commit" -F force=false >/dev/null; then
		echo "main can't fast-forward to ${commit}: if it moved meanwhile, merge main into next, then release again"
		exit 1
	fi
fi
if [ -n "$tagged" ]; then
	echo "${VERSION} is already tagged: only merging main back into next"
else
	"$(dirname "$0")/create-tag.sh" "$VERSION" "$commit"
fi
[ "$FROM" = main ] || exit 0

# A hotfix goes back into next with a real merge commit (a squashed one would
# stop main from fast-forwarding to next). The release is already out here: if
# this fails, run it again, or merge by hand after a conflict.
by_hand="${VERSION} is released, but main must be merged into next by hand (see Releases in CONTRIBUTING.md)"
git config core.hooksPath /dev/null
git config user.name "${BOT}[bot]"
git config user.email "${BOT}[bot]@users.noreply.github.com"
git fetch --quiet origin main next || {
	echo "$by_hand"
	exit 1
}
git switch --quiet --detach origin/next
if git merge-base --is-ancestor origin/main HEAD; then
	echo "next already has everything main has"
	exit 0
fi
if ! git merge --no-ff -m "chore: merge ${VERSION} back into next" origin/main; then
	echo "conflicts in:"
	git diff --name-only --diff-filter=U
	echo "$by_hand"
	exit 1
fi
# Pushed as the release bot (gh reads GH_TOKEN), without the read-only token
# that actions/checkout set as a header.
if ! git -c "http.${GITHUB_SERVER_URL}/.extraheader=" \
	-c credential.helper= -c credential.helper='!gh auth git-credential' \
	push origin HEAD:refs/heads/next; then
	echo "${VERSION} is released, but the push to next failed: run the workflow again with the same inputs to merge main back"
	exit 1
fi
