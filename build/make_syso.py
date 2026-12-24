# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
"""Write resource_windows_amd64.syso: the icon, version details and manifest
that Windows shows for EVTX_Log_Viewer.exe. `go build` links it automatically.

Inputs: build/app.ico, build/versioninfo.json, build/app.manifest.
Standard library only; the output is byte-for-byte reproducible.
Run:  python3 build/make_syso.py
"""
import json, os, struct

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
RT_ICON, RT_GROUP_ICON, RT_VERSION, RT_MANIFEST = 3, 14, 16, 24
LANG = 0x0409


def pad4(b):
    return b + b"\0" * (-len(b) % 4)


def block(key, value=b"", children=b"", text=False):
    """One VS_VERSIONINFO node (length, value length, type, key, value, children)."""
    head = pad4(struct.pack("<HHH", 0, len(value) // 2 if text else len(value), int(text)) +
                (key + "\0").encode("utf-16le"))
    body = head + value
    if children:
        body = pad4(body) + children
    return struct.pack("<H", len(body)) + body[2:]


def version_info(info):
    f = info["FixedFileInfo"]
    quad = lambda v: ((v["Major"] << 16) | v["Minor"], (v["Patch"] << 16) | v["Build"])
    fixed = struct.pack("<13I", 0xFEEF04BD, 0x10000, *quad(f["FileVersion"]), *quad(f["ProductVersion"]),
                        0x3F, 0, 0x40004, 1, 0, 0, 0)
    strings = b"".join(pad4(block(k, (v + "\0").encode("utf-16le"), text=True))
                       for k, v in sorted(info["StringFileInfo"].items()))
    table = block("StringFileInfo", children=block("040904B0", children=strings, text=True), text=True)
    var = block("VarFileInfo", children=block("Translation", struct.pack("<HH", LANG, 1200)), text=True)
    return block("VS_VERSION_INFO", fixed, pad4(table) + var)


def icons(path):
    d = open(path, "rb").read()
    n = struct.unpack_from("<H", d, 4)[0]
    images, group = [], struct.pack("<HHH", 0, 1, n)
    for i in range(n):
        w, h, c, z, planes, bpp, size, off = struct.unpack_from("<BBBBHHII", d, 6 + 16 * i)
        images.append(d[off:off + size])
        group += struct.pack("<BBBBHHIH", w, h, c, z, planes, bpp, size, i + 1)
    return images, group


def build():
    info = json.load(open(os.path.join(HERE, "versioninfo.json"), encoding="utf-8"))
    images, group = icons(os.path.join(HERE, "app.ico"))
    manifest = open(os.path.join(HERE, "app.manifest"), "rb").read()
    tree = {RT_ICON: {i + 1: im for i, im in enumerate(images)}, RT_GROUP_ICON: {1: group},
            RT_VERSION: {1: version_info(info)}, RT_MANIFEST: {1: manifest}}

    # resource directory: type -> name -> language -> data entry
    leaves = [(t, n) for t in tree for n in tree[t]]
    type_dirs = 16 + 8 * len(tree)
    name_dirs = type_dirs + sum(16 + 8 * len(tree[t]) for t in tree)
    entries = name_dirs + 24 * len(leaves)
    data_at = entries + 16 * len(leaves)
    directory = lambda ids: struct.pack("<IIHHHH", 0, 0, 0, 0, 0, ids)

    root = directory(len(tree))
    second, third, table, blob, relocs = b"", b"", b"", b"", []
    leaf = 0
    for t in tree:
        root += struct.pack("<II", t, 0x80000000 | (type_dirs + len(second)))
        second += directory(len(tree[t]))
        for n in tree[t]:
            second += struct.pack("<II", n, 0x80000000 | (name_dirs + 24 * leaf))
            third += directory(1) + struct.pack("<II", LANG, entries + 16 * leaf)
            data = tree[t][n]
            relocs.append(entries + 16 * leaf)
            table += struct.pack("<IIII", data_at + len(blob), len(data), 0, 0)
            blob += data + b"\0" * (-len(data) % 8)
            leaf += 1
    raw = root + second + third + table + blob

    reloc_at = 60 + len(raw)
    symbols_at = reloc_at + 10 * len(relocs)
    out = struct.pack("<HHIIIHH", 0x8664, 1, 0, symbols_at, 1, 0, 0)
    out += struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(raw), 60, reloc_at, 0, len(relocs), 0, 0x40000040)
    out += raw
    out += b"".join(struct.pack("<IIH", r, 0, 3) for r in relocs)          # IMAGE_REL_AMD64_ADDR32NB
    out += struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)                # the section symbol
    out += struct.pack("<I", 4)                                            # empty string table
    return out


if __name__ == "__main__":
    out = build()
    open(os.path.join(ROOT, "resource_windows_amd64.syso"), "wb").write(out)
    print(f"resource_windows_amd64.syso written ({len(out):,} bytes)")
