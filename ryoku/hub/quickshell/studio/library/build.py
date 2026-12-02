#!/usr/bin/env python3
"""Rebuild the Card Studio shape and icon library from pinned upstream sources.

Downloads Tabler Icons and game-icons.net at fixed versions, keeps the curated
subset below, normalises every SVG to single-colour white with no ids, styles,
scripts or external references, writes the Ryoku shapes, and regenerates
manifest.json, LICENSES/ and the per-author credits. Standard library only.

    python3 build.py [--cache DIR]
"""

import argparse
import hashlib
import io
import json
import math
import os
import re
import shutil
import sys
import tarfile
import urllib.request
import xml.etree.ElementTree as ET
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[4]

TABLER_VERSION = "3.55.0"
TABLER_URL = f"https://registry.npmjs.org/@tabler/icons/-/icons-{TABLER_VERSION}.tgz"
TABLER_SHA256 = "3691110196cacc12039008244534389efe2e00b89e7127505d887bf1140bec7e"

GAME_COMMIT = "82d948812bfe3f269ef8f731dcdb07b08160edc4"
GAME_URL = f"https://codeload.github.com/game-icons/icons/tar.gz/{GAME_COMMIT}"

CC_BY_URL = "https://creativecommons.org/licenses/by/3.0/legalcode.txt"

SETS = [
    {"id": "tabler", "name": "Tabler Icons", "author": "Paweł Kuna", "license": "MIT", "url": "https://tabler.io/icons"},
    {"id": "game", "name": "game-icons.net", "license": "CC BY 3.0", "url": "https://game-icons.net"},
    {"id": "shape", "name": "Ryoku shapes", "author": "Ryoku", "license": "GPL-3.0-or-later"},
]

CATEGORIES = [
    ("shapes", "Shapes"), ("symbols", "Symbols"), ("stars", "Stars"), ("hearts", "Hearts"),
    ("sigils", "Sigils"), ("skulls", "Skulls"), ("creatures", "Creatures"), ("masks", "Masks"),
    ("wings", "Wings"), ("weapons", "Weapons"), ("shields", "Shields"), ("fire", "Fire"),
    ("royal", "Royal"), ("animals", "Animals"), ("nature", "Nature"), ("weather", "Weather"),
    ("cosmos", "Cosmos"), ("tech", "Tech"), ("gaming", "Gaming"), ("music", "Music"),
    ("arrows", "Arrows"), ("flags", "Flags"),
]

# Tabler names kept per studio category; each brings its filled variant too when upstream has one.
TABLER = {
    "symbols": "ankh biohazard radioactive peace yin-yang om torii cross menorah infinity atom atom-2 spiral "
               "command asterisk hash at wand crystal-ball eye eye-closed fingerprint key lock anchor compass "
               "target crosshair focus-2 bomb bell hourglass recycle copyleft ribbon-health badge badges "
               "military-award military-rank award medal medal-2 brain dna flask test-pipe bulb puzzle mask "
               "mood-happy mood-angry mood-wink mood-crazy-happy mood-xd mood-tongue-wink mood-smile "
               "mood-surprised mood-wrrr mood-nerd mood-sick mood-cry thumb-up hand-stop hand-love-you "
               "hand-finger poo zzz",
    "stars": "star star-half stars sparkles north-star meteor comet michelin-star brightness",
    "hearts": "heart hearts heart-broken heart-handshake heartbeat activity-heartbeat circle-heart",
    "arrows": "arrow-big-up arrow-big-down arrow-big-left arrow-big-right arrow-big-up-lines "
              "arrow-big-right-lines arrow-badge-up arrow-badge-down arrow-badge-left arrow-badge-right "
              "chevron-up chevrons-up chevrons-down chevrons-left chevrons-right arrow-up arrow-right "
              "arrow-loop-right arrows-shuffle arrows-cross arrow-curve-right arrow-wave-right-up "
              "arrow-zig-zag arrows-move refresh rotate repeat caret-up caret-right location navigation "
              "send direction-sign arrow-autofit-up arrows-maximize",
    "flags": "flag flag-2 flag-3 pennant pennant-2 building-castle",
    "music": "music playlist vinyl disc guitar-pick headphones microphone microphone-2 piano player-play "
             "player-record wave-sine wave-square wave-saw-tool volume speakerphone radio metronome",
    "weather": "sun sun-high sun-low moon moon-stars moon-2 cloud cloud-rain cloud-storm cloud-snow "
               "cloud-bolt cloud-fog snowflake tornado rainbow wind storm sunrise sunset temperature "
               "umbrella droplet droplets flare haze mist whirl bolt",
    "nature": "leaf leaf-2 leaf-maple plant plant-2 seedling tree trees flower cactus clover cherry feather "
              "mountain mushroom acorn iceberg ripple twig",
    "animals": "bat cat dog deer dragon fish fish-bone horse paw pig snail spider butterfly bug",
    "cosmos": "planet rocket ufo alien orbit satellite telescope galaxy universe",
    "tech": "cpu cpu-2 robot robot-face keyboard code terminal terminal-2 binary binary-tree wifi antenna "
            "radar radar-2 battery battery-charging plug power device-desktop device-laptop device-mobile "
            "server database qrcode headset camera box augmented-reality drone circuit-diode",
    "gaming": "device-gamepad device-gamepad-2 device-gamepad-3 dice dice-5 dice-6 chess-knight chess-king "
              "chess-queen chess-rook chess cards poker-chip treasure-chest trophy target-arrow karate "
              "ball-football ball-basketball olympic-torch meeple joker fidget-spinner ghost ghost-2 "
              "ghost-3 pumpkin-scary skull bone helmet tank spade clubs diamonds",
    "weapons": "sword swords axe archery-arrow bow",
    "shields": "shield shield-half shield-chevron shield-lock",
    "fire": "flame campfire candle",
    "royal": "crown diamond",
    "shapes": "circle square triangle triangle-inverted hexagon octagon pentagon square-rotated circles cube "
              "cone cylinder sphere pyramid oval octahedron square-rounded circle-dashed circle-dotted "
              "circle-half hexagons triangles polygon prism rectangle",
}

