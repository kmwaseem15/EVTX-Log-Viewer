# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
"""Render the repository's Markdown documents into the app's offline pages.

Source of truth: HELP.md, PRIVACY.md, TERMS.md, ACCEPTABLE_USE.md,
SECURITY.md, THIRD_PARTY_NOTICES.md at the repository root (what GitHub
shows). Output: web/help.html, privacy.html, terms.html, acceptable-use.html,
security.html, notices.html, embedded in the EXE and served on 127.0.0.1.

No inline scripts (CSP): theme handling is in web/doc.js; styles in web/doc.css.
Run:  python3 docs/build_pages.py
"""
import html, os, re
import markdown

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PAGES = [  # (source, output, nav label)
    ("HELP.md", "help.html", "Help"),
    ("PRIVACY.md", "privacy.html", "Privacy"),
    ("TERMS.md", "terms.html", "Terms"),
    ("ACCEPTABLE_USE.md", "acceptable-use.html", "Acceptable use"),
    ("SECURITY.md", "security.html", "Security"),
    ("THIRD_PARTY_NOTICES.md", "notices.html", "Notices"),
    ("DONATIONS.md", "donations.html", "Donations"),
    ("docs/support.body.html", "support.html", "Support"),  # hand-written body + support.js
]
LINKMAP = {src: out for src, out, _ in PAGES}

def version():
    src = open(os.path.join(ROOT, "version.go"), encoding="utf-8").read()
    m = re.search(r'appVersion = "([^"]+)"', src)
    return m.group(1) if m else ""

def render(src, out, label, ver):
    md = open(os.path.join(ROOT, src), encoding="utf-8").read()
    conv = markdown.Markdown(extensions=["tables", "toc", "fenced_code", "sane_lists"],
                             extension_configs={"toc": {"toc_depth": "2-2", "permalink": False}})
    raw = src.endswith(".html")
    body = md if raw else conv.convert(md)
    title = re.search(r"<h1[^>]*>(.+?)</h1>", md).group(1) if raw else re.search(r"^# (.+)$", md, re.M).group(1)
    # links: repo .md files -> local pages; external links open in a new tab
    for s, o in LINKMAP.items():
        body = body.replace(f'href="{s}', f'href="{o}')
    # other repository documents (TRADEMARKS.md, CONTRIBUTING.md, …) live on GitHub only
    body = re.sub(r'href="([A-Za-z_]+\.md)(#[^"]*)?"', r'href="https://github.com/kmwaseem15/EVTX-Log-Viewer/blob/main/\1\2"', body)
    body = re.sub(r'<a href="(https?://[^"]+)"', r'<a href="\1" target="_blank" rel="noopener noreferrer"', body)
    # "name [at] host [dot] com" becomes a button; doc.js turns it into a mailto link when clicked,
    # so the address is never in the page source in a form that address harvesters collect
    body = re.sub(r"<strong>([\w.+-]+) \[at\] ([\w-]+) \[dot\] (\w+)</strong>",
                  r'<button type="button" class="email" title="Click to write an e-mail">\1 [at] \2 [dot] \3</button>', body)
    body = re.sub(r"<table>", '<div class="tablewrap"><table>', body).replace("</table>", "</table></div>")
    toc = "" if raw else (conv.toc if "<li>" in conv.toc else "")
    extra_head = '\n<link rel="stylesheet" href="support.css">' if out == "support.html" else ""
    extra_body = '\n<script src="vendor/qrcode.js"></script>\n<script src="support.js"></script>' if out == "support.html" else ""
    nav = "".join(f'<a href="{o}"{" aria-current=\"page\"" if o == out else ""}>{html.escape(l)}</a>' for _, o, l in PAGES)
    page = f'''<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{html.escape(title)} · EVTX Log Viewer</title>
<link rel="icon" href="favicon.svg" type="image/svg+xml">
<meta name="color-scheme" content="light dark">
<link rel="stylesheet" href="tokens.css">
<link rel="stylesheet" href="doc.css">
<script src="doc.js"></script>{extra_head}
</head>
<body>
<header class="dochead">
  <a class="brand" href="help.html"><img src="favicon.svg" alt="" width="22" height="22"><span>EVTX Log Viewer</span><span class="ver">v{html.escape(ver)}</span></a>
  <nav aria-label="Documents">{nav}</nav>
</header>
<div class="docwrap">
  {f'<aside class="doctoc" aria-label="On this page"><div class="toch">On this page</div>{toc}</aside>' if toc and src in ("HELP.md", "PRIVACY.md", "TERMS.md") else ''}
  <main class="doc">{body}</main>
</div>
<footer class="docfoot">© 2026 Khan Waseem and contributors · Open source · <a href="https://github.com/kmwaseem15/EVTX-Log-Viewer" target="_blank" rel="noopener noreferrer">github.com/kmwaseem15/EVTX-Log-Viewer</a> · Runs locally — no data leaves this computer</footer>{extra_body}
</body>
</html>
'''
    open(os.path.join(ROOT, "web", out), "w", encoding="utf-8").write(page)
    return out

if __name__ == "__main__":
    v = version()
    print("built:", ", ".join(render(s, o, l, v) for s, o, l in PAGES))
