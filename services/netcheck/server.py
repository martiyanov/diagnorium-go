#!/usr/bin/env python3
"""Minimal self-hosted endpoint for Diagnorium network test.

Only loopback: nginx proxies /netcheck/. GET /netcheck/down?bytes=N returns
deterministic non-secret bytes; POST /netcheck/up drains and discards a bounded
body; GET /netcheck/ping returns 204. Request bodies are never logged or saved.
"""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse, parse_qs
import os

BLOCK = (bytes(range(256)) * 4096)  # 1 MiB pattern; not random, not secret
MAX_DOWN = 16 * 1024 * 1024
MAX_UP = 4 * 1024 * 1024


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        return

    def _headers(self, status, length=None):
        self.send_response(status)
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        if length is not None:
            self.send_header("Content-Type", "application/octet-stream")
            self.send_header("Content-Length", str(length))
        self.end_headers()

    def do_GET(self):
        path = urlparse(self.path).path
        if path == "/netcheck/ping":
            self._headers(204)
            return
        if path == "/netcheck/down":
            try:
                n = int(parse_qs(urlparse(self.path).query).get("bytes", [str(8 << 20)])[0])
            except Exception:
                n = 8 << 20
            n = max(1, min(n, MAX_DOWN))
            self._headers(200, n)
            sent = 0
            while sent < n:
                chunk = BLOCK[:min(len(BLOCK), n - sent)]
                try:
                    self.wfile.write(chunk)
                    self.wfile.flush()
                except (BrokenPipeError, ConnectionResetError, OSError):
                    return
                sent += len(chunk)
            return
        self._headers(404)

    def do_HEAD(self):
        path = urlparse(self.path).path
        if path == "/netcheck/ping":
            self._headers(204)
            return
        if path == "/netcheck/down":
            try:
                n = int(parse_qs(urlparse(self.path).query).get("bytes", [str(8 << 20)])[0])
            except Exception:
                n = 8 << 20
            n = max(1, min(n, MAX_DOWN))
            self._headers(200, n)
            return
        self._headers(404)

    def do_POST(self):
        if urlparse(self.path).path != "/netcheck/up":
            self._headers(404)
            return
        try:
            remaining = int(self.headers.get("Content-Length", "0"))
        except Exception:
            remaining = 0
        if remaining < 0 or remaining > MAX_UP:
            self._headers(413)
            return
        try:
            while remaining > 0:
                chunk = self.rfile.read(min(65536, remaining))
                if not chunk:
                    break
                remaining -= len(chunk)
        except (ConnectionResetError, OSError):
            return
        self._headers(204)


if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", 8792), Handler).serve_forever()