# game-icons.net authors whose icons are CC BY 3.0 (upstream folder → credited name).
GAME_AUTHORS = {
    "lorc": "Lorc", "delapouite": "Delapouite", "john-colburn": "John Colburn", "felbrigg": "Felbrigg",
    "john-redman": "John Redman", "carl-olsen": "Carl Olsen", "sbed": "Sbed", "priorblue": "PriorBlue",
    "willdabeast": "Willdabeast", "lord-berandas": "Lord Berandas", "irongamer": "Irongamer",
    "heavenly-dog": "HeavenlyDog", "lucasms": "Lucas", "faithtoken": "Faithtoken", "skoll": "Skoll",
    "andymeneely": "Andy Meneely", "cathelineau": "Cathelineau", "kier-heyl": "Kier Heyl",
    "aussiesim": "Aussiesim", "sparker": "Sparker", "rihlsul": "Rihlsul", "quoting": "Quoting",
    "guard13007": "Guard13007", "darkzaitzev": "DarkZaitzev", "spencerdub": "SpencerDub",
    "generalace135": "GeneralAce135", "zajkonur": "Zajkonur", "catsu": "Catsu", "starseeker": "Starseeker",
    "pepijn-poolman": "Pepijn Poolman", "pierre-leducq": "Pierre Leducq", "caro-asercion": "Caro Asercion",
    "seregacthtuf": "SeregaCthtuf",
}
AUTHOR_RANK = {"lorc": 0, "delapouite": 1, "skoll": 2, "caro-asercion": 2}

# First matching category wins; MUST names are always kept, the rest fill up to CAP by simplest name.
GAME_KEYWORDS = [
    ("skulls", "skull death bone bones skeleton reaper grim"),
    ("wings", "wing wings winged feather feathered"),
    ("masks", "mask oni kabuki samurai ninja"),
    ("creatures", "dragon demon devil ghost monster kraken hydra phoenix griffin unicorn wyvern tentacle troll "
                  "goblin vampire werewolf minotaur cyclops imp spectre wraith zombie golem chimera basilisk "
                  "medusa harpy fairy angel spirit banshee serpent"),
    ("royal", "crown throne scepter crowned tiara king queen gem jewel crystal diamond"),
    ("weapons", "sword katana axe dagger spear bow scythe hammer mace shuriken kunai crossbow trident halberd "
                "blade sai"),
    ("shields", "shield armor helmet helm gauntlet"),
    ("fire", "flame fire burning torch inferno campfire explosion fireball embers"),
    ("hearts", "heart hearts"),
    ("cosmos", "planet moon sun comet galaxy meteor saturn orbit ufo rocket astronaut star sunrise"),
    ("sigils", "rune sigil pentagram ankh eye triskelion yin celtic knot glyph emblem symbol magic spell lotus "
               "mandala totem alchemy cross pentacle portal"),
    ("animals", "wolf lion tiger bear eagle raven crow snake cobra fox owl bull ram horse stag deer shark "
                "scorpion spider bat cat boar hawk falcon panther koi octopus crab beetle butterfly moth bee "
                "rabbit gorilla elephant whale turtle frog lizard rooster dolphin squid jellyfish swan dove "
                "phoenix griffin"),
    ("nature", "tree leaf flower rose mushroom mountain wave lightning tornado snowflake sakura bamboo vine "
               "thorn cherry oak pine palm cactus volcano water drop icicle sunflower tulip clover"),
    ("gaming", "dice chess controller joystick trophy medal target crosshair rubik puzzle"),
]
GAME_MUST = {
    "skulls": "death-skull skull-crossed-bones crowned-skull horned-skull burning-skull grim-reaper",
    "masks": "oni devil-mask samurai-helmet ninja-mask tribal-mask",
    "creatures": "dragon-head ghost kraken-tentacle hydra griffin-symbol",
    "wings": "angel-wings evil-wings feathered-wing winged-sword winged-shield",
    "weapons": "katana ninja-star north-star-shuriken crossed-swords battle-axe trident scythe",
    "shields": "shield checked-shield spartan-helmet visored-helm",
    "fire": "flame fire fireball campfire",
    "royal": "crown imperial-crown laurel-crown",
    "cosmos": "ringed-planet galaxy comet-spark moon rocket",
    "sigils": "all-seeing-eye ankh eye-of-horus pentacle light-thorny-triskelion",
    "animals": "wolf-head lion eagle-emblem raven snake-bite fox-head",
}
GAME_CAP = {
    "skulls": 28, "wings": 18, "masks": 22, "creatures": 40, "royal": 22, "weapons": 45, "shields": 32,
    "fire": 28, "hearts": 14, "cosmos": 36, "sigils": 40, "animals": 50, "nature": 34, "gaming": 14,
}
# Many upstream icons are variations on one motif; capping each keyword keeps every category varied.
KEYWORD_CAP = 7
GAME_EXCLUDE = re.compile(
    r"potter|jason|diablo|hammer-sickle|iron-cross|spectre-m4|american|death-star|dragon-balls|pacman|"
    r"desert-eagle|baseball-bat|cricket-bat|ping-pong-bat|butterfly-knife|bow-tie|gas-mask|scuba|tarot|"
    r"cyborg|robber|nun|pope|^card-|death-note|syringe|android|zone$|bat-leth|pschent|deshret|hedjet|"
    r"ubisoft|sheikah|hospital-cross|gamepad-cross|checkbox|outfit|velociraptor|architect|pot$|bottle|"
    r"condylura|wound|winged-leg|hand-wing|dummy|ninja-armor|burning-book|punch|organ|coin|meeple|"
    r"bat-blade|nails|gear-hammer|flat-hammer|claw-hammer|bone-knife|necklace|spanner|frequency|electron|"
    r"dissipation|shout|saber|lightning-tear|grade$|mining|diving|astronaut|cadillac|abdominal|cuisses|"
    r"mushroom-cloud|chemical|death-juice|human-target"
)
STOP_WORDS = {"the", "of", "in", "with", "and", "on", "a"}

