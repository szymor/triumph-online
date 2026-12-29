#!/usr/bin/env bash
# Builds the downloads of a version into build/release/. It publishes nothing.
#   scripts/release.sh 0.1.0
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "FAILED: $*" >&2; exit 1; }

version=${1:-}
[[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || fail "give a version such as 0.1.0"
[ -z "$(git status --porcelain)" ] || [ -n "${ALLOW_CHANGES:-}" ] || fail "commit your changes first"

out=build/release
rm -rf "$out"
mkdir -p "$out"
flags="-s -w -X github.com/szymor/triumph-online/internal/release.Version=$version"

# notices FOLDER PACKAGE: the licences of everything that is built into the program
notices() {
	{
		echo "This program contains the following libraries."
		go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' "$2" | sort -u |
			while read -r path number dir; do
				files=$(find "$dir" -maxdepth 1 -iname 'licen[sc]e*' -o -maxdepth 1 -iname 'copying*' -o -maxdepth 1 -iname 'notice*' | sort)
				[ -n "$files" ] || fail "$path has no licence file"
				printf '\n================ %s %s\n\n' "$path" "$number"
				while read -r f; do cat "$f"; echo; done <<<"$files"
			done
		printf '\n================ Go\n\n'
		# Some Linux distributions keep it in another place.
		cat "$(go env GOROOT)/LICENSE" 2>/dev/null || cat /usr/share/licenses/go/LICENSE
	} >"$1/LIBRARIES.txt"
}

# pack NAME OS ARCH PACKAGE PROGRAM EXTRA_FLAGS FILES...
pack() {
	local name=triumph-online-$1 os=$2 arch=$3 package=$4 program=$5 extra=$6
	shift 6
	local dir=$out/$name
	mkdir "$dir"
	# Without cgo, the program does not depend on the C library of this computer.
	env GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -ldflags="$flags $extra" -o "$dir/$program" "$package"
	cp LICENSE CREDITS.md "$@" "$dir/"
	GOOS=$os GOARCH=$arch CGO_ENABLED=0 notices "$dir" "$package"
	if [ "$os" = windows ]; then
		python3 -m zipfile -c "$out/$name.zip" "$dir"
	else
		tar -C "$out" --owner=0 --group=0 --sort=name -czf "$out/$name.tar.gz" "$name"
	fi
	rm -r "$dir"
	echo "built $name"
}

pack "$version-linux-amd64" linux amd64 ./cmd/triumph triumph "" README.md
pack "$version-windows-amd64" windows amd64 ./cmd/triumph triumph.exe -H=windowsgui README.md
for arch in amd64 arm64; do
	pack "server-$version-linux-$arch" linux "$arch" ./cmd/triumph-server triumph-server "" \
		docs/hosting.md deploy/server.conf deploy/triumph-online.service
done
pack "server-$version-windows-amd64" windows amd64 ./cmd/triumph-server triumph-server.exe "" docs/hosting.md deploy/server.conf

(cd "$out" && sha256sum triumph-online-* >SHA256SUMS && cat SHA256SUMS)
