#!/usr/bin/env python3
"""Draws the sword icon and writes lsm.ico and lsm_windows_amd64.syso.

The .syso is a Windows resource (icon + version info) that `go build` links
into the exe by itself. Run:  python3 make_resources.py   (needs Pillow)
"""
import io, struct
from PIL import Image, ImageDraw

SIZES = [16, 24, 32, 48, 64, 256]
NAME = "LSM"


def sword(master=1024):
    """A sword, tip to the upper right, drawn bold so it reads at 16 px."""
    k = master / 256
    S = lambda pts: [(x * k, y * k) for x, y in pts]
    outline = (22, 22, 28, 255)
    img = Image.new("RGBA", (master, master), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)

    def shape(pts, fill, width=7):
        pts = S(pts)
        d.polygon(pts, fill=fill, outline=outline, width=int(width * k))

    # blade, two-toned for depth
    shape([(128, 8), (150, 52), (150, 152), (106, 152), (106, 52)], (226, 233, 243, 255))
    d.polygon(S([(128, 14), (146, 52), (146, 150), (128, 150)]), fill=(168, 181, 201, 255))
    d.line(S([(128, 40), (128, 140)]), fill=(120, 134, 158, 255), width=int(4 * k))
    # crossguard
    shape([(62, 150), (194, 150), (194, 176), (62, 176)], (240, 186, 52, 255), 8)
    d.rectangle(S([(66, 166), (190, 172)]), fill=(184, 128, 24, 255))
    # grip with wraps
    shape([(116, 176), (140, 176), (140, 214), (116, 214)], (128, 76, 42, 255), 7)
    for y in (186, 197, 208):
        d.line(S([(117, y), (139, y)]), fill=(70, 40, 22, 255), width=int(3 * k))
    # pommel
    c = S([(128, 226)])[0]
    r = 17 * k
    d.ellipse([c[0] - r, c[1] - r, c[0] + r, c[1] + r], fill=(240, 186, 52, 255), outline=outline, width=int(7 * k))

    img = img.rotate(-45, resample=Image.BICUBIC, center=(master / 2, master / 2))
    # scale up a little around the middle so it fills the square
    f = 1.12
    big = img.resize((int(master * f), int(master * f)), Image.LANCZOS)
    o = (big.width - master) // 2
    return big.crop((o, o + int(master * 0.015), o + master, o + int(master * 0.015) + master))


def png_bytes(im):
    b = io.BytesIO()
    im.save(b, "PNG")
    return b.getvalue()


