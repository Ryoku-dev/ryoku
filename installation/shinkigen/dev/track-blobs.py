#!/usr/bin/env python3
"""Find the salient blobs the Shinkigen tracker locks onto, per figure.

Reads every figure core/Look.qml names (id -> path, depth) plus every other
gui/art/<id>/statue-1024.webp or composite.webp (with statue-depth.webp when present), finds 5-8
spread-out salient regions per figure and writes gui/art/tracks.json:

    { "<figure id>": [ { "x", "y", "w", "h", "tag" }, ... ] }

and, in the same run, gui/art/levels.json (the matte's luminance levels):

    { "<figure id>": { "black": p2, "white": p98, "gamma": g } }

where g maps the median to 0.5 after levelling, clamped 0.5..2.

Boxes are normalised 0..1 of the full image, sorted top to bottom. With a depth
map the blobs come from local protrusion (what stands out of the stone); without
one from bright, high local contrast regions inside the alpha matte. Output is
deterministic.

Usage: python3 installation/shinkigen/dev/track-blobs.py
"""

import json
import re
import sys
from collections import deque
from pathlib import Path

import numpy as np
from PIL import Image

HERE = Path(__file__).resolve().parent
GUI = HERE.parent / "gui"
REPO = HERE.parent.parent.parent
LOOK = GUI / "core" / "Look.qml"
ART = GUI / "art"
OUT = ART / "tracks.json"
LEVELS = ART / "levels.json"

LONG_SIDE = 128
MIN_BLOBS, MAX_BLOBS = 5, 8
FILL_TO = 7  # peaks top up thin results to this many
PERCENTILES = (90, 86, 82, 78, 74, 70)

# how to read a position inside the matte; anything unlisted is a full statue
KIND = {
    "hannya": "mask",
    "zeus": "bust", "zeus-otricoli": "bust", "anytos": "bust", "caracalla": "bust",
}
# for busts: how far down the matte the head reaches (crown 0 .. chin 1); the rest is chest
HEAD = {"caracalla": 0.52, "anytos": 0.82, "zeus": 0.6}
HEAD_DEFAULT = 0.68
HEAD_PICKS = 4  # a bust's tracker should mostly lock on the face, not the drapery
# the word for a bust's top band where it is not hair
TOP = {}
# art Look lists that no tracker locks on (the Reach hands draw their own light)
UNTRACKED = {"hands"}


def figures():
    """[(id, image path, depth path or None)] in Look order, then any other art/<id>/ sets."""
    text = LOOK.read_text(encoding="utf-8")
    art_dir = re.search(r'artDir:\s*root\.repo\s*\+\s*"([^"]+)"', text)
    dirs = {
        "artDir": REPO / (art_dir.group(1).lstrip("/") if art_dir else "ryoku/shell/quickshell/welcome/art"),
        "guiDir": GUI,
        "repo": REPO,
    }

    def resolve(fid, expr):
        # root.<dir> + "/rel" (the current form) or a bare file name under artDir (the old one)
        m = re.fullmatch(r'root\.(\w+)\s*\+\s*"([^"]+)"', expr.strip())
        if m and m.group(1) in dirs:
            return dirs[m.group(1)] / m.group(2).lstrip("/")
        m = re.fullmatch(r'"([^"]+)"', expr.strip())
        if m:
            return dirs["artDir"] / m.group(1)
        sys.exit(f"track-blobs: {fid}: cannot read path {expr!r} in {LOOK}")

    block = re.search(r"figures:\s*\(\{(.*?)\}\)", text, re.S)
    if not block:
        sys.exit("track-blobs: no figures map in " + str(LOOK))
    out = []
    for quoted, bare, body in re.findall(r'(?:"([^"]+)"|([A-Za-z_][\w-]*))\s*:\s*\{(.*?)\}', block.group(1), re.S):
        fid = quoted or bare
        fields = dict(re.findall(r'(\w+)\s*:\s*((?:root\.\w+\s*\+\s*)?"[^"]*")', body))
        image = fields.get("path") or fields.get("file")
        if not image:
            sys.exit(f"track-blobs: {fid}: no path in {LOOK}")
        depth = resolve(fid, fields["depth"]) if "depth" in fields else None
        if fid not in UNTRACKED:
            out.append((fid, resolve(fid, image), depth))
    ids = re.search(r"figureIds:\s*\[([^\]]*)\]", text)
    if ids:
        order = re.findall(r'"([^"]+)"', ids.group(1))
        out.sort(key=lambda f: order.index(f[0]) if f[0] in order else len(order))
    known = {f[0] for f in out}
    for d in sorted(p for p in ART.iterdir() if p.is_dir() and p.name not in known):
        # a copied statue (statue-1024 + statue-depth) or a generated composite
        img = next((d / n for n in ("statue-1024.webp", "composite.webp") if (d / n).exists()), None)
        if img is not None:
            depth = d / "statue-depth.webp"
            out.append((d.name, img, depth if depth.exists() else None))
    # art Look already lists but nobody has made yet waits
    # for the next run; a missing depth map just means no depth
    ready = []
    for fid, img, depth in out:
        if not img.exists():
            print(f"track-blobs: {fid}: skipped, {img} does not exist yet", file=sys.stderr)
            continue
        ready.append((fid, img, depth if depth is not None and depth.exists() else None))
    return ready


