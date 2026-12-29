#!/bin/bash
# Builds the folders that an admin publishes on the hub as "miese.gg LAN client".
#   scripts/release.sh windows   needs MinGW and the Rust target x86_64-pc-windows-gnu
#   scripts/release.sh linux     needs Docker; builds on an old Ubuntu, so that it runs on most systems
#   scripts/release.sh macos     needs a Mac; builds one client for Apple and Intel processors
set -euo pipefail
cd "$(dirname "$(realpath "$0")")/.."

system=${1:-}
folder=release/$system
case $system in
windows)
  targets=x86_64-pc-windows-gnu
  npm run app:build -- --no-bundle --target $targets
  rm -rf "$folder"
  mkdir -p "$folder"
  cp src-tauri/target/$targets/release/{miesegg.exe,WebView2Loader.dll} "$folder/"
  ;;
linux)
  targets=x86_64-unknown-linux-gnu
  rm -rf "$folder"
  mkdir -p "$folder"
  # Unpacked here, so that the file belongs to you even if DOCKER is "sudo docker".
  ${DOCKER:-docker} build --file scripts/linux.Dockerfile --output type=tar,dest=- . | tar -x -C "$folder"
  test -x "$folder/miesegg"
  ;;
macos)
  if [ "$(uname -s)" != Darwin ]; then
    echo "The macOS client can only be built on a Mac. See README.md." >&2
    exit 1
  fi
  targets="aarch64-apple-darwin x86_64-apple-darwin"
  npm run app:build -- --bundles app --target universal-apple-darwin
  rm -rf "$folder"
  mkdir -p "$folder"
  cp -R "src-tauri/target/universal-apple-darwin/release/bundle/macos/miese.gg LAN client.app" "$folder/"
  codesign --verify --deep --strict "$folder/miese.gg LAN client.app"
  ;;
*)
  echo "Usage: scripts/release.sh windows | linux | macos" >&2
  exit 2
  ;;
esac
# One or more words on purpose.
# shellcheck disable=SC2086
node scripts/licenses.mjs $targets >"$folder/THIRD-PARTY-LICENSES.txt"
cp ../LICENSE "$folder/LICENSE.txt"
echo
ls -lh "$folder"
if [ "$system" = macos ]; then
  COPYFILE_DISABLE=1 tar -czf release/macos.tar.gz -C release macos
  echo "Copy release/macos.tar.gz to the computer you publish from, and unpack it there."
else
  echo "Choose the folder $PWD/$folder on the Publish page."
fi
