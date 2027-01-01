#!/usr/bin/env python3
"""Ryoku i18n sync: keep the per-language catalogs current from English.

A developer only ever writes English, wrapped at the point it is displayed:
`I18n.tr("...")` in QML, a Hub registry or schema field, `i18n.T("...")` in Go,
`t "..."` in the installer's shell. This tool does the rest:

  langs    print the language codes this repo ships (one per line), so CI and
           the shell runtime read the same table this file does.
  extract  scan the tree for every English UI string -> catalog/en.json
  sync     for each target language, translate ONLY the strings it is missing
           (keeping what is already translated and any human overrides), so a
           normal update translates a handful of new strings, never the file.
           --engine google  keyless Google endpoint (default; free, no secret,
                            but context-blind: "Shell" may become a seashell).
           --engine llm     a configured LLM with a domain prompt + glossary,
                            so word senses ("Shell" = the desktop shell) and
                            length are honoured. Needs an API key.
           --force          re-translate every string, not just the missing
                            ones (a one-time pass to upgrade old translations),
                            overrides still win.
           --strict         exit non-zero if any missing string got no
                            translation (so CI surfaces the gap instead of
                            silently shipping English).
  check    fail on a translation that lost a placeholder, markup, a `command` or a
           key name (--broken checks only that, --fix puts them back to English),
           and report those much longer than their English source, the cause of
           overflowing UI (--strict to fail on them).
  pseudo [rtl]  print a stand-in catalog for layout tests: long accented
           words, or Hebrew letters for the right-to-left check
  todo     write the desktop's missing strings as batch files with where each is
           shown, for a translator agent; --review writes the translated ones
  apps     record the strings of the other Ryoku apps' checkouts
  export   write one app's translations out, for an app that carries them
  merge    put the agents' answers into a catalog, refusing what would break
  overrides
           write every human override into its catalog now, offline: nothing
           is translated, so a fix ships without waiting for the next sync.
  cost     price the next full pass: source tokens, output tokens and dollars
           per language for the configured model. --model/--force to compare.
  llm      regenerate a shipped language in the layered config dir
           (~/.config/ryoku/i18n/<lang>.json), for a higher-quality pass.
           Uses the same prompt + glossary.
  ensure   create ~/.config/ryoku/i18n-llm.json from a template if absent, so
           the user has a key file to fill in.

The LLM is configured either by ~/.config/ryoku/i18n-llm.json or by environment
(RYOKU_I18N_PROVIDER / _KEY / _MODEL / _URL), env winning, so CI can drive it
from a repository secret with no committed key. OpenRouter is the recommended
backend (OpenAI-compatible, one key, cheap models); Anthropic and OpenAI work
too. Placeholders (%1, %2, ...) are shielded so they survive translation, and
overrides/<lang>.json always wins, so a human fix is never overwritten.

  python3 sync.py extract
  python3 sync.py extract --store ../ryostore
  python3 sync.py sync                       # all targets, Google
  python3 sync.py sync --engine llm          # all targets, LLM
  python3 sync.py sync --engine llm --force  # full LLM re-translate
  python3 sync.py check --strict             # length guard
  python3 sync.py overrides                  # ship overrides/<lang>.json now
  python3 sync.py cost                       # price the next full pass

`--store` adds an official catalogue checkout to extraction. The
`RYOKU_STORE_SRC` environment variable provides the same source root.
"""

import concurrent.futures
import glob
import json
import os
import random
import re
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request

# this file lives in ryoku/i18n/tools; the module root one level up holds the
# catalog and the language table, and is a Go module, so the tools stay out
# of it (a `go mod vendor` in a consumer would otherwise copy them).
HERE = os.path.dirname(os.path.abspath(__file__))
I18N = os.path.abspath(os.path.join(HERE, ".."))
REPO = os.path.abspath(os.path.join(I18N, "..", ".."))
TRANS = os.path.join(I18N, "catalog")
if not os.path.isfile(os.path.join(I18N, "langs.json")):
    # installed as /usr/bin/ryoku-i18n: the package lays langs.json and the
    # catalog flat in the directory every runtime reads (ryoku/i18n/i18n.go)
    I18N = TRANS = os.environ.get("RYOKU_I18N_DIR") or "/usr/share/ryoku/i18n"
OVERRIDES = os.path.join(TRANS, "overrides")
# the other Ryoku apps translate through the same catalog: one key list each,
# written by `apps <checkout>`, so a refresh here keeps their strings
APPS = os.path.join(I18N, "apps")
LANGS_FILE = os.path.join(I18N, "langs.json")


def _langs():
    """The one language table (langs.json). Everything else derives from it."""
    with open(LANGS_FILE, encoding="utf-8") as fh:
        return json.load(fh)["languages"]


LANGS = _langs()
# file code -> Google target code. "pt" is Brazilian on that endpoint and
# "pt-PT" European, so the table carries the endpoint's spelling, not ours.
TARGETS = {l["code"]: l["google"] for l in LANGS if l["code"] != "en"}
# human names for the LLM prompt (an endpoint code is meaningless to a model).
LANG_NAMES = {l["code"]: l["name"] for l in LANGS}
RTL = {l["code"] for l in LANGS if l.get("dir") == "rtl"}

# Every tree that holds displayed copy. QML and the Hub's schema are the
# desktop; the Go and shell roots are the two installers and the CLI, which
# speak the same catalog through ryoku/i18n/i18n.go and ryoku/i18n/i18n.sh.
QML_ROOT = os.path.join(REPO, "ryoku")
# the Lithic library's own words (Changed, Cancel, ...), which Ryoku's apps
# route through Lithic.tr to I18n.tr
LITHIC_QML_ROOT = os.path.join(REPO, "docs", "lithic", "library", "qml", "Lithic")
# the same, in the Go kit: the words kit.word and kit.wordf hand kit.Words
LITHIC_KIT_ROOT = os.path.join(REPO, "docs", "lithic", "library", "go", "kit")
# the graphical installer, which looks its words up in these catalogues through T.tr
SHINKIGEN_QML_ROOT = os.path.join(REPO, "installation", "shinkigen", "gui")
HUB_ROOT = os.path.join(REPO, "ryoku", "hub", "quickshell")
KIT_COMMANDS_ROOT = os.path.join(REPO, "ryoku", "shell", "quickshell", "shell",
                             "modules", "kit", "sections", "commands", "catalog")
# the launcher's system actions: data in a JS literal, shown through I18n.tr
LAUNCHER_ACTIONS = os.path.join(REPO, "ryoku", "shell", "quickshell", "shell", "modules",
                                "launcher", "shared", "providers", "actions", "catalog.js")
MOUSE_NAMES = os.path.join(REPO, "ryoku", "shell", "ipc", "mousecatalog.json")
ACTION_FIELD = re.compile(r'\b(?:name|description):\s*"((?:[^"\\]|\\.)*)"')
GO_ROOTS = [os.path.join(REPO, p) for p in
            ("installation/tui", "ryoku-shell-installer", "ryoku/cli",
             "ryoku/shell/ipc", "ryoku/shell/ryoget", "ryoku/hub/backend",
             "ryoku/apps/ryostore/backend", "ryoku/oni/app")]
SH_ROOTS = [os.path.join(REPO, p) for p in
            ("installation/backend", "ryoku-shell-installer")]
# Card Studio, the Electron app: tr("...") in its TypeScript, the main process's included
APP_ROOT = os.path.join(REPO, "apps", "card-studio")

# QML/JS: the shared I18n lookup, catalogue translation bridges, the Lithic
# library's lookup, the installer's T.tr and Qt's qsTr marker. Quickshell has
# no qsTr loader, but matching it still keeps a stray marker in the catalog.
TR_CALL = re.compile(r"""(?:I18n\.tr|Translation\.tr|Lithic\.tr|(?<![\w.])T\.tr|qsTr)\(\s*(["'])((?:\\.|(?!\1).)*)\1""")
# Card Studio's TypeScript: tr("...") or tr('...'), a bare call or a member of a module
# (i18n.tr), never the end of a longer name (attr, ctr)
APP_CALL = re.compile(r"""(?<![\w$])tr\(\s*(["'])((?:\\[\s\S]|(?!\1)[^\\\n])*)\1""")
JS_ESCAPE = re.compile(r"\\(u\{[0-9a-fA-F]+\}|u[0-9a-fA-F]{4}|x[0-9a-fA-F]{2}|\r\n|[\s\S])")
JS_ESCAPES = {"n": "\n", "t": "\t", "r": "\r", "b": "\b", "f": "\f", "v": "\v", "0": "\0",
              "\n": "", "\r": "", "\r\n": ""}
# Go: i18n.T("..."), i18n.Tf("...", a, b) and the bare T/Tf a program dot-imports.
GO_CALL = re.compile(r'\b(?:i18n\.)?Tf?\(\s*"((?:\\.|[^"\\])*)"')
# the kit's own words: word("...") and wordf("...", value), collected the same way
KIT_WORD_CALL = re.compile(r'\bwordf?\(\s*"((?:\\.|[^"\\])*)"')
# "a\n" +<newline> "b" is one string to the program
GO_JOIN = re.compile(r'"[ \t]*\+[ \t]*\n\s*"')
# shell: the installer's own helpers. log/die take the message as their first
# argument and run it through tf (installation/backend/lib/common.sh), so their
# format string is the catalog key exactly as t/tf's is; `step` is a protocol
# sentinel the TUI parses and is deliberately absent.
SH_CALL = re.compile(
    r"""(?:^|[|(&;`$]|\s)(?:tf?|log|die)\s+(["'])((?:\\.|(?!\1).)*)\1""", re.M)
# the Hub's registry and page schemas: the fields its frame shows through
# I18n.tr, the summaries' ctx.tr templates and the values of their `still` map
HUB_FIELD = re.compile(r'\b(?:title|lead|label|detail|missing|actionText|changeLabel)"?\s*:\s*"((?:\\.|[^"\\])*)"')
# the Sounds schema passes its words by position: cue(event, section, label, changeLabel, detail)
HUB_CUE = re.compile(r'\bcue\(\s*"[\w-]+",\s*"\w+",' +
                     r'\s*"((?:\\.|[^"\\])*)",\s*"((?:\\.|[^"\\])*)",\s*"((?:\\.|[^"\\])*)"')
