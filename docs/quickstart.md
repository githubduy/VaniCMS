# Quickstart

VaniCMS is one program. Download it, run it, and you have a shop in about four minutes.

## 1. Download and run

1. Download `vanicms-<version>-windows-amd64.zip` (or the zip for your system) and unzip it into a folder you own, for example `C:\VaniCMS`.
2. Run `vanicms.exe`. A browser opens on the setup page at `http://127.0.0.1:8080/setup`.

The first start creates a `data` folder next to the program:

```
data/
  config.json     server settings and the secret key (keep it private); "allow_local_fetch": true lets the photo library fetch pictures from the local network
  site.db         everything you enter: pages, products, orders, settings
  uploads/        photos you upload
  themes/         optional: your own themes (see themes.md)
```

Flags:

| Flag | Meaning |
|---|---|
| `--port 8081` | use another port (a free port is picked if it is taken) |
| `--data <folder>` | keep data somewhere else |
| `--no-browser` | do not open the browser |

## 2. Setup (about 90 seconds)

1. **Admin account**: name, email, password (at least 10 characters). You are logged in after this step.
2. **Site type**: Web Shop is available now. News and Business come later.
3. **Theme**: Aurora, Market or Minimal. You can change it any time.

Setup ends on the dashboard.

## 3. Add products

Dashboard → **Products** → **Add product**.

- Name and price are required. Category, sale price, stock and description are optional.
- Paste a photo with Ctrl+V, drop files onto the box, or choose files. Photos are shrunk in the browser and compressed again on the server to about 900 KB each (never more than 1.2 MB).
- Options (size, colour) create one variant per combination, each with its own price and stock.
- **Save as draft** hides a product from visitors.

## 4. Set up payments

Dashboard → **Store settings**:

- Turn on **cash on delivery**, **bank transfer** or **confirm by message**.
- For bank transfer in Vietnam, choose the bank and enter the account number; a VietQR code is shown to the customer. Elsewhere, type the bank details as text.
- For messages, choose Zalo, WhatsApp, Messenger or Telegram and enter the number or page.

## 5. Publish

Dashboard → **Publish the store**. The button stays disabled until the checklist passes: at least one published product and at least one way to receive orders. Until then, visitors see a "Coming soon" page; you can always preview the real store while logged in.

## Languages

English and Tiếng Việt. Each visitor picks a language with the switch in the header; the site-wide default is set in **Appearance → Site language**.

## Backup and restore

Dashboard → **Backup and restore** → **Download backup**. The zip holds the database, photos and custom themes. It does not hold `config.json`; a restore creates a new one.

To restore, use the same page (or **Restore a backup instead** on the first setup screen), tick the confirmation box, then close VaniCMS and open it again. The restore is applied at start-up and the replaced files are kept in a `before-restore-<time>` folder.

## Where to go next

- Deploying on a server with HTTPS: [deploy-vps.md](deploy-vps.md)
- Making your own theme: [themes.md](themes.md)
- Writing a plugin: [plugins.md](plugins.md)
