#!/usr/bin/env python3
"""Smoke/regression tests for services/report-intake/app.py (no real mail)."""
from __future__ import annotations

import importlib.util
import hashlib
import json
import os
import sqlite3
import stat
import tempfile
import threading
import time
import urllib.error
import urllib.request
from email.generator import _make_boundary
from http.server import ThreadingHTTPServer
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
APP_PATH = ROOT / 'services' / 'report-intake' / 'app.py'
DEMO = (ROOT / 'landing' / 'diagnorium' / 'demo.json').read_bytes()

spec = importlib.util.spec_from_file_location('report_intake', APP_PATH)
app = importlib.util.module_from_spec(spec)
spec.loader.exec_module(app)

real_notify = app.notify
real_notify_submitter = app.notify_submitter
notified = []
confirmations = []
app.notify = lambda sid, email, message, raw, digest: notified.append((sid, email, message, raw, digest)) or True
app.notify_submitter = lambda sid, email, lang, raw, digest: confirmations.append((sid, email, lang, raw, digest)) or True


class FakeSMTP:
    sent = []

    def __init__(self, *args, **kwargs):
        pass

    def __enter__(self):
        return self

    def __exit__(self, *args):
        return False

    def send_message(self, message):
        FakeSMTP.sent.append(message)


def multipart(fields, files=()):
    boundary = _make_boundary()
    body = bytearray()
    for name, value in fields.items():
        body += f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"\r\n\r\n{value}\r\n'.encode()
    for name, filename, content, ctype in files:
        body += f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"; filename="{filename}"\r\nContent-Type: {ctype}\r\n\r\n'.encode()
        body += content + b'\r\n'
    body += f'--{boundary}--\r\n'.encode()
    return bytes(body), f'multipart/form-data; boundary={boundary}'


def request(port, method, path, body=None, ctype=None, headers=None):
    h = {'Origin': 'https://diagnorium.ru', 'X-Real-IP': '198.51.100.10'}
    if ctype:
        h['Content-Type'] = ctype
    if headers:
        h.update(headers)
    req = urllib.request.Request(f'http://127.0.0.1:{port}{path}', data=body, headers=h, method=method)
    try:
        with urllib.request.urlopen(req, timeout=20) as res:
            return res.status, json.loads(res.read()), dict(res.headers)
    except urllib.error.HTTPError as exc:
        return exc.code, json.loads(exc.read()), dict(exc.headers)


def fields(consent=True, website='', email='tester@example.com', personal_consent=True):
    return {'lang': 'ru', 'email': email, 'message': 'test', 'consent': 'yes' if consent else '', 'personal_consent': 'yes' if personal_consent else '', 'website': website}


def report_body(email='tester@example.com'):
    return multipart(fields(email=email), [('report', 'r.json', DEMO, 'application/json')])


def rate_conn():
    return sqlite3.connect(str(app.STORAGE / app.RATE_DB_NAME))


def shift_ip(ip, seconds):
    with rate_conn() as conn:
        conn.execute('UPDATE rate_events SET ts = ts - ? WHERE ip_hash = ?', (seconds, app._rate_ip_hash(ip)))
    # sqlite3.Connection.__exit__ commits only on normal exit


def clear_events():
    with rate_conn() as conn:
        conn.execute('DELETE FROM rate_events')


