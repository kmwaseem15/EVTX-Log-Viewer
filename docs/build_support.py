# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
"""Approve the payment details in web/support.json. MAINTAINER ONLY.

Writes the SHA-256 of the details into web/support.js (the Support page shows
no payment option when they disagree) and redraws docs/images/support-upi.png,
the QR code in the README. repo_test.go checks the two always match.

Run after every change to web/support.json:
    pip install segno pillow && python3 docs/build_support.py
"""
import hashlib, io, json, os, re
from urllib.parse import quote

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def main():
    import segno
    from PIL import Image
    cfg = json.load(open(os.path.join(ROOT, "web", "support.json"), encoding="utf-8"))
    u = cfg["upi"]
    pin = hashlib.sha256("\n".join([u["user"], u["handle"], u["payee"], cfg["razorpay"], cfg["paypal"]]).encode()).hexdigest()
    p = os.path.join(ROOT, "web", "support.js")
    s = open(p, encoding="utf-8").read()
    s, n = re.subn(r'var PIN = "[0-9a-f]*";', f'var PIN = "{pin}";', s)
    assert n == 1, "PIN line not found in support.js"
    open(p, "w", encoding="utf-8", newline="\n").write(s)

    link = f"upi://pay?pa={u['user']}@{u['handle']}&pn={quote(u['payee'])}&cu=INR&tn={quote(u['note'])}"
    buf = io.BytesIO()
    segno.make(link, error="h", micro=False).save(buf, kind="png", scale=10, border=4)
    qr = Image.open(buf).convert("RGB")
    # the app icon in the middle (error correction level H leaves room for it)
    icon = Image.open(os.path.join(ROOT, "build", "app.png")).convert("RGBA")
    side = qr.width * 18 // 100
    icon = icon.resize((side, side), Image.LANCZOS)
    at = (qr.width - side) // 2
    qr.paste("white", (at - 6, at - 6, at + side + 6, at + side + 6))
    qr.paste(icon, (at, at), icon)
    qr.save(os.path.join(ROOT, "docs", "images", "support-upi.png"))
    print("official payment details pinned:", pin[:16] + "…  Scan docs/images/support-upi.png with your own phone before you commit.")


if __name__ == "__main__":
    main()
