#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp ../../02-how_to_build_a_recursive_agent/final/{agent,executor,harness,loop,meta}.go "$work/"
cp ../../02-how_to_build_a_recursive_agent/final/{go.mod,go.sum} "$work/"
cp _harness/terminal.go "$work/terminal.go"
out="$PWD/terminal-agent"
cd "$work"
CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -o "$out" .

cd - >/dev/null
CGO_ENABLED=0 GOOS=linux go build -o freehand-agent ./cmd/freehand