# a placeholder is copy or a sample value (a device path, an address) that stays as written
HUB_PLACEHOLDER = re.compile(r'\bplaceholder\s*:\s*"((?:\\.|[^"\\])*)"')
HUB_VAR = re.compile(r'^var (?:title|lead)\s*=\s*"((?:\\.|[^"\\])*)"', re.M)
HUB_TR = re.compile(r'\bctx\.tr\(\s*"((?:\\.|[^"\\])*)"')
HUB_STILL = re.compile(r'^var still\s*=\s*\{(.*?)^\};', re.M | re.S)
# helpers under the Hub's components/ take the page's tr as a parameter and call it on literals
HUB_HELPER_TR = re.compile(r'(?<![\w.])tr\(\s*"((?:\\.|[^"\\])*)"')
# the shortcut catalogue (ryoku/wm/binds.go) and each compositor's reason for a
# bind it cannot honour are Go data that Kit and the Hub show through I18n.tr.
WM_ROOT = os.path.join(REPO, "ryoku", "wm")
WM_BIND_FILES = ("binds.go", "config_binds.go", "legend.go")
BIND_FIELD = re.compile(r'\b(?:Category|Label|Hint|reason):\s*"((?:\\.|[^"\\])*)"')
UNHONORED_MAP = re.compile(r'Unhonored = map\[string\]string\{(.*?)\n\}', re.S)
MAP_VALUE = re.compile(r'"[^"\n]*":\s*"((?:\\.|[^"\\])*)"')
# a provider's plugin roster: each plugin's description, shown through I18n.tr
# on the Window manager page
WM_PLUGIN_FILES = ("config_plugins_tier.go",)
PLUGIN_DESC = re.compile(r'\bDesc:\s*"((?:\\.|[^"\\])*)"')

# a field worded by a condition: label: wide ? "Beside" : "Under" (the first may be a name)
HUB_EITHER = re.compile(r'\b(?:title|label|detail|unavailable|actionText)\s*:\s*[\w.()!\[\] ]+?\s*\?\s*'
                        r'("(?:\\.|[^"\\])*"|[\w.\[\]]+)\s*:\s*"((?:\\.|[^"\\])*)"')
HUB_UNAVAILABLE = re.compile(r'\bunavailable\s*:\s*"((?:\\.|[^"\\])*)"')
# the animation groups, styles and curve feels are names in a script the page words
ANIM_JS = os.path.join(HUB_ROOT, "components", "animations", "anim.js")
ANIM_BLOCK = re.compile(r'^var (?:groupNames|styleNames|feels) = [\[{](.*?)^[\]}];', re.M | re.S)
ANIM_NAME = re.compile(r'(?::|\bname:)\s*"((?:\\.|[^"\\])*)"')
# what each compositor says it cannot do, and Hyprdrive's shortcuts: whole sentences in Go
WM_NOTES = [re.compile(p) for p in (
    r'\b(?:Reason|Detail|Label|Hint|Description):\s*"((?:\\.|[^"\\])*)"(?![ \t]*\+)',
    r'\b(?:reason|Unhonored|info\.Detail)\s*=\s*"((?:\\.|[^"\\])*)"(?![ \t]*\+)',
    r'\binfo\.Status, info\.Detail = "\w+", "((?:\\.|[^"\\])*)"(?![ \t]*\+)',
    r'\breturn (?:"", )?"((?:Niri|Umbriel|Hyprland|Works|Not|On NVIDIA,?) (?:\\.|[^"\\])*)"',
)]
# umbriel's bind table: {"label", "hint"} rows and its reasons by id
WM_PAIRS = re.compile(r'"[\w.-]+":\s*\{"((?:\\.|[^"\\])*)",\s*"((?:\\.|[^"\\])*)"\}')
WM_REASONS = re.compile(r'unboundReasons = map\[string\]string\{(.*?)\n\}', re.S)


def _scan_shell_data(keys, repo):
    """The words in the shell's JSON: subshell settings pages and the component kinds."""
    shell = os.path.join(repo, "ryoku", "shell", "quickshell", "shell")
    paths = [os.path.join(shell, "components.json")]
    subshells = os.path.join(shell, "subshells")
    for name in sorted(os.listdir(subshells)) if os.path.isdir(subshells) else []:
        settings = os.path.join(subshells, name, "data", "settings")
        if os.path.isdir(settings):
            paths += [os.path.join(settings, f) for f in sorted(os.listdir(settings)) if f.endswith(".json")]

    def walk(node):
        if isinstance(node, dict):
            for key, value in node.items():
                if key in ("title", "label", "detail", "lead") and isinstance(value, str):
                    if _copy(value):
                        keys.add(value)
                else:
                    walk(value)
        elif isinstance(node, list):
            for value in node:
                walk(value)

    for path in paths:
        if os.path.isfile(path):
            walk(load_json(path))


def _unescape(lit):
    """Turn a source string literal body into its runtime value (\\n, \\" ...)."""
    try:
        return json.loads('"' + lit.replace('"', '\\"') + '"')
    except Exception:
        return lit


# data-model copy can hold engineering notes and placeholder rows rather than
# UI. These markers drop that noise so only real, displayed strings become
# translation keys.
NOISE = ("SettingSection", "PluginPlacementEditor", "disclosure)", "readout)",
         "Repeater", "bespoke", "transient page state", "(no ", "(none", "(header",
         "(action", "(install", "(bottom", "(plugin", "(embedded", "(field")


def _noise(s):
    return s.startswith("(") or any(n in s for n in NOISE)


def _brand(s):
    return any(ord(c) >= 0x3000 for c in s)          # CJK / kana / kanji

# rows a page builds itself, in the same words the schemas use
PAGE_FIELD = re.compile(r'\b(?:title|detail|actionText|changeLabel)\s*:\s*"((?:\\.|[^"\\])*)"')
PAGE_OPTS = re.compile(r'\boptions\s*:\s*\[([^\]]*)\]', re.S)   # inline page option arrays
STR_LIT = re.compile(r'"((?:\\.|[^"\\])*)"')
# data-model display fields, key quoted ("label":) or not (label:).
MODEL_LABEL = re.compile(r'\b(?:label|name|desc|altLabel)"?\s*:\s*"((?:\\.|[^"\\])*)"')
# Catalogue data tables are translated where their values are rendered, so
# their English literals have no direct tr() call for the extractor to see.
QML_MODEL_FIELD = re.compile(
    r'\b(?:label|description|desc|group|title|subtitle|tip|detail|button|placeholder|'
    r'zeroLabel|emptyText|caption|heading|message|note|summary|blurb|eyebrow)\s*:\s*'
    r'"((?:\\.|[^"\\])*)"')


def _shebang(path):
    """A shell script with no extension (ryoku-install and install.sh's kin)."""
    try:
        with open(path, "rb") as fh:
            head = fh.read(64)
    except OSError:
        return False
    return head.startswith(b"#!") and b"sh" in head.split(b"\n", 1)[0]


# Units and symbols read as words but must never change language: a translated
# "GB" or "Hz" is wrong in every locale, and a two-letter column head is a
# coin toss a translator loses.
VERBATIM = {"GB", "MB", "KB", "TB", "KiB", "MiB", "GiB", "Hz", "kHz", "MHz",
            "GHz", "ms", "px", "dpi", "fps", "W", "mW", "V", "mV", "C", "F",
            "RX", "TX", "IP", "OS", "WM", "FG", "WE", "CPU", "GPU", "RAM",
            "Ryoku", "Ryoku Ember", "\u00b0C", "\u00b0F", "CR", "CW", "P1", "P2"}


def _copy(s):
    """Is this string displayed copy, rather than a variable, a flag, a path or
    a symbol? The Go and shell wrappers take an expression, so a helper that
    calls t() on its own argument would otherwise seed the catalog with "$f";
    and a lone letter is an axis mark or a keycap, never a sentence, so asking
    for a translation of it only invites a wrong one."""
    if not s or s in VERBATIM or len(s.strip()) < 2:
        return False
    if s.startswith(("$", "-", "/")) or "$(" in s or "${" in s:
        return False
    if re.fullmatch(r"%[-+#0-9.*]*[A-Za-z]", s):
        return False
    return any(c.isalpha() and ord(c) < 0x80 for c in s)



def _scan_qml(keys, root_dir, include_model_fields=False):
    for root, _, files in os.walk(root_dir):
        for f in files:
            if not f.endswith(".qml"):
                continue
            # vendored Qt imports are symlinks into /usr/lib/qt6; on a runner
            # without Qt they dangle, so skip anything that won't open.
            path = os.path.join(root, f)
            try:
                text = open(path, encoding="utf-8", errors="ignore").read()
            except OSError:
                continue
            for _, body in TR_CALL.findall(text):
                s = _unescape(body).strip()
                if s:
                    keys.add(s)
            if include_model_fields:
                for body in QML_MODEL_FIELD.findall(text):
                    s = _unescape(body).strip()
                    if s and not _noise(s) and not _brand(s):
                        keys.add(s)


def _js_unescape(lit):
    """A JavaScript string literal's body as the string it makes: \\' and \\x41 and \\u{1F600}
    are not JSON, so _unescape would hand them back as written."""
    def one(m):
        e = m.group(1)
        if len(e) > 1 and e[0] in "ux":
            return chr(int(e.strip("u{}x"), 16))
        return JS_ESCAPES.get(e, e)
    # \\uD83D\\uDE00 arrives as two halves; joining them makes the one character
    return JS_ESCAPE.sub(one, lit).encode("utf-16", "surrogatepass").decode("utf-16")


def _scan_app(keys, app_root):
    """tr("...") in Card Studio's src and electron. Tests are not shipped copy and src/vendor is
    other people's code."""
    for sub in ("src", "electron"):
        for root, dirs, files in os.walk(os.path.join(app_root, sub)):
            dirs[:] = [d for d in dirs if d not in ("test", "tests", "__tests__")
                       and os.path.join(root, d) != os.path.join(app_root, "src", "vendor")]
            for f in files:
                if not f.endswith((".ts", ".tsx", ".mts")) or re.search(r"\.(test|spec)\.", f):
                    continue
                with open(os.path.join(root, f), encoding="utf-8") as fh:
                    text = fh.read()
                for _, body in APP_CALL.findall(text):
                    s = _js_unescape(body).strip()
                    if s:
                        keys.add(s)


def _scan_command_catalogue(keys, root_dir):
    for name in sorted(os.listdir(root_dir)) if os.path.isdir(root_dir) else []:
        if not name.endswith(".json"):
            continue
        with open(os.path.join(root_dir, name), encoding="utf-8") as source:
            data = json.load(source)
        for command in data.get("commands", []):
            for field in ("title", "description"):
                value = command.get(field)
                if isinstance(value, str) and value.strip():
                    keys.add(value.strip())
        for library in data.get("libraries", []):
            for row in [library] + library.get("groups", []):
                value = row.get("label")
                if isinstance(value, str) and value.strip():
                    keys.add(value.strip())