ANIMATED = [
    ("spinning-star", "Spinning star", "shape/star-5", [("spin", 1, 1, 0)]),
    ("pulsing-heart", "Pulsing heart", "tabler/heart-filled", [("pulse", 1, 2, 0)]),
    ("flickering-flame", "Flickering flame", "game/flame", [("flicker", 0.6, 1, 0), ("pulse", 0.4, 3, 0)]),
    ("spinning-shuriken", "Spinning shuriken", "game/ninja-star", [("spin", 1, 2, 0)]),
    ("orbiting-planet", "Orbiting planet", "game/ringed-planet", [("orbit", 1, 1, 0)]),
    ("blinking-eye", "Blinking eye", "tabler/eye-filled", [("blink", 1, 1, 0)]),
    ("bobbing-ghost", "Bobbing ghost", "tabler/ghost-filled", [("bob", 1, 1, 0), ("sway", 0.3, 1, 0.25)]),
    ("shimmering-crown", "Shimmering crown", "game/crown", [("shimmer", 0.8, 2, 0)]),
    ("swaying-leaf", "Swaying leaf", "tabler/leaf-filled", [("sway", 1, 1, 0)]),
    ("bouncing-ball", "Bouncing ball", "tabler/ball-basketball-filled", [("bounce", 1, 2, 0)]),
    ("floating-skull", "Floating skull", "game/death-skull", [("float", 1, 1, 0)]),
    ("spinning-burst", "Spinning burst", "shape/burst-12", [("spin", 1, 1, 0)]),
    ("pulsing-ring", "Pulsing ring", "shape/ring", [("pulse", 1, 2, 0), ("shimmer", 0.5, 2, 0.5)]),
    ("drifting-cloud", "Drifting cloud", "tabler/cloud-filled", [("drift", 1, 1, 0)]),
    ("wobbling-oni", "Wobbling oni", "game/oni", [("wobble", 0.8, 2, 0)]),
    ("twinkling-sparkles", "Twinkling sparkles", "tabler/sparkles-filled", [("shimmer", 1, 3, 0), ("pulse", 0.5, 3, 0)]),
    ("turning-sun", "Turning sun", "shape/sun", [("spin", 0.25, 1, 0), ("pulse", 0.4, 2, 0)]),
    ("striking-bolt", "Striking bolt", "tabler/bolt-filled", [("flicker", 1, 1, 0)]),
    ("hovering-ufo", "Hovering UFO", "tabler/ufo-filled", [("float", 1, 1, 0)]),
    ("pulsing-target", "Pulsing target", "shape/target", [("pulse", 0.8, 1, 0)]),
    ("waving-flag", "Waving flag", "tabler/flag-filled", [("sway", 0.5, 2, 0), ("wobble", 0.5, 2, 0.25)]),
    ("spinning-atom", "Spinning atom", "tabler/atom", [("spin", 1, 1, 0)]),
    ("blinking-star", "Blinking star", "shape/star-4", [("blink", 1, 2, 0)]),
    ("bouncing-dice", "Bouncing dice", "tabler/dice-5-filled", [("bounce", 1, 1, 0), ("sway", 0.4, 1, 0)]),
    ("drifting-halftone", "Drifting halftone", "shape/halftone", [("drift", 0.6, 1, 0)]),
    ("orbiting-moon", "Orbiting moon", "tabler/moon-filled", [("orbit", 1, 1, 0)]),
    ("shimmering-diamond", "Shimmering diamond", "tabler/diamond-filled", [("shimmer", 1, 2, 0)]),
    ("swinging-katana", "Swinging katana", "game/katana", [("sway", 1, 1, 0)]),
    ("floating-feather", "Floating feather", "tabler/feather-filled", [("float", 1, 1, 0), ("drift", 0.5, 1, 0.5)]),
    ("roaring-dragon", "Roaring dragon", "game/dragon-head", [("pulse", 0.6, 2, 0), ("wobble", 0.3, 2, 0)]),
    ("beating-wing", "Beating wing", "shape/wing", [("wobble", 1, 2, 0)]),
    ("spinning-yin-yang", "Spinning yin yang", "tabler/yin-yang-filled", [("spin", 1, 1, 0)]),
    ("launching-rocket", "Launching rocket", "tabler/rocket", [("bob", 1, 2, 0)]),
]

SVG_NS = "http://www.w3.org/2000/svg"
DRAWING = {"svg", "g", "path", "circle", "ellipse", "rect", "line", "polyline", "polygon"}
HARMLESS = {"title", "desc", "metadata"}
KEEP_ATTRS = {
    "d", "cx", "cy", "r", "rx", "ry", "x", "y", "width", "height", "x1", "y1", "x2", "y2", "points",
    "transform", "fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin", "stroke-miterlimit",
    "fill-rule", "clip-rule", "opacity", "fill-opacity", "stroke-opacity", "viewBox",
}
STYLE_PROPS = KEEP_ATTRS - {"d", "points", "viewBox", "transform"}
ID_RE = re.compile(r"^[a-z0-9-]+$")
LIMIT_BYTES = 5 * 1024 * 1024


