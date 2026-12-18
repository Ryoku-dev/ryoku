#!/usr/bin/env bash
# The Nautilus "Install with Ryoku" and "Compress with Ryoku" actions must run
# the stash helpers where packages and the checkout install them (PATH, then
# ~/.local/bin), never an old compositor config path (#1148). gi is stubbed so
# the extension loads without Nautilus.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
py=$(command -v python3)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/gi" "$work/bin" "$work/home/.local/bin" "$work/home/.config/hypr/scripts"
cat >"$work/gi/repository.py" <<'PY'
class GObject:
    class GObject:
        pass
class Nautilus:
    class MenuProvider:
        pass
PY
: >"$work/gi/__init__.py"
: >"$work/bin/stash-install.sh"
: >"$work/home/.local/bin/stash-compress.sh"
: >"$work/home/.config/hypr/scripts/stash-install.sh"
: >"$work/home/.config/hypr/scripts/stash-compress.sh"
chmod +x "$work/bin/stash-install.sh"

HOME="$work/home" XDG_CONFIG_HOME="$work/home/.config" PATH="$work/bin" \
"$py" -I - "$ROOT/ryoku/apps/nautilus/ryoku-stash-menu.py" "$work" <<'PY'
import importlib.util, os, sys
ext, work = sys.argv[1], sys.argv[2]
sys.path.insert(0, work)
spec = importlib.util.spec_from_file_location("stash_menu", ext)
menu = importlib.util.module_from_spec(spec)
spec.loader.exec_module(menu)
calls = []
menu._spawn = lambda argv, env=None: calls.append(argv)
provider = menu.RyokuStashMenu()

provider._install(None, ["/x.AppImage"])
assert calls[-1][4] == work + "/bin/stash-install.sh", calls[-1]
provider._compress(None, ["/x.png"])
assert calls[-1][4] == work + "/home/.local/bin/stash-compress.sh", calls[-1]

os.remove(work + "/bin/stash-install.sh")
provider._install(None, ["/x.AppImage"])
assert calls[-1][0] == "notify-send", calls[-1]
assert not any("hypr" in a for argv in calls for a in argv), calls
print("ok: the stash actions run the installed helpers")
PY
