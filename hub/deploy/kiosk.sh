#!/bin/bash
# Shows the kiosk screen in Firefox.
#   deploy/kiosk.sh             show it now
#   deploy/kiosk.sh stop        close it; the hub keeps running
#   deploy/kiosk.sh install     also show it after every login
#   deploy/kiosk.sh uninstall   no longer show it after every login
set -euo pipefail
script=$(realpath "$0")
cd "$(dirname "$script")/.."
autostart=${XDG_CONFIG_HOME:-$HOME/.config}/autostart/miese-kiosk.desktop

case ${1:-} in
"") ;;
stop)
  # Other Firefox windows stay open, unless the kiosk was opened by a Firefox that already ran.
  if pkill -u "$(id -u)" -f -- '--kiosk http://localhost:[0-9]+/kiosk'; then
    echo "The kiosk screen is closed."
  else
    echo "No kiosk screen was found. If you still see it, press Alt+F4 there." >&2
    exit 1
  fi
  exit
  ;;
install)
  mkdir -p "$(dirname "$autostart")"
  printf '[Desktop Entry]\nType=Application\nName=miese.gg kiosk\nExec="%s"\n' "$script" >"$autostart"
  echo "The kiosk screen now starts after every login. To undo that: deploy/kiosk.sh uninstall"
  exit
  ;;
uninstall)
  rm -f "$autostart"
  echo "The kiosk screen no longer starts after login. To close it now: deploy/kiosk.sh stop"
  exit
  ;;
*)
  echo "Usage: deploy/kiosk.sh [stop | install | uninstall]" >&2
  exit 2
  ;;
esac

# After a reboot, Docker and the hub may need a moment.
echo "Waiting for the hub ..."
until page=$(docker compose exec -T hub hub kiosk | grep -o '/kiosk?key=.*'); do sleep 3; done

# localhost always works on this computer, also without a network.
port=$(docker compose port hub 8080 | head -n 1)
exec firefox --kiosk "http://localhost:${port##*:}$page"
