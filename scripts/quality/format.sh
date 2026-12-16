#!/bin/sh
set -eu
output=$(gofmt -l .)
if [ -n "$output" ]; then
  printf '%s\n' "$output" >&2
  exit 1
fi