def fetch(url, cache, sha256=None):
    name = hashlib.sha256(url.encode()).hexdigest()[:16]
    path = cache / name
    if not path.exists():
        request = urllib.request.Request(url, headers={"User-Agent": "ryoku-card-studio-library/1"})
        with urllib.request.urlopen(request, timeout=120) as response:
            data = response.read()
        path.write_bytes(data)
    data = path.read_bytes()
    if sha256 and hashlib.sha256(data).hexdigest() != sha256:
        path.unlink()
        sys.exit(f"checksum mismatch for {url}")
    return data


def local(tag):
    return tag.rsplit("}", 1)[-1]


def num(value):
    text = f"{value:.2f}".rstrip("0").rstrip(".")
    return "0" if text in ("-0", "") else text


def sanitise(source):
    """Return minified single-colour white SVG text or raise ValueError."""
    root = ET.fromstring(source)
    if local(root.tag) != "svg":
        raise ValueError("root is not <svg>")
    view_box = root.get("viewBox")
    if not view_box:
        raise ValueError("missing viewBox")
    vw, vh = (num(float(v)) for v in view_box.replace(",", " ").split()[2:4])
    backdrop = re.compile(rf"^M0 0h{re.escape(vw)}v{re.escape(vh)}H0z$")

    def clean(el, is_root):
        tag = local(el.tag)
        attrs = {}
        style = el.get("style", "")
        for decl in style.split(";"):
            if ":" in decl:
                key, value = (p.strip() for p in decl.split(":", 1))
                if key in STYLE_PROPS:
                    attrs[key] = value
        for key, value in el.attrib.items():
            key = local(key)
            if key in KEEP_ATTRS and not (is_root and key in ("width", "height", "x", "y")):
                attrs.setdefault(key, value)
        if is_root:
            attrs["viewBox"] = " ".join(view_box.replace(",", " ").split())
            # SVG's default fill is black, which would not tint; make the inherited default white.
            attrs.setdefault("fill", "#ffffff")
        for key in ("fill", "stroke"):
            if key in attrs and attrs[key] != "none":
                attrs[key] = "#ffffff"
        if "d" in attrs:
            attrs["d"] = " ".join(attrs["d"].split())
            if backdrop.match(attrs["d"]):
                return None
        if "points" in attrs:
            attrs["points"] = " ".join(attrs["points"].split())
        children = []
        for child in el:
            child_tag = local(child.tag)
            if child_tag in HARMLESS:
                continue
            if child_tag not in DRAWING:
                raise ValueError(f"unsupported element <{child_tag}>")
            out = clean(child, False)
            if out is not None:
                children.append(out)
        if tag == "g" and not children:
            return None
        head = tag + "".join(f' {k}="{v}"' for k, v in attrs.items())
        if is_root:
            head = f'svg xmlns="{SVG_NS}"' + head[3:]
        return f"<{head}>{''.join(children)}</{tag}>" if children else f"<{head}/>"

    text = clean(root, True)
    if not re.search(r"<(path|circle|ellipse|rect|line|polyline|polygon)\b", text):
        raise ValueError("no drawing left")
    return text


def title(slug):
    words = slug.replace("-", " ").split()
    return " ".join(w.upper() if len(w) <= 2 and w.isalpha() and w not in ("of", "in", "on", "a") else w.capitalize() for w in words)


def tabler_items(archive):
    with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
        def read(name):
            return tar.extractfile(f"package/{name}").read()
        meta = json.loads(read("icons.json"))
        licence = read("LICENSE").decode()
        files, items = {}, []
        for category, names in TABLER.items():
            for name in names.split():
                if name not in meta:
                    sys.exit(f"tabler icon {name} missing in {TABLER_VERSION}")
                tags = [t.lower() for t in meta[name].get("tags", []) if t.lower() != name][:8]
                for style in ("outline", "filled"):
                    if style not in meta[name]["styles"]:
                        continue
                    slug = name if style == "outline" else f"{name}-filled"
                    files[f"tabler/{slug}.svg"] = sanitise(read(f"icons/{style}/{name}.svg"))
                    items.append({
                        "id": f"tabler/{slug}", "set": "tabler", "file": f"tabler/{slug}.svg",
                        "name": title(name) + (" (filled)" if style == "filled" else ""),
                        "category": category, "tags": tags + [style],
                    })
    return files, items, licence


