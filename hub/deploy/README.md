# Setting up the LAN hub

For Ubuntu Desktop. Do this **before** the party: downloading the hub needs the internet, running it does not.

## 1. Prepare the computer

```bash
sudo apt update
sudo apt install git make docker.io docker-buildx docker-compose-v2
sudo usermod -aG docker $USER
sudo hostnamectl set-hostname lanbox
sudo reboot
```

- Members of the `docker` group can do everything on this computer, like root.
- The name makes the LAN hub reachable as `lanbox.local`. Ubuntu Desktop announces it by itself.
- Use a network cable. Wi-Fi often keeps computers from seeing each other.
- The hub is only made for the local network and doesn't encrypt anything. Don't make it reachable from the internet.

Keep the LAN hub awake while it is plugged in:

```bash
gsettings set org.gnome.desktop.session idle-delay 0
gsettings set org.gnome.settings-daemon.plugins.power sleep-inactive-ac-type nothing
```

A laptop still sleeps when you close the lid, so leave it open.

## 2. Start the hub

```bash
git clone https://github.com/miese-gg/lan.git
cd lan/hub
mkdir -p data/hub
docker compose up -d
make docker-admin NAME=<your nickname>
```

Enter the printed code in the client, with `lanbox.local` as the hub. The hub starts again by itself after a
reboot.

This downloads the finished hub of the newest release. It contains the clients for Windows, Linux, and macOS, and its
start page, <http://lanbox.local>, offers them to everyone.

To run your own changes instead, build the hub from the source code: `docker compose up -d --build`. Such a hub has no
clients inside, so an admin publishes them under **Admin → Client**.

Run all commands below in the folder `lan/hub`.

The defaults fit a LAN hub named `lanbox`. To change them, copy the template with
`cp .env.example .env`, edit the copy, and run `docker compose up -d`:

| Setting | Default | Meaning |
|---|---|---|
| `MIESE_PUBLIC_URL` | `http://lanbox.local` | Exact address that players use. Accounts only work with this address |
| `MIESE_PORT` | `80` | Port on the LAN hub. Any other port must also be in the address, like `http://lanbox.local:8080` |
| `MIESE_USER` | `1000:1000` | Owner of the data folder: the output of `id -u` and `id -g` |
| `MIESE_DATA` | `./data/hub` | Folder for the database and all games |
| `MIESE_VERSION` | `latest` | Version of the hub, such as `0.1.4`, to stay on it |

## 3. Show the kiosk screen

```bash
deploy/kiosk.sh install
deploy/kiosk.sh
```

It shows the address, an invite code, and the newest games. As soon as somebody uses the code, the next one
appears. Close it with Alt+F4 or `deploy/kiosk.sh stop`; the hub keeps running. Every start makes a new secret link,
and the old one stops working.

For the screen to come back after a reboot, turn on automatic login in the settings of Ubuntu under Users. To no longer
show it after login, run `deploy/kiosk.sh uninstall`.

Whoever can use the keyboard of the LAN hub can close the screen and control the hub. If you don't know everyone
at the party, put the keyboard away.

## Everyday tasks

| Task | Command |
|---|---|
| See what the hub is doing | `docker compose logs -f` |
| Stop, start | `docker compose stop`, `docker compose start` |
| Another admin | `docker compose exec hub hub create-admin <nickname>` |
| Update | `make backup`, `git pull`, `docker compose pull`, then `docker compose up -d`. Accounts and games stay, and everyone's client updates itself |
| See the version | `docker compose exec hub hub version` |

Some tasks also have short names: `make logs`, `make docker-admin NAME=<nickname>`, and `make docker-kiosk`.

## Backup

```bash
make backup
```

This stops the hub for a moment, because copies of a running database can be damaged, and copies its data folder with
all games into `backups/<date and time>`. Old copies are not deleted.

Keep a copy on another computer. It contains accounts, open invite codes, and the hub's own key, so don't share it. If
the data and all copies are lost, everyone has to join again. To restore, stop the hub, put the copy back as `data/hub`,
and start the hub.

## If something doesn't work

- **`lanbox.local` isn't found:** try `ping lanbox.local` on the LAN hub and on another computer. Both must be in
  the same network. Some guest networks and routers keep computers apart.
- **"address already in use":** another program, often a web server, uses port 80. Stop it, or set another
  `MIESE_PORT` together with `MIESE_PUBLIC_URL`.
- **"bind source path does not exist":** create the data folder with `mkdir -p data/hub`.
- **"permission denied" in the log:** the data folder belongs to someone else. Set `MIESE_USER`.
- **"wrong clock" in the client:** the clocks of the LAN hub and the player differ by more than a minute.
