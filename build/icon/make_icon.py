# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
"""EVTX Log Viewer app icon — source of truth ("Merge mark").

Concept: the app merges many event logs into one timeline. On a midnight tile,
three coloured log bands (cyan, blue, lavender) blend like light (screen
blend) into one white timeline ending in a node holding a three-colour pie. Bands of equal width,
merging seamlessly, so the mark stays crisp from 256 px
down to 16 px. Generator: build/icon/concepts/merge.py → merge_final().

Run:  python3 build/icon/make_icon.py   (needs Playwright + Pillow)
Writes build/icon/*.svg, build/app.ico, build/app.png, web/favicon.svg;
regenerate resource_windows_amd64.syso afterwards (goversioninfo).
"""
import io, os, struct, sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
sys.path.insert(0, os.path.join(HERE, "concepts"))
from merge import merge_final

def large(uid="L"): return merge_final(uid, w=30)                   # 40–256 px
def small(uid="S", dot=True): return merge_final(uid, w=36, small=True)  # 24–32 px: full-bleed, bolder
def tiny(uid="T"): return merge_final(uid, w=42, small=True)        # 16–20 px: boldest

def render(svg, size):
    """Rasterise with Chromium (exact SVG filters and gradients)."""
    from playwright.sync_api import sync_playwright
    with sync_playwright() as p:
        b = p.chromium.launch()
        pg = b.new_page(viewport={"width": size, "height": size}, device_scale_factor=1)
        pg.set_content(f'<html><body style="margin:0;background:transparent">'
                       f'<div style="width:{size}px;height:{size}px">{svg.replace("<svg ", f"<svg width={size} height={size} ", 1)}</div></body></html>')
        png = pg.screenshot(omit_background=True, clip={"x": 0, "y": 0, "width": size, "height": size})
        b.close()
    return png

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

if __name__ == "__main__":
    L, Sm = large(), small()
    open(os.path.join(HERE, "icon-large.svg"), "w").write(L)
    open(os.path.join(HERE, "icon-small.svg"), "w").write(Sm)
    # favicon: the small drawing (browser tabs are 16–32 px)
    open(os.path.join(ROOT, "web", "favicon.svg"), "w").write(small("F"))
    pngs = {}
    pngs[16] = render(tiny(), 16)
    open(os.path.join(HERE, "icon-16.svg"), "w").write(tiny())
    pngs[20] = render(tiny("T2"), 20)
    for s in (24, 32):
        pngs[s] = render(small(), s)
    for s in (40, 48, 64, 96, 128, 256):
        pngs[s] = render(L, s)
    write_ico(os.path.join(ROOT, "build", "app.ico"), pngs)
    open(os.path.join(ROOT, "build", "app.png"), "wb").write(pngs[256])
    big = render(L, 1024)
    open(os.path.join(HERE, "icon-1024.png"), "wb").write(big)
    print("sizes:", sorted(pngs))