def game_items(archive):
    prefix = f"icons-{GAME_COMMIT}/"
    sources = {}
    with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
        for member in tar.getmembers():
            if not member.isfile() or not member.name.startswith(prefix):
                continue
            rel = member.name[len(prefix):]
            if rel == "license.txt":
                upstream_licence = tar.extractfile(member).read().decode()
            parts = rel.split("/")
            if len(parts) == 2 and parts[1].endswith(".svg") and parts[0] in GAME_AUTHORS:
                sources[(parts[0], parts[1][:-4])] = member
        candidates = {}
        for (folder, name) in sorted(sources, key=lambda k: (AUTHOR_RANK.get(k[0], 3), k[1])):
            if name in candidates or GAME_EXCLUDE.search(name) or not ID_RE.match(name):
                continue
            candidates[name] = folder

        chosen = {}
        for category, names in GAME_MUST.items():
            for name in names.split():
                if name not in candidates:
                    sys.exit(f"game icon {name} missing at {GAME_COMMIT}")
                chosen[name] = category
        pools = {c: [] for c, _ in GAME_KEYWORDS}
        for name in candidates:
            if name in chosen:
                continue
            tokens = name.split("-")
            for category, words in GAME_KEYWORDS:
                keyword = next((w for w in words.split() if w in tokens), None)
                if keyword:
                    pools[category].append((name, keyword))
                    break
        for category, pool in pools.items():
            room = GAME_CAP[category] - sum(1 for c in chosen.values() if c == category)
            per_keyword = {}
            pool.sort(key=lambda p: (len(p[0].split("-")), AUTHOR_RANK.get(candidates[p[0]], 3), p[0]))
            for name, keyword in pool:
                if room <= 0:
                    break
                if per_keyword.get(keyword, 0) < KEYWORD_CAP:
                    per_keyword[keyword] = per_keyword.get(keyword, 0) + 1
                    chosen[name] = category
                    room -= 1

        files, items = {}, []
        for name in sorted(chosen):
            folder = candidates[name]
            files[f"game/{name}.svg"] = sanitise(tar.extractfile(sources[(folder, name)]).read())
            category = chosen[name]
            tags = [t for t in dict.fromkeys(name.split("-")) if t not in STOP_WORDS and not t.isdigit()]
            items.append({
                "id": f"game/{name}", "set": "game", "file": f"game/{name}.svg", "name": title(name),
                "category": category, "tags": [t for t in tags if t != category] + [category],
                "author": GAME_AUTHORS[folder],
            })
    return files, items, upstream_licence


# --- Ryoku shapes (100x100 viewBox, white) -------------------------------------------------------

def pts(points):
    return " ".join(f"{num(x)},{num(y)}" for x, y in points)


def svg(body):
    return f'<svg xmlns="{SVG_NS}" viewBox="0 0 100 100" fill="#fff">{body}</svg>'


def outline(body, width=6, join="miter", cap="butt"):
    return (f'<svg xmlns="{SVG_NS}" viewBox="0 0 100 100" fill="none" stroke="#fff" '
            f'stroke-width="{width}" stroke-linejoin="{join}" stroke-linecap="{cap}">{body}</svg>')


def ring_path(cx, cy, r):
    return f"M{num(cx - r)} {num(cy)}a{num(r)} {num(r)} 0 1 0 {num(2 * r)} 0a{num(r)} {num(r)} 0 1 0 {num(-2 * r)} 0z"


def regular(n, r, rot=-90.0, cx=50.0, cy=50.0):
    return [(cx + r * math.cos(math.radians(rot + 360 * i / n)), cy + r * math.sin(math.radians(rot + 360 * i / n)))
            for i in range(n)]


def star(n, outer, inner, rot=-90.0):
    out = []
    for i in range(2 * n):
        r = outer if i % 2 == 0 else inner
        a = math.radians(rot + 180 * i / n)
        out.append((50 + r * math.cos(a), 50 + r * math.sin(a)))
    return out


def arc(centre, r, a, b):
    """SVG arc segment from point a to b along the circle, the short way."""
    cross = (a[0] - centre[0]) * (b[1] - centre[1]) - (a[1] - centre[1]) * (b[0] - centre[0])
    return f"A{num(r)} {num(r)} 0 0 {1 if cross > 0 else 0} {num(b[0])} {num(b[1])}"


def crescent(c1, r1, c2, r2):
    dx, dy = c2[0] - c1[0], c2[1] - c1[1]
    d = math.hypot(dx, dy)
    ux, uy = dx / d, dy / d
    a = (r1 * r1 - r2 * r2 + d * d) / (2 * d)
    h = math.sqrt(r1 * r1 - a * a)
    mx, my = c1[0] + a * ux, c1[1] + a * uy
    p, q = (mx - h * uy, my + h * ux), (mx + h * uy, my - h * ux)
    far = (c1[0] - r1 * ux, c1[1] - r1 * uy)
    near = (c2[0] - r2 * ux, c2[1] - r2 * uy)
    return (f"M{num(p[0])} {num(p[1])}{arc(c1, r1, p, far)}{arc(c1, r1, far, q)}"
            f"{arc(c2, r2, q, near)}{arc(c2, r2, near, p)}Z")


def smooth(points):
    """Closed Catmull-Rom spline through points as cubic Béziers."""
    n = len(points)
    out = [f"M{num(points[0][0])} {num(points[0][1])}"]
    for i in range(n):
        p0, p1, p2, p3 = points[i - 1], points[i], points[(i + 1) % n], points[(i + 2) % n]
        c1 = (p1[0] + (p2[0] - p0[0]) / 6, p1[1] + (p2[1] - p0[1]) / 6)
        c2 = (p2[0] - (p3[0] - p1[0]) / 6, p2[1] - (p3[1] - p1[1]) / 6)
        out.append(f"C{num(c1[0])} {num(c1[1])} {num(c2[0])} {num(c2[1])} {num(p2[0])} {num(p2[1])}")
    return "".join(out) + "Z"


class Lcg:
    def __init__(self, seed):
        self.state = seed

    def next(self):
        self.state = (self.state * 1103515245 + 12345) % 2147483648
        return self.state / 2147483648


def splatter(seed):
    rng = Lcg(seed)
    k = [(rng.next() * 6, 2 + int(rng.next() * 5)) for _ in range(3)]
    blob = []
    for i in range(24):
        a = 2 * math.pi * i / 24
        r = 26 + sum(4 * math.sin(f * a + ph) for ph, f in k) + (9 if i % 3 == 0 else 0) * rng.next()
        blob.append((50 + r * math.cos(a), 50 + r * math.sin(a)))
    drops = []
    for _ in range(9):
        a = rng.next() * 2 * math.pi
        dist = 38 + rng.next() * 10
        drops.append(f'<circle cx="{num(50 + dist * math.cos(a))}" cy="{num(50 + dist * math.sin(a))}" '
                     f'r="{num(1.5 + rng.next() * 3.5)}"/>')
    return svg(f'<path d="{smooth(blob)}"/>' + "".join(drops))