def _scan_launcher_actions(keys, path):
    try:
        text = open(path, encoding="utf-8").read()
    except OSError:
        return
    for body in ACTION_FIELD.findall(text):
        s = _unescape(body).strip()
        if _copy(s):
            keys.add(s)


def _scan_mouse_names(keys, path):
    # the button names of known mice, buttons.js hands them to tr
    for mouse in load_json(path):
        keys.update(mouse.get("labels", {}).values())


def _scan_hub_data(keys, hub_root):
    # keywords stay English: search matches them beside the translated titles
    for sub in ("registry", "schema"):
        data_dir = os.path.join(hub_root, sub)
        if not os.path.isdir(data_dir):
            continue
        for f in sorted(os.listdir(data_dir)):
            if not f.endswith(".js"):
                continue
            text = open(os.path.join(data_dir, f), encoding="utf-8", errors="ignore").read()
            bodies = HUB_FIELD.findall(text) + HUB_VAR.findall(text) + HUB_TR.findall(text)
            bodies += HUB_HELPER_TR.findall(text) + HUB_UNAVAILABLE.findall(text)
            for first, second in HUB_EITHER.findall(text):
                bodies += [first[1:-1], second] if first.startswith('"') else [second]
            bodies += [b for words in HUB_CUE.findall(text) for b in words]
            bodies += [b for b in HUB_PLACEHOLDER.findall(text) if _copy(_unescape(b).strip())]
            for block in HUB_STILL.findall(text):
                bodies += MAP_VALUE.findall(block)
            for body in bodies:
                s = _unescape(body).strip()
                if s and not _brand(s):
                    keys.add(s)
    for sub in ("components", "studio"):
        for root, _, files in os.walk(os.path.join(hub_root, sub)):
            for f in sorted(files):
                if not f.endswith(".js"):
                    continue
                text = open(os.path.join(root, f), encoding="utf-8", errors="ignore").read()
                bodies = HUB_HELPER_TR.findall(text) + HUB_TR.findall(text)
                # Card Studio's palettes and motions are named in their data
                if sub == "studio":
                    bodies += [b for b in MODEL_LABEL.findall(text) if b[:1].isupper()]
                for body in bodies:
                    s = _unescape(body).strip()
                    if s:
                        keys.add(s)
    # a ready-made design shows its own name; the names of its layers stay as drawn
    templates = os.path.join(hub_root, "studio", "templates")
    for f in sorted(os.listdir(templates)) if os.path.isdir(templates) else []:
        if f.endswith(".json"):
            with open(os.path.join(templates, f), encoding="utf-8") as source:
                keys.add(json.load(source)["name"])


def _scan_provider_rows(keys, wm_root):
    # an option without its own name shows its value the way the Hub's
    # provider map words it: first letter capitalised, underscores as spaces
    for root, dirs, files in os.walk(wm_root):
        dirs[:] = [d for d in dirs if d not in ("vendor", "testdata", ".git")]
        for f in files:
            if not (f.startswith("schema") and f.endswith(".json")):
                continue
            try:
                with open(os.path.join(root, f), encoding="utf-8") as fh:
                    rows = json.load(fh)
            except (OSError, ValueError):
                continue
            for row in rows if isinstance(rows, list) else []:
                if not isinstance(row, dict):
                    continue
                names = row.get("optLabels") or {}
                shown = [row.get("label"), row.get("desc"), row.get("actionLabel")]
                # the Animations page names an animation by its label's part
                # before " · ", without a "(group)" or "(root)" mark
                if "[leaf=" in str(row.get("key", "")):
                    leaf = str(row.get("label") or "").split(" \u00b7 ")[0]
                    shown.append(re.sub(r"\s*\((group|root)\)\s*$", "", leaf))
                for value in row.get("opts") or []:
                    key = value if isinstance(value, str) else json.dumps(value)
                    name = str(names.get(key, key))
                    shown.append(name[:1].upper() + name[1:].replace("_", " "))
                for s in shown:
                    if isinstance(s, str) and s.strip():
                        keys.add(s.strip())


def _catalogue_qml_roots(store_root=None):
    root = store_root if store_root is not None else os.environ.get("RYOKU_STORE_SRC", "")
    if not root:
        return []
    root = os.path.abspath(os.path.expanduser(root))
    if not os.path.isdir(root):
        raise ValueError(f"store source root does not exist: {root}")
    roots = []
    for category in ("subshells", "barstyles"):
        category_root = os.path.join(root, category)
        if not os.path.isdir(category_root):
            continue
        for item in sorted(os.listdir(category_root)):
            qml = os.path.join(category_root, item, "qml")
            if os.path.isdir(qml):
                roots.append(qml)
    return roots


# the phone app's tr("...") and trf("...", ...)
KT_CALL = re.compile(r'\btrf?\(\s*"((?:[^"\\\n]|\\.)*)"')


# "Play\u0004game": an app's own sense of a word, listed in its i18n/senses.go
APP_SENSE = re.compile(r'"([^"\\\n]+\\u0004[a-z]+)"')


def _scan_kit_words(keys, kit_root):
    """The words the Go kit hands the app's kit.Words translator."""
    for root, _, files in os.walk(kit_root):
        for f in files:
            if not f.endswith(".go") or f.endswith("_test.go"):
                continue
            with open(os.path.join(root, f), encoding="utf-8", errors="ignore") as fh:
                text = fh.read()
            for body in KIT_WORD_CALL.findall(GO_JOIN.sub("", text)):
                s = _unescape(body).strip()
                if s and _copy(s):
                    keys.add(s)


def app_keys(checkout):
    """The strings one app repo shows. Store items under content/ are not its own."""
    keys, kotlin = set(), []
    for root, dirs, files in os.walk(checkout):
        dirs[:] = sorted(d for d in dirs if d not in
                         ("vendor", "third_party", "testdata", "node_modules", "content", "tests", "build", ".git"))
        for f in files:
            go = f.endswith(".go") and not f.endswith("_test.go")
            kt = f.endswith(".kt")
            if not (go or kt or f.endswith(".qml")) or os.path.islink(os.path.join(root, f)):
                continue
            with open(os.path.join(root, f), encoding="utf-8", errors="ignore") as fh:
                text = fh.read()
            if kt:
                # Kotlin writes a literal dollar as \$, which JSON does not know
                text = text.replace("\\$", "$")
                kotlin.append(text)
                bodies = KT_CALL.findall(text)
            elif go:
                bodies = GO_CALL.findall(GO_JOIN.sub("", text))
            else:
                bodies = [b for _, b in TR_CALL.findall(text)]
            keys.update(s for s in (_unescape(b).strip() for b in bodies) if s and (not go or _copy(s)))
            if go:
                keys.update(_unescape(b) for b in APP_SENSE.findall(text))
    # the phone app hands some strings to tr() through helpers; its own catalogs name those too
    kotlin = "\n".join(kotlin)
    for f in glob.glob(os.path.join(checkout, "app/src/main/assets/i18n/*.json")):
        keys.update(k.strip() for k in load_json(f) if f'"{k}"' in kotlin)
    # an app on the Go kit also shows the kit's own words
    gomod = os.path.join(checkout, "go.mod")
    if os.path.isfile(gomod):
        with open(gomod, encoding="utf-8") as fh:
            if "docs/lithic/library/go" in fh.read():
                _scan_kit_words(keys, LITHIC_KIT_ROOT)
    return keys


def cmd_apps(argv):
    """apps <checkout>...: record each app's strings in apps/<folder name>.json,
    then extract so en.json holds them."""
    for checkout in argv:
        name = os.path.basename(os.path.abspath(checkout))
        keys = sorted(app_keys(checkout))
        if not keys:
            print(f"apps: {name} has no strings", file=sys.stderr)
            return 1
        os.makedirs(APPS, exist_ok=True)
        with open(os.path.join(APPS, f"{name}.json"), "w", encoding="utf-8") as fh:
            json.dump(keys, fh, ensure_ascii=False, indent=2)
            fh.write("\n")
        print(f"apps: {name}: {len(keys)} strings")
    path = os.path.join(TRANS, "en.json")
    en = load_json(path)
    for f in os.listdir(APPS):
        en.update({k: k for k in load_json(os.path.join(APPS, f))})
    write_json(path, en)
    return 0


def cmd_export(argv):
    """export <app> <dir> [<lang>...]: that app's translations as <lang>.json
    files, for an app that carries them itself (the phone app's assets). A word
    the app has already stays, what the desktop says instead is listed last."""
    name, out_dir, *langs = argv
    keys = load_json(os.path.join(APPS, f"{name}.json"))
    if not keys:
        # a mistyped name would empty every file of the app
        raise SystemExit(f"export: no strings for an app named {name}")
    os.makedirs(out_dir, exist_ok=True)
    differs = []
    for f in sorted(os.listdir(TRANS)):
        if not f.endswith(".json") or f == "en.json" or (langs and f[:-5] not in langs):
            continue
        catalog = load_json(os.path.join(TRANS, f))
        catalog.update(load_json(os.path.join(OVERRIDES, f)))
        path, theirs = os.path.join(out_dir, f), {}
        if os.path.exists(path):
            # not load_json, a broken file would read as empty and lose every word
            with open(path, encoding="utf-8") as fh:
                theirs = json.load(fh)
        # the app can hold " Saved %s." where the catalog has "Saved %s."
        own = {k: t for k, t in theirs.items() if t and k.strip() in keys}
        differs += [(f[:-5], k, t, catalog[k.strip()]) for k, t in own.items()
                    if catalog.get(k.strip(), t).strip() != t.strip()]
        kept = {k.strip() for k in own}
        own.update((k, catalog[k]) for k in keys if k not in kept and catalog.get(k, k) != k)
        write_json(path, own)
        print(f"export {f[:-5]}: {len(own)} of {len(keys)}")
    for lang, key, app, ours in differs:
        print(f"  {lang} {key!r}: the app says {app!r}, the desktop {ours!r}")
    if differs:
        print(f"export: kept {len(differs)} words of the app")
    return 0