def box_blur(a, r):
    """Mean over a (2r+1)^2 window, edges clamped."""
    if r <= 0:
        return a.copy()
    p = np.pad(a, r, mode="edge")
    k = 2 * r + 1
    c = np.cumsum(np.pad(p, ((1, 0), (0, 0))), axis=0)
    p = (c[k:] - c[:-k]) / k
    c = np.cumsum(np.pad(p, ((0, 0), (1, 0))), axis=1)
    return (c[:, k:] - c[:, :-k]) / k


def masked_blur(a, m, r):
    """Blur of a counting only matte pixels, so the transparent ground adds no contrast."""
    return box_blur(a * m, r) / np.maximum(box_blur(m, r), 1e-6)


def erode(m, r):
    """Shrink the matte, treating the image border as outside (a bust cut by the frame)."""
    p = np.pad(m.astype(float), r)
    return box_blur(p, r)[r:-r, r:-r] > 0.999


def norm(a, m):
    v = a[m]
    lo, hi = np.percentile(v, 2), np.percentile(v, 98)
    return np.clip((a - lo) / max(hi - lo, 1e-6), 0, 1) * m


def components(mask):
    """8-connected components as lists of (y, x), in raster order of their first pixel."""
    h, w = mask.shape
    seen = np.zeros_like(mask, dtype=bool)
    out = []
    for y0, x0 in zip(*np.nonzero(mask)):
        if seen[y0, x0]:
            continue
        seen[y0, x0] = True
        q, pix = deque([(y0, x0)]), []
        while q:
            y, x = q.popleft()
            pix.append((y, x))
            for dy in (-1, 0, 1):
                for dx in (-1, 0, 1):
                    ny, nx = y + dy, x + dx
                    if 0 <= ny < h and 0 <= nx < w and mask[ny, nx] and not seen[ny, nx]:
                        seen[ny, nx] = True
                        q.append((ny, nx))
        out.append(pix)
    return out


def saliency(img_path, depth_path):
    im = Image.open(img_path).convert("RGBA")
    W, H = im.size
    s = LONG_SIDE / max(W, H)
    w, h = max(1, round(W * s)), max(1, round(H * s))
    small = np.asarray(im.resize((w, h), Image.BOX), dtype=float) / 255.0
    alpha = small[..., 3]
    matte = alpha >= 0.5
    inner = erode(matte, 2) & matte
    if inner.sum() < 50:
        inner = matte
    m = matte.astype(float)
    lum = (0.2126 * small[..., 0] + 0.7152 * small[..., 1] + 0.0722 * small[..., 2])
    mean = masked_blur(lum, m, 3)
    var = masked_blur(lum * lum, m, 2) - masked_blur(lum, m, 2) ** 2
    contrast = np.sqrt(np.maximum(var, 0))
    sal = 0.45 * norm(mean, inner) + 0.55 * norm(contrast, inner)
    if depth_path is not None:
        d = Image.open(depth_path).convert("L").resize((w, h), Image.BOX)
        depth = np.asarray(d, dtype=float) / 255.0
        protrusion = depth - masked_blur(depth, m, 9)
        sal = 0.7 * norm(protrusion, inner) + 0.3 * sal
    sal = box_blur(sal, 1) * inner
    return sal, inner, (w, h)


