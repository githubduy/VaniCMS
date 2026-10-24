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
