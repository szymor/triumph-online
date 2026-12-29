#!/usr/bin/env bash
# Runs every check and builds every platform into build/, or only the parts that are named:
#   scripts/check.sh [style] [builds] [extraction] [rules] [client] [others]
# GitHub runs each part on a computer of its own.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "FAILED: $*" >&2; exit 1; }

declare -A jobs
start() { local name=$1; shift; "$@" & jobs[$name]=$!; }

style() {
	local unformatted pkg deps
	unformatted=$(gofmt -l assets cmd internal)
	[ -z "$unformatted" ] || fail "run gofmt on: $unformatted"
	# The rules and the server must stay free of graphics code.
	for pkg in ./internal/sim ./cmd/triumph-server; do
		deps=$(go list -deps "$pkg")
		if grep -q hajimehoshi/ebiten <<<"$deps"; then fail "$pkg depends on Ebitengine"; fi
	done
	start "vet" go vet ./...
}

builds() {
	mkdir -p build
	start "Linux client" go build -o build/triumph ./cmd/triumph
	start "Windows client" env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags=-H=windowsgui -o build/triumph.exe ./cmd/triumph
	start "browser client" env GOOS=js GOARCH=wasm go build -o build/triumph.wasm ./cmd/triumph
	start "Linux server" env CGO_ENABLED=0 go build -o build/triumph-server ./cmd/triumph-server
	start "Windows server" env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o build/triumph-server.exe ./cmd/triumph-server
}

extraction() { start "extraction test" python3 -m unittest discover -q tools/extract; }

# Whole games on every level take minutes, and longer on a slow computer.
rules() { start "test of the rules" go test -timeout 30m ./internal/sim; }

client() { start "test of the client" go test ./internal/client; }

others() {
	local packages
	packages=$(go list ./... | grep -v -e /internal/sim$ -e /internal/client$)
	# shellcheck disable=SC2086
	start "other tests" go test $packages
}

for part in "${@:-all}"; do
	case $part in
	all) style; builds; extraction; rules; client; others ;;
	style | builds | extraction | rules | client | others) "$part" ;;
	*) fail "there is no part $part" ;;
	esac
done

failed=()
for name in "${!jobs[@]}"; do
	wait "${jobs[$name]}" || failed+=("$name")
done
[ ${#failed[@]} -eq 0 ] || fail "$(IFS=,; echo "${failed[*]}")"
echo "All checks passed."