def dib_bytes(im):
    """32-bit icon image: BITMAPINFOHEADER, bottom-up BGRA, empty AND mask."""
    w, h = im.size
    px = im.convert("RGBA").load()
    rows = []
    for y in range(h - 1, -1, -1):
        rows.append(b"".join(struct.pack("<BBBB", px[x, y][2], px[x, y][1], px[x, y][0], px[x, y][3]) for x in range(w)))
    mask = (b"\0" * (((w + 31) // 32) * 4)) * h
    hdr = struct.pack("<IiiHHIIiiII", 40, w, h * 2, 1, 32, 0, w * h * 4 + len(mask), 0, 0, 0, 0)
    return hdr + b"".join(rows) + mask


def make_images():
    m = sword()
    out = []
    for s in SIZES:
        im = m.resize((s, s), Image.LANCZOS)
        out.append((s, png_bytes(im) if s >= 256 else dib_bytes(im)))
    return m, out


# ---------------------------------------------------------------- .ico file
def write_ico(path, images):
    head = struct.pack("<HHH", 0, 1, len(images))
    off = 6 + 16 * len(images)
    ents, data = b"", b""
    for s, blob in images:
        ents += struct.pack("<BBBBHHII", s % 256, s % 256, 0, 0, 1, 32, len(blob), off + len(data))
        data += blob
    open(path, "wb").write(head + ents + data)


# ---------------------------------------------------------------- version info
def pad4(b):
    return b + b"\0" * (-len(b) % 4)


def vs_node(key, value=b"", children=b"", wtype=1, vlen=0):
    body = struct.pack("<HHH", 0, vlen, wtype) + (key + "\0").encode("utf-16le")
    body = pad4(body) + value
    body = pad4(body) + children
    return struct.pack("<H", len(body)) + body[2:]


def version_info():
    v = (1, 0, 0, 0)
    ms, ls = v[0] << 16 | v[1], v[2] << 16 | v[3]
    fixed = struct.pack("<13I", 0xFEEF04BD, 0x00010000, ms, ls, ms, ls, 0x3F, 0, 0x00040004, 1, 0, 0, 0)
    strings = {"CompanyName": "", "FileDescription": NAME, "FileVersion": "1.0.0.0", "InternalName": NAME,
               "OriginalFilename": NAME + ".exe", "ProductName": NAME, "ProductVersion": "1.0.0.0"}
    items = b""
    for k, val in strings.items():
        data = (val + "\0").encode("utf-16le")
        items += pad4(vs_node(k, data, wtype=1, vlen=len(data) // 2))
    table = vs_node("040904B0", children=items, wtype=1)
    sfi = vs_node("StringFileInfo", children=pad4(table), wtype=1)
    var = vs_node("Translation", struct.pack("<HH", 0x0409, 0x04B0), wtype=0, vlen=4)
    vfi = vs_node("VarFileInfo", children=pad4(var), wtype=1)
    return vs_node("VS_VERSION_INFO", fixed, pad4(sfi) + pad4(vfi), wtype=0, vlen=len(fixed))


# ---------------------------------------------------------------- .syso (COFF)
def build_syso(resources, lang=0x0409):
    """resources: {type: [(id, bytes)]}. Returns a COFF object with one .rsrc section."""
    types = sorted(resources)
    # layout: root dir, type dirs (id level), language dirs, data entries, blobs
    pos = 16 + 8 * len(types)
    id_dir = {}
    for t in types:
        id_dir[t] = pos
        pos += 16 + 8 * len(resources[t])
    lang_dir = {}
    for t in types:
        for rid, _ in resources[t]:
            lang_dir[t, rid] = pos
            pos += 16 + 8
    entry = {}
    for t in types:
        for rid, _ in resources[t]:
            entry[t, rid] = pos
            pos += 16
    blob_at = {}
    for t in types:
        for rid, blob in resources[t]:
            pos = (pos + 7) & ~7
            blob_at[t, rid] = pos
            pos += len(blob)
    total = (pos + 3) & ~3

    sec = bytearray(total)
    relocs = []

    def dir_header(at, n):
        struct.pack_into("<IIHHHH", sec, at, 0, 0, 0, 0, 0, n)

    dir_header(0, len(types))
    for i, t in enumerate(types):
        struct.pack_into("<II", sec, 16 + 8 * i, t, 0x80000000 | id_dir[t])
        dir_header(id_dir[t], len(resources[t]))
        for j, (rid, _) in enumerate(sorted(resources[t])):
            struct.pack_into("<II", sec, id_dir[t] + 16 + 8 * j, rid, 0x80000000 | lang_dir[t, rid])
            dir_header(lang_dir[t, rid], 1)
            struct.pack_into("<II", sec, lang_dir[t, rid] + 16, lang, entry[t, rid])
            blob = dict(resources[t])[rid]
            struct.pack_into("<IIII", sec, entry[t, rid], blob_at[t, rid], len(blob), 0, 0)
            relocs.append(entry[t, rid])  # OffsetToData becomes an RVA
            sec[blob_at[t, rid]:blob_at[t, rid] + len(blob)] = blob

    raw = 20 + 40
    coff = struct.pack("<HHIIIHH", 0x8664, 1, 0, raw + len(sec) + 10 * len(relocs), 1, 0, 0)
    shdr = struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(sec), raw, raw + len(sec), 0, len(relocs), 0, 0x40000040)
    rel = b"".join(struct.pack("<IIH", r, 0, 3) for r in relocs)  # IMAGE_REL_AMD64_ADDR32NB
    sym = struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
    return coff + shdr + bytes(sec) + rel + sym + struct.pack("<I", 4)


def main():
    master, images = make_images()
    master.resize((256, 256), Image.LANCZOS).save("lsm_preview.png")
    write_ico("lsm.ico", images)
    group = struct.pack("<HHH", 0, 1, len(images))
    icons = []
    for i, (s, blob) in enumerate(images, start=1):
        group += struct.pack("<BBBBHHIH", s % 256, s % 256, 0, 0, 1, 32, len(blob), i)
        icons.append((i, blob))
    syso = build_syso({3: icons, 14: [(1, group)], 16: [(1, version_info())]})
    open("lsm_windows_amd64.syso", "wb").write(syso)
    print("wrote lsm.ico, lsm_windows_amd64.syso (%d bytes)" % len(syso))


if __name__ == "__main__":
    main()
