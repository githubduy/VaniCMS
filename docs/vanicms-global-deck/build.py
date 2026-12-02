#!/usr/bin/env python3
"""Build the VaniCMS global sales deck into one offline HTML file.

    python3 build.py            # src.html -> index.html (Vietnamese), src.en.html -> index.en.html (English)

src*.html hold the slides. {{img:NAME}} becomes a data URI of img/NAME.jpg, {{globe}} becomes the world-routes SVG
of slide 1. Edit the sources or this script, then build again; do not edit index*.html.
The two sources share CSS and JS: change both when you change one.
"""
import base64
import math
import os
import random
import re

HERE = os.path.dirname(os.path.abspath(__file__))


def img(name):
    with open(os.path.join(HERE, "img", name + ".jpg"), "rb") as f:
        return "data:image/jpeg;base64," + base64.b64encode(f.read()).decode()


GLOBE_TEXT = {
    "vi": ("Cửa hàng bán tới Mỹ, Anh, châu Âu, Nhật Bản và Việt Nam", "cửa hàng của cô"),
    "en": ("Your store selling to the US, the UK, Europe, Japan and Vietnam", "your store"),
}
DECKS = [("src.html", "index.html", "vi"), ("src.en.html", "index.en.html", "en")]


def globe(lang):
    label, sub = GLOBE_TEXT[lang]
    cx = cy = 340
    nodes = [("US", "USD", 192), ("UK", "GBP", 246), ("EU", "EUR", 296), ("JP", "JPY", 346), ("VN", "VND", 38)]
    rnd = random.Random(7)
    dots = []
    while len(dots) < 170:
        x, y = rnd.uniform(-1, 1), rnd.uniform(-1, 1)
        if x * x + y * y < 0.93:
            # denser bands give a hint of continents without drawing a real map
            if rnd.random() < 0.55 + 0.4 * math.sin(3 * x + 2 * y):
                dots.append((cx + x * 228, cy + y * 228, rnd.choice([1.6, 2.0, 2.4])))
    out = [f'<svg class="globe-svg" viewBox="0 0 680 680" role="img" aria-label="{label}">',
           '<defs><radialGradient id="sph" cx="38%" cy="32%" r="75%"><stop offset="0" stop-color="#3b2f8f" stop-opacity=".95"/>'
           '<stop offset=".6" stop-color="#1a1d4d" stop-opacity=".9"/><stop offset="1" stop-color="#0b1030" stop-opacity=".2"/></radialGradient>'
           '<radialGradient id="core" cx="50%" cy="45%" r="60%"><stop offset="0" stop-color="#c4b5fd"/><stop offset=".55" stop-color="#7c3aed"/>'
           '<stop offset="1" stop-color="#4c1d95"/></radialGradient>'
           '<linearGradient id="arcg" x1="0" x2="1"><stop offset="0" stop-color="#a78bfa"/><stop offset="1" stop-color="#22d3ee"/></linearGradient></defs>',
           f'<circle cx="{cx}" cy="{cy}" r="300" class="halo"/>',
           f'<circle cx="{cx}" cy="{cy}" r="232" fill="url(#sph)" stroke="rgba(167,139,250,.35)" stroke-width="1.5"/>']
    for ry in (70, 140, 200):
        out.append(f'<ellipse cx="{cx}" cy="{cy}" rx="232" ry="{ry}" class="mer"/>')
    for rx in (70, 140, 200):
        out.append(f'<ellipse cx="{cx}" cy="{cy}" rx="{rx}" ry="232" class="mer"/>')
    out.append('<g class="land">' + "".join(f'<circle cx="{x:.1f}" cy="{y:.1f}" r="{r}"/>' for x, y, r in dots) + "</g>")
    arcs, chips = [], []
    for i, (code, cur, ang) in enumerate(nodes):
        a = math.radians(ang)
        x, y = cx + 268 * math.cos(a), cy + 268 * math.sin(a)
        mx, my = (cx + x) / 2, (cy + y) / 2
        dx, dy = x - cx, y - cy
        ln = math.hypot(dx, dy)
        k = 70 if i % 2 == 0 else -70
        qx, qy = mx - dy / ln * k, my + dx / ln * k
        d = f"M{cx},{cy} Q{qx:.1f},{qy:.1f} {x:.1f},{y:.1f}"
        arcs.append(f'<path class="arc" d="{d}" style="--i:{i}"/>')
        arcs.append(f'<circle class="pkt" r="5"><animateMotion dur="3.2s" begin="{-i * 0.64:.2f}s" repeatCount="indefinite" path="{d}"/></circle>')
        chips.append(f'<g class="chip" transform="translate({x:.1f},{y:.1f})" style="--i:{i}"><rect x="-70" y="-22" width="140" height="44" rx="22"/>'
                     f'<circle class="ping" cx="-46" cy="0" r="7"/><circle cx="-46" cy="0" r="5" class="pin"/>'
                     f'<text x="8" y="7" text-anchor="middle"><tspan class="cc">{code}</tspan> · {cur}</text></g>')
    out += arcs
    out.append(f'<circle cx="{cx}" cy="{cy}" r="78" class="core-ring"/>')
    out.append(f'<circle cx="{cx}" cy="{cy}" r="62" fill="url(#core)"/>')
    out.append(f'<text x="{cx}" y="{cy - 2}" text-anchor="middle" class="core-t">VaniCMS</text>')
    out.append(f'<text x="{cx}" y="{cy + 22}" text-anchor="middle" class="core-s">{sub}</text>')
    out += chips
    out.append("</svg>")
    return "\n".join(out)


def build(src, dst, lang):
    with open(os.path.join(HERE, src), encoding="utf-8") as f:
        page = f.read()
    page = page.replace("{{globe}}", globe(lang))
    page = re.sub(r"\{\{img:([a-z0-9-]+)\}\}", lambda m: img(m.group(1)), page)
    left = re.findall(r"\{\{[^}]+\}\}", page)
    if left:
        raise SystemExit(f"{src}: placeholders left: {left}")
    out = os.path.join(HERE, dst)
    with open(out, "w", encoding="utf-8") as f:
        f.write(page)
    print(out, len(page.encode()), "bytes")


def main():
    for src, dst, lang in DECKS:
        build(src, dst, lang)


if __name__ == "__main__":
    main()
