#!/usr/bin/env bash
# Runs every check and builds every platform into build/.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "FAILED: $*" >&2; exit 1; }

unformatted=$(gofmt -l assets cmd internal)
[ -z "$unformatted" ] || fail "run gofmt on: $unformatted"

# The rules and the server must stay free of graphics code.
for pkg in ./internal/sim ./cmd/triumph-server; do
	deps=$(go list -deps "$pkg")
	if grep -q hajimehoshi/ebiten <<<"$deps"; then fail "$pkg depends on Ebitengine"; fi
done

mkdir -p build
declare -A jobs
start() { local name=$1; shift; "$@" & jobs[$name]=$!; }

start "vet" go vet ./...
start "test" go test ./...
start "extraction test" python3 -m unittest discover -q tools/extract
start "Linux client" go build -o build/triumph ./cmd/triumph
start "Windows client" env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags=-H=windowsgui -o build/triumph.exe ./cmd/triumph
start "browser client" env GOOS=js GOARCH=wasm go build -o build/triumph.wasm ./cmd/triumph
start "Linux server" env CGO_ENABLED=0 go build -o build/triumph-server ./cmd/triumph-server
start "Windows server" env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o build/triumph-server.exe ./cmd/triumph-server

failed=()
for name in "${!jobs[@]}"; do
	wait "${jobs[$name]}" || failed+=("$name")
done
[ ${#failed[@]} -eq 0 ] || fail "$(IFS=,; echo "${failed[*]}")"
echo "All checks passed."
