#!/bin/sh
# Installs the miese.gg LAN client for macOS from the hub {{.URL}}
set -eu

# A function, so that an incomplete download of this script does nothing.
main() {
  if [ "$(uname -s)" != Darwin ]; then
    echo "This script is for macOS. For other systems, open {{.URL}} in a browser." >&2
    exit 1
  fi
  if pgrep -x miesegg >/dev/null; then
    echo "The miese.gg LAN client is running. Quit it first, then try again." >&2
    exit 1
  fi
  target="$HOME/Applications/miese.gg LAN client.app"
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT

  echo "Downloading the miese.gg LAN client {{.Version}} ..."
  curl -fsS -o "$work/client.tar.gz" "{{.URL}}/download/macos"
  if ! echo "{{.SHA256}}  $work/client.tar.gz" | shasum -a 256 -c - >/dev/null 2>&1; then
    echo "The download is damaged, or a new version has just appeared. Try again." >&2
    exit 1
  fi
  mkdir "$work/new"
  tar -xzf "$work/client.tar.gz" -C "$work/new"
  test -d "$work/new/miese.gg LAN client.app"

  mkdir -p "$HOME/Applications"
  if [ -e "$target" ]; then mv "$target" "$work/old"; fi
  mv "$work/new/miese.gg LAN client.app" "$target"
  echo "Installed in $target"
  open "$target"
}
main