def blobs_for(sal, inner, size, head=None):
    """head: for a bust, the matte fraction its head reaches; up to HEAD_PICKS blobs go there first."""
    w, h = size
    ys, xs = np.nonzero(inner)
    my0, my1, mx0, mx1 = ys.min(), ys.max() + 1, xs.min(), xs.max() + 1
    mspan = max(my1 - my0, mx1 - mx0)
    min_dist = 0.2 * np.sqrt((my1 - my0) * (mx1 - mx0))
    min_side, max_side = 0.06 * mspan, 0.15 * mspan
    min_area = max(4, int(0.0015 * inner.sum()))

    cands = []
    for p in PERCENTILES:
        cut = np.percentile(sal[inner], p)
        for pix in components(sal >= cut):
            if len(pix) < min_area:
                continue  # tiny specks fold into the neighbours that survive
            py = np.array([q[0] for q in pix])
            px = np.array([q[1] for q in pix])
            wt = sal[py, px]
            cy, cx = float((py * wt).sum() / wt.sum()), float((px * wt).sum() / wt.sum())
            bw = np.clip(px.max() - px.min() + 1, min_side, max_side)
            bh = np.clip(py.max() - py.min() + 1, min_side, max_side)
            cands.append((float(wt.sum()) * (1.0 + p / 100.0), cy, cx, float(bw), float(bh)))
    # strongest first; ties broken by position so the order never depends on luck
    cands.sort(key=lambda c: (-round(c[0], 6), round(c[1], 3), round(c[2], 3)))

    chosen = []

    def far(cy, cx, dist):
        return all((cy - c[0]) ** 2 + (cx - c[1]) ** 2 >= dist ** 2 for c in chosen)

    # a bust's head is small next to its drapery: lock on it first, spaced by its own size
    if head is not None:
        hy1 = my0 + head * (my1 - my0)
        rows = inner[my0:int(np.ceil(hy1))]
        cols = np.nonzero(rows.any(0))[0]
        if cols.size:
            head_dist = 0.32 * np.sqrt((hy1 - my0) * (cols.max() + 1 - cols.min()))
            # shoulders and drapery reach up beside the head: keep to the central 60 %
            cx0, cx1 = mx0 + 0.2 * (mx1 - mx0), mx1 - 0.2 * (mx1 - mx0)
            for _, cy, cx, bw, bh in cands:
                if len(chosen) >= HEAD_PICKS:
                    break
                if cy < hy1 and cx0 <= cx <= cx1 and far(cy, cx, head_dist):
                    chosen.append((cy, cx, min(bw, 1.1 * head_dist), min(bh, 1.1 * head_dist)))
            # the head's own peaks when the thresholds merged it into too few regions
            rest = sal.copy()
            rest[int(np.ceil(hy1)):] = 0
            rest[:, :int(np.ceil(cx0))] = 0
            rest[:, int(cx1) + 1:] = 0
            yy, xx = np.mgrid[0:h, 0:w]
            for cy, cx, _, _ in chosen:
                rest[(yy - cy) ** 2 + (xx - cx) ** 2 < head_dist ** 2] = 0
            side = min(max_side, 0.9 * head_dist)
            while len(chosen) < HEAD_PICKS and rest.max() > 0:
                cy, cx = np.unravel_index(int(np.argmax(rest)), rest.shape)
                chosen.append((float(cy), float(cx), side, side))
                rest[(yy - cy) ** 2 + (xx - cx) ** 2 < head_dist ** 2] = 0

    for _, cy, cx, bw, bh in cands:
        if len(chosen) >= MAX_BLOBS:
            break
        if far(cy, cx, min_dist):
            chosen.append((cy, cx, bw, bh))

    # too few distinct components: take the strongest remaining peaks, spread out
    if len(chosen) < FILL_TO:
        rest = sal.copy()
        yy, xx = np.mgrid[0:h, 0:w]
        for cy, cx, _, _ in chosen:
            rest[(yy - cy) ** 2 + (xx - cx) ** 2 < min_dist ** 2] = 0
        while len(chosen) < FILL_TO and rest.max() > 0:
            cy, cx = np.unravel_index(int(np.argmax(rest)), rest.shape)
            side = 0.5 * (min_side + max_side)
            chosen.append((float(cy), float(cx), side, side))
            rest[(yy - cy) ** 2 + (xx - cx) ** 2 < min_dist ** 2] = 0

    out = []
    for cy, cx, bw, bh in chosen:
        bw, bh = bw * 1.1, bh * 1.1
        x0 = min(max(cx - bw / 2, 0), w - bw)
        y0 = min(max(cy - bh / 2, 0), h - bh)
        out.append({
            "x": round(x0 / w, 4), "y": round(y0 / h, 4),
            "w": round(bw / w, 4), "h": round(bh / h, 4),
            "u": (cx - mx0) / max(mx1 - mx0, 1), "v": (cy - my0) / max(my1 - my0, 1),
        })
    return out


