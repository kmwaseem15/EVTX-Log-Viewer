# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
"""Build the browser edition of EVTX Log Viewer as a static website.

Output (default dist/site/): the app's web/ files, site/web-shim.js, Go's
wasm_exec.js, app.wasm (this repository compiled with GOOS=js GOARCH=wasm),
and _headers / robots.txt for Cloudflare Pages. Any static host works; the
_headers file sets the Content-Security-Policy on Cloudflare Pages and Netlify.

Run from the repository root:  python3 site/build_site.py [--out dist/site]
Needs Go (the version in go.mod) on PATH. Standard library only.
Optional: SUPPORT_URL=https://… sets where "Support the project" links go.
"""
import argparse, base64, hashlib, os, re, shutil, subprocess, sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
INLINE = re.compile(rb"(?s)<script>(.*?)</script>")


def go(*args, env=None):
    return subprocess.run(["go", *args], cwd=ROOT, env=env, check=True,
                          capture_output=True, text=True).stdout.strip()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default=os.path.join(ROOT, "dist", "site"))
    out = os.path.abspath(ap.parse_args().out)
    if os.path.exists(out):
        shutil.rmtree(out)
    shutil.copytree(os.path.join(ROOT, "web"), out)
    shutil.copy(os.path.join(ROOT, "site", "web-shim.js"), out)
    goroot = go("env", "GOROOT")
    for cand in ("lib/wasm/wasm_exec.js", "misc/wasm/wasm_exec.js"):
        p = os.path.join(goroot, cand)
        if os.path.exists(p):
            shutil.copy(p, os.path.join(out, "wasm_exec.js"))
            break
    else:
        sys.exit("wasm_exec.js not found in GOROOT")

    env = dict(os.environ, GOOS="js", GOARCH="wasm", CGO_ENABLED="0")
    go("build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w",
       "-o", os.path.join(out, "app.wasm"), ".", env=env)

    # index.html: the EXE serves saved preferences at /api/prefs.js; the
    # browser keeps them in localStorage instead, and loads the shim first.
    idx = os.path.join(out, "index.html")
    page = open(idx, encoding="utf-8").read()
    if '<script src="/api/prefs.js"></script>' not in page:
        sys.exit("index.html: prefs.js script tag not found")
    page = page.replace('<script src="/api/prefs.js"></script>', '<script src="web-shim.js"></script>')
    page = page.replace("<title>EVTX Log Viewer</title>",
                        '<title>EVTX Log Viewer</title>\n<meta name="description" content="Open, search and merge Windows Event Log (.evtx) files in your browser. Files are processed on your device and never uploaded.">')
    support = os.environ.get("SUPPORT_URL", "").strip()
    if support:  # e.g. a Ko-fi, Buy Me a Coffee or Razorpay page
        if not support.startswith("https://"):
            sys.exit("SUPPORT_URL must start with https://")
        page = re.sub(r'(<meta name="support-url" content=")[^"]*(")', lambda m: m.group(1) + support.replace('"', "") + m.group(2), page)
    open(idx, "w", encoding="utf-8").write(page)

    # Content-Security-Policy: same as the EXE's, plus 'wasm-unsafe-eval' so the
    # page may compile app.wasm, and the hashes of inline scripts in the pages.
    hashes = set()
    for name in os.listdir(out):
        if name.endswith(".html"):
            for m in INLINE.findall(open(os.path.join(out, name), "rb").read()):
                hashes.add("'sha256-" + base64.b64encode(hashlib.sha256(m).digest()).decode() + "'")
    script = " ".join(["'self'", "'wasm-unsafe-eval'", *sorted(hashes)])
    csp = (f"default-src 'self'; script-src {script}; style-src 'self' 'unsafe-inline'; "
           "img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; "
           "base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
    with open(os.path.join(out, "_headers"), "w") as f:
        f.write("/*\n"
                f"  Content-Security-Policy: {csp}\n"
                "  X-Content-Type-Options: nosniff\n"
                "  Referrer-Policy: no-referrer\n"
                "  Cross-Origin-Opener-Policy: same-origin\n"
                "  Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=()\n"
                "/app.wasm\n"
                "  Content-Type: application/wasm\n")
    with open(os.path.join(out, "robots.txt"), "w") as f:
        f.write("User-agent: *\nAllow: /\n")
    size = os.path.getsize(os.path.join(out, "app.wasm"))
    print(f"site built: {out}  (app.wasm {size / 1e6:.1f} MB)")


if __name__ == "__main__":
    main()
