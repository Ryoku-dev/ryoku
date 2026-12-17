#!/usr/bin/env python3
"""A failed VM install has to print the serial tail and name the full log.

install-vm.py's fail() used to print only its message, so a CI run that saw
BACKEND_EXIT nonzero left nothing to read. Runs without QEMU: pexpect is
stubbed when absent, and the child is a stand-in with a real log file.
"""
import contextlib
import importlib.util
import io
from pathlib import Path
import sys
import tempfile
import types
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "installation/tests/install-vm.py"


def load_install_vm():
    try:
        import pexpect  # noqa: F401
    except ImportError:
        stub = types.ModuleType("pexpect")
        stub.TIMEOUT = type("TIMEOUT", (Exception,), {})
        stub.EOF = type("EOF", (Exception,), {})
        sys.modules["pexpect"] = stub
    spec = importlib.util.spec_from_file_location("install_vm", SCRIPT)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class FakeChild:
    def __init__(self, logfile):
        self.logfile = logfile
        self.closed = False

    def close(self, force=False):
        self.closed = True


class SerialTailOnFailure(unittest.TestCase):
    def test_fail_prints_last_lines_and_log_path(self):
        install_vm = load_install_vm()
        with tempfile.TemporaryDirectory(prefix="install-vm-tail-") as work:
            log = Path(work) / "serial.log"
            child = FakeChild(open(log, "w"))
            for n in range(1, 301):
                child.logfile.write(f"serial line {n}\n")
            child.logfile.write("BACKEND_EXIT:1\n")
            err = io.StringIO()
            with contextlib.redirect_stderr(err), self.assertRaises(SystemExit) as done:
                install_vm.fail(child, "the installer did not reach @@RYOKU_DONE")
            out = err.getvalue()
        self.assertEqual(done.exception.code, 1)
        self.assertTrue(child.closed)
        self.assertIn("did not reach @@RYOKU_DONE", out)
        self.assertIn(f"full log: {log}", out)
        self.assertIn("BACKEND_EXIT:1", out)
        self.assertIn("serial line 300\n", out)
        self.assertIn("serial line 102\n", out)
        self.assertNotIn("serial line 101\n", out)


if __name__ == "__main__":
    unittest.main()
