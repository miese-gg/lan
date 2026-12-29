#!/bin/bash
# Runs all Rust tests, also those that need a hub, with a new hub in a temporary folder.
# Needs Go and the sqlite3 command.
set -euo pipefail
cd "$(dirname "$(realpath "$0")")/.."
work=$(mktemp -d)
hub=
trap '[ -z "$hub" ] || kill "$hub" 2>/dev/null; rm -rf "$work"' EXIT
(cd ../hub && CGO_ENABLED=0 go build -o "$work/hub" .)

# Most tests share this hub; the one for updates starts its own.
address=127.0.0.1:18095
export MIESE_PUBLIC_URL=http://$address MIESE_LISTEN=$address MIESE_DATA_DIR=$work/data
"$work/hub" version >/dev/null
"$work/hub" serve 2>"$work/log" &
hub=$!
until curl -sf "http://$address/api/meta" >/dev/null; do
  kill -0 "$hub" 2>/dev/null || { cat "$work/log" >&2; exit 1; }
  sleep 0.1
done

now=$(date +%s)000
invite() { # role, code
  local hash readable=NULL
  hash=$(printf %s "$2" | sha256sum | cut -d' ' -f1)
  [ "$1" = admin ] || readable="'$2'"
  sqlite3 -cmd '.timeout 3000' "$work/data/hub.db" "INSERT INTO invites (id, role, code_hash, code, created_at, expires_at)
    VALUES ('invite_$2', '$1', '$hash', $readable, $now, $now + 3600000)"
}
invites=
for number in 1 2 3 4 5; do
  invite member "TEST-MEMBER-$number"
  invites+="TEST-MEMBER-$number,"
done
invite admin TEST-ADMIN-1

export MIESE_TEST_HUB=$address MIESE_TEST_INVITES=${invites%,} MIESE_TEST_ADMIN=TEST-ADMIN-1 MIESE_TEST_HUB_PROGRAM=$work/hub
unset MIESE_PUBLIC_URL MIESE_LISTEN MIESE_DATA_DIR
cd src-tauri
# The password store of this computer stays untouched.
cargo test --locked -- --include-ignored --skip the_system_store