def tag(kind, u, v, head=HEAD_DEFAULT, top="CURL"):
    """A short word for where a blob sits inside the matte (u, v in 0..1)."""
    side = abs(u - 0.5)
    if kind == "mask":
        if v < 0.2:
            return "HORN" if side > 0.22 else "BROW"
        if v < 0.36:
            return "BROW"
        if v < 0.52:
            return "EYE" if side > 0.08 else "NOSE"
        if v < 0.62:
            return "CHEEK" if side > 0.2 else "NOSE"
        if v < 0.86:
            return "FANG" if side < 0.2 else "JAW"
        return "CHIN"
    if kind == "bust":
        if v >= head:
            return "DRAPE" if side > 0.2 else "CHEST"
        v *= HEAD_DEFAULT / head  # the breakpoints below are for a head reaching 0.68
        if v < 0.14:
            return top
        if v < 0.28:
            return "HAIR" if side > 0.2 else "BROW"
        if v < 0.4:
            return "HAIR" if side > 0.24 else "EYE" if side > 0.05 else "BROW"
        if v < 0.5:
            return "HAIR" if side > 0.26 else "CHEEK" if side > 0.1 else "NOSE"
        return "BEARD"
    if v < 0.13:
        return "HEAD"
    if v < 0.24:
        return "SHOULDER" if side > 0.12 else "NECK"
    if v < 0.42:
        return "HAND" if side > 0.3 else "ARM" if side > 0.18 else "CHEST"
    if v < 0.58:
        return "HAND" if side > 0.28 else "TORSO"
    if v < 0.76:
        return "ROBE" if side > 0.25 else "THIGH"
    if v < 0.9:
        return "KNEE" if side < 0.2 else "LEG"
    return "BASE"


def track(fid, img, depth):
    sal, inner, size = saliency(img, depth)
    kind = KIND.get(fid, "statue")
    head = HEAD.get(fid, HEAD_DEFAULT)
    blobs = blobs_for(sal, inner, size, head if kind == "bust" else None)
    blobs.sort(key=lambda b: (b["y"], b["x"]))
    words = [tag(kind, b["u"], b["v"], head, TOP.get(fid, "CURL")) for b in blobs]
    out = []
    for b, word in zip(blobs, words):
        if words.count(word) > 1:
            # duplicates read by side; the image's left is the figure's right
            word += " R" if b["u"] < 0.47 else " L" if b["u"] > 0.53 else " C"
            n = sum(1 for o in out if o["tag"] == word)
            if n:
                word += str(n + 1)
        out.append({"x": b["x"], "y": b["y"], "w": b["w"], "h": b["h"], "tag": word})
    return out


def levels(img):
    """p2 / p98 of the matte's luminance (alpha > 0.5) and the gamma that puts its median at 0.5."""
    a = np.asarray(Image.open(img).convert("RGBA"), dtype=float) / 255.0
    lum = 0.2126 * a[..., 0] + 0.7152 * a[..., 1] + 0.0722 * a[..., 2]
    v = lum[a[..., 3] > 0.5]
    black, median, white = (float(x) for x in np.percentile(v, (2, 50, 98)))
    mid = np.clip((median - black) / max(white - black, 1e-6), 1e-3, 1 - 1e-3)
    gamma = float(np.clip(np.log(0.5) / np.log(mid), 0.5, 2.0))
    return {"black": round(black, 4), "white": round(white, 4), "gamma": round(gamma, 4)}


def main():
    figs = figures()
    tracks = {fid: track(fid, img, depth) for fid, img, depth in figs}
    lines = ["{"]
    keys = list(tracks)
    for i, fid in enumerate(keys):
        lines.append(f"  {json.dumps(fid)}: [")
        rows = [json.dumps(b, separators=(", ", ": ")) for b in tracks[fid]]
        lines += [f"    {r}{',' if j < len(rows) - 1 else ''}" for j, r in enumerate(rows)]
        lines.append("  ]" + ("," if i < len(keys) - 1 else ""))
    lines.append("}")
    OUT.write_text("\n".join(lines) + "\n", encoding="utf-8")
    level = {fid: levels(img) for fid, img, _ in figs}
    rows = [f"  {json.dumps(fid)}: {json.dumps(level[fid], separators=(', ', ': '))}" for fid in keys]
    LEVELS.write_text("{\n" + ",\n".join(rows) + "\n}\n", encoding="utf-8")
    for fid in keys:
        print(f"{fid}: {len(tracks[fid])} blobs  " + " ".join(b["tag"] for b in tracks[fid]))
        print(f"{fid}: levels {level[fid]}")


if __name__ == "__main__":
    main()
