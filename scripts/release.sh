#!/usr/bin/env bash
# Builds the downloads of the current commit into build/release/. It publishes nothing.
# The version is the hash of the commit, which Go also writes into the programs.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "FAILED: $*" >&2; exit 1; }

[ -z "$(git status --porcelain)" ] || fail "commit your changes first"
version=$(git rev-parse HEAD | cut -c1-7)

out=build/release
rm -rf "$out"
mkdir -p "$out"
flags="-s -w"

# pack NAME OS ARCH PACKAGE PROGRAM EXTRA_FLAGS FILES...
pack() {
	local name=triumph-online-$1 os=$2 arch=$3 package=$4 program=$5 extra=$6
	shift 6
	local dir=$out/$name
	mkdir "$dir"
	# Without cgo, the program does not depend on the C library of this computer.
	env GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -buildvcs=true -trimpath -ldflags="$flags $extra" -o "$dir/$program" "$package"
	cp LICENSE CREDITS.md "$@" "$dir/"
	if [ -f "$dir/README.md" ]; then
		# The pictures and the other documents are only on GitHub.
		sed -e '/^!\[/d' -e 's#](docs/#](https://github.com/szymor/triumph-online/blob/master/docs/#g' README.md | cat -s >"$dir/README.md"
	fi
	GOOS=$os GOARCH=$arch CGO_ENABLED=0 scripts/notices.sh "$package" >"$dir/LIBRARIES.txt"
	if [ "$os" = windows ]; then
		python3 -m zipfile -c "$out/$name.zip" "$dir"
	else
		tar -C "$out" --owner=0 --group=0 --sort=name -czf "$out/$name.tar.gz" "$name"
	fi
	rm -r "$dir"
	echo "built $name"
}

# The server contains the browser version.
scripts/web.sh

pack "$version-linux-amd64" linux amd64 ./cmd/triumph triumph "" README.md
pack "$version-windows-amd64" windows amd64 ./cmd/triumph triumph.exe -H=windowsgui README.md
for arch in amd64 arm64; do
	pack "server-$version-linux-$arch" linux "$arch" ./cmd/triumph-server triumph-server "" \
		docs/hosting.md deploy/server.conf deploy/triumph-online.service
done
pack "server-$version-windows-amd64" windows amd64 ./cmd/triumph-server triumph-server.exe "" docs/hosting.md deploy/server.conf

(cd "$out" && sha256sum triumph-online-* >SHA256SUMS && cat SHA256SUMS)
