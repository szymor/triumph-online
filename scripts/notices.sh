#!/usr/bin/env bash
# Prints the licences of everything that is built into a program: scripts/notices.sh PACKAGE
# GOOS and GOARCH choose the platform.
set -euo pipefail
cd "$(dirname "$0")/.."

echo "This program contains the following libraries."
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' "$1" | sort -u |
	while read -r path number dir; do
		files=$(find "$dir" -maxdepth 1 -iname 'licen[sc]e*' -o -maxdepth 1 -iname 'copying*' -o -maxdepth 1 -iname 'notice*' | sort)
		[ -n "$files" ] || { echo "FAILED: $path has no licence file" >&2; exit 1; }
		printf '\n================ %s %s\n\n' "$path" "$number"
		while read -r f; do cat "$f"; echo; done <<<"$files"
	done
printf '\n================ Go\n\n'
# Some Linux distributions keep it in another place.
cat "$(go env GOROOT)/LICENSE" 2>/dev/null || cat /usr/share/licenses/go/LICENSE
