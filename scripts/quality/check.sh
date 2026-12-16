#!/bin/sh
set -eu
sh scripts/quality/format-test.sh
sh scripts/quality/format.sh
go run ./cmd/nancygen -dir examples/generated -check
go run ./cmd/parity --root .
for module in . research/http research/support research.tmp; do
  (
    cd "$module"
    go build -p 1 ./...
    go vet -p 1 ./...
    go test -p 1 -parallel 1 ./...
    go test -race -p 1 -parallel 1 ./...
  )
done
go test -run '^$' -fuzz '^FuzzCapturedPathRoundTrip$' -fuzztime 3s -parallel 1 .
sh scripts/quality/crap.sh
