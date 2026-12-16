#!/bin/sh
set -eu
fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT
printf '#!/bin/sh\necho formatter-failed >&2\nexit 42\n' > "$fixture/gofmt"
chmod +x "$fixture/gofmt"
if PATH="$fixture:$PATH" sh scripts/quality/format.sh; then
  echo "formatter failure incorrectly passed" >&2
  exit 1
fi
printf '#!/bin/sh\necho unformatted.go\n' > "$fixture/gofmt"
if PATH="$fixture:$PATH" sh scripts/quality/format.sh; then exit 1; fi
printf '#!/bin/sh\nexit 0\n' > "$fixture/gofmt"
PATH="$fixture:$PATH" sh scripts/quality/format.sh
