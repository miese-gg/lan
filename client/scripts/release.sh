#!/bin/bash
# Builds the folders that an admin publishes on the hub as "miese.gg app".
#   scripts/release.sh windows   needs MinGW and the Rust target x86_64-pc-windows-gnu
#   scripts/release.sh linux     needs Docker; builds on an old Ubuntu, so that it runs on most systems
set -euo pipefail
cd "$(dirname "$(realpath "$0")")/.."

system=${1:-}
folder=release/$system
case $system in
windows)
  target=x86_64-pc-windows-gnu
  npm run app:build -- --no-bundle --target $target
  rm -rf "$folder"
  mkdir -p "$folder"
  cp src-tauri/target/$target/release/{miesegg.exe,WebView2Loader.dll} "$folder/"
  ;;
linux)
  target=x86_64-unknown-linux-gnu
  rm -rf "$folder"
  docker build --file scripts/linux.Dockerfile --output "$folder" .
  ;;
*)
  echo "Usage: scripts/release.sh windows | linux" >&2
  exit 2
  ;;
esac
node scripts/licenses.mjs $target >"$folder/THIRD-PARTY-LICENSES.txt"
echo
ls -lh "$folder"
echo "Choose the folder $PWD/$folder on the Publish page."
