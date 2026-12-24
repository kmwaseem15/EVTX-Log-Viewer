# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
"""EVTX Log Viewer app icon: source of truth ("Merge mark").

Concept: three event logs (cyan, blue, lavender) merge into one white timeline
that ends in a node holding a three-colour pie: many sources, one picture.

The three bands are ONE shape filled by position (colour runs top to bottom,
then fades to white where the bands meet), so nothing overlaps and there are no
seams. Only plain gradients are used (no filters or blend modes), so it looks
the same in every renderer. Three drawings are used, each made for its size:

  large   40-256 px   floating tile, fine detail
  small   20-32 px    full-bleed tile, heavier bands, bigger node
  tiny    16 px       bands and node placed on the 16 px pixel grid

Run:  python3 build/icon/make_icon.py   (needs Playwright + Pillow)
Writes build/icon/*.svg, build/app.ico, build/app.png, web/favicon.svg and
docs/images/icon-sizes.png. Afterwards regenerate resource_windows_amd64.syso
(docs/PUBLISHING.md, "Icon and version resource").
"""
import io, math, os, struct

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
CYAN, BLUE, LAVENDER, AMBER = "#22D3F5", "#4C7DFF", "#A779FF", "#FFB020"


def pie(cx, cy, r, gap):
    """Three equal slices, separated by thin white gaps."""
    pt = lambda deg: (cx + r * math.cos(math.radians(deg)), cy + r * math.sin(math.radians(deg)))
    out = []
    for start, col in ((-90, CYAN), (30, LAVENDER), (150, AMBER)):
        (x0, y0), (x1, y1) = pt(start), pt(start + 120)
        out.append(f'<path d="M{cx} {cy}L{x0:.2f} {y0:.2f}A{r} {r} 0 0 1 {x1:.2f} {y1:.2f}Z" fill="{col}"/>')
    if gap:
        spokes = "".join(f"M{cx} {cy}L{pt(d)[0]:.2f} {pt(d)[1]:.2f}" for d in (-90, 30, 150))
        out.append(f'<path d="{spokes}" stroke="#fff" stroke-width="{gap}" fill="none"/>')
    return "".join(out)


