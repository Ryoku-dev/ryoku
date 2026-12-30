#!/usr/bin/env python3
import contextlib
import hashlib
import http.server
import importlib.machinery
import importlib.util
import io
from pathlib import Path
import socket
import ssl
import tempfile
import threading
import unittest
import urllib.error
from unittest.mock import patch

helper = Path(__file__).resolve().parents[2] / 'fedora/system/extras/ryoku-install-extra'
loader = importlib.machinery.SourceFileLoader('extra', str(helper))
spec = importlib.util.spec_from_loader('extra', loader)
extra = importlib.util.module_from_spec(spec)
loader.exec_module(extra)


class GoodResponse:
    def __init__(self, body):
        self.body = body

    def read(self, cap):
        return self.body

    def __enter__(self):
        return self

    def __exit__(self, *args):
        return False


class Extras(unittest.TestCase):
    def test_failed_update_preserves_file_and_retry_works(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            target = root / 'share/fonts/MaterialSymbolsRounded.ttf'
            target.parent.mkdir(parents=True)
            target.write_bytes(b'\x00\x01\x00\x00old font')
            with patch.object(extra, 'download', side_effect=ValueError('truncated')):
                with self.assertRaises(ValueError):
                    extra.install('material-symbols', root)
            self.assertEqual(target.read_bytes(), b'\x00\x01\x00\x00old font')
            receipt = root / 'state/ryoku/extras/material-symbols.json'
            self.assertFalse(receipt.exists())
            updated = b'\x00\x01\x00\x00new font'
            with patch.object(extra, 'download', return_value=updated):
                extra.install('material-symbols', root)
            self.assertEqual(target.read_bytes(), updated)
            with patch.object(extra, 'download', side_effect=AssertionError('should use receipt')):
                extra.install('material-symbols', root)

    def test_bad_content_does_not_become_skip_marker(self):
        with tempfile.TemporaryDirectory() as directory:
            with patch.object(extra, 'download', return_value=b'<html>failure</html>'):
                with self.assertRaises(ValueError):
                    extra.install('material-symbols', Path(directory))
            self.assertFalse((Path(directory) / 'share/fonts/MaterialSymbolsRounded.ttf').exists())

    def test_every_material_symbols_cut_installs_as_its_own_font(self):
        font = b'\x00\x01\x00\x00cut'
        for name, filename in (('material-symbols', 'MaterialSymbolsRounded.ttf'),
                               ('material-symbols-sharp', 'MaterialSymbolsSharp.ttf'),
                               ('material-symbols-outlined', 'MaterialSymbolsOutlined.ttf')):
            self.assertIn(name, extra.FONTS)
            with tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                with patch.object(extra, 'download', return_value=font):
                    extra.install(name, root)
                self.assertEqual((root / 'share/fonts' / filename).read_bytes(), font)

    def test_cursor_aliases_remain_links(self):
        import io
        import tarfile
        blob = io.BytesIO()
        with tarfile.open(fileobj=blob, mode='w:xz') as archive:
            regular = tarfile.TarInfo('Bibata-Modern-Ice/cursors/left_ptr')
            regular.size = 6
            archive.addfile(regular, io.BytesIO(b'cursor'))
            alias = tarfile.TarInfo('Bibata-Modern-Ice/cursors/arrow')
            alias.type = tarfile.SYMTYPE
            alias.linkname = 'left_ptr'
            archive.addfile(alias)
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            with patch.object(extra, 'download', return_value=blob.getvalue()):
                extra.install('bibata', root)
            alias_path = root / 'share/icons/Bibata-Modern-Ice/cursors/arrow'
            self.assertTrue(alias_path.is_symlink())
            self.assertEqual(alias_path.read_bytes(), b'cursor')


    def test_jetbrains_mono_nerd_fonts_extraction(self):
        import io, tarfile
        blob = io.BytesIO()
        with tarfile.open(fileobj=blob, mode='w:xz') as archive:
            font_data = b'\x00\x01\x00\x00mock font data'
            info = tarfile.TarInfo('JetBrainsMonoNerdFont-Regular.ttf')
            info.size = len(font_data)
            archive.addfile(info, io.BytesIO(font_data))
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            with patch.object(extra, 'download', return_value=blob.getvalue()):
                extra.install('jetbrains-mono-nerd-fonts', root)
            target = root / 'share/fonts/JetBrainsMonoNerdFont/JetBrainsMonoNerdFont-Regular.ttf'
            self.assertTrue(target.is_file())
            self.assertEqual(target.read_bytes(), font_data)

    def test_space_mono_nerd_fonts_extraction(self):
        import io, tarfile
        blob = io.BytesIO()
        with tarfile.open(fileobj=blob, mode='w:xz') as archive:
            font_data = b'\x00\x01\x00\x00mock font data'
            info = tarfile.TarInfo('SpaceMonoNerdFont-Regular.ttf')
            info.size = len(font_data)
            archive.addfile(info, io.BytesIO(font_data))
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            with patch.object(extra, 'download', return_value=blob.getvalue()):
                extra.install('space-mono-nerd-fonts', root)
            target = root / 'share/fonts/SpaceMonoNerdFont/SpaceMonoNerdFont-Regular.ttf'
            self.assertEqual(target.read_bytes(), font_data)

    def test_truncated_download_fails_checksum(self):
        import io
        with patch.object(extra.urllib.request, 'urlopen', return_value=io.BytesIO(b'partial')):
            with self.assertRaises(ValueError):
                extra.download('https://example.invalid', hashlib.sha256(b'complete').hexdigest())


class DownloadRetry(unittest.TestCase):
    good = b'\x00\x01\x00\x00font bytes'

    def serve(self, replies):
        class Handler(http.server.BaseHTTPRequestHandler):
            requests = 0

            def do_GET(self):
                reply = replies[min(type(self).requests, len(replies) - 1)]
                type(self).requests += 1
                if 'cut' in reply:
                    self.wfile.write(reply['cut'])
                    self.close_connection = True
                    return
                self.send_response(reply.get('status', 200))
                for name, value in reply.get('headers', ()):
                    self.send_header(name, value)
                self.end_headers()
                self.wfile.write(reply.get('body', b''))

            def log_message(self, *args):
                pass
        return Handler

    def download_against(self, replies, digest=None):
        handler = self.serve(replies)
        server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        url = 'http://127.0.0.1:%d/JetBrainsMono.tar.xz' % server.server_address[1]
        log = io.StringIO()
        try:
            with patch.object(extra, 'time', create=True) as slept, contextlib.redirect_stderr(log):
                try:
                    data = extra.download(url, digest or hashlib.sha256(self.good).hexdigest())
                    error = None
                except Exception as exc:
                    data, error = None, exc
        finally:
            server.shutdown()
            server.server_close()
        waits = [call.args[0] for call in slept.sleep.call_args_list]
        return data, error, waits, handler.requests, log.getvalue()

    def test_503_then_payload_succeeds_on_second_ask(self):
        data, error, waits, asks, log = self.download_against([{'status': 503}, {'body': self.good}])
        self.assertIsNone(error)
        self.assertEqual(data, self.good)
        self.assertEqual(asks, 2)
        self.assertEqual(waits, [2])
        self.assertIn('JetBrainsMono.tar.xz', log)
        self.assertIn('503', log)

    def test_cut_off_mid_answer_asks_again(self):
        cut = b'HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nxxxxx\r\n'
        data, error, waits, asks, log = self.download_against([{'cut': cut}, {'body': self.good}])
        self.assertIsNone(error)
        self.assertEqual(data, self.good)
        self.assertEqual(asks, 2)
        self.assertEqual(waits, [2])

    def test_answer_shorter_than_its_content_length_asks_again(self):
        cut = b'HTTP/1.1 200 OK\r\nContent-Length: 1000\r\n\r\nxxxxx'
        data, error, waits, asks, log = self.download_against([{'cut': cut}, {'body': self.good}])
        self.assertIsNone(error)
        self.assertEqual(data, self.good)
        self.assertEqual(asks, 2)
        self.assertEqual(waits, [2])

    def test_unresolvable_name_is_asked_once_more(self):
        failure = urllib.error.URLError(socket.gaierror(-2, 'Name or service not known'))
        with patch.object(extra.urllib.request, 'urlopen', side_effect=failure) as opened, \
                patch.object(extra, 'time', create=True) as slept, \
                contextlib.redirect_stderr(io.StringIO()):
            with self.assertRaises(urllib.error.URLError):
                extra.fetch_bytes('https://nowhere.invalid/font.tar.xz')
        self.assertEqual(opened.call_count, 2)
        self.assertEqual([c.args[0] for c in slept.sleep.call_args_list], [2])

    def test_still_503_after_five_asks_fails_with_503(self):
        data, error, waits, asks, log = self.download_against([{'status': 503}])
        self.assertIsInstance(error, urllib.error.HTTPError)
        self.assertEqual(error.code, 503)
        self.assertEqual(asks, 5)
        self.assertEqual(waits, [2, 4, 8, 16])

    def test_404_is_not_asked_again(self):
        data, error, waits, asks, log = self.download_against([{'status': 404}])
        self.assertIsInstance(error, urllib.error.HTTPError)
        self.assertEqual(error.code, 404)
        self.assertEqual(asks, 1)
        self.assertEqual(waits, [])

    def test_wrong_checksum_is_not_asked_again(self):
        digest = hashlib.sha256(self.good).hexdigest()
        data, error, waits, asks, log = self.download_against([{'body': b'other bytes'}], digest)
        self.assertIsInstance(error, ValueError)
        self.assertEqual(asks, 1)
        self.assertEqual(waits, [])

    def test_retry_after_seconds_is_honoured(self):
        replies = [{'status': 429, 'headers': [('Retry-After', '7')]}, {'body': self.good}]
        data, error, waits, asks, log = self.download_against(replies)
        self.assertIsNone(error)
        self.assertEqual(waits, [7])

    def test_retry_after_capped_at_sixty(self):
        replies = [{'status': 503, 'headers': [('Retry-After', '9999')]}, {'body': self.good}]
        data, error, waits, asks, log = self.download_against(replies)
        self.assertIsNone(error)
        self.assertEqual(waits, [60])

    def test_retry_after_date_falls_back_to_the_normal_wait(self):
        replies = [{'status': 503, 'headers': [('Retry-After', 'Wed, 21 Oct 2015 07:28:00 GMT')]},
                   {'body': self.good}]
        data, error, waits, asks, log = self.download_against(replies)
        self.assertIsNone(error)
        self.assertEqual(waits, [2])

    def test_no_route_is_asked_again(self):
        failure = OSError(113, 'No route to host')
        with patch.object(extra.urllib.request, 'urlopen',
                          side_effect=[failure, GoodResponse(self.good)]) as opened, \
                patch.object(extra, 'time', create=True) as slept, \
                contextlib.redirect_stderr(io.StringIO()):
            data = extra.fetch_bytes('https://example.invalid/font.tar.xz')
        self.assertEqual(data, self.good)
        self.assertEqual(opened.call_count, 2)
        self.assertEqual([c.args[0] for c in slept.sleep.call_args_list], [2])

    def test_ssl_error_while_reading_asks_again(self):
        class HalfRead:
            def __init__(self):
                self.n = 0

            def read(self, cap):
                self.n += 1
                if self.n == 1:
                    raise ssl.SSLError('unexpected handshake while reading')
                return DownloadRetry.good

            def __enter__(self):
                return self

            def __exit__(self, *args):
                return False

        with patch.object(extra.urllib.request, 'urlopen',
                          return_value=HalfRead()) as opened, \
                patch.object(extra, 'time', create=True) as slept, \
                contextlib.redirect_stderr(io.StringIO()):
            data = extra.fetch_bytes('https://example.invalid/font.tar.xz')
        self.assertEqual(data, self.good)
        self.assertEqual(opened.call_count, 2)
        self.assertEqual([c.args[0] for c in slept.sleep.call_args_list], [2])

    def test_bad_certificate_wrapped_is_asked_once(self):
        cert = ssl.SSLCertVerificationError(1, 'certificate verify failed')
        failure = urllib.error.URLError(cert)
        with patch.object(extra.urllib.request, 'urlopen', side_effect=failure) as opened, \
                patch.object(extra, 'time', create=True) as slept, \
                contextlib.redirect_stderr(io.StringIO()):
            with self.assertRaises(urllib.error.URLError):
                extra.fetch_bytes('https://example.invalid/font.tar.xz')
        self.assertEqual(opened.call_count, 1)
        self.assertEqual(slept.sleep.call_args_list, [])

    def test_bad_certificate_raw_is_asked_once(self):
        # this one is an OSError too
        failure = ssl.SSLCertVerificationError(1, 'certificate verify failed')
        with patch.object(extra.urllib.request, 'urlopen', side_effect=failure) as opened, \
                patch.object(extra, 'time', create=True) as slept, \
                contextlib.redirect_stderr(io.StringIO()):
            with self.assertRaises(ssl.SSLCertVerificationError):
                extra.fetch_bytes('https://example.invalid/font.tar.xz')
        self.assertEqual(opened.call_count, 1)
        self.assertEqual(slept.sleep.call_args_list, [])


if __name__ == '__main__':
    unittest.main()
