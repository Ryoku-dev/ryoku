#!/usr/bin/env python3
"""Build, verify, or prepare the allowlist for the shipped semantic index.

From the checkout root:
  python3 ryoku/vault/semantic/index.py manifest
  python3 ryoku/vault/semantic/index.py regenerate
  python3 ryoku/vault/semantic/index.py check
Manifest writes sorted unique corpus-text SHA-256 hashes as JSON to stdout.
Publish that manifest with the Ember service before regenerating. Regeneration
uses the linked Account via ryoku-hub and counts against its Oni allowance.
Check and manifest are offline.
The source hash covers regular wiki Markdown files, recursively, sorted by UTF-8
relative path bytes. Each path and content is preceded by its unsigned 64-bit
big-endian byte length. Symlinks are excluded.
"""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import re
import selectors
import stat
import struct
import subprocess
import sys
import tempfile
import time

VAULT = Path(__file__).resolve().parent.parent
WIKI = VAULT / "wiki"
INDEX = VAULT / "semantic-index.json"
MODEL = "ryoku-oni-v1"
DIMENSIONS = 256
MAX_CHARS = 350
ROUTE_TIMEOUT = 60
MAX_ROUTE_OUTPUT = 64 * 1024
HEADING = re.compile(r"^(#{1,6})\s+(.+?)\s*#*\s*$")
FENCE = re.compile(r"^\s*(`{3,}|~{3,})")


def documents(directory):
    files = []
    total = 0
    def fail_walk(error):
        raise error
    for root, dirs, names in os.walk(directory, followlinks=False, onerror=fail_walk):
        if len(dirs) + len(names) > 128:
            raise ValueError("wiki directory exceeds entry limit")
        dirs[:] = [name for name in dirs if not (Path(root) / name).is_symlink()]
        if len(Path(root).relative_to(directory).parts) > 4:
            raise ValueError("wiki exceeds directory depth limit")
        for name in names:
            path = Path(root) / name
            if not name.lower().endswith(".md") or not stat.S_ISREG(path.lstat().st_mode):
                continue
            if len(files) >= 128 or path.stat().st_size > 128 * 1024:
                raise ValueError("wiki exceeds file count or file size limit")
            data = path.read_bytes()
            total += len(data)
            if len(data) > 128 * 1024 or total > 1024 * 1024:
                raise ValueError("wiki exceeds file size or total size limit")
            relative = path.relative_to(directory).as_posix()
            if len(relative) > 200:
                raise ValueError("wiki source path exceeds length limit")
            files.append((relative, data))
    files.sort(key=lambda item: item[0].encode("utf-8"))
    digest = hashlib.sha256()
    for name, data in files:
        name_bytes = name.encode("utf-8")
        for value in (name_bytes, data):
            digest.update(struct.pack(">Q", len(value)))
            digest.update(value)
    return files, digest.hexdigest()


def chunks(name, content):
    """Split at headings and paragraph boundaries, including long single lines."""
    lines = content.decode("utf-8").splitlines(keepends=True)
    headings = []
    entries = []
    section = []
    fence_char = None
    fence_length = 0

    def emit():
        body = "".join(section).strip()
        if not body:
            section.clear()
            return
        heading = " > ".join(title for _, title in headings) or name
        # The heading is metadata rather than duplicated inside the bounded text.
        while body:
            if len(body) <= MAX_CHARS:
                piece, body = body, ""
            else:
                cut = body.rfind("\n\n", 0, MAX_CHARS + 1)
                if cut < MAX_CHARS // 3:
                    cut = body.rfind("\n", 0, MAX_CHARS + 1)
                if cut < MAX_CHARS // 3:
                    cut = body.rfind(" ", 0, MAX_CHARS + 1)
                if cut < MAX_CHARS // 3:
                    cut = MAX_CHARS
                piece, body = body[:cut].strip(), body[cut:].lstrip()
            if piece:
                entries.append({"source": name, "heading": heading, "text": piece})
        section.clear()

    for line in lines:
        fence = FENCE.match(line)
        if fence:
            marker = fence.group(1)
            if fence_char is None:
                fence_char, fence_length = marker[0], len(marker)
            elif marker[0] == fence_char and len(marker) >= fence_length:
                fence_char = None
            section.append(line)
            continue
        heading = HEADING.match(line) if fence_char is None else None
        if heading:
            emit()
            level = len(heading.group(1))
            headings[:] = [item for item in headings if item[0] < level]
            headings.append((level, heading.group(2)))
        else:
            section.append(line)
    emit()
    return entries


def source_entries(directory):
    files, source_hash = documents(directory)
    entries = []
    for name, data in files:
        entries.extend(chunks(name, data))
    return source_hash, entries


def valid_vector(vector):
    return (isinstance(vector, list) and len(vector) == DIMENSIONS
            and all(type(x) in (int, float) and math.isfinite(x) for x in vector)
            and any(x != 0 for x in vector))