def mark(uid, tile, ys, x0, bend, join, node, w, r_node, r_pie, gap, fade, rim):
    x, y, s, r = tile
    top, mid, bot = ys
    c = (bend + join) / 2
    bands = (f"M{x0} {top}H{bend}C{c} {top} {c} {mid} {join} {mid}"
             f"M{x0} {bot}H{bend}C{c} {bot} {c} {mid} {join} {mid}"
             f"M{x0} {mid}H{node}")
    f0, f1 = fade
    stroke = f'd="{bands}" fill="none" stroke-width="{w}" stroke-linecap="round" stroke-linejoin="round"'
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256"><defs>
<linearGradient id="{uid}bg" x1="40" y1="0" x2="216" y2="256" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#26336F"/><stop offset=".55" stop-color="#121A42"/><stop offset="1" stop-color="#080C22"/></linearGradient>
<radialGradient id="{uid}gl" cx="{node}" cy="{mid}" r="120" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#6F8BFF" stop-opacity=".42"/><stop offset="1" stop-color="#6F8BFF" stop-opacity="0"/></radialGradient>
<linearGradient id="{uid}c" x1="0" y1="{top}" x2="0" y2="{bot}" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="{CYAN}"/><stop offset=".5" stop-color="{BLUE}"/><stop offset="1" stop-color="{LAVENDER}"/></linearGradient>
<linearGradient id="{uid}w" x1="{f0}" y1="0" x2="{f1}" y2="0" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#fff" stop-opacity="0"/><stop offset=".25" stop-color="#fff" stop-opacity=".1"/><stop offset=".5" stop-color="#fff" stop-opacity=".5"/><stop offset=".78" stop-color="#fff" stop-opacity=".92"/><stop offset="1" stop-color="#fff"/></linearGradient>
<linearGradient id="{uid}r" x1="0" y1="{y}" x2="0" y2="{y + s}" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#fff" stop-opacity=".2"/><stop offset="1" stop-color="#fff" stop-opacity=".05"/></linearGradient></defs>
<rect x="{x}" y="{y}" width="{s}" height="{s}" rx="{r}" fill="url(#{uid}bg)"/>
<rect x="{x}" y="{y}" width="{s}" height="{s}" rx="{r}" fill="url(#{uid}gl)"/>
<rect x="{x + rim / 2}" y="{y + rim / 2}" width="{s - rim}" height="{s - rim}" rx="{r - rim / 2}" fill="none" stroke="url(#{uid}r)" stroke-width="{rim}"/>
<path {stroke} stroke="url(#{uid}c)"/>
<path {stroke} stroke="url(#{uid}w)"/>
<circle cx="{node}" cy="{mid}" r="{r_node}" fill="#fff"/>
{pie(node, mid, r_pie, gap)}
</svg>'''


def large(uid="L"):
    return mark(uid, (8, 8, 240, 56), (74, 128, 182), 50, 66, 146, 184, 28, 36, 25, 3.5, (78, 150), 2)

def small(uid="S"):
    return mark(uid, (0, 0, 256, 58), (64, 128, 192), 38, 52, 140, 180, 34, 52, 37, 0, (84, 140), 4)

def tiny(uid="T"):
    # 16 units = 1 px at 16 px: bands are 2 px tall with 2 px gaps
    return mark(uid, (0, 0, 256, 52), (64, 128, 192), 40, 44, 126, 176, 32, 64, 44, 0, (76, 126), 0.01)


def render_all(jobs):
    """[(svg, size)] -> [png bytes], rasterised with Chromium."""
    from playwright.sync_api import sync_playwright
    out = []
    with sync_playwright() as p:
        b = p.chromium.launch()
        pg = b.new_page(device_scale_factor=1)
        for svg, size in jobs:
            pg.set_viewport_size({"width": size, "height": size})
            pg.set_content('<body style="margin:0;background:transparent">' +
                           svg.replace("<svg ", f'<svg style="display:block" width="{size}" height="{size}" ', 1))
            out.append(pg.screenshot(omit_background=True))
        b.close()
    return out


def write_ico(path, pngs):
    """ICO with PNG-compressed entries (Windows Vista+)."""
    entries = sorted(pngs.items())
    out = io.BytesIO()
    out.write(struct.pack("<HHH", 0, 1, len(entries)))
    off = 6 + 16 * len(entries)
    for size, data in entries:
        w = 0 if size >= 256 else size
        out.write(struct.pack("<BBBBHHII", w, w, 0, 0, 1, 32, len(data), off))
        off += len(data)
    for _, data in entries:
        out.write(data)
    open(path, "wb").write(out.getvalue())


def main():
    from PIL import Image
    L, S, T = large(), small(), tiny()
    for name, svg in (("icon-large.svg", L), ("icon-small.svg", S), ("icon-16.svg", T)):
        open(os.path.join(HERE, name), "w").write(svg + "\n")
    open(os.path.join(ROOT, "web", "favicon.svg"), "w").write(small("F") + "\n")
    sizes = (16, 20, 24, 32, 40, 48, 64, 96, 128, 256)
    art = [T if s == 16 else S if s <= 32 else L for s in sizes]
    *pngs, big = render_all([*zip(art, sizes), (L, 512)])
    write_ico(os.path.join(ROOT, "build", "app.ico"), dict(zip(sizes, pngs)))
    open(os.path.join(ROOT, "build", "app.png"), "wb").write(big)

    # contact sheet on light and dark taskbar colours
    sheet = Image.new("RGB", (760, 400), "#f3f3f3")
    sheet.paste("#1c1c1c", (0, 200, 760, 400))
    for row in (0, 200):
        x = 20
        for s, png in reversed(list(zip(sizes, pngs))):
            if s > 128:
                continue
            im = Image.open(io.BytesIO(png)).convert("RGBA")
            sheet.paste(im, (x, row + 100 - s // 2), im)
            x += s + 24
    sheet.save(os.path.join(ROOT, "docs", "images", "icon-sizes.png"))


if __name__ == "__main__":
    main()