def main():
    # Exercise the real email builders through a fake local SMTP server.
    original_smtp = app.smtplib.SMTP
    app.smtplib.SMTP = FakeSMTP
    try:
        FakeSMTP.sent.clear()
        digest = hashlib.sha256(DEMO).hexdigest()
        assert real_notify('mail-test', 'tester@example.com', 'test comment', DEMO, digest) is True
        assert real_notify_submitter('mail-test', 'tester@example.com', 'ru', DEMO, digest) is True
        owner_message, sender_message = FakeSMTP.sent
        assert '[Diagnorium] Report request mail-test' in owner_message['Subject']
        assert 'HP Pavilion' in owner_message['Subject']
        assert 'HP HP' not in owner_message['Subject']
        owner_body = owner_message.get_body().get_content()
        assert 'HP Pavilion' in owner_body
        assert 'Системный диск C: свободно' in owner_body
        assert 'C::' not in owner_body
        assert 'Кратко из отчёта' in owner_body
        assert 'ОЗУ:' in owner_body
        assert 'tester@example.com' == owner_message['Reply-To']
        assert sender_message['To'] == 'tester@example.com'
        assert 'Отчёт получен' in sender_message['Subject']
        assert sender_message['Auto-Submitted'] == 'auto-replied'
        assert sender_message['Reply-To'] == 'support@diagnorium.com'
        assert 'Ваш отчёт Diagnorium получен' in sender_message.get_body().get_content()
        for message in (owner_message, sender_message):
            attachments = list(message.iter_attachments())
            assert len(attachments) == 1
            assert attachments[0].get_filename() == 'diagnorium-report.json'
            assert attachments[0].get_payload(decode=True) == DEMO
    finally:
        app.smtplib.SMTP = original_smtp

    with tempfile.TemporaryDirectory() as td:
        app.STORAGE = Path(td) / 'audit-requests'
        app.STORAGE.mkdir(mode=0o700)
        app.init_rate_store()
        assert stat.S_IMODE((app.STORAGE / app.RATE_SALT_NAME).stat().st_mode) == 0o600
        server = ThreadingHTTPServer(('127.0.0.1', 0), app.Handler)
        server.daemon_threads = True
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        port = server.server_port
        try:
            status, data, _ = request(port, 'GET', '/api/report-request/health')
            assert status == 200 and data == {'ok': True}

            body, ctype = multipart(fields(), [('report', 'diagnorium-report.json', DEMO, 'application/json')])
            status, data, _ = request(port, 'POST', '/api/report-request', body, ctype)
            assert status == 200 and data['ok'] and data['id'], data
            sid = data['id']
            d = app.STORAGE / sid
            assert (d / 'report.json').read_bytes() == DEMO
            assert (d / 'meta.json').exists()
            assert stat.S_IMODE((d / 'report.json').stat().st_mode) == 0o600
            assert stat.S_IMODE(d.stat().st_mode) == 0o700
            meta = json.loads((d / 'meta.json').read_text())
            assert meta['reply_email'] == 'tester@example.com' and meta['notified'] is True
            assert meta.get('consent_version') == app.CONSENT_VERSION, meta
            assert meta.get('consent_at'), 'consent timestamp is missing'
            assert data.get('confirmation_sent') is True
            assert meta.get('confirmation_sent') is True
            assert notified and notified[-1][0] == sid
            assert confirmations and confirmations[-1][0] == sid
            assert confirmations[-1][1] == 'tester@example.com' and confirmations[-1][2] == 'ru'
            assert confirmations[-1][3] == DEMO
            computer, brief = app.report_brief(DEMO)
            assert computer == 'HP Pavilion Laptop 15-ck0xx'
            assert any('ОЗУ:' in line for line in brief)
            assert any('Проверки:' in line for line in brief)

            # The same report+email is idempotent: a repeat returns the same request, without more mail.
            before_notified, before_confirmations = len(notified), len(confirmations)
            body, ctype = multipart(fields(), [('report', 'diagnorium-report.json', DEMO, 'application/json')])
            status, duplicate, _ = request(port, 'POST', '/api/report-request', body, ctype)
            assert status == 200 and duplicate['duplicate'] is True and duplicate['id'] == sid, duplicate
            assert len(notified) == before_notified and len(confirmations) == before_confirmations

            # Email is mandatory for a review request, and personal-data consent is separate.
            body, ctype = multipart(fields(email=''), [('report', 'r.json', DEMO, 'application/json')])
            assert request(port, 'POST', '/api/report-request', body, ctype, {'X-Real-IP': '198.51.100.26'})[0] == 400
            body, ctype = multipart(fields(personal_consent=False), [('report', 'r.json', DEMO, 'application/json')])
            assert request(port, 'POST', '/api/report-request', body, ctype, {'X-Real-IP': '198.51.100.27'})[0] == 400

            # A failed notification is retried; successful ones are not duplicated.
            retry_dir = app.STORAGE / 'retry-case'
            retry_dir.mkdir(mode=0o700)
            (retry_dir / 'report.json').write_bytes(DEMO)
            (retry_dir / 'meta.json').write_text(json.dumps({
                'id': 'retry-case', 'received_at': '2026-12-20T00:00:00Z', 'locale': 'en',
                'reply_email': 'retry@example.com', 'message': '', 'notified': False,
                'confirmation_sent': False,
            }), encoding='utf-8')
            before_notified, before_confirmations = len(notified), len(confirmations)
            app.retry_pending_notifications()
            retry_meta = json.loads((retry_dir / 'meta.json').read_text())
            assert retry_meta['notified'] is True and retry_meta['confirmation_sent'] is True
            assert len(notified) == before_notified + 1
            assert len(confirmations) == before_confirmations + 1
            app.retry_pending_notifications()
            assert len(notified) == before_notified + 1 and len(confirmations) == before_confirmations + 1

            # Only a keyed hash of the IP is persisted, never the raw address.
            assert b'198.51.100.10' not in (app.STORAGE / app.RATE_DB_NAME).read_bytes()
            loaded = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(loaded)
            loaded.STORAGE = app.STORAGE
            allowed, retry, reason = loaded.rate_reserve('198.51.100.10')
            assert not allowed and reason == 'cooldown' and retry > 0

            body, ctype = multipart(fields(consent=False), [('report', 'r.json', DEMO, 'application/json')])
            assert request(port, 'POST', '/api/report-request', body, ctype, {'X-Real-IP': '198.51.100.11'})[0] == 400

            body, ctype = multipart(fields(), [('report', 'r.json', b'{not json', 'application/json')])
            assert request(port, 'POST', '/api/report-request', body, ctype, {'X-Real-IP': '198.51.100.12'})[0] == 400

            body, ctype = multipart(fields(), [('report', 'r.json', b'{"x":1}', 'application/json')])
            assert request(port, 'POST', '/api/report-request', body, ctype, {'X-Real-IP': '198.51.100.13'})[0] == 400

            body, ctype = multipart(fields(), [('report', 'r.json', b'x' * (app.MAX_FILE + 1), 'application/json')])
            assert request(port, 'POST', '/api/report-request', body, ctype, {'X-Real-IP': '198.51.100.14'})[0] == 413

            body, ctype = multipart(fields(), [('report', 'r.json', DEMO, 'application/json')])
            assert request(port, 'POST', '/api/report-request', body, ctype, {'Origin': 'https://evil.example'})[0] == 403

            before = len(list(app.STORAGE.iterdir()))
            body, ctype = multipart(fields(website='spam'), [('report', 'r.json', DEMO, 'application/json')])
            assert request(port, 'POST', '/api/report-request', body, ctype, {'X-Real-IP': '198.51.100.15'})[0] == 200
            assert len(list(app.STORAGE.iterdir())) == before

            # Cooldown then per-IP hourly cap (the shift simulates elapsed minutes).
            ip = '198.51.100.16'
            body_a, ctype_a = report_body('rate16a@example.com')
            body_b, ctype_b = report_body('rate16b@example.com')
            body_c, ctype_c = report_body('rate16c@example.com')
            body_d, ctype_d = report_body('rate16d@example.com')
            body_e, ctype_e = report_body('rate16e@example.com')
            status, data, headers = request(port, 'POST', '/api/report-request', body_a, ctype_a, {'X-Real-IP': ip})
            assert status == 200, data
            status, data, headers = request(port, 'POST', '/api/report-request', body_b, ctype_b, {'X-Real-IP': ip})
            assert status == 429 and data['error'] == 'rate_limited' and int(headers['Retry-After']) > 0
            shift_ip(ip, 61)
            assert request(port, 'POST', '/api/report-request', body_c, ctype_c, {'X-Real-IP': ip})[0] == 200
            shift_ip(ip, 61)
            assert request(port, 'POST', '/api/report-request', body_d, ctype_d, {'X-Real-IP': ip})[0] == 200
            shift_ip(ip, 61)
            status, data, headers = request(port, 'POST', '/api/report-request', body_e, ctype_e, {'X-Real-IP': ip})
            assert status == 429 and data['error'] == 'rate_limited' and int(headers['Retry-After']) > 60
            allowed, retry, reason = app.rate_reserve(ip)
            assert not allowed and reason == 'ip_hour'

            # Daily per-IP cap. Five two-hour-old events plus one live submission = six.
            clear_events()
            ip = '198.51.100.21'
            key = app._rate_ip_hash(ip)
            now = int(time.time())
            with rate_conn() as conn:
                conn.executemany('INSERT INTO rate_events(ts, ip_hash) VALUES (?, ?)', [(now - 7200, key)] * 5)
            old_global_hourly, old_global_daily = app.RATE_GLOBAL_HOURLY, app.RATE_GLOBAL_DAILY
            app.RATE_GLOBAL_HOURLY = app.RATE_GLOBAL_DAILY = 1000
            body_day1, ctype_day1 = report_body('day1@example.com')
            body_day2, ctype_day2 = report_body('day2@example.com')
            assert request(port, 'POST', '/api/report-request', body_day1, ctype_day1, {'X-Real-IP': ip})[0] == 200
            status, data, headers = request(port, 'POST', '/api/report-request', body_day2, ctype_day2, {'X-Real-IP': ip})
            assert status == 429 and int(headers['Retry-After']) > 3600
            shift_ip(ip, 61)  # clear cooldown, keep the daily count
            allowed, retry, reason = app.rate_reserve(ip)
            assert not allowed and reason == 'ip_day'
            app.RATE_GLOBAL_HOURLY, app.RATE_GLOBAL_DAILY = old_global_hourly, old_global_daily

            # Global hourly cap with distinct IPs.
            clear_events()
            old = app.RATE_GLOBAL_HOURLY
            app.RATE_GLOBAL_HOURLY = 1
            body_ga, ctype_ga = report_body('globala@example.com')
            body_gb, ctype_gb = report_body('globalb@example.com')
            assert request(port, 'POST', '/api/report-request', body_ga, ctype_ga, {'X-Real-IP': '198.51.100.22'})[0] == 200
            status, data, headers = request(port, 'POST', '/api/report-request', body_gb, ctype_gb, {'X-Real-IP': '198.51.100.23'})
            assert status == 429 and int(headers['Retry-After']) > 0
            allowed, retry, reason = app.rate_reserve('198.51.100.24')
            assert not allowed and reason == 'global_hour'
            app.RATE_GLOBAL_HOURLY = old

            original_connect = app._rate_connect
            app._rate_connect = lambda: (_ for _ in ()).throw(sqlite3.OperationalError('test'))
            try:
                body_err, ctype_err = report_body('rateerr@example.com')
                status, data, headers = request(port, 'POST', '/api/report-request', body_err, ctype_err, {'X-Real-IP': '198.51.100.25'})
                assert status == 503 and data['error'] == 'rate_store_unavailable' and headers['Retry-After'] == '60'
            finally:
                app._rate_connect = original_connect

            old = next(d for d in app.STORAGE.iterdir() if d.is_dir())
            os.utime(old, (time.time() - 31 * 86400, time.time() - 31 * 86400))
            assert app.cleanup_old() >= 1 and not old.exists()
        finally:
            server.shutdown()
            server.server_close()
    print('Report intake API regression: OK')


if __name__ == '__main__':
    main()
