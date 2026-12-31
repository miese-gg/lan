#!/bin/sh
# Prints the section of one version from CHANGELOG.md: scripts/changelog.sh 0.1.2
version=${1:?Usage: scripts/changelog.sh <version>}
text=$(awk -v start="## [$version]" '
  index($0, "## [") == 1 || /^\[.*\]: / { inside = index($0, start) == 1; next }
  inside { print }
' "$(dirname "$0")/../CHANGELOG.md")
if [ -z "$text" ]; then
  echo "CHANGELOG.md has no section for $version." >&2
  exit 1
fi
echo "$text"
