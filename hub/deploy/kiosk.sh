#!/bin/bash
# Shows the kiosk screen in Firefox.
#   deploy/kiosk.sh           show it now
#   deploy/kiosk.sh install   also show it after every login
set -euo pipefail
script=$(realpath "$0")
cd "$(dirname "$script")/.."

if [ "${1:-}" = install ]; then
  folder=${XDG_CONFIG_HOME:-$HOME/.config}/autostart
  mkdir -p "$folder"
  printf '[Desktop Entry]\nType=Application\nName=miese.gg kiosk\nExec="%s"\n' "$script" >"$folder/miese-kiosk.desktop"
  echo "The kiosk screen now starts after every login. To stop that, delete $folder/miese-kiosk.desktop"
  exit
fi

# After a reboot, Docker and the hub may need a moment.
echo "Waiting for the hub ..."
until page=$(docker compose exec -T hub hub kiosk | grep -o '/kiosk?key=.*'); do sleep 3; done

# localhost always works on this computer, also without a network.
port=$(docker compose port hub 8080 | head -n 1)
exec firefox --kiosk "http://localhost:${port##*:}$page"
