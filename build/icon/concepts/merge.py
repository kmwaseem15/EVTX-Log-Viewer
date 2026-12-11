# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
"""Merge mark: three log streams (bands) merge into one timeline.
Built like a corporate brand mark: one idea, geometric bands of equal
width, crisp separation where they overlap, restrained colour."""

BG_COBALT = '<stop offset="0" stop-color="#3A78FF"/><stop offset=".55" stop-color="#2450D6"/><stop offset="1" stop-color="#1A2F9A"/>'
BG_DARK = '<stop offset="0" stop-color="#232C66"/><stop offset=".55" stop-color="#121842"/><stop offset="1" stop-color="#080B22"/>'

def pie(cx, cy, r, cols=("#38D3F0", "#A98BFF", "#FFB020"), start=-90):
    """Three equal slices: the logs that merged into the timeline."""
    import math
    out = []
    n = len(cols)
    for i, c in enumerate(cols):
        a0 = math.radians(start + i * 360 / n)
        a1 = math.radians(start + (i + 1) * 360 / n)
        x0, y0 = cx + r * math.cos(a0), cy + r * math.sin(a0)
        x1, y1 = cx + r * math.cos(a1), cy + r * math.sin(a1)
        out.append(f'<path d="M{cx} {cy}L{x0:.2f} {y0:.2f}A{r:.2f} {r:.2f} 0 0 1 {x1:.2f} {y1:.2f}Z" fill="{c}"/>')
    return "".join(out)

def merge_final(u="MF", w=30, small=False, end="node", dark=True):
    """Final mark (P1 tile + P2 bands): on a cobalt tile, two coloured log
    bands (cyan, lavender) merge with the white main log into one timeline
    that ends in a white node holding a three-colour pie (the merged logs). Bands are cut out of the tile where they
    overlap, so the interlace stays crisp at every size."""
    gap = 10 if not small else 12
    tile = (0, 0, 256, 60) if small else (8, 8, 240, 56)
    x, y, s, r = tile
    def band(d, col):
        # no cut-outs: the bands flow into each other where they meet
        return f'<path d="{d}" stroke="{col}" stroke-width="{w}" fill="none" stroke-linecap="round"/>'
    # three logs (cyan, blue, lavender) converge at J and continue as one white timeline
    top = "M52 74H78C122 74 126 128 168 128"
    bot = "M52 182H78C122 182 126 128 168 128"
    mid = "M52 128H168"
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256"><defs>
<linearGradient id="{u}bg" x1="0" y1="0" x2="256" y2="256" gradientUnits="userSpaceOnUse">{BG_DARK if dark else BG_COBALT}</linearGradient>
<linearGradient id="{u}sh" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff" stop-opacity="{.25 if dark else .45}"/><stop offset=".5" stop-color="#fff" stop-opacity="0"/></linearGradient>
<linearGradient id="{u}t" x1="56" x2="170" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#7DF0FF"/><stop offset="1" stop-color="#38D3F0"/></linearGradient>
<linearGradient id="{u}b" x1="56" x2="170" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#D9C9FF"/><stop offset="1" stop-color="#A98BFF"/></linearGradient>
<linearGradient id="{u}tr" x1="148" x2="176" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#FFFFFF" stop-opacity="0"/><stop offset="1" stop-color="#FFFFFF"/></linearGradient>
<linearGradient id="{u}m" x1="56" x2="168" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#9DB9FF"/><stop offset="1" stop-color="#5A86FF"/></linearGradient>
<filter id="{u}ds" filterUnits="userSpaceOnUse" x="0" y="0" width="256" height="256"><feDropShadow dx="0" dy="3" stdDeviation="3" flood-color="#0A1460" flood-opacity=".35"/></filter></defs>
<rect x="{x}" y="{y}" width="{s}" height="{s}" rx="{r}" fill="url(#{u}bg)"/>
<g style="isolation:isolate">
<g style="mix-blend-mode:screen">{band(top, f"url(#{u}t)")}</g>
<g style="mix-blend-mode:screen">{band(mid, f"url(#{u}m)")}</g>
<g style="mix-blend-mode:screen">{band(bot, f"url(#{u}b)")}</g>
</g>
<path d="M148 128H{196 if end == "plain" else (180 if small else 182)}" stroke="url(#{u}tr)" stroke-width="{w}"/>
{'' if end == "plain" else f'<circle cx="{192 if small else 196}" cy="128" r="{w*(0.92 if small else 0.80):.1f}" fill="#fff" {"" if small else f'filter="url(#{u}ds)"'}/>'}
<rect x="{x}" y="{y}" width="{s}" height="{s}" rx="{r}" fill="url(#{u}sh)" style="mix-blend-mode:soft-light"/>
{'' if end == "plain" else pie(192 if small else 196, 128, w * (0.62 if small else 0.40))}
{f'<rect x="1.5" y="1.5" width="253" height="253" rx="58.5" fill="none" stroke="#fff" stroke-opacity="{.22 if dark else 0}" stroke-width="3"/>' if small else f'<rect x="9" y="9" width="238" height="238" rx="55" fill="none" stroke="#fff" stroke-opacity=".16" stroke-width="2"/>'}
</svg>'''
