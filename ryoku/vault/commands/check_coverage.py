#!/usr/bin/env python3
"""Check documented top-level command names against Go dispatchers, offline.

This checks names, not semantics, nested actions, runtime availability or safety.
Run from any directory: python3 ryoku/vault/commands/check_coverage.py
"""
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[3]
DOC = ROOT / "ryoku/vault/wiki/commands.md"
CASE = re.compile(r'^\tcase\s+(.+?):\s*$', re.MULTILINE)
LITERAL = re.compile(r'"([^"\n]+)"')


def function(path, name):
    text = (ROOT / path).read_text(encoding="utf-8")
    # Go's gofmt emits the function's closing brace at column zero.
    match = re.search(r'^func (?:\([^\n]*\) )?' + re.escape(name)
                      + r'\([^\n]*\)[^\n]*\{\n(.*?)^}',
                      text, re.MULTILINE | re.DOTALL)
    if not match:
        raise ValueError(f"cannot locate {name} in {path}; update checker")
    return match.group(1)


def cases(body):
    return {value for match in CASE.finditer(body)
            for value in LITERAL.findall(match.group(1))
            if value and not value.startswith('-') and value != 'help'}


def if_args(body):
    return set(re.findall(r'\bargs\[0\]\s*==\s*"([^"]+)"', body)) - {'help', '-h', '--help'}


def verb_table(directory):
    # ryoni lists its verbs in one slice literal, each entry starting with the verb's name
    source = (ROOT / directory / "main.go").read_text(encoding="utf-8")
    literal = re.search(r'^\tverbs = \[\]verb\{\n(.*?)^\t}',
                        source, re.MULTILINE | re.DOTALL)
    if not literal:
        raise ValueError(f"cannot locate the verbs table in {directory}/main.go; update checker")
    names = set(re.findall(r'^\t\t\{"([^"]+)"\s*,', literal.group(1), re.MULTILINE))
    return names - {'help', '-h', '--help'}


def main():
    doc = DOC.read_text(encoding="utf-8")
    shell = function("ryoku/shell/ipc/daemon.go", "dispatch")
    shell_client = function("ryoku/shell/ipc/main.go", "main")
    shell_source = (ROOT / "ryoku/shell/ipc/daemon.go").read_text(encoding="utf-8")
    surface = re.search(r'var surfaceCommands = map\[string\]string\{\n(.*?)^}',
                        shell_source, re.MULTILINE | re.DOTALL)
    if not surface:
        raise ValueError("cannot locate surfaceCommands; update checker")
    surface_names = {name.split()[0] for name in
                     re.findall(r'^\s*"([^"]+)"\s*:', surface.group(1), re.MULTILINE)}
    groups = {
        "ryoku": cases(function("ryoku/cli/main.go", "main")),
        "ryoku-hub": cases(function("ryoku/hub/backend/main.go", "main")),
        "ryoku-host": cases(function("ryoku/cli/internal/host/command.go", "Execute")),
        "ryogami": cases(function("ryoku/shell/ryogami/daemon/main.go", "main")) | {"daemon"},
        "ryoni": verb_table("ryoku/oni/cmd/ryoni"),
        "ryoku-shell": cases(shell) | if_args(shell_client) | surface_names,
    }
    missing = []
    for executable, names in groups.items():
        if not names:
            raise ValueError(f"no commands found for {executable}; update checker")
        for name in sorted(names):
            if not re.search(r'(?<![\w-])' + re.escape(executable + ' ' + name)
                             + r'(?![\w-])', doc):
                missing.append(f"{executable} {name}")
    if missing:
        print("Missing from catalogue:\n" + "\n".join(missing), file=sys.stderr)
        return 1
    print("Documented top-level dispatcher names: " + ", ".join(
        f"{name}={len(values)}" for name, values in groups.items()))
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError) as exc:
        print(f"coverage check failed: {exc}", file=sys.stderr)
        sys.exit(2)