def extract_keys(store_root=None):
    keys = set()
    _scan_qml(keys, QML_ROOT)
    _scan_qml(keys, LITHIC_QML_ROOT)
    _scan_qml(keys, SHINKIGEN_QML_ROOT)
    for root in _catalogue_qml_roots(store_root):
        _scan_qml(keys, root, include_model_fields=True)
    _scan_hub_data(keys, HUB_ROOT)
    _scan_command_catalogue(keys, KIT_COMMANDS_ROOT)
    _scan_launcher_actions(keys, LAUNCHER_ACTIONS)
    _scan_mouse_names(keys, MOUSE_NAMES)
    _scan_app(keys, APP_ROOT)
    if os.path.isdir(APPS):
        for f in os.listdir(APPS):
            keys.update(load_json(os.path.join(APPS, f)))
    pages = os.path.join(HUB_ROOT, "pages")
    if os.path.isdir(pages):
        for f in os.listdir(pages):
            if not f.endswith(".qml"):
                continue
            text = open(os.path.join(pages, f), encoding="utf-8", errors="ignore").read()
            # data-model display labels ({key, label} arrays, FnCard names, ...);
            # the controls / render sites translate them, brand kana excluded.
            for body in MODEL_LABEL.findall(text) + PAGE_FIELD.findall(text):
                s = _unescape(body).strip()
                if s and not _noise(s) and not _brand(s):
                    keys.add(s)
            either = [b for pair in HUB_EITHER.findall(text)
                      for b in ([pair[0][1:-1], pair[1]] if pair[0].startswith('"') else [pair[1]])]
            for body in either + HUB_UNAVAILABLE.findall(text):
                s = _unescape(body).strip()
                if _copy(s) and not _noise(s) and not _brand(s):
                    keys.add(s)
            # inline option arrays in a page (options: ["FOLLOW","LIGHT",...]);
            # a control translates the display, the value stays the source string.
            for arr in PAGE_OPTS.findall(text):
                for body in STR_LIT.findall(arr):
                    s = _unescape(body).strip()
                    if s and not _noise(s) and not _brand(s):
                        keys.add(s)
    # the two installers and the CLI: Go and shell wrap at the display site the
    # same way QML does, so the same catalog serves them. vendor/ is other
    # people's code and _test.go is not shipped copy. i18n.sh is skipped
    # because it calls t() on its own argument, which is a variable, not copy.
    for root_dir in GO_ROOTS:
        for root, dirs, files in os.walk(root_dir):
            dirs[:] = [d for d in dirs if d not in ("vendor", "testdata", ".git")]
            for f in files:
                if not f.endswith(".go") or f.endswith("_test.go"):
                    continue
                text = open(os.path.join(root, f), encoding="utf-8", errors="ignore").read()
                for body in GO_CALL.findall(GO_JOIN.sub("", text)):
                    s = _unescape(body).strip()
                    if _copy(s):
                        keys.add(s)
    for root, dirs, files in os.walk(WM_ROOT):
        dirs[:] = [d for d in dirs if d not in ("vendor", "testdata", ".git")]
        for f in files:
            if f not in WM_BIND_FILES and f not in WM_PLUGIN_FILES:
                continue
            text = open(os.path.join(root, f), encoding="utf-8", errors="ignore").read()
            if f in WM_PLUGIN_FILES:
                bodies = PLUGIN_DESC.findall(text)
            else:
                bodies = BIND_FIELD.findall(text)
            for block in UNHONORED_MAP.findall(text):
                bodies += MAP_VALUE.findall(block)
            for body in bodies:
                s = _unescape(body).strip()
                if _copy(s):
                    keys.add(s)
    for root, dirs, files in os.walk(WM_ROOT):
        dirs[:] = [d for d in dirs if d not in ("vendor", "testdata", ".git")]
        for f in files:
            if not f.endswith(".go") or f.endswith("_test.go"):
                continue
            text = open(os.path.join(root, f), encoding="utf-8", errors="ignore").read()
            bodies = [b for pattern in WM_NOTES for b in pattern.findall(text)]
            bodies += [b for pair in WM_PAIRS.findall(text) for b in pair]
            for block in WM_REASONS.findall(text):
                bodies += MAP_VALUE.findall(block)
            for body in bodies:
                s = _unescape(body).strip()
                # a sentence or a name; a lone lower-case word is a value, not copy
                if _copy(s) and (" " in s or s[:1].isupper()):
                    keys.add(s)
    _scan_provider_rows(keys, WM_ROOT)
    _scan_shell_data(keys, REPO)
    if os.path.isfile(ANIM_JS):
        with open(ANIM_JS, encoding="utf-8") as fh:
            for block in ANIM_BLOCK.findall(fh.read()):
                keys.update(k for k in (_unescape(b) for b in ANIM_NAME.findall(block)) if _copy(k))
    for root_dir in SH_ROOTS:
        for root, dirs, files in os.walk(root_dir):
            dirs[:] = [d for d in dirs if d not in ("vendor", "testdata", ".git")]
            for f in files:
                p = os.path.join(root, f)
                if f in ("i18n.sh", "common.sh"):
                    continue
                if not (f.endswith((".sh", ".bash")) or _shebang(p)):
                    continue
                text = open(p, encoding="utf-8", errors="ignore").read()
                for _, body in SH_CALL.findall(text):
                    s = _unescape(body).strip()
                    if _copy(s):
                        keys.add(s)
    # the installers' browser/shell/compositor choices are data, translated by
    # variable at render, so pull their display columns from the one manifest.
    choices = os.path.join(REPO, "installation", "installerplan", "choices.tsv")
    if os.path.isfile(choices):
        with open(choices, encoding="utf-8", errors="ignore") as fh:
            rows = [line.rstrip("\n").split("\t") for line in fh if line.strip()]
        header = rows[0] if rows else []
        wanted = [header.index(c) for c in ("label", "tui_hint", "shell_detail") if c in header]
        for row in rows[1:]:
            if not row or row[0] != "choice":
                continue
            for i in wanted:
                s = row[i].strip() if i < len(row) else ""
                if s and s != "-" and _copy(s):
                    keys.add(s)
    # a last pass over everything, whatever wrapped it: a string with no ASCII
    # letter is a number, a glyph or a symbol, and asking a translator for one
    # invites localized digits in a numeric readout.
    return {k for k in keys if _copy(k)}


def load_json(path):
    try:
        with open(path, encoding="utf-8") as fh:
            return json.load(fh)
    except Exception:
        return {}


def write_json(path, obj):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as fh:
        json.dump(dict(sorted(obj.items())), fh, ensure_ascii=False, indent=2)
        fh.write("\n")


def store_lines(store_root):
    """What Settings shows for a Store item, looked up by its English text: each
    subshell's one line and its launcher designs'."""
    import tomllib  # 3.11, and only a refresh with a Store checkout needs it
    lines = set()
    for path in glob.glob(os.path.join(store_root, "subshells", "*", "item.toml")):
        with open(path, "rb") as fh:
            item = tomllib.load(fh)
        lines.add(item.get("summary") or item.get("description", ""))
        lines.update(d.get("description", "") for d in item.get("provides", {}).get("launcher", []))
    return sorted(s for s in (line.strip() for line in lines) if s)


def cmd_extract(store_root=None):
    root = store_root or os.environ.get("RYOKU_STORE_SRC", "")
    lines = store_lines(os.path.expanduser(root)) if root else []
    if lines:
        # kept like an app's list, so a refresh without the Store keeps them
        with open(os.path.join(APPS, "store-items.json"), "w", encoding="utf-8") as fh:
            json.dump(lines, fh, ensure_ascii=False, indent=2)
            fh.write("\n")
    keys = extract_keys(store_root)
    write_json(os.path.join(TRANS, "en.json"), {k: k for k in keys})
    print(f"extract: {len(keys)} strings -> catalog/en.json")


# Placeholders differ per runtime: QML uses .arg() with %1..%9, Go and the
# installer's printf use %s/%d/%v (and %[1]s). All of them are substituted at
# runtime, so a translator must return them untouched and in a usable order.
PLACEHOLDER = re.compile(r"%(?:%|\d|\[\d+\][a-zA-Z]|[-+#0-9.]*[a-zA-Z])")


def _ph(s):
    """The placeholder multiset of a string, order-independent."""
    return sorted(PLACEHOLDER.findall(s))


# What a translation must carry over as written: text a program fills in or reads
# ({name}, markup, a `command`) and, in a shortcut, the names engraved on the keys.
KEPT = (("a {name} placeholder", re.compile(r"\{[A-Za-z0-9_.]*\}")),
        ("markup", re.compile(r"</?(?:a|b|i|u|s|br|em|strong|font|span|img|p|tt|sub|sup)\b[^<>]*>")),
        ("a `command`", re.compile(r"`[^`]*`")),
        # the program reads y and n, whatever the language calls yes
        ("the y/n keys", re.compile(r"(?<![A-Za-z])[yY]/[nN](?![A-Za-z])")),
        # typed as written even without backticks: a command line, a search filter
        ("a typed command", re.compile(r"\bsudo (?:ryoku|pacman|systemctl|mkinitcpio|dnf|grub2?-[\w-]+|limine-[\w-]+|xbps-[\w-]+)(?: [a-z][\w-]*)?")),
        ("a search filter", re.compile(r"(?<![\w-])(?:type|kind|ext):[a-z0-9]+")))
COMBO = re.compile(r"\b(?:Super|Ctrl|Alt|Shift)(?:\s?\+\s?\w+)+")
MODIFIER = re.compile(r"(?<![A-Za-z])(?:Super|Ctrl|Alt|Shift)(?![A-Za-z])")
# a Qt date format ("ddd, d MMM"): its letters are orders, not words. Quoted
# text ('de') and other scripts are free.
DATE_FORMAT = re.compile(r"(?=.*(?:ddd|MMM|yyyy))[dMyHhms:,./ \-]+")


# Chinese characters inside Russian or Hindi words: a machine lost its language
HAN = re.compile(r"[\u4e00-\u9fff]")
CYRILLIC_OR_DEVANAGARI = re.compile(r"[\u0400-\u04ff\u0900-\u097f]")

# a file or folder the reader goes looking for, spelled the way the disk has it
FILE_PATH = re.compile(r"(?<![\w>.:/])(?:~/[\w.-]+(?:/[\w.-]+)*"
                       r"|/(?:etc|usr|boot|EFI|var|home|opt|run|sys|proc|dev|tmp|mnt)(?:/[\w.-]+)*)")

# an icon or program name (check_box_outline_blank, wpa_supplicant): no words
IDENTIFIER = re.compile(r"[a-z0-9]+(?:_[a-z0-9]+)+")

