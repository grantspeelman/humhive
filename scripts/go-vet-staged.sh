#!/bin/bash
# Runs go vet on each package that contains one of the given Go files.
# go vet runs inside each package's directory, so it finds the right module
# wherever it lives (for example backend/ with its own go.mod).
set -euo pipefail

status=0
while IFS= read -r -d '' dir; do
  [ -d "$dir" ] || continue
  (cd "$dir" && go vet .) || status=1
done < <(for f in "$@"; do printf '%s\0' "$(dirname "$f")"; done | sort -zu)

exit "$status"
