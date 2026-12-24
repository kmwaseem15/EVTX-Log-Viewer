# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
"""Set the app's version everywhere in one step.

    python3 build/set_version.py 4.6.0

Updates version.go, build/versioninfo.json and docs/ARCHITECTURE.md, then
regenerates the Windows resource (.syso) and the built-in Help pages
(needs `pip install markdown`). repo_test.go fails if they ever disagree.
"""
import json, os, re, subprocess, sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def sub(path, pattern, repl):
    p = os.path.join(ROOT, path)
    s = open(p, encoding="utf-8").read()
    s, n = re.subn(pattern, repl, s, count=1)
    if n != 1:
        sys.exit(f"{path}: version line not found")
    open(p, "w", encoding="utf-8", newline="\n").write(s)


def main():
    if len(sys.argv) != 2 or not re.fullmatch(r"\d+\.\d+\.\d+", sys.argv[1]):
        sys.exit("usage: python3 build/set_version.py MAJOR.MINOR.PATCH")
    v = sys.argv[1]
    sub("version.go", r'appVersion = "[^"]+"', f'appVersion = "{v}"')
    sub("docs/ARCHITECTURE.md", r"\*\*Version:\*\* [\d.]+", f"**Version:** {v}")
    p = os.path.join(ROOT, "build", "versioninfo.json")
    info = json.load(open(p, encoding="utf-8"))
    major, minor, patch = map(int, v.split("."))
    for k in ("FileVersion", "ProductVersion"):
        info["FixedFileInfo"][k] = {"Major": major, "Minor": minor, "Patch": patch, "Build": 0}
    info["StringFileInfo"].update(FileVersion=v + ".0", ProductVersion=v)
    open(p, "w", encoding="utf-8", newline="\n").write(json.dumps(info, indent=2) + "\n")
    for script in ("build/make_syso.py", "docs/build_pages.py"):
        subprocess.run([sys.executable, os.path.join(ROOT, script)], check=True)
    print("version set to", v)


if __name__ == "__main__":
    main()