def _printf(s):
    """printf verbs in the order they take arguments. QML's %1 names its
    argument, so it may move."""
    return [p for p in PLACEHOLDER.findall(s) if p != "%%" and not re.match(r"%[1-9\[]", p)]


def broken(src, tr, human=False):
    """Why this translation may not ship, or "" when it may. The one rule every
    path obeys: a fresh machine translation, a kept one and a human override.
    A person may name the keys as their keyboard engraves them (Mayús, Supr)."""
    if _ph(src) != _ph(tr):
        return "a % placeholder"
    if _printf(tr) != _printf(src):
        return "the order of % arguments"
    for what, pattern in KEPT:
        if sorted(pattern.findall(src)) != sorted(pattern.findall(tr)):
            return what
    if IDENTIFIER.fullmatch(src) and tr != src:
        return "a name the program reads"
    if any(path.rstrip(".-") not in tr for path in FILE_PATH.findall(src)):
        return "a file path"
    keys = set() if human else {k for combo in COMBO.findall(src) for k in MODIFIER.findall(combo)}
    if keys - set(MODIFIER.findall(tr)):
        return "a key name"
    if DATE_FORMAT.fullmatch(src) and re.search(r"[a-zA-Z]", re.sub(r"'[^']*'|[dMyHhmsAPapt]", "", tr)):
        return "a date format letter"
    if re.search(r"(?i:type) ERASE", src) and "ERASE" not in tr:
        return "the word to type, ERASE"
    if HAN.search(tr) and not HAN.search(src) and CYRILLIC_OR_DEVANAGARI.search(tr):
        return "one script (stray Chinese characters)"
    return ""


# accents keep a pseudo string readable and show which fonts lack a mark
ACCENTED = str.maketrans("aceinorsuyzACEINORSUYZ", "áçéíñóŕśúýźÁÇÉÍÑÓŔŚÚÝŹ")
PROTECTED = re.compile("|".join([PLACEHOLDER.pattern] + [p.pattern for _, p in KEPT]
                                + [r"\b(?:Super|Ctrl|Alt|Shift)\b"]))


HEBREW = "אבגדהוזחטיכלמנסעפצקרשת"
# Hebrew has 22 letters, so the last four Latin ones repeat the first
TO_HEBREW = str.maketrans("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ",
                          (HEBREW + HEBREW[:4]) * 2)