def validate_index(index, source_hash, entries):
    if not isinstance(index, dict) or index.get("format") != 1 or index.get("model") != MODEL or index.get("dimensions") != DIMENSIONS:
        raise ValueError("invalid index format, model, or dimensions")
    if index.get("source_hash") != source_hash:
        raise ValueError("index is stale: wiki inputs changed")
    actual = index.get("entries")
    if not isinstance(actual, list) or len(actual) != len(entries):
        raise ValueError("index entries do not match wiki chunks")
    for expected, item in zip(entries, actual):
        if not isinstance(item, dict) or any(item.get(k) != v for k, v in expected.items()) or not valid_vector(item.get("vector")):
            raise ValueError("invalid index entry or vector")


def corpus_text(entry):
    return entry["heading"] + "\n\n" + entry["text"]


def manifest(entries):
    return {"format": 1, "hashes": sorted({
        hashlib.sha256(corpus_text(entry).encode("utf-8")).hexdigest()
        for entry in entries
    })}


def embedding(text):
    payload = json.dumps({"text": text, "purpose": "corpus"}, ensure_ascii=False).encode("utf-8")
    try:
        # File-backed stdin avoids pipe deadlocks even for unusually long headings.
        with tempfile.TemporaryFile() as input_file:
            input_file.write(payload)
            input_file.seek(0)
            with subprocess.Popen(
                ["ryoku-hub", "oni", "route"], stdin=input_file,
                stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
            ) as process:
                deadline = time.monotonic() + ROUTE_TIMEOUT
                output = bytearray()
                try:
                    with selectors.DefaultSelector() as selector:
                        selector.register(process.stdout, selectors.EVENT_READ)
                        while True:
                            remaining = deadline - time.monotonic()
                            if remaining <= 0 or not selector.select(remaining):
                                raise ValueError("embedding request timed out")
                            part = os.read(process.stdout.fileno(), min(8192, MAX_ROUTE_OUTPUT + 1 - len(output)))
                            if not part:
                                break
                            output.extend(part)
                            if len(output) > MAX_ROUTE_OUTPUT:
                                raise ValueError("embedding response exceeds size limit")
                    if process.wait(timeout=max(0, deadline - time.monotonic())) != 0:
                        raise ValueError("embedding request failed")
                finally:
                    if process.poll() is None:
                        process.kill()
                        process.wait()
        result = json.loads(output)
    except (OSError, UnicodeError, json.JSONDecodeError, subprocess.TimeoutExpired):
        # Never echo subprocess output, exception details, or corpus text.
        raise ValueError("embedding request failed or returned invalid JSON") from None
    if not isinstance(result, dict):
        raise ValueError("invalid embedding response")
    item = result.get("embedding")
    if not isinstance(item, dict) or item.get("model") != MODEL or not valid_vector(item.get("values")):
        raise ValueError("invalid embedding model or vector")
    return item["values"]


def regenerate(directory, index_path):
    source_hash, entries = source_entries(directory)
    if not entries:
        raise ValueError("no readable wiki content")
    for position, item in enumerate(entries, 1):
        item["vector"] = embedding(corpus_text(item))
        if position % 16 == 0 or position == len(entries):
            print(f"Indexed {position}/{len(entries)} passages", file=sys.stderr)
    index = {"format": 1, "model": MODEL, "dimensions": DIMENSIONS, "source_hash": source_hash, "entries": entries}
    # Refuse to publish vectors for a corpus changed while requests were in flight.
    current_hash, current_entries = source_entries(directory)
    validate_index(index, current_hash, current_entries)
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=index_path.parent, prefix=".semantic-index-", delete=False) as stream:
            temporary = stream.name
            json.dump(index, stream, ensure_ascii=False, allow_nan=False, separators=(",", ":"))
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())
        os.chmod(temporary, 0o644)
        os.replace(temporary, index_path)
        temporary = None
    finally:
        if temporary is not None:
            os.unlink(temporary)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("mode", choices=("regenerate", "check", "manifest"))
    args = parser.parse_args()
    try:
        if args.mode == "regenerate":
            regenerate(WIKI, INDEX)
        elif args.mode == "manifest":
            _, entries = source_entries(WIKI)
            print(json.dumps(manifest(entries), separators=(",", ":")))
            return 0
        else:
            source_hash, entries = source_entries(WIKI)
            with INDEX.open(encoding="utf-8") as stream:
                index = json.load(stream)
            validate_index(index, source_hash, entries)
    except (OSError, UnicodeError, ValueError) as exc:
        # File system errors may contain paths but never request headers or text.
        print(f"semantic index: {exc}", file=sys.stderr)
        return 1
    print("semantic index: " + ("regenerated" if args.mode == "regenerate" else "valid"))
    return 0


if __name__ == "__main__":
    sys.exit(main())
