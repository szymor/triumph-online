#!/usr/bin/env bash
# Builds the browser version into internal/web/game/. A server that is built afterwards contains it.
set -euo pipefail
cd "$(dirname "$0")/.."

export GOOS=js GOARCH=wasm CGO_ENABLED=0
out=internal/web/game
mkdir -p build
go build -trimpath -ldflags="-s -w" -o build/triumph.wasm ./cmd/triumph
gzip -9nc build/triumph.wasm >"$out/triumph.wasm.gz"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
{
	printf 'Triumph Online is free software. Its source code is at https://github.com/szymor/triumph-online\n\n'
	cat CREDITS.md
	printf '\n================ Triumph Online\n\n'
	cat LICENSE
	echo
	scripts/notices.sh ./cmd/triumph
} >"$out/licences.txt"
echo "built the browser version, $(($(stat -c %s "$out/triumph.wasm.gz") / 1000000)) MB"