def pseudo(s, rtl=False):
    """A stand-in translation for layout tests: accented, about 35% longer and
    bracketed, so a cut, an overlap or a string nobody translates shows at once.
    With rtl, Hebrew letters at the English length instead, and no brackets or
    filler: the stand-in for a right-to-left language no catalog ships."""
    if DATE_FORMAT.fullmatch(s):
        return s
    table = TO_HEBREW if rtl else ACCENTED
    parts, last = [], 0
    for m in PROTECTED.finditer(s):
        parts += [s[last:m.start()].translate(table), m.group(0)]
        last = m.end()
    parts.append(s[last:].translate(table))
    if rtl:
        return "".join(parts)
    pad = max(1, round(len(s) * 0.35))
    filler = ("lorem " * (pad // 6 + 1))[:pad].strip()
    return f"\u27e6{''.join(parts)} {filler}\u27e7"


def shield(s):
    """Swap placeholders for stable ASCII tokens before machine translation."""
    toks = []

    def take(m):
        toks.append(m.group(0))
        return f"__RYOKU_PH_{len(toks) - 1}__"
    return PLACEHOLDER.sub(take, s), toks


def unshield(s, toks):
    for i, token in enumerate(toks):
        s = s.replace(f"__RYOKU_PH_{i}__", token)
    return s


def _sanitize(s):
    # the repo's pre-commit forbids em-dashes in text files (and en-dashes read
    # as machine-styled); translators emit both, so normalise them to a hyphen.
    return s.replace("\u2014", "-").replace("\u2013", "-")


def google_translate(text, tl, tries=4):
    q, toks = shield(text)
    url = "https://translate.googleapis.com/translate_a/single?" + urllib.parse.urlencode(
        {"client": "gtx", "sl": "en", "tl": tl, "dt": "t", "q": q})
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    for attempt in range(tries):
        try:
            _pace()
            with urllib.request.urlopen(req, timeout=15) as resp:
                data = json.loads(resp.read().decode("utf-8"))
            out = "".join(seg[0] for seg in data[0] if seg and seg[0])
            return _sanitize(unshield(out, toks))
        except Exception as e:
            if attempt == tries - 1:
                print(f"  ! translate failed ({tl}): {e}", file=sys.stderr)
                return None
            # exponential backoff + jitter: datacenter IPs (CI) get rate-limited
            # by the keyless endpoint, and the block clears if we back off.
            time.sleep(1.5 * (attempt + 1) + random.random())
    return None


# One throttle for every request to the keyless endpoint, whatever thread makes
# it. The block that matters is per IP per window, so what keeps a full catalog
# run alive is a steady rate, not a worker count: threads only cover latency.
# RYOKU_I18N_RATE tunes it (requests per second).
_pace_lock = threading.Lock()
_pace_last = [0.0]
_PACE_MIN = 1.0 / float(os.environ.get("RYOKU_I18N_RATE") or 2.0)


def _pace():
    with _pace_lock:
        wait = _pace_last[0] + _PACE_MIN - time.monotonic()
        if wait > 0:
            time.sleep(wait)
        _pace_last[0] = time.monotonic()


def _google_get(payload, tl, tries=7):
    url = "https://translate.googleapis.com/translate_a/single?" + urllib.parse.urlencode(
        {"client": "gtx", "sl": "en", "tl": tl, "dt": "t", "q": payload})
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    for attempt in range(tries):
        try:
            _pace()
            with urllib.request.urlopen(req, timeout=20) as resp:
                return json.loads(resp.read().decode("utf-8"))
        except Exception as e:
            if attempt == tries - 1:
                print(f"  ! translate failed ({tl}): {e}", file=sys.stderr)
                return None
            # exponential backoff + jitter. A 429 is the endpoint asking for a
            # real pause, not a hiccup: back off hard on it, because retrying
            # inside a second only deepens the block and loses the whole
            # language. Everything else is a transient network fault.
            rate_limited = "429" in str(e)
            base = 8.0 if rate_limited else 1.5
            time.sleep(base * (2 ** attempt) + random.random() * 2)
    return None


# The endpoint segments a newline-joined payload and echoes each source line
# beside its translation, so many strings travel in one request and every result
# is matched by its source rather than by position. One string per request over
# a whole catalog is hours of round trips; this is the difference between the
# keyless engine being a real fallback and being unusable.
GOOGLE_BUDGET = 1500        # payload chars: a GET URL has to stay well short of 8k


def google_batch(texts, tl):
    """Translate a list of newline-free strings. Returns {source: translation}
    for what came back; a string the endpoint did not echo is simply absent, so
    the caller falls back or ships English."""
    out = {}
    shielded = {}
    for t in texts:
        q, toks = shield(t)
        shielded[q] = (t, toks)
    batch, size = [], 0
    def flush():
        if not batch:
            return
        data = _google_get("\n".join(batch), tl)
        if not data or not data[0]:
            return
        for seg in data[0]:
            if not seg or len(seg) < 2 or not seg[0] or not seg[1]:
                continue
            src = seg[1].strip("\n")
            got = shielded.get(src)
            if not got:
                continue
            orig, toks = got
            out[orig] = _sanitize(unshield(seg[0].strip("\n"), toks))
    for q in shielded:
        if size + len(q) + 1 > GOOGLE_BUDGET and batch:
            flush()
            batch, size = [], 0
        batch.append(q)
        size += len(q) + 1
    flush()
    return out


def google_translate_all(texts, tl, workers=4):
    """Every string for one language. Multi-line sources cannot ride a
    newline-joined payload, so they go one at a time; the rest batch. Requests
    run a few at a time, which is what makes a 4000-string language minutes
    rather than hours, while staying gentle enough not to trip the block."""
    multiline = [t for t in texts if "\n" in t]
    flat = [t for t in texts if "\n" not in t]
    out = {}

    chunks, batch, size = [], [], 0
    for t in flat:
        if size + len(t) + 1 > GOOGLE_BUDGET and batch:
            chunks.append(batch)
            batch, size = [], 0
        batch.append(t)
        size += len(t) + 1
    if batch:
        chunks.append(batch)

    with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
        for got in pool.map(lambda c: google_batch(c, tl), chunks):
            out.update(got)
        for t, got in zip(multiline, pool.map(lambda s: google_translate(s, tl), multiline)):
            if got:
                out[t] = got

    # anything the batch did not echo back, retried on its own.
    missed = [t for t in texts if t not in out]
    if missed:
        with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
            for t, got in zip(missed, pool.map(lambda s: google_translate(s, tl), missed)):
                if got:
                    out[t] = got
    return out


# ── glossary: the domain knowledge Google cannot have and an LLM can ──────────
# Ryoku is a Linux/Wayland desktop shell, so its words carry software senses, not
# everyday ones. KEEP stays verbatim in every language; SENSE disambiguates the
# words a generic translator gets wrong ("Shell" -> command-line shell, never a
# seashell). Both are injected into the LLM prompt.
KEEP = [
    "Ryoku", "Wi-Fi", "Bluetooth", "GPU", "CPU", "RAM", "VPN", "SSID", "DNS",
    "IP", "MAC", "USB", "HDMI", "RGB", "PID", "OSD", "QR", "PipeWire",
    "PulseAudio", "Wayland", "Hyprland", "Niri", "Sway", "systemd",
    "opencode", "codex", "Grok", "Whisper", "gpu-screen-recorder",
    "Rashin", "Ryoni", "Oni", "RyoStore", "Ryogami",
]
SENSE = {
    "Shell": "the desktop shell / Unix command-line shell software, never a seashell",
    "Bar": "the desktop top panel / status bar, not a place that serves drinks",
    "Dock": "the application dock / taskbar, never a ship dock or a courtroom dock",
    "Tray": "the system tray (notification area)",
    "Idle": "the session's idle / inactivity state",
    "Lock": "locking the screen",
    "Sink": "an audio output device",
    "Source": "an audio input device",
    "Mount": "mounting a filesystem / drive",
    "Window": "an application window (window manager)",
    "Windows": "application windows on screen (the plural of Window), never the Microsoft Windows operating system",
    "Workspace": "a virtual desktop / workspace",
    "Tile": "a tiling window layout",
    "Key": "a keyboard key or a config key, not a door key; Key sounds are keyboard click sounds",
    "Launcher": "the application launcher",
    "Hero": "the large feature widget / image / clock area of a page, not a person or superhero",
    "Deck": "a stacked panel of results (e.g. the launcher result deck), not a card deck or a ship deck",
    "Frost": "a frosted-glass blur effect (also frosts / frosted), not weather or ice",
    "Passthrough": "GPU passthrough (a VM gets direct GPU access), not a keyboard shortcut",
    "Dictation": "voice dictation / speech to text, never dictatorship",
    "Clockwork": "a clockwork gears mechanism, not a watchmaker",
    "X-ray": "a see-through blur that reveals the wallpaper, not medical imaging",
    "Snap": "snapping / aligning a window to a screen edge, not attaching",
    "Reflection": "a visual mirror reflection, not contemplation",
    "Passes": "rendering / blur passes (a count), not passages or walkways",
    "Fade-in": "content appearing as opacity rises; fade-out is the reverse, never swap them",
    "Displays": "the monitors / screens attached to the computer (a plural noun naming the monitor settings), never the verb 'shows'",
    "Display": "a monitor / screen (a noun), never the verb 'to show'",
    "Updates": "software updates (new versions to install, a plural noun), never medical side effects and never the verb 'updates'",
    "Update": "a software update, or the action of installing one",
    "Sounds": "the desktop's sound effects (alerts, clicks, chimes), a plural noun, never the verb 'sounds like'",
    "Power": "electrical power, battery and power management (power mode, power button), never strength, force or authority",
    "Graphics": "the graphics card (GPU) and its mode, never images or pictures",
    "Accent": "the theme's accent colour, never a speech accent, pronunciation or emphasis",
    "Focus": "keyboard focus: the window or control that receives input (a noun), never an instruction to concentrate",
    "Look": "how something looks, its appearance (a noun heading), never the verb 'look at'",
    "Recording": "screen recording (capturing video of the screen), never audio-only recording",
    "Credits": "acknowledgement of the people and projects behind Ryoku, never financial credit or loans",
    "Keyring": "the password and secret store (GNOME Keyring), never a physical key ring or key fob",
    "Media": "music and video playback (media keys, the media player), never news media or the press",
    "Theme": "a visual theme (colours and style), never a topic or subject",
    "Terminal": "a terminal emulator / command line, never a station or an airport terminal",
    "Borders": "the outline drawn around a window, never national borders or limits",
    "Wallpaper": "the desktop background picture, never paper glued to a real wall",
    "Mouse": "the pointing device, never the animal",
    "Shortcuts": "keyboard shortcuts (key combinations), never file links or desktop shortcut icons",
    "Tuning": "hardware performance tuning (GPU tuning presets), never musical or radio tuning",
    "Home": "the start page of Settings, never a house",
    "Open": "the action of opening something (a button), never the adjective 'opened'",
    "Undo": "reverting the last change, never 'cancel'",
    "Blur": "a frosted-glass blur effect (a noun), never the imperative 'blur!'",
}


def build_prompt(lang_name, chunk):
    senses = "".join(f'    - "{t}": {d}\n' for t, d in SENSE.items())
    return (
        f"You translate UI strings for Ryoku, a Linux/Wayland desktop shell "
        f"(status bars, launcher, control center, notifications, settings). "
        f"Translate from English into {lang_name}.\n"
        "Rules:\n"
        "- Return ONLY a JSON object mapping each English source string to its "
        "translation. No prose, no code fences.\n"
        "- Match the terse tone of a settings app. Keep each translation as short "
        "as the English, and never more than ~1.3x its character length, so the "
        "UI does not overflow.\n"
        "- Copy every placeholder through untouched and keep each one's meaning: "
        "%1 %2 (QML), %s %d %v (Go and shell printf), %% for a literal percent. "
        "Never translate, reorder into nonsense, add or drop one.\n"
        "- Do not use em dashes or en dashes; use a comma, colon, or parentheses.\n"
        "- A short label (a page title, a section heading, a category) is a noun "
        "phrase in the target language: never turn it into a verb, a polite "
        "imperative sentence or a progressive form ('Displays' names the monitors, "
        "it does not mean 'shows'). A button keeps the language's usual form for "
        "an action, the infinitive where that is the convention.\n"
        "- Write the target language's own script, never a Latin transliteration.\n"
        f"- Keep these terms untranslated: {', '.join(KEEP)}.\n"
        "- These words are desktop-software terms, not everyday language:\n"
        f"{senses}"
        "\nStrings to translate:\n"
        + json.dumps({k: k for k in chunk}, ensure_ascii=False)
    )


def _cfg_home():
    return os.environ.get("XDG_CONFIG_HOME") or os.path.join(os.path.expanduser("~"), ".config")


LLM_CFG = os.path.join(_cfg_home(), "ryoku", "i18n-llm.json")
GEN_DIR = os.path.join(_cfg_home(), "ryoku", "i18n")

LLM_CFG_TEMPLATE = {
    "_help": ("Paste your API key into \"key\". The default is OpenRouter "
              "(OpenAI-compatible, one key for every model, cheap): get a key at "
              "https://openrouter.ai/keys and pick a model at "
              "https://openrouter.ai/models . For vanilla OpenAI set provider "
              "\"openai\" and url \"\"; for Anthropic set provider \"anthropic\". "
              "Any field can also be set via env: RYOKU_I18N_PROVIDER / _KEY / "
              "_MODEL / _URL (env wins, used by CI)."),
    "provider": "openai",
    "url": "https://openrouter.ai/api/v1/chat/completions",
    "model": "google/gemini-2.5-flash",
    "key": "",
}


def load_llm_cfg():
    """File config overlaid with environment (env wins), so CI drives it from a
    secret with nothing committed."""
    cfg = load_json(LLM_CFG)
    env = os.environ
    for field, var in (("provider", "RYOKU_I18N_PROVIDER"), ("key", "RYOKU_I18N_KEY"),
                       ("model", "RYOKU_I18N_MODEL"), ("url", "RYOKU_I18N_URL")):
        val = env.get(var)
        if val:
            cfg[field] = val
    return cfg


def seed_llm_cfg():
    """Create the LLM key file from the template if absent. Idempotent."""
    if os.path.exists(LLM_CFG):
        return False
    os.makedirs(os.path.dirname(LLM_CFG), exist_ok=True)
    with open(LLM_CFG, "w", encoding="utf-8") as fh:
        json.dump(LLM_CFG_TEMPLATE, fh, ensure_ascii=False, indent=2)
        fh.write("\n")
    os.chmod(LLM_CFG, 0o600)
    return True


def cmd_ensure():
    seed_llm_cfg()
    return 0


class LLMUnavailable(Exception):
    """The configured translation provider cannot currently serve requests."""


def llm_call(cfg, prompt):
    provider = cfg.get("provider", "openai")
    key = cfg.get("key", "")
    if provider == "anthropic":
        model = cfg.get("model") or "claude-3-5-haiku-latest"
        url = "https://api.anthropic.com/v1/messages"
        body = {"model": model, "max_tokens": 4096,
                "messages": [{"role": "user", "content": prompt}]}
        headers = {"x-api-key": key, "anthropic-version": "2023-06-01", "content-type": "application/json"}
    else:  # openai-compatible (OpenRouter by default, or vanilla OpenAI)
        model = cfg.get("model") or "gpt-4o-mini"
        url = cfg.get("url") or "https://api.openai.com/v1/chat/completions"
        body = {"model": model, "max_tokens": 8192,
                "messages": [{"role": "user", "content": prompt}]}
        headers = {"Authorization": "Bearer " + key, "content-type": "application/json",
                   "X-Title": "Ryoku i18n",
                   "HTTP-Referer": "https://github.com/noctalia-dev"}
    req = urllib.request.Request(url, data=json.dumps(body).encode(), headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=90) as resp:
            data = json.loads(resp.read().decode())
    except urllib.error.HTTPError as exc:
        body = exc.read().decode("utf-8", errors="replace")
        unavailable = ("credit", "quota", "insufficient", "billing",
                       "unauthorized", "invalid api key")
        if exc.code in (401, 402, 403, 429) and any(
                marker in body.lower() for marker in unavailable):
            snippet = " ".join(body.split())[:240]
            raise LLMUnavailable(f"HTTP {exc.code}: {snippet}") from exc
        raise
    except urllib.error.URLError as exc:
        reason = exc.reason
        reason_text = str(reason).lower()
        if isinstance(reason, TimeoutError) or "timeout" in reason_text or "timed out" in reason_text:
            raise
        raise LLMUnavailable(str(reason)) from exc
    if provider == "anthropic":
        return data["content"][0]["text"]
    return data["choices"][0]["message"]["content"]


def _extract_json(text):
    a, b = text.find("{"), text.rfind("}")
    return json.loads(text[a:b + 1]) if a >= 0 and b > a else {}


def llm_translate(cfg, lang, keys, batch=40):
    """Translate `keys` into `lang` (a file code or name) via the model, in
    batches with the domain prompt + glossary. A batch whose reply is not valid
    JSON is bisected and retried, so one malformed string never sinks a whole
    batch. Returns {key: translation} for what came back; caller picks fallback."""
    name = LANG_NAMES.get(lang, lang)
    out = {}
    lock = threading.Lock()

    def run(chunk, depth, tries=0):
        if not chunk:
            return
        try:
            got = _extract_json(llm_call(cfg, build_prompt(name, chunk)))
            # a translation that lost a placeholder or renamed a command would
            # break at runtime, so it is dropped and the English ships instead.
            good = {k: _sanitize(v) for k, v in got.items()
                    if k in chunk and isinstance(v, str) and v
                    and not broken(k, v)}
            with lock:
                out.update(good)
        except LLMUnavailable:
            raise
        except Exception as e:
            throttled = isinstance(e, urllib.error.HTTPError) and e.code in (429, 500, 502, 503, 504)
            transient = isinstance(e, (TimeoutError, urllib.error.URLError)) and not isinstance(e, urllib.error.HTTPError)
            if (throttled or transient) and tries < 4:
                time.sleep(5 * (tries + 1) + random.random() * 3)
                run(chunk, depth, tries + 1)
            elif len(chunk) > 1 and depth < 6:
                mid = len(chunk) // 2
                run(chunk[:mid], depth + 1)
                run(chunk[mid:], depth + 1)
            else:
                print(f"  ! llm failed ({lang}) on {chunk!r}: {str(e)[:80]}", file=sys.stderr, flush=True)

    # one batch at a time took days for a full catalog; a paid endpoint takes
    # several in flight, RYOKU_I18N_WORKERS tunes how many
    workers = max(1, int(os.environ.get("RYOKU_I18N_WORKERS") or 8))
    chunks = [keys[i:i + batch] for i in range(0, len(keys), batch)]
    with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
        futures = [pool.submit(run, c, 0) for c in chunks]
        for n, fut in enumerate(concurrent.futures.as_completed(futures), 1):
            fut.result()
            if n % 10 == 0 or n == len(futures):
                with lock:
                    print(f"  {lang}: {len(out)}/{len(keys)}", flush=True)
    return out


def _parse_sync_args(argv):
    engine, force, strict, langs = "google", False, False, []
    i = 0
    while i < len(argv):
        a = argv[i]
        if a == "--engine":
            engine = argv[i + 1]
            i += 2
        elif a == "--force":
            force = True
            i += 1
        elif a == "--strict":
            strict = True
            i += 1
        else:
            langs.append(a)
            i += 1
    return engine, force, strict, langs


def cmd_sync(argv):
    engine, force, strict, langs = _parse_sync_args(argv)
    if engine not in ("google", "llm"):
        print(f"sync: unknown engine {engine} (google|llm)", file=sys.stderr)
        return 2
    en = load_json(os.path.join(TRANS, "en.json"))
    if not en:
        print("sync: run extract first (catalog/en.json is empty)", file=sys.stderr)
        return 1
    langs = langs or list(TARGETS)

    cfg = None
    if engine == "llm":
        cfg = load_llm_cfg()
        if not cfg.get("key"):
            print("sync --engine llm: no API key. Set RYOKU_I18N_KEY (CI) or edit "
                  f"{LLM_CFG} (run `ensure` to create it).", file=sys.stderr)
            return 1

    unresolved = 0
    try:
        for lang in langs:
            tl = TARGETS.get(lang)
            if not tl:
                print(f"sync: unknown language {lang}", file=sys.stderr)
                continue
            existing = load_json(os.path.join(TRANS, f"{lang}.json"))
            overrides = load_json(os.path.join(OVERRIDES, f"{lang}.json"))

            # a string needs translating unless a human override covers it, or (when
            # not forcing) it is already translated (present and not equal to English).
            def kept(k):
                return k in existing and existing[k] != k and not broken(k, existing[k])

            def done(k):
                return k in overrides or (not force and kept(k))
            missing = [k for k in en if not done(k)]

            translated = {}
            if missing:
                if engine == "llm":
                    translated = llm_translate(cfg, lang, missing)
                else:
                    got = google_translate_all(missing, tl)
                    translated = {k: v for k, v in got.items() if not broken(k, v)}

            out, failed = {}, []
            for k in en:
                if k in overrides:
                    out[k] = overrides[k]
                elif not force and kept(k):
                    out[k] = existing[k]                  # keep prior translation
                elif k in translated:
                    out[k] = translated[k]
                else:
                    out[k] = _sanitize(k)                  # unresolved -> English source
                    if k in missing:
                        failed.append(k)                  # a real miss, not a kept string
            write_json(os.path.join(TRANS, f"{lang}.json"), out)
            unresolved += len(failed)
            print(f"sync[{engine}] {lang}: {len(out)} strings "
                  f"({len(translated)} newly translated, {len(overrides)} overrides, "
                  f"{len(failed)} unresolved)")
            # a whole catalog is thousands of requests; running the next language
            # straight after is what turns the keyless endpoint's rate limiter on.
            # the LLM engine is paid for and needs no such pause.
            if engine == "google" and lang != langs[-1]:
                sys.stdout.flush()
                time.sleep(10)
    except LLMUnavailable as exc:
        # Keep completed catalogs so a later retry does not discard useful work.
        print(f"i18n: translation provider unavailable: {exc}; nothing was translated, "
              "run the workflow again when credits are back", file=sys.stderr)
        return 3

    if strict and unresolved:
        print(f"strict: {unresolved} string(s) left untranslated", file=sys.stderr)
        return 1
    return 0


def check_broken(fix=False):
    """Every shipped and hand-written translation against `broken`. `fix` puts a
    generated string back to English; an override is a person's and only reported."""
    bad = []
    for lang in TARGETS:
        overrides = load_json(os.path.join(OVERRIDES, f"{lang}.json"))
        for path, fixable in ((os.path.join(OVERRIDES, f"{lang}.json"), False),
                              (os.path.join(TRANS, f"{lang}.json"), fix)):
            catalog = load_json(path)
            wrong = {k: why for k, v in catalog.items() if (why := broken(k, v, k in overrides))}
            if fixable:
                if wrong:
                    write_json(path, {**catalog, **{k: k for k in wrong}})
                continue
            bad += [(os.path.relpath(path, TRANS), why, k, catalog[k]) for k, why in wrong.items()]
    return bad


def cmd_check(argv):
    """Fail on a translation that lost a placeholder, markup, command or key name.
    Also flag those far longer than their English source, the cause of
    overflowing UI: advice by default, a failure with --strict. --fix puts broken
    generated strings back to English."""
    strict = "--strict" in argv
    if "--fix" in argv:
        check_broken(fix=True)
    broke = check_broken()
    for path, why, src, tr in broke:
        print(f"  {path}: lost {why}: {src!r} -> {tr!r}", file=sys.stderr)
    if broke:
        print(f"check: {len(broke)} broken translation(s)", file=sys.stderr)
    if "--broken" in argv:
        return 1 if broke else 0
    factor, min_src = 1.5, 12
    for a in argv:
        if a.startswith("--factor="):
            factor = float(a.split("=", 1)[1])
    en = load_json(os.path.join(TRANS, "en.json"))
    if not en:
        print("check: run extract first (catalog/en.json is empty)", file=sys.stderr)
        return 1
    offenders = []
    for lang in TARGETS:
        m = load_json(os.path.join(TRANS, f"{lang}.json"))
        for k, src in en.items():
            tr = m.get(k)
            if not tr or tr == src or len(src) < min_src:
                continue
            if len(tr) > len(src) * factor:
                offenders.append((len(tr) / len(src), lang, src, tr))
    offenders.sort(reverse=True)
    for ratio, lang, src, tr in offenders:
        print(f"  {lang} {ratio:.2f}x  {src!r} -> {tr!r}")
    print(f"check: {len(offenders)} translation(s) exceed {factor:.2f}x the "
          f"English length (source >= {min_src} chars)")
    return 1 if broke or (strict and offenders) else 0


def cmd_overrides(argv):
    """Write each language's overrides/<lang>.json into its catalog without
    translating anything, exactly as `sync` would place them, so a human fix
    ships now instead of with the next translation pass. Only strings English
    still has (catalog/en.json) are written; everything else is left alone."""
    en = load_json(os.path.join(TRANS, "en.json"))
    if not en:
        print("overrides: run extract first (catalog/en.json is empty)", file=sys.stderr)
        return 1
    for lang in argv or list(TARGETS):
        if lang not in TARGETS:
            print(f"overrides: unknown language {lang}", file=sys.stderr)
            return 2
        overrides = load_json(os.path.join(OVERRIDES, f"{lang}.json"))
        if not overrides:
            continue
        path = os.path.join(TRANS, f"{lang}.json")
        catalog = load_json(path)
        changed = [k for k, v in overrides.items() if k in en and catalog.get(k) != v]
        if not changed:
            continue
        for k in changed:
            catalog[k] = overrides[k]
        write_json(path, catalog)
        print(f"overrides {lang}: {len(changed)} string(s) written")
    return 0


def cmd_llm(langs):
    """Full LLM generation into the layered config overlay (~/.config/ryoku/i18n)."""
    seed_llm_cfg()
    cfg = load_llm_cfg()
    for lang in (langs or [cfg.get("target", "es")]):
        if lang not in TARGETS:
            print(f'llm: Ryoku does not show "{lang}". '
                  f"Choose one of: {', '.join(sorted(TARGETS))}.", file=sys.stderr)
            return 2
    if not cfg.get("key"):
        print(f"llm: no API key set. Edit {LLM_CFG} and paste your key into the "
              "\"key\" field (or set RYOKU_I18N_KEY), then try again.", file=sys.stderr)
        return 1
    en = load_json(os.path.join(TRANS, "en.json"))
    if not en:
        cmd_extract()
        en = load_json(os.path.join(TRANS, "en.json"))
    keys = list(en)
    for lang in (langs or [cfg.get("target", "es")]):
        out = llm_translate(cfg, lang, keys)
        os.makedirs(GEN_DIR, exist_ok=True)
        with open(os.path.join(GEN_DIR, f"{lang}.json"), "w", encoding="utf-8") as fh:
            json.dump(dict(sorted(out.items())), fh, ensure_ascii=False, indent=2)
        print(f"llm {lang}: wrote {len(out)} strings -> {GEN_DIR}/{lang}.json")
    return 0


# ── todo / merge: translating by agent, batch files out and answers back in ──
# Where a string is shown decides how soon it is translated and tells the
# translator what kind of thing it is. First match wins; a lower rank goes first.
AREAS = (
    (4, ("ryoku/shell/quickshell/shell/modules/kit/sections/commands/",)),
    (1, ("ryoku/hub/quickshell/studio/", "apps/card-studio/", "installation/",
         "ryoku-shell-installer/")),
    (0, ("ryoku/shell/quickshell/", "ryoku/hub/quickshell/", "ryoku/ui/",
         "ryoku/lockscreen/", "ryoku/wm/", "docs/lithic/library/")),
    (3, ("ryoku/cli/",)),
    (2, ("ryoku/",)),
)
LITERAL = re.compile(r'"((?:\\.|[^"\\\n])*)"|' + r"'((?:\\.|[^'\\\n])*)'")


DESKTOP_TOPS = ("ryoku", "installation", "ryoku-shell-installer", "apps/card-studio/src",
                "apps/card-studio/electron", "docs/lithic/library/qml/Lithic")


def locate(keys, repo=REPO, tops=DESKTOP_TOPS):
    """{key: (rank, "path: the code before it")} for every key a source holds."""
    found = {}
    for top in tops:
        for root, dirs, files in os.walk(os.path.join(repo, top)):
            dirs[:] = sorted(d for d in dirs if d not in
                             ("vendor", "testdata", "node_modules", ".git", "i18n", "assets", "tests"))
            for f in sorted(files):
                path = os.path.join(root, f)
                if f.endswith(("_test.go", ".md")) or os.path.islink(path):
                    continue
                rel = os.path.relpath(path, repo)
                rank = next((r for r, pre in AREAS if rel.startswith(pre)), 2)
                try:
                    with open(path, encoding="utf-8") as fh:
                        lines = fh.read(3_000_000).splitlines()
                except (OSError, UnicodeDecodeError):
                    continue
                for line in lines:
                    for m in LITERAL.finditer(line):
                        key = _unescape(m.group(1) or m.group(2) or "").strip()
                        if key in keys and (key not in found or rank < found[key][0]):
                            found[key] = (rank, f"{rel}: {line[:m.start()].strip()[-40:]}")
    return found


def cmd_todo(argv):
    """todo <lang> <dir> [--review] [--size=N] [--app=<checkout>]: batch files of the desktop's own
    strings (Store items left out), most seen first. Without --review the ones
    the language is missing; with it the ones it has, to be read in context."""
    review = "--review" in argv
    size = next((int(a.split("=", 1)[1]) for a in argv if a.startswith("--size=")), 400)
    app = next((a.split("=", 1)[1] for a in argv if a.startswith("--app=")), "")
    lang, out_dir = [a for a in argv if not a.startswith("--")]
    keys = app_keys(app) if app else extract_keys()
    have = load_json(os.path.join(TRANS, f"{lang}.json"))
    overrides = load_json(os.path.join(OVERRIDES, f"{lang}.json"))
    done = {k for k, v in have.items() if v != k and not broken(k, v)}
    want = [k for k in keys if k not in overrides and ((k in done) if review else (k not in done))]
    places = locate(set(want), app, (".",)) if app else locate(set(want))
    want.sort(key=lambda k: (places.get(k, (2, ""))[0], places.get(k, (2, ""))[1], k))
    os.makedirs(out_dir, exist_ok=True)
    kind = "review" if review else "todo"
    write_json(os.path.join(out_dir, f"{kind}-ids.json"), {f"{i:05d}": k for i, k in enumerate(want)})
    for n, start in enumerate(range(0, len(want), size)):
        rows = []
        for i, k in enumerate(want[start:start + size], start):
            row = [f"{i:05d}", k] + ([have[k]] if review else []) + [places.get(k, (2, ""))[1]]
            rows.append(json.dumps(row, ensure_ascii=False))
        with open(os.path.join(out_dir, f"{kind}-{n:03d}.json"), "w", encoding="utf-8") as fh:
            fh.write("[\n" + ",\n".join(rows) + "\n]\n")
    ranks = [places.get(k, (2, ""))[0] for k in want]
    print(f"{kind} {lang}: {len(want)} strings in {-(-len(want) // size)} batches, "
          + ", ".join(f"rank {r}: {ranks.count(r)}" for r in sorted(set(ranks))))
    return 0


def cmd_merge(argv):
    """merge <lang> <dir>: put the answers (done-*.json or fix-*.json, {id:
    translation}) into the catalog. An answer that would break something is
    refused and listed; a person's override is never touched."""
    lang, out_dir = argv
    path = os.path.join(TRANS, f"{lang}.json")
    catalog = load_json(path)
    overrides = load_json(os.path.join(OVERRIDES, f"{lang}.json"))
    en_path = os.path.join(TRANS, "en.json")
    en = load_json(en_path)
    merged, refused = 0, []
    for kind, ids_file in (("done", "todo-ids.json"), ("fix", "review-ids.json")):
        ids = load_json(os.path.join(out_dir, ids_file))
        for name in sorted(os.listdir(out_dir)):
            if not (name.startswith(kind + "-") and name.endswith(".json")):
                continue
            with open(os.path.join(out_dir, name), encoding="utf-8") as fh:
                answers = json.load(fh)  # a file that is not JSON must stop the merge
            for i, tr in answers.items():
                k = ids.get(i)
                if k is None or k in overrides or not isinstance(tr, str) or not tr.strip():
                    continue
                tr = _sanitize(tr)
                why = broken(k, tr)
                if why:
                    refused.append((i, why, k, tr))
                    continue
                catalog[k] = tr
                en[k] = k
                merged += 1
    write_json(path, catalog)
    write_json(en_path, en)
    for i, why, k, tr in refused:
        print(f"  refused {i}, lost {why}: {k!r} -> {tr!r}")
    print(f"merge {lang}: {merged} merged, {len(refused)} refused")
    return 0


# ── cost: what the next pass costs, so a model choice is a number not a guess ─
# USD per million tokens (input, output) at the OpenRouter list price. A model
# missing here is priced from --in/--out on the command line.
PRICES = {
    "google/gemini-2.5-flash": (0.30, 2.50),
    "google/gemini-2.5-flash-lite": (0.10, 0.40),
    "google/gemini-2.5-pro": (1.25, 10.00),
    "openai/gpt-5-mini": (0.25, 2.00),
    "openai/gpt-5": (1.25, 10.00),
    "anthropic/claude-haiku-4.5": (1.00, 5.00),
    "anthropic/claude-sonnet-4.5": (3.00, 15.00),
    "deepseek/deepseek-v3.2": (0.27, 0.41),
    "qwen/qwen3-235b-a22b": (0.13, 0.60),
}


def _toks(s):
    """Token estimate. Latin prose runs ~4 chars/token; a script with no BPE
    merges to lean on (CJK, Devanagari, Arabic) runs closer to 1.5, so a
    per-language output estimate has to weight by script, not by character."""
    return max(1, round(len(s) / 4))


def cmd_cost(argv):
    model = None
    force = "--force" in argv
    price_in = price_out = None
    for a in argv:
        if a.startswith("--model="):
            model = a.split("=", 1)[1]
        elif a.startswith("--in="):
            price_in = float(a.split("=", 1)[1])
        elif a.startswith("--out="):
            price_out = float(a.split("=", 1)[1])
    if model is None:
        model = load_llm_cfg().get("model") or LLM_CFG_TEMPLATE["model"]
    if price_in is None or price_out is None:
        got = PRICES.get(model)
        if not got:
            print(f"cost: no list price for {model}; pass --in=<usd/Mtok> "
                  "--out=<usd/Mtok>", file=sys.stderr)
            return 1
        price_in, price_out = got

    en = load_json(os.path.join(TRANS, "en.json"))
    if not en:
        print("cost: run extract first (catalog/en.json is empty)", file=sys.stderr)
        return 1
    # the prompt is rebuilt per batch, so its glossary is paid for once per
    # batch, not once per string: that overhead dominates on small deltas.
    batch = 40
    overhead = _toks(build_prompt("English", []))
    total_in = total_out = 0.0
    rows = []
    for lang in TARGETS:
        existing = load_json(os.path.join(TRANS, f"{lang}.json"))
        overrides = load_json(os.path.join(OVERRIDES, f"{lang}.json"))
        missing = [k for k in en if k not in overrides
                   and (force or k not in existing or existing[k] == k)]
        if not missing:
            rows.append((lang, 0, 0.0, 0.0, 0.0))
            continue
        src = sum(_toks(k) for k in missing)
        batches = (len(missing) + batch - 1) // batch
        tin = src + overhead * batches
        # a translation is about as long as its source in Latin script, and
        # tokenizes far worse outside it; JSON echoes the English key too, so
        # output carries the source string as well as the translation.
        expand = 2.4 if lang in ("ar", "bn", "el", "fa", "he", "hi", "ja", "ko",
                                 "ml", "mr", "ru", "ta", "te", "th", "uk",
                                 "zh_CN", "zh_TW") else 1.35
        tout = src * (1 + expand)
        cin, cout = tin / 1e6 * price_in, tout / 1e6 * price_out
        total_in += cin
        total_out += cout
        rows.append((lang, len(missing), tin, tout, cin + cout))
    print(f"cost[{model}]  ${price_in:.2f}/Mtok in, ${price_out:.2f}/Mtok out"
          f"   ({'full re-translate' if force else 'missing strings only'})")
    print(f"  {'lang':7s} {'strings':>8s} {'in tok':>10s} {'out tok':>10s} {'USD':>9s}")
    for lang, n, tin, tout, usd in rows:
        print(f"  {lang:7s} {n:8d} {tin:10.0f} {tout:10.0f} {usd:9.4f}")
    print(f"  {'TOTAL':7s} {sum(r[1] for r in rows):8d} "
          f"{sum(r[2] for r in rows):10.0f} {sum(r[3] for r in rows):10.0f} "
          f"{total_in + total_out:9.4f}")
    return 0


def cmd_langs():
    for l in LANGS:
        print(l["code"])
    return 0


def _parse_store_arg(args):
    store_root = None
    remaining = []
    i = 0
    while i < len(args):
        arg = args[i]
        if arg == "--store":
            if i + 1 >= len(args):
                raise ValueError("--store requires a directory")
            store_root = args[i + 1]
            i += 2
        elif arg.startswith("--store="):
            store_root = arg.split("=", 1)[1]
            if not store_root:
                raise ValueError("--store requires a directory")
            i += 1
        else:
            remaining.append(arg)
            i += 1
    return store_root, remaining


def main():
    try:
        store_root, args = _parse_store_arg(sys.argv[1:])
    except ValueError as exc:
        print(f"sync.py: {exc}", file=sys.stderr)
        return 2
    cmds = ("extract", "sync", "check", "overrides", "llm", "ensure", "cost", "langs", "pseudo", "todo", "merge", "apps", "export")
    if not args or args[0] not in cmds:
        print(__doc__)
        return 2
    if args[0] == "langs":
        return cmd_langs()
    if args[0] == "ensure":
        return cmd_ensure()
    if args[0] == "extract":
        try:
            cmd_extract(store_root)
        except ValueError as exc:
            print(f"extract: {exc}", file=sys.stderr)
            return 2
        return 0
    if args[0] == "pseudo":
        json.dump({k: pseudo(k, "rtl" in args[1:]) for k in extract_keys(store_root)},
                  sys.stdout, ensure_ascii=False)
        return 0
    if args[0] == "apps":
        return cmd_apps(args[1:])
    if args[0] == "export":
        return cmd_export(args[1:])
    if args[0] == "todo":
        return cmd_todo(args[1:])
    if args[0] == "merge":
        return cmd_merge(args[1:])
    if args[0] == "check":
        return cmd_check(args[1:])
    if args[0] == "overrides":
        return cmd_overrides(args[1:])
    if args[0] == "cost":
        return cmd_cost(args[1:])
    if args[0] == "llm":
        return cmd_llm(args[1:])
    return cmd_sync(args[1:])


if __name__ == "__main__":
    sys.exit(main())
