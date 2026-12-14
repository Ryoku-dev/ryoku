# Ryoku stash actions in the Nautilus right-click menu. Install and compress
# reuse the same helpers as the preserved sidebar stash without opening it.
import json
import locale
import os
import subprocess
from functools import lru_cache
from pathlib import Path
from threading import Thread
from gi.repository import Nautilus, GObject

# Anything stash-install.sh can turn into a launcher: AppImages, self-contained
# tarballs, Arch/foreign packages, Flatpak bundles. Matched on the full suffix
# so ".pkg.tar.zst" lands via ".tar.zst".
INSTALLABLE = (
    ".appimage", ".flatpak", ".deb", ".rpm",
    ".tar.gz", ".tgz", ".tar.xz", ".tar.bz2", ".tar.zst", ".tar",
)

# Exactly what stash-compress.sh re-encodes; offering it on anything else would
# just pop a "can't compress" error.
COMPRESSIBLE = (
    ".mp4", ".mkv", ".mov", ".webm", ".avi", ".m4v",
    ".jpg", ".jpeg", ".png", ".webp", ".bmp",
)


def _scripts_dir():
    base = os.environ.get("XDG_CONFIG_HOME") or os.path.expanduser("~/.config")
    return os.path.join(base, "hypr", "scripts")


def _local_paths(files):
    paths = []
    for f in files:
        if f.get_uri_scheme() != "file" or f.is_directory():
            continue
        loc = f.get_location()
        p = loc.get_path() if loc else None
        if p:
            paths.append(p)
    return paths


def _spawn(argv, env=None):
    merged = dict(os.environ, **(env or {}))
    subprocess.Popen(
        argv, env=merged, start_new_session=True,
        stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )


# Run one stash helper over each selected path in turn. Sequential so N package
# installs raise their polkit prompts one at a time instead of all at once.
def _run_each(script, paths, env=None):
    _spawn(
        ["bash", "-c", 's="$1"; shift; for f in "$@"; do bash "$s" "$f"; done', "--", script, *paths],
        env=env,
    )


@lru_cache(maxsize=1)
def _translations(lang):
    data = Path(os.environ.get("XDG_DATA_HOME") or Path.home() / ".local/share")
    root = Path(os.environ.get("RYOKU_I18N_DIR") or data / "ryoku/i18n")
    if not (root / "langs.json").exists():
        root = Path("/usr/share/ryoku/i18n")
    try:
        languages = json.loads((root / "langs.json").read_text())["languages"]
        names = {entry[key]: entry["code"] for entry in languages for key in ("code", "name", "native")}
        tag = lang.replace("-", "_")
        code = names.get(tag, names.get(tag.split("_")[0], "en"))
        if code != "en":
            return json.loads((root / (code + ".json")).read_text())
    except (OSError, ValueError, KeyError, TypeError):
        pass
    return {}


def _tr(text):
    config = Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config") / "ryoku"
    try:
        lang = json.loads((config / "shell.json").read_text()).get("language")
    except (OSError, ValueError, AttributeError):
        lang = None
    if not isinstance(lang, str) or not lang or lang.lower() == "auto":
        lang = locale.getlocale()[0] or "en"
    return _translations(lang).get(text, text)


def _phones():
    state = os.environ.get("XDG_STATE_HOME") or os.path.expanduser("~/.local/state")
    if not os.path.isfile(os.path.join(state, "ryoku", "mobile", "state.json")):
        return []
    try:
        out = subprocess.check_output(["ryoku-hub", "mobile", "status"],
                                      stderr=subprocess.DEVNULL, timeout=0.2)
        status = json.loads(out)
    except (OSError, ValueError, subprocess.SubprocessError):
        return []
    if not status.get("running") or not status.get("files"):
        return []
    return status.get("devices") or []


def _send_to_phone(path, phone):
    try:
        subprocess.run(["ryoku-hub", "mobile", "send", path, phone["id"]],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                       check=True, timeout=120)
        message = _tr("Open Ryoku Hub on %1 to save the file.").replace("%1", phone["name"])
    except (OSError, subprocess.SubprocessError):
        message = _tr("Could not send the file.")
    _spawn(["notify-send", "-a", "Ryoku Hub", "--", message])


# register once: nautilus-python can load this extension twice, doubling menu entries
if not getattr(Nautilus, "_ryoku_stash_menu_registered", False):
    Nautilus._ryoku_stash_menu_registered = True

    class RyokuStashMenu(GObject.GObject, Nautilus.MenuProvider):
        def get_file_items(self, files):
            paths = _local_paths(files)
            if not paths:
                return []

            items = []

            installable = [p for p in paths if p.lower().endswith(INSTALLABLE)]
            if installable:
                item = Nautilus.MenuItem(
                    name="RyokuStashMenu::install",
                    label="Install with Ryoku",
                    tip="Install the selected app with the Ryoku Stash helper",
                    icon="system-software-install",
                )
                item.connect("activate", self._install, installable)
                items.append(item)

            compressible = [p for p in paths if p.lower().endswith(COMPRESSIBLE)]
            if compressible:
                item = Nautilus.MenuItem(
                    name="RyokuStashMenu::compress",
                    label="Compress with Ryoku",
                    tip="Shrink the selected media in place",
                    icon="application-x-archive",
                )
                item.connect("activate", self._compress, compressible)
                items.append(item)

            if len(files) == 1:
                phones = _phones()
                for phone in phones:
                    name = phone["name"]
                    if len(phones) > 1:
                        name += " · " + phone["id"][-6:]
                    item = Nautilus.MenuItem(
                        name="RyokuStashMenu::phone-" + phone["id"],
                        label=_tr("Send to %1").replace("%1", name),
                        tip="Ryoku Hub",
                        icon="phone-symbolic",
                    )
                    item.connect("activate", self._send, paths[0], phone)
                    items.append(item)

            return items

        def _send(self, menu, path, phone):
            Thread(target=_send_to_phone, args=(path, phone), daemon=True).start()

        # The deck drops a stash source after installing it (it's a redundant copy
        # by then); a file the user right-clicked is theirs to keep, so hold onto it.
        def _install(self, menu, paths):
            _run_each(os.path.join(_scripts_dir(), "stash-install.sh"), paths,
                      env={"RYOKU_STASH_KEEP": "1"})

        def _compress(self, menu, paths):
            _run_each(os.path.join(_scripts_dir(), "stash-compress.sh"), paths)