def burst(n):
    wedges = []
    for i in range(n):
        a0 = math.radians(-90 + 360 * i / n)
        a1 = a0 + math.radians(180 / n)
        wedges.append(f"M50 50L{num(50 + 49 * math.cos(a0))} {num(50 + 49 * math.sin(a0))}"
                      f"L{num(50 + 49 * math.cos(a1))} {num(50 + 49 * math.sin(a1))}Z")
    return svg(f'<path d="{"".join(wedges)}"/>')


def chevrons(count):
    rows = []
    scale = 0.72 if count > 2 else 1.0
    step = 26 * scale + 8
    top = 50 - (52 * scale + (count - 1) * step) / 2
    shape = [(0, 0), (40, 40), (28, 52), (0, 24), (-28, 52), (-40, 40)]
    for i in range(count):
        y = top + i * step
        rows.append(f'<polygon points="{pts([(50 + x * scale, y + v * scale) for x, v in shape])}"/>')
    return svg("".join(rows))


def laurel():
    leaves, stem = [], []
    for i in range(9):
        a = math.radians(100 + i * 14)
        x, y = 50 + 40 * math.cos(a), 50 + 40 * math.sin(a)
        stem.append((x, y))
        tangent = math.degrees(a) + 90
        for side in (-1, 1):
            off = 6 * side
            lx, ly = x + off * math.cos(a), y + off * math.sin(a)
            leaves.append(f'<ellipse cx="{num(lx)}" cy="{num(ly)}" rx="8" ry="3.2" '
                          f'transform="rotate({num(tangent + 40 * side)} {num(lx)} {num(ly)})"/>')
    branch = "".join(leaves) + f'<polyline points="{pts(stem)}" fill="none" stroke="#fff" stroke-width="2.5"/>'
    return svg(f"<g>{branch}</g><g transform=\"matrix(-1 0 0 1 100 0)\">{branch}</g>")


def wing():
    feathers = []
    for i in range(7):
        a = math.radians(-58 + i * 13)
        length = 50 - i * 4
        cx, cy = 14 + length * math.cos(a), 74 + length * math.sin(a)
        feathers.append(f'<ellipse cx="{num(cx)}" cy="{num(cy)}" rx="{num(length)}" ry="{num(7 - i * 0.4)}" '
                        f'transform="rotate({num(math.degrees(a))} {num(cx)} {num(cy)})"/>')
    return svg('<path d="M8 80C10 52 34 26 70 12C54 30 44 46 40 62Z"/>' + "".join(feathers))


