# Deploy on a VPS (Linux, HTTPS)

This guide puts VaniCMS on a Linux server with HTTPS. It uses Caddy, which obtains and renews the certificate by itself.

## What you need

- A Linux server (Debian or Ubuntu, amd64 or arm64) with a public IP address.
- A domain name whose DNS `A` record points to the server.
- Ports 80 and 443 open in the firewall. Port 8080 stays closed to the internet.

## 1. Install the program

```bash
sudo useradd --system --home /opt/vanicms --shell /usr/sbin/nologin vanicms
sudo mkdir -p /opt/vanicms
# copy the zip for your server (linux-amd64 or linux-arm64) to the server, then:
sudo unzip vanicms-1.0.0-linux-amd64.zip -d /tmp/vanicms
sudo cp -r /tmp/vanicms/vanicms-1.0.0-linux-amd64/. /opt/vanicms/
sudo chmod +x /opt/vanicms/vanicms /opt/vanicms/plugins/shop/vani-shop
sudo chown -R vanicms:vanicms /opt/vanicms
```

## 2. Run it as a service

`/etc/systemd/system/vanicms.service`:

```ini
[Unit]
Description=VaniCMS
After=network-online.target
Wants=network-online.target

[Service]
User=vanicms
WorkingDirectory=/opt/vanicms
ExecStart=/opt/vanicms/vanicms --no-browser --port 8080
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/opt/vanicms
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now vanicms
sudo systemctl status vanicms
```

VaniCMS listens on `127.0.0.1:8080` only, so nothing outside the server can reach it directly.

## 3. Put HTTPS in front of it

Install Caddy from the official repository (see caddyserver.com/docs/install), then `/etc/caddy/Caddyfile`:

```
shop.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

```bash
sudo systemctl reload caddy
```

Caddy sends `X-Forwarded-Proto: https`, so VaniCMS marks its cookies `Secure` and sends HSTS. Nothing else needs configuring.

Open `https://shop.example.com/setup` and finish the setup wizard.

## 4. Firewall

```bash
sudo ufw allow OpenSSH
sudo ufw allow 80,443/tcp
sudo ufw enable
```

## 5. Update

```bash
sudo systemctl stop vanicms
sudo unzip -o vanicms-NEW-linux-amd64.zip -d /tmp/vanicms-new
sudo cp /tmp/vanicms-new/vanicms-NEW-linux-amd64/vanicms /opt/vanicms/vanicms
sudo cp -r /tmp/vanicms-new/vanicms-NEW-linux-amd64/plugins/. /opt/vanicms/plugins/
sudo chown -R vanicms:vanicms /opt/vanicms
sudo systemctl start vanicms
```

The `data` folder is not touched by an update. Migrations run at start-up.

## 6. Backups

Keep backups off the server. Two ways:

- **From the dashboard**: log in, **Backup and restore → Download backup**. Save the zip somewhere safe. Do it before each update.
- **Scheduled copy**: stop the service for a moment and copy the folder, which is always consistent:

```bash
sudo systemctl stop vanicms && sudo tar -C /opt -czf /root/vanicms-$(date +%F).tar.gz vanicms/data && sudo systemctl start vanicms
```

Then move the archive to another machine. The archive contains `config.json`, so protect it like a password.

## 7. Checklist

- [ ] HTTPS works and `http://` redirects to `https://`.
- [ ] Port 8080 is not reachable from outside (`curl http://<server-ip>:8080` times out).
- [ ] The owner account has a strong password (at least 10 characters) and nobody else knows it.
- [ ] `data/` is owned by `vanicms` and not readable by other users (`chmod 700 /opt/vanicms/data`).
- [ ] A backup was downloaded and stored off the server.
- [ ] The store is published only after a test order.

## 8. Several stores on one server (one per market)

Each store is a separate install. Give each one its own folder, its own data folder and port, its own service, and its own Caddy block. The example below runs two stores, `vn` and `th`. Repeat the steps for each store.

### Folders

```bash
sudo mkdir -p /opt/vanicms-vn /opt/vanicms-th
# unzip the release into each folder, as in step 1, then:
sudo chown -R vanicms:vanicms /opt/vanicms-vn /opt/vanicms-th
# after the first start creates the data folders, lock them down:
sudo chmod 700 /opt/vanicms-vn/data /opt/vanicms-th/data
```

Each folder holds its own `vanicms` program and its own `plugins/` folder. Do not share a folder or a data folder between stores.

### Ports and services

VaniCMS takes its data folder from `--data` and its port from `--port`. The `--port` flag wins over `config.json`. Use one free port per store, on `127.0.0.1` only:

| Store | Folder | Data | Port | Service |
|---|---|---|---|---|
| vn | `/opt/vanicms-vn` | `/opt/vanicms-vn/data` | 8081 | `vanicms-vn` |
| th | `/opt/vanicms-th` | `/opt/vanicms-th/data` | 8082 | `vanicms-th` |

If the port is already in use, VaniCMS does not stop. It starts on another free port and prints the address on its first log line. Check that line with `journalctl -u vanicms-vn -n 5` after a change, so you know the real port.

`/etc/systemd/system/vanicms-vn.service`:

```ini
[Unit]
Description=VaniCMS (vn)
After=network-online.target
Wants=network-online.target

[Service]
User=vanicms
WorkingDirectory=/opt/vanicms-vn
ExecStart=/opt/vanicms-vn/vanicms --data /opt/vanicms-vn/data --port 8081 --no-browser
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/opt/vanicms-vn
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

Make a second file, `vanicms-th.service`, with `vn` replaced by `th` and port `8082`. Then:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now vanicms-vn vanicms-th
sudo systemctl status vanicms-vn vanicms-th
```

Each store has its own service, so one store can be updated or restarted without touching the others.

### HTTPS: one Caddy block per domain

Add one block for each domain in `/etc/caddy/Caddyfile`:

```
shop-vn.example.com {
	reverse_proxy 127.0.0.1:8081
}

shop-th.example.com {
	reverse_proxy 127.0.0.1:8082
}
```

```bash
sudo systemctl reload caddy
```

Each domain needs its own DNS `A` record. Caddy gets a certificate for each one.

### Backups: one per store

Back up each data folder separately. Each store has its own data folder, so a backup of one store does not include the others.

```bash
sudo systemctl stop vanicms-vn && sudo tar -C /opt -czf /root/vanicms-vn-$(date +%F).tar.gz vanicms-vn/data && sudo systemctl start vanicms-vn
sudo systemctl stop vanicms-th && sudo tar -C /opt -czf /root/vanicms-th-$(date +%F).tar.gz vanicms-th/data && sudo systemctl start vanicms-th
```

You can also download a backup from each store's dashboard (**Backup and restore → Download backup**). Store each archive off the server, as in step 6.

### Updates

Update one store at a time: stop its service, replace its program and `plugins/` folder, then start it again. The steps are the same as step 5, with the folder and service name of that store.
