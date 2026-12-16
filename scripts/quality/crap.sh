#!/bin/sh
set -eu
# Each module has its own import-path mapping and measured coverage.
for module in . research/http research/support research.tmp; do
  (
    cd "$module"
    go test -race -coverpkg=./... -coverprofile=coverage.out -covermode=atomic -p 1 -parallel 1 ./...
    # Nested independent modules are scanned in their own iteration below.
    set --
    if [ "$module" = . ]; then set -- --exclude '(^|/)research/'; fi
    go run github.com/padiazg/go-crap@v0.5.1 scan "$@" --threshold 30 --fail-above --missing pessimistic --coverage-profile coverage.out --no-progress --format json --output crap-report.json
  )
done
