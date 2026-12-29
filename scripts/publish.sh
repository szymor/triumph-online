#!/usr/bin/env bash
# Publishes the downloads from scripts/release.sh on GitHub, and then removes the older releases, so that
# only the newest one is left. GitHub runs this. With -n, it only prints the notes.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "FAILED: $*" >&2; exit 1; }

version=$(git rev-parse HEAD | cut -c1-7)
tag=build-$version
page=https://github.com/${GITHUB_REPOSITORY:-szymor/triumph-online}
files=build/release

(cd "$files" && sha256sum --quiet -c SHA256SUMS) || fail "the downloads are damaged"
[ -f "$files/triumph-online-$version-linux-amd64.tar.gz" ] || fail "run scripts/release.sh for this commit first"

# What a player gets has to know its version.
trial=$(mktemp -d)
trap 'rm -r "$trial"' EXIT
tar -C "$trial" -xzf "$files/triumph-online-server-$version-linux-amd64.tar.gz"
"$trial/triumph-online-server-$version-linux-amd64/triumph-server" -version | grep -q "version $version$" || fail "wrong version"

old=$(gh release list --limit 100 --json tagName -q '.[].tagName' | grep '^build-[0-9a-f]\{7\}$' || true)
! grep -qx "$tag" <<<"$old" || fail "$tag is already published"
protocol=$(sed -n 's/^const Version = \([0-9]*\)$/\1/p' internal/protocol/protocol.go)
[ -n "$protocol" ] || fail "the protocol number is missing"

notes=$trial/notes.md
cat >"$notes" <<END
## Download

| | File |
|---|---|
| **Windows** | \`triumph-online-$version-windows-amd64.zip\` |
| **Linux** | \`triumph-online-$version-linux-amd64.tar.gz\` |

Unpack it and start \`triumph.exe\` or \`triumph\`. Windows may warn about an unknown publisher, because the program is not
signed. The files with \`server\` in their names are only for [hosting a server]($page/blob/$tag/docs/hosting.md) of your own.

Network protocol: $protocol. Games and servers with the same number work together.

END
# The newest of the older releases, if its commit is still part of the history.
last=
for t in $old; do
	if git merge-base --is-ancestor "$t" HEAD 2>/dev/null; then last=$t; break; fi
done
if [ -n "$last" ]; then
	printf '## Changes since `%s`\n\n' "${last#build-}" >>"$notes"
	git log --no-merges --format='- %s' "$last..HEAD" >>"$notes"
	echo >>"$notes"
fi
echo "This is an unofficial fan project, a remake of *Triumph! War 2099* by Anthony Lopes. See the [credits]($page/blob/$tag/CREDITS.md)." >>"$notes"

cat "$notes"
[ "${1:-}" != -n ] || exit 0

gh release create "$tag" "$files"/* --target "$(git rev-parse HEAD)" --title "Triumph Online $version" --notes-file "$notes" --latest
published=$(gh release view "$tag" --json isDraft,assets -q 'select(.isDraft | not) | .assets | length')
[ "$published" = "$(find "$files" -type f | wc -l)" ] || fail "some downloads are missing, so the older releases stay"
for t in $old; do
	gh release delete "$t" --cleanup-tag --yes
	echo "removed $t"
done