def shapes():
    out = {}
    out["circle"] = svg('<circle cx="50" cy="50" r="48"/>')
    out["ring"] = svg(f'<path fill-rule="evenodd" d="{ring_path(50, 50, 48)}{ring_path(50, 50, 36)}"/>')
    out["ring-thin"] = svg(f'<path fill-rule="evenodd" d="{ring_path(50, 50, 48)}{ring_path(50, 50, 43)}"/>')
    out["half-ring"] = svg('<path d="M4 72A46 46 0 0 1 96 72H82A32 32 0 0 0 18 72Z"/>')
    out["ellipse"] = svg('<ellipse cx="50" cy="50" rx="48" ry="30"/>')
    out["triangle"] = svg(f'<polygon points="{pts([(50, 6), (97, 88), (3, 88)])}"/>')
    out["triangle-right"] = svg(f'<polygon points="{pts([(6, 6), (94, 94), (6, 94)])}"/>')
    out["triangle-outline"] = outline(f'<polygon points="{pts([(50, 10), (93, 85), (7, 85)])}"/>')
    out["square"] = svg('<rect x="4" y="4" width="92" height="92"/>')
    out["square-outline"] = outline('<rect x="7" y="7" width="86" height="86"/>')
    out["diamond"] = svg(f'<polygon points="{pts([(50, 2), (98, 50), (50, 98), (2, 50)])}"/>')
    out["diamond-outline"] = outline(f'<polygon points="{pts([(50, 6), (94, 50), (50, 94), (6, 50)])}"/>')
    out["cut-rect"] = svg(f'<polygon points="{pts([(18, 22), (96, 22), (96, 64), (82, 78), (4, 78), (4, 36)])}"/>')
    out["cut-square"] = svg(f'<polygon points="{pts([(18, 4), (82, 4), (96, 18), (96, 82), (82, 96), (18, 96), (4, 82), (4, 18)])}"/>')
    out["pentagon"] = svg(f'<polygon points="{pts(regular(5, 49, cy=53))}"/>')
    out["hexagon"] = svg(f'<polygon points="{pts(regular(6, 48))}"/>')
    out["hexagon-flat"] = svg(f'<polygon points="{pts(regular(6, 48, rot=0))}"/>')
    out["hexagon-outline"] = outline(f'<polygon points="{pts(regular(6, 44))}"/>')
    out["octagon"] = svg(f'<polygon points="{pts(regular(8, 50, rot=-67.5))}"/>')
    for n, fat, thin in ((4, 20, 9), (5, 24, 14), (6, 28, 16), (8, 30, 18), (12, 36, 26)):
        out[f"star-{n}"] = svg(f'<polygon points="{pts(star(n, 48, fat))}"/>')
        out[f"star-{n}-thin"] = svg(f'<polygon points="{pts(star(n, 48, thin))}"/>')
    for n in (8, 12, 24):
        out[f"burst-{n}"] = burst(n)
    out["chevron"] = chevrons(1)
    out["chevrons"] = chevrons(2)
    out["chevrons-triple"] = chevrons(3)
    out["arrow"] = svg(f'<polygon points="{pts([(4, 38), (56, 38), (56, 16), (96, 50), (56, 84), (56, 62), (4, 62)])}"/>')
    out["arrow-line"] = outline('<path d="M8 50H90M62 22L90 50L62 78"/>', 8, "round", "round")
    out["crescent"] = svg(f'<path d="{crescent((46, 50), 44, (64, 40), 36)}"/>')
    out["cross"] = svg(f'<polygon points="{pts([(42, 4), (58, 4), (58, 28), (82, 28), (82, 44), (58, 44), (58, 96), (42, 96), (42, 44), (18, 44), (18, 28), (42, 28)])}"/>')
    plus = pts([(40, 4), (60, 4), (60, 40), (96, 40), (96, 60), (60, 60), (60, 96), (40, 96), (40, 60), (4, 60), (4, 40), (40, 40)])
    out["plus"] = svg(f'<polygon points="{plus}"/>')
    out["x"] = svg(f'<polygon points="{plus}" transform="rotate(45 50 50)"/>')
    out["bar"] = svg('<rect x="4" y="42" width="92" height="16"/>')
    out["slash"] = svg(f'<polygon points="{pts([(30, 96), (48, 96), (70, 4), (52, 4)])}"/>')
    out["slash-bars"] = svg("".join(
        f'<polygon points="{pts([(10 + d, 96), (24 + d, 96), (46 + d, 4), (32 + d, 4)])}"/>' for d in (0, 22, 44)))
    out["stripes"] = svg("".join(f'<rect x="4" y="{6 + 16 * k}" width="92" height="8"/>' for k in range(6)))
    out["halftone"] = svg("".join(
        f'<circle cx="{5 + 10 * i}" cy="{5 + 10 * j}" r="{num(0.6 + 4.2 * (i + j) / 18)}"/>'
        for j in range(10) for i in range(10)))
    out["dots-grid"] = svg("".join(
        f'<circle cx="{8 + 12 * i}" cy="{8 + 12 * j}" r="3.2"/>' for j in range(8) for i in range(8)))
    out["grid"] = outline("".join(f'<path d="M{5 + 18 * k} 5V95M5 {5 + 18 * k}H95"/>' for k in range(6)), 2.5)
    rings = "".join(ring_path(50, 50, r) for r in (48, 43, 36, 31, 24, 19, 12, 7))
    out["concentric-rings"] = svg(f'<path fill-rule="evenodd" d="{rings}"/>')
    out["target"] = svg(f'<path fill-rule="evenodd" d="{rings}"/><circle cx="50" cy="50" r="3"/>')
    out["lightning"] = svg(f'<polygon points="{pts([(60, 2), (18, 58), (46, 58), (36, 98), (82, 38), (54, 38), (68, 2)])}"/>')
    out["flame"] = svg('<path d="M50 2C58 22 80 34 80 62C80 84 66 98 50 98C34 98 20 84 20 64C20 50 28 42 34 36'
                       'C34 48 38 54 44 56C40 38 44 20 50 2Z"/>')
    out["wing"] = wing()
    shield = "M50 4L90 16V46C90 72 72 88 50 96C28 88 10 72 10 46V16Z"
    out["shield"] = svg(f'<path d="{shield}"/>')
    out["shield-outline"] = outline('<path d="M50 8L86 19V46C86 69 70 84 50 91C30 84 14 69 14 46V19Z"/>')
    out["shield-round-outline"] = outline('<path d="M14 10H86V50C86 72 70 87 50 93C30 87 14 72 14 50Z"/>')
    out["laurel"] = laurel()
    out["banner"] = svg(f'<polygon points="{pts([(2, 34), (98, 34), (88, 50), (98, 66), (2, 66), (12, 50)])}"/>')
    out["ribbon"] = svg(
        f'<polygon points="{pts([(2, 42), (22, 42), (22, 72), (2, 72), (10, 57)])}"/>'
        f'<polygon points="{pts([(98, 42), (78, 42), (78, 72), (98, 72), (90, 57)])}"/>'
        '<rect x="14" y="28" width="72" height="34"/>')
    out["pennant"] = svg(f'<rect x="10" y="4" width="6" height="94"/><polygon points="{pts([(16, 8), (94, 30), (16, 52)])}"/>')
    for i, seed in enumerate((7, 23, 101), 1):
        out[f"splatter-{i}"] = splatter(seed)
    rng = Lcg(42)
    tris = []
    for j in range(5):
        for i in range(5):
            s = 6 + rng.next() * 8
            cx, cy = 10 + 20 * i, 10 + 20 * j
            up = (i + j) % 2 == 0
            tris.append(f'<polygon points="{pts([(cx, cy - s if up else cy + s), (cx + s, cy + s * 0.7 if up else cy - s * 0.7), (cx - s, cy + s * 0.7 if up else cy - s * 0.7)])}"/>')
    out["triangles-field"] = svg("".join(tris))
    rays = []
    for i in range(12):
        a = math.radians(-90 + 30 * i)
        w = math.radians(7)
        rays.append(f"M{num(50 + 30 * math.cos(a - w))} {num(50 + 30 * math.sin(a - w))}"
                    f"L{num(50 + 48 * math.cos(a))} {num(50 + 48 * math.sin(a))}"
                    f"L{num(50 + 30 * math.cos(a + w))} {num(50 + 30 * math.sin(a + w))}Z")
    out["sun"] = svg(f'<circle cx="50" cy="50" r="22"/><path d="{"".join(rays)}"/>')
    out["corners"] = outline('<path d="M6 30V6H30M70 6H94V30M94 70V94H70M30 94H6V70"/>', 6)
    return out


