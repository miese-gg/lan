#!/bin/bash
# Copies the data folder of the hub in Docker into backups/. Started by: make backup
set -euo pipefail
cd "$(dirname "$(realpath "$0")")/.."
data=${1:?Usage: deploy/backup.sh <data folder>}
read -ra docker <<<"${DOCKER:-docker}"

if [ ! -f "$data/hub.db" ]; then
  echo "There is no hub in $data." >&2
  exit 1
fi
mkdir -p backups
chmod 700 backups # It contains accounts and the hub's own key.
target=backups/$(date +%F-%H%M%S)

# Copies of a running database can be damaged.
running=$("${docker[@]}" compose ps --quiet --status running hub)
finish() {
  rm -rf "$target.unfinished"
  [ -z "$running" ] || "${docker[@]}" compose start hub
}
trap finish EXIT
[ -z "$running" ] || "${docker[@]}" compose stop hub

cp -a "$data" "$target.unfinished"
mv -T "$target.unfinished" "$target"
echo "Saved $(du -sh "$target" | cut -f1) in hub/$target. Keep a copy on another computer."
