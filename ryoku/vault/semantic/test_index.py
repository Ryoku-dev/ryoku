import contextlib
import copy
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import struct
import tempfile
import sys
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location("semantic_index", Path(__file__).with_name("index.py"))
index = importlib.util.module_from_spec(spec)
spec.loader.exec_module(index)


def response():
    return {"embedding": {"model": index.MODEL, "values": [1.0] + [0.0] * 255}}


class IndexTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.wiki = self.root / "wiki"
        self.wiki.mkdir()
        self.output = self.root / "semantic-index.json"
        self.calls = self.root / "calls"
        self.result = self.root / "result"
        self.result.write_text(json.dumps(response()))
        command = self.root / "ryoku-hub"
        command.write_text(
            f"#!{sys.executable}\n"
            "import os, sys\n"
            "with open(os.environ['STUB_CALLS'], 'a') as f:\n"
            "    f.write(repr(sys.argv[1:]) + '\\t' + sys.stdin.read() + '\\n')\n"
            "sys.stdout.buffer.write(open(os.environ['STUB_RESULT'], 'rb').read())\n"
        )
        os.chmod(command, 0o755)
        env = mock.patch.dict(os.environ, {
            "PATH": str(self.root) + os.pathsep + os.environ.get("PATH", ""),
            "STUB_CALLS": str(self.calls), "STUB_RESULT": str(self.result),
        })
        env.start()
        self.addCleanup(env.stop)

    def test_chunks_boundaries_fences_and_long_words(self):
        text = "# Root\n\nIntro\n\n## Commands\n```sh\n# not a heading\nrun\n```\n\n" + "x" * 2600
        chunks = index.chunks("a.md", text.encode())
        self.assertEqual(chunks[0]["heading"], "Root")
        self.assertTrue(all(c["heading"] == "Root > Commands" for c in chunks[1:]))
        self.assertIn("# not a heading", chunks[1]["text"])
        self.assertTrue(all(0 < len(c["text"]) <= index.MAX_CHARS for c in chunks))
        self.assertEqual(sum(c["text"].count("x") for c in chunks), 2600)

    def test_long_table_and_list_rows_remain_source_substrings(self):
        source = "# Commands\r\n" + (
            "| `ryoku command` | " + "detailed description " * 35 + "|\r\n"
            "- `other command` " + "more explanation " * 35 + "\r\n"
        )
        name = "x" * 197 + ".md"
        pieces = index.chunks(name, source.encode())
        self.assertTrue(pieces)
        for piece in pieces:
            self.assertEqual(piece["heading"], "Commands")
            self.assertIn(piece["text"], source)
            self.assertLessEqual(len(piece["text"]), 350)
            self.assertLessEqual(len(piece["text"]) + len(name) + 50, 600)
        self.assertIn("`ryoku command`", pieces[0]["text"])
        self.assertTrue(any("`other command`" in piece["text"] for piece in pieces))

    def test_hash_recursive_regular_markdown(self):
        (self.wiki / "b.md").write_bytes(b"B")
        (self.wiki / "a.md").write_bytes(b"A")
        (self.wiki / "nested").mkdir()
        (self.wiki / "nested" / "hidden.md").write_text("nested")
        (self.wiki / "link.md").symlink_to(self.wiki / "a.md")
        actual = index.documents(self.wiki)[1]
        raw = b"".join(struct.pack(">Q", len(value)) + value for value in (b"a.md", b"A", b"b.md", b"B", b"nested/hidden.md", b"nested"))
        self.assertEqual(actual, hashlib.sha256(raw).hexdigest())

    def test_limits_reject_instead_of_truncating(self):
        oversized = self.wiki / "large.md"
        oversized.write_bytes(b"x" * (128 * 1024 + 1))
        with self.assertRaises(ValueError):
            index.documents(self.wiki)
        oversized.unlink()
        for i in range(129):
            (self.wiki / (str(i) + ".md")).touch()
        with self.assertRaises(ValueError):
            index.documents(self.wiki)

    def test_regenerate_and_offline_validation(self):
        (self.wiki / "a.md").write_text("# Title\n\nFirst paragraph\n\n## More\nSecond paragraph")
        index.regenerate(self.wiki, self.output)
        stored = json.loads(self.output.read_text())
        calls = [line.split("\t", 1) for line in self.calls.read_text().splitlines()]
        self.assertEqual([args for args, _ in calls], ["['oni', 'route']"] * len(stored["entries"]))
        self.assertEqual([json.loads(payload) for _, payload in calls], [
            {"text": e["heading"] + "\n\n" + e["text"], "purpose": "corpus"} for e in stored["entries"]
        ])
        source_hash, entries = index.source_entries(self.wiki)
        index.validate_index(stored, source_hash, entries)
        altered = copy.deepcopy(stored)
        altered["entries"][0]["text"] = "injected"
        with self.assertRaises(ValueError):
            index.validate_index(altered, source_hash, entries)
        (self.wiki / "a.md").write_text("# Changed")
        with self.assertRaisesRegex(ValueError, "stale"):
            index.validate_index(stored, *index.source_entries(self.wiki))

    def test_rejects_bad_responses_without_replacing_index(self):
        (self.wiki / "a.md").write_text("# One\nFirst")
        self.output.write_text("original")
        cases = [{}, {"embedding": {}}, {"embedding": {"model": "wrong", "values": [1.0] * 256}}]
        for vector in ([0.0] * 256, [float("nan")] * 256, [1.0], [True] * 256):
            cases.append({"embedding": {"model": index.MODEL, "values": vector}})
        for result in cases:
            with self.subTest(result=result):
                self.result.write_text(json.dumps(result))
                with self.assertRaises(ValueError):
                    index.regenerate(self.wiki, self.output)
                self.assertEqual(self.output.read_text(), "original")
        self.result.write_bytes(b"x" * (index.MAX_ROUTE_OUTPUT + 1))
        with self.assertRaises(ValueError):
            index.regenerate(self.wiki, self.output)
        self.assertEqual(self.output.read_text(), "original")

    def test_errors_do_not_echo_response_or_input(self):
        self.result.write_text("secret-value private input")
        with self.assertRaises(ValueError) as caught:
            index.embedding("private input")
        self.assertNotIn("secret-value", str(caught.exception))
        self.assertNotIn("private input", str(caught.exception))

    def test_manifest_exact_sorted_unique_and_cli(self):
        (self.wiki / "a.md").write_text("# A\nSame\n# B\nOther\n# A\nSame")
        _, entries = index.source_entries(self.wiki)
        expected = {"format": 1, "hashes": sorted({
            hashlib.sha256((entry["heading"] + "\n\n" + entry["text"]).encode()).hexdigest()
            for entry in entries
        })}
        self.assertEqual(index.manifest(entries), expected)
        output = io.StringIO()
        with mock.patch.object(index, "WIKI", self.wiki), mock.patch.object(sys, "argv", ["index.py", "manifest"]), contextlib.redirect_stdout(output):
            self.assertEqual(index.main(), 0)
        self.assertEqual(json.loads(output.getvalue()), expected)

    def test_source_change_does_not_replace_index(self):
        source = self.wiki / "a.md"
        source.write_text("# A\nOriginal")
        self.output.write_text("original")
        def change_source(_):
            source.write_text("# A\nChanged")
            return response()["embedding"]["values"]
        with mock.patch.object(index, "embedding", side_effect=change_source), self.assertRaises(ValueError):
            index.regenerate(self.wiki, self.output)
        self.assertEqual(self.output.read_text(), "original")


if __name__ == "__main__":
    unittest.main()
