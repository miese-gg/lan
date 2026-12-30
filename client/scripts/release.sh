#!/bin/bash
# Builds the client for one system and packs it into release/hub/, the folder that a hub distributes.
#   scripts/release.sh windows   needs MinGW, Python, and the Rust target x86_64-pc-windows-gnu
#   scripts/release.sh linux     needs Docker; builds on an old Ubuntu, so that it runs on most systems
#   scripts/release.sh macos     needs a Mac; builds one client for Apple and Intel processors
# The version comes from the newest Git tag. To choose another one: VERSION=0.2.0-dev.1 scripts/release.sh linux
set -euo pipefail
cd "$(dirname "$(realpath "$0")")/.."

version=${VERSION:-$(../scripts/version.sh)}
settings="{\"version\":\"$version\"}"
system=${1:-}
folder=release/$system
case $system in
windows)
  targets=x86_64-pc-windows-gnu
  npm run app:build -- --config "$settings" --no-bundle --target $targets
  python3 scripts/check-windows.py src-tauri/target/$targets/release/miesegg.exe
  rm -rf "$folder"
  mkdir -p "$folder"
  cp src-tauri/target/$targets/release/{miesegg.exe,WebView2Loader.dll} "$folder/"
  ;;
linux)
  targets=x86_64-unknown-linux-gnu
  rm -rf "$folder"
  mkdir -p "$folder"
  # Unpacked here, so that the file belongs to you even if DOCKER is "sudo docker".
  ${DOCKER:-docker} build --file scripts/linux.Dockerfile --build-arg "VERSION=$version" --output type=tar,dest=- . | tar -x -C "$folder"
  test -x "$folder/miesegg"
  ;;
macos)
  if [ "$(uname -s)" != Darwin ]; then
    echo "The macOS client can only be built on a Mac. See README.md." >&2
    exit 1
  fi
  targets="aarch64-apple-darwin x86_64-apple-darwin"
  npm run app:build -- --config "$settings" --bundles app --target universal-apple-darwin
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
hub=release/hub
# Archives of different versions must never be mixed.
[ "$(cat $hub/VERSION 2>/dev/null)" = "$version" ] || rm -rf $hub
mkdir -p $hub
case $system in
windows) (cd "$folder" && rm -f ../hub/windows.zip && python3 -m zipfile -c ../hub/windows.zip *) ;;
# The archives must not contain the names of the user who built them.
linux) tar -czf $hub/linux.tar.gz -C "$folder" --owner=0 --group=0 --numeric-owner . ;;
macos) COPYFILE_DISABLE=1 tar -czf $hub/macos.tar.gz -C "$folder" --uid 0 --gid 0 --uname "" --gname "" . ;;
esac
echo "$version" >$hub/VERSION
ls -lh $hub
echo "The hub of this repository offers version $version after its next start: make run-hub"
