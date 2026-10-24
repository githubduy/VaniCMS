# Themes

A theme changes how the site looks. It never changes content: products, pages, orders and photos stay the same when you switch themes.

A theme is a folder with a few plain files. There is no build step and no JavaScript framework.

## Where themes live

- **Built in**: Aurora, Market and Minimal ship inside `vanicms.exe`.
- **Yours**: `data/themes/<id>/`. A folder here with the same `<id>` as a built-in theme replaces the built-in files one by one. A new folder appears in **Appearance** only if it has a `theme.json`.

## Files

```
data/themes/mytheme/
  theme.json     name, description, default accent, font and two preview colours (required)
  theme.css      colours, type and shared components (served on every device)
  mobile.css     rules for phones only (below 768 px)
  desktop.css    rules for laptops and larger screens (768 px and up)
```

Phones and laptops load different files, so changing `mobile.css` never affects the laptop layout and the reverse is also true. A missing file is simply skipped.

`theme.json`:

```json
{
  "name": "My theme",
  "description": "Warm colours, serif headings",
  "accent": "#9a3412",
  "font": "serif",
  "preview": ["#9a3412", "#fff7ed"]
}
```

`font` is one of `system`, `serif` or `rounded`. The owner can override the accent colour and the font in **Appearance**.

## Design tokens

`theme.css` can change these variables; the owner's accent colour and font are applied on top:

| Variable | Used for |
|---|---|
| `--bg` | page background |
| `--surface` | cards and boxes |
| `--fg` | text |
| `--muted` | secondary text |
| `--line` | borders |
| `--radius` | corner radius |
| `--accent` | buttons, links, prices (set from the owner's colour) |
| `--font` | body font (set from the font choice) |

Dark mode: wrap overrides in `@media (prefers-color-scheme: dark) { :root { … } }`.

## Layout classes

These classes exist on every public page, so a theme can restyle them:

- `.site-header`, `.inner`, `.brand-name`, `.site-nav`, `.langs`
- `.site-main` (the content column), `.crumbs`, `.site-footer`
- Shop: `.grid` (product list), `.product-grid`, `.gallery`, `.price`, `.buy`, `.variants`, `.rows`, `.card`, `.button`

The header and footer are produced by the core. A theme cannot add HTML around the content yet; that is planned.

## Rules for themes

- Do not load fonts, scripts or images from other websites. The site's Content Security Policy blocks them.
- Do not hide focus outlines. Keyboard users need them.
- Keep tap targets at least 44 px on phones (`min-height: 44px`).
- Test at 375 px and 1366 px wide.

## Try a change

1. Create the four files above in `data/themes/<id>/`.
2. Open **Admin → Appearance** and pick the theme. Theme files are read on each request, so no restart is needed; the browser may keep the CSS for up to five minutes, so reload with Ctrl+F5 after a change.
3. Check the phone and laptop widths.