SHAPE_CATEGORY = {"star": "stars", "burst": "stars", "arrow": "arrows", "chevron": "arrows",
                  "lightning": "weather", "sun": "weather", "crescent": "cosmos", "flame": "fire",
                  "wing": "wings", "shield": "shields", "laurel": "royal", "banner": "flags",
                  "ribbon": "flags", "pennant": "flags"}


def shape_items():
    files, items = {}, []
    for name, text in shapes().items():
        files[f"shape/{name}.svg"] = sanitise(text)
        head = name.split("-")[0]
        tags = [t for t in name.split("-") if not t.isdigit()]
        items.append({"id": f"shape/{name}", "set": "shape", "file": f"shape/{name}.svg", "name": title(name),
                      "category": SHAPE_CATEGORY.get(head, "shapes"), "tags": tags + ["shape"]})
    return files, items


# --- Output ---------------------------------------------------------------------------------------

def dump_manifest(manifest):
    def line(obj):
        return json.dumps(obj, ensure_ascii=False, separators=(",", ":"))
    parts = ['{"version":1,']
    for key in ("sets", "categories", "items", "animated"):
        rows = ",\n ".join(line(o) for o in manifest[key])
        parts.append(f'"{key}":[\n {rows}\n]' + ("," if key != "animated" else ""))
    parts.append("}")
    return "\n".join(parts) + "\n"


def credits_text(items):
    counts = {}
    for item in items:
        if item["set"] == "game":
            counts[item["author"]] = counts.get(item["author"], 0) + 1
    tabler = sum(1 for i in items if i["set"] == "tabler")
    shape = sum(1 for i in items if i["set"] == "shape")
    lines = [
        "Ryoku Card Studio library credits",
        "",
        f"Tabler Icons {TABLER_VERSION} by Paweł Kuna, MIT licence (tabler-MIT.txt): {tabler} files.",
        "https://tabler.io/icons",
        "",
        f"game-icons.net (commit {GAME_COMMIT}), CC BY 3.0 (game-icons-CC-BY-3.0.txt).",
        "https://game-icons.net. Icons made by:",
    ]
    lines += [f"  {author}: {n}" for author, n in sorted(counts.items(), key=lambda kv: (-kv[1], kv[0]))]
    lines += [
        "Changes: recoloured to single-colour white, black backdrop removed, markup minified.",
        "",
        f"Ryoku shapes by Ryoku, GPL-3.0-or-later (ryoku-GPL-3.0.txt): {shape} files.",
        "",
    ]
    return "\n".join(lines)


def check(manifest):
    ids = set()
    categories = {c["id"] for c in manifest["categories"]}
    sets = {s["id"] for s in manifest["sets"]}
    for item in manifest["items"]:
        set_id, slug = item["id"].split("/", 1)
        assert set_id == item["set"] in sets, item
        assert ID_RE.match(slug), item
        assert item["id"] not in ids, item
        ids.add(item["id"])
        assert item["category"] in categories, item
        text = (HERE / item["file"]).read_text()
        for bad in ("<script", 'href="http', "xlink:href", "style=", "<image", " id=", "<style"):
            assert bad not in text, (item["file"], bad)
    for anim in manifest["animated"]:
        assert anim["item"] in ids, anim
        assert ID_RE.match(anim["id"].split("/", 1)[1]), anim
    used = {i["category"] for i in manifest["items"]}
    assert used == categories, categories - used


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    cache_home = Path(os.environ.get("XDG_CACHE_HOME", Path.home() / ".cache"))
    parser.add_argument("--cache", type=Path, default=cache_home / "ryoku-card-studio-library")
    args = parser.parse_args()
    args.cache.mkdir(parents=True, exist_ok=True)

    tabler_files, tabler, tabler_licence = tabler_items(fetch(TABLER_URL, args.cache, TABLER_SHA256))
    game_files, game, game_upstream = game_items(fetch(GAME_URL, args.cache))
    shape_files, shape = shape_items()
    cc_by = fetch(CC_BY_URL, args.cache).decode()

    for folder in ("tabler", "game", "shape", "LICENSES"):
        shutil.rmtree(HERE / folder, ignore_errors=True)
        (HERE / folder).mkdir()
    for rel, text in {**tabler_files, **game_files, **shape_files}.items():
        (HERE / rel).write_text(text)

    items = sorted(shape + tabler + game, key=lambda i: (["shape", "tabler", "game"].index(i["set"]), i["id"]))
    manifest = {
        "sets": SETS,
        "categories": [{"id": c, "name": n} for c, n in CATEGORIES],
        "items": items,
        "animated": [
            {"id": f"anim/{aid}", "name": name, "item": item,
             "motion": [{"preset": p, "amount": a, "speed": s, "phase": ph} for p, a, s, ph in motion]}
            for aid, name, item, motion in ANIMATED
        ],
    }
    (HERE / "manifest.json").write_text(dump_manifest(manifest))
    licences = HERE / "LICENSES"
    (licences / "tabler-MIT.txt").write_text(tabler_licence)
    (licences / "game-icons-CC-BY-3.0.txt").write_text(cc_by)
    (licences / "game-icons-upstream-license.txt").write_text(game_upstream)
    shutil.copyfile(REPO / "LICENSE", licences / "ryoku-GPL-3.0.txt")
    (licences / "CREDITS.txt").write_text(credits_text(items))

    check(manifest)
    total = sum(p.stat().st_size for p in HERE.rglob("*") if p.is_file())
    print(f"{len(shape)} shapes, {len(tabler)} tabler, {len(game)} game, {len(manifest['animated'])} animated; "
          f"{total / 1024 / 1024:.2f} MiB")
    if total > LIMIT_BYTES:
        sys.exit("library is over the 5 MiB budget")


if __name__ == "__main__":
    main()
