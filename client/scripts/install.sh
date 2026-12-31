#!/bin/bash
# Installs the Linux client for your user, without sudo: it must be able to update itself.
#   scripts/install.sh [linux.tar.gz]
set -euo pipefail
archive=${1:-$(dirname "$(realpath "$0")")/../release/hub/linux.tar.gz}
folder=$HOME/.local/opt/miesegg
link=$HOME/.local/bin/miesegg

if [ "$(uname -s)" != Linux ]; then
  echo "This is only for Linux. See client/README.md for other systems." >&2
  exit 1
fi
if [ "$(id -u)" = 0 ]; then
  echo "Run this without sudo. The client belongs to your own user." >&2
  exit 1
fi
if [ ! -f "$archive" ]; then
  echo "There is no $archive." >&2
  echo "Build it with make release-linux, or use a download: make install ARCHIVE=\$HOME/Downloads/linux.tar.gz" >&2
  exit 1
fi
if [ -e "$link" ] && [ ! -L "$link" ]; then
  echo "$link already exists and is not a link. Remove it first." >&2
  exit 1
fi
tar -tzf "$archive" ./miesegg >/dev/null # Fails before anything changes.

mkdir -p "$folder" "$(dirname "$link")"
tar -xzf "$archive" -C "$folder"
ln -sfn "$folder/miesegg" "$link"
echo "Installed in $folder. Start it with $link; after that, it is also in the start menu."
