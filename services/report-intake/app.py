#!/usr/bin/env python3
"""Secure report intake for the online AI-audit form.

Listens on localhost behind nginx only. Stores submissions outside the web root
with private permissions and emails a notification (with the JSON attached) to
support@diagnorium.com through local Postfix.
"""
from __future__ import annotations

import hashlib
import json
import os
import re
import shutil
import smtplib
import sqlite3
import sys
import threading
import time
import uuid
from cgi import FieldStorage
from datetime import datetime, timezone
from email.message import EmailMessage
from email.utils import formatdate, make_msgid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from io import BytesIO
from pathlib import Path

HOST = '127.0.0.1'
PORT = int(os.environ.get('DIAGNORIUM_INTAKE_PORT', '8791'))
STORAGE = Path(os.environ.get('DIAGNORIUM_AUDIT_DIR', '/var/lib/diagnorium/audit-requests'))
MAX_FILE = 2 * 1024 * 1024
MAX_BODY = MAX_FILE + 1024 * 1024
MAX_MESSAGE = 500
MAX_EMAIL = 254
RETENTION_DAYS = 30
CONSENT_VERSION = '2026-12-22'
ALLOWED_ORIGINS = {'https://diagnorium.ru', 'https://diagnorium.com'}
ALLOWED_LANGS = {'ru', 'en', 'es', 'zh-cn', 'hi', 'ar', 'pt-br', 'de', 'ja'}
EMAIL_RE = re.compile(r'^[^@\s<>]+@[^@\s<>]+\.[^@\s<>]+$')

os.umask(0o077)
RATE_LOCK = threading.Lock()
RATE_DB_NAME = '.rate-limits.sqlite3'
RATE_SALT_NAME = '.rate-salt'
RATE_MIN_INTERVAL = 60
RATE_IP_HOURLY = 3
RATE_IP_DAILY = 6
RATE_GLOBAL_HOURLY = 20
RATE_GLOBAL_DAILY = 80


def iso_now() -> str:
    return datetime.now(timezone.utc).replace(microsecond=0).isoformat().replace('+00:00', 'Z')


def _number(value):
    """Return a finite number from a report field, never coerce strings."""
    return value if isinstance(value, (int, float)) and not isinstance(value, bool) else None


def _clean_text(value, limit=120) -> str:
    if not isinstance(value, str):
        return ''
    text = ' '.join(value.split())
    return text if len(text) <= limit else text[:limit - 1].rstrip() + '…'


def report_brief(raw: bytes) -> tuple[str, list[str]]:
    """A short, inert summary for the owner's notification email.

    The uploaded JSON is untrusted input. Read only a few scalar fields and
    never throw from this helper: the full JSON remains attached to the email.
    """
    try:
        report = json.loads(raw.decode('utf-8-sig'))
    except Exception:
        return '', []
    if not isinstance(report, dict):
        return '', []
    system = report.get('system') if isinstance(report.get('system'), dict) else {}
    os_info = report.get('os') if isinstance(report.get('os'), dict) else {}
    memory = report.get('memory') if isinstance(report.get('memory'), dict) else {}
    diagnostics = report.get('diagnostics') if isinstance(report.get('diagnostics'), dict) else {}
    manufacturer = _clean_text(system.get('manufacturer'), 60)
    model = _clean_text(system.get('model'), 80)
    computer = model if manufacturer and model.lower().startswith(manufacturer.lower()) else ' '.join(part for part in (manufacturer, model) if part).strip()
    lines = []
    if computer:
        lines.append(f'Компьютер: {computer}')
    caption = _clean_text(os_info.get('caption'), 120)
    build = _clean_text(os_info.get('build'), 20)
    if caption:
        lines.append(f'ОС: {caption}' + (f' (build {build})' if build else ''))
    total = _number(memory.get('total_mb'))
    available = _number(memory.get('available_mb'))
    load = _number(memory.get('load_percent'))
    if total is not None and total > 0:
        bits = [f'{total / 1024:.1f} ГБ всего']
        if available is not None:
            bits.append(f'{available:.0f} МБ свободно')
        if load is not None:
            bits.append(f'{load:.1f}% занято')
        lines.append('ОЗУ: ' + ', '.join(bits) + '.')
    volumes = report.get('volumes') if isinstance(report.get('volumes'), list) else []
    sys_drive = _clean_text(os_info.get('system_drive'), 4).upper()
    for volume in volumes[:16]:
        if not isinstance(volume, dict):
            continue
        letter = _clean_text(volume.get('drive_letter'), 4).upper()
        if sys_drive and letter == sys_drive:
            free_gb = _number(volume.get('free_gb'))
            free_percent = _number(volume.get('free_percent'))
            if free_gb is not None:
                lines.append(
                    f'Системный диск {letter} свободно {free_gb:.1f} ГБ'
                    + (f' ({free_percent:.1f}%)' if free_percent is not None else '') + '.'
                )
            break
    modules = diagnostics.get('module_results') if isinstance(diagnostics.get('module_results'), list) else []
    if modules:
        ok = sum(
            1 for item in modules
            if isinstance(item, dict) and item.get('ok') is True and item.get('status', 'ok') == 'ok'
        )
        lines.append(f'Проверки: {ok}/{len(modules)} завершены без ошибок.')
    if report.get('elevated') is False:
        lines.append('Права: без администратора.')
    return computer, lines


def cleanup_old() -> int:
    """Delete submissions older than RETENTION_DAYS days."""
    removed = 0
    cutoff = time.time() - RETENTION_DAYS * 86400
    try:
        entries = list(STORAGE.iterdir())
    except FileNotFoundError:
        return 0
    for entry in entries:
        try:
            if entry.is_dir() and entry.stat().st_mtime < cutoff:
                shutil.rmtree(entry)
                removed += 1
        except OSError as exc:
            print(f'cleanup failed for {entry.name}: {exc}', file=sys.stderr)
    return removed


def cleanup_loop() -> None:
    while True:
        cleanup_old()
        retry_pending_notifications()
        time.sleep(6 * 3600)


def retry_pending_notifications() -> None:
    """Retry reports whose owner notification or sender confirmation was not accepted.

    This is deliberately simple and at-least-once: a crash between SMTP accept
    and the meta update can cause a duplicate. Missing email delivery is worse.
    """
    try:
        entries = list(STORAGE.iterdir())
    except FileNotFoundError:
        return
    for entry in entries:
        if not entry.is_dir():
            continue
        meta_path = entry / 'meta.json'
        report_path = entry / 'report.json'
        try:
            meta = json.loads(meta_path.read_text(encoding='utf-8'))
            raw = report_path.read_bytes()
        except Exception:
            continue
        if not isinstance(meta, dict) or not isinstance(meta.get('id'), str):
            continue
        sid = meta['id']
        digest = hashlib.sha256(raw).hexdigest()
        changed = False
        if meta.get('notified') is not True:
            if notify(sid, meta.get('reply_email') or '', meta.get('message') or '', raw, digest):
                meta['notified'] = True
                changed = True
        if meta.get('reply_email') and meta.get('confirmation_sent') is not True:
            if notify_submitter(sid, meta['reply_email'], meta.get('locale') or '', raw, digest):
                meta['confirmation_sent'] = True
                changed = True
        if changed:
            try:
                meta_path.write_text(json.dumps(meta, ensure_ascii=False, indent=2), encoding='utf-8')
                os.chmod(meta_path, 0o600)
            except OSError as exc:
                print(f'meta update failed for {sid}: {exc}', file=sys.stderr)


def _rate_salt() -> bytes:
    path = STORAGE / RATE_SALT_NAME
    try:
        salt = path.read_bytes()
    except FileNotFoundError:
        salt = os.urandom(32)
        try:
            fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        except FileExistsError:
            return path.read_bytes()
        with os.fdopen(fd, 'wb') as handle:
            handle.write(salt)
    if len(salt) < 16:
        raise RuntimeError('rate-limit salt is too short')
    return salt


def _rate_ip_hash(ip: str) -> str:
    return hashlib.blake2b(ip.encode('utf-8', 'replace'), key=_rate_salt(), digest_size=16).hexdigest()


def _rate_connect() -> sqlite3.Connection:
    conn = sqlite3.connect(str(STORAGE / RATE_DB_NAME), timeout=5)
    conn.execute('PRAGMA busy_timeout=5000')
    conn.execute(
        'CREATE TABLE IF NOT EXISTS rate_events ('
        'id INTEGER PRIMARY KEY AUTOINCREMENT, ts INTEGER NOT NULL, ip_hash TEXT NOT NULL)'
    )
    conn.execute('CREATE INDEX IF NOT EXISTS idx_rate_ts ON rate_events(ts)')
    conn.execute('CREATE INDEX IF NOT EXISTS idx_rate_ip_ts ON rate_events(ip_hash, ts)')
    conn.commit()
    return conn


def init_rate_store() -> None:
    """Create the private rate-limit DB/salt early so a broken state fails loud."""
    with RATE_LOCK:
        _rate_salt()
        _rate_connect().close()


def rate_reserve(ip: str) -> tuple[bool, int, str]:
    """Atomically reserve one submission slot for this hashed IP.

    Returns (allowed, retry_after_seconds, reason). Counts are persistent
    across restarts. IP addresses themselves are never stored, only a
    keyed hash for the sliding-window limiter.
    """
    now = int(time.time())
    with RATE_LOCK:
        try:
            ip_hash = _rate_ip_hash(ip)
            conn = _rate_connect()
            try:
                conn.execute('BEGIN IMMEDIATE')
                conn.execute('DELETE FROM rate_events WHERE ts < ?', (now - 86400,))
                checks = [
                    ('cooldown', 'ip_hash = ?', (ip_hash,), RATE_MIN_INTERVAL, 1),
                    ('ip_hour', 'ip_hash = ?', (ip_hash,), 3600, RATE_IP_HOURLY),
                    ('ip_day', 'ip_hash = ?', (ip_hash,), 86400, RATE_IP_DAILY),
                    ('global_hour', '1 = 1', (), 3600, RATE_GLOBAL_HOURLY),
                    ('global_day', '1 = 1', (), 86400, RATE_GLOBAL_DAILY),
                ]
                reason = ''
                wait = 0
                for name, where, params, window, limit in checks:
                    row = conn.execute(
                        f'SELECT COUNT(*), MIN(ts) FROM rate_events WHERE {where} AND ts > ?',
                        (*params, now - window),
                    ).fetchone()
                    count, oldest = row
                    if count >= limit:
                        reason = reason or name
                        wait = max(wait, int(oldest) + window - now)
                if reason:
                    conn.rollback()
                    return False, max(1, wait), reason
                conn.execute('INSERT INTO rate_events(ts, ip_hash) VALUES (?, ?)', (now, ip_hash))
                conn.commit()
                return True, 0, ''
            except Exception:
                conn.rollback()
                raise
            finally:
                conn.close()
        except Exception as exc:
            print(f'rate store error: {exc}', file=sys.stderr)
            return False, 60, 'rate_store_error'


def find_duplicate(digest: str, email: str) -> dict | None:
    """Return an existing request for this report+email, if it is still retained."""
    wanted = email.strip().lower()
    if not wanted:
        return None
    try:
        entries = list(STORAGE.iterdir())
    except OSError:
        return None
    for entry in entries:
        if not entry.is_dir():
            continue
        try:
            meta = json.loads((entry / 'meta.json').read_text(encoding='utf-8'))
        except (OSError, ValueError):
            continue
        if not isinstance(meta, dict) or meta.get('report_sha256') != digest:
            continue
        if str(meta.get('reply_email') or '').strip().lower() == wanted and isinstance(meta.get('id'), str):
            return meta
    return None


def notify(submission_id: str, email: str, message: str, raw: bytes, digest: str) -> bool:
    computer, brief = report_brief(raw)
    body = '\n'.join([
        f'New Diagnorium report submission: {submission_id}',
        f'Received: {iso_now()}',
        f'Reply email: {email or "(not provided)"}',
        f'Comment: {message or "(none)"}',
        f'Report size: {len(raw)} bytes',
        f'SHA-256: {digest}',
        f'Stored on VDS: /var/lib/diagnorium/audit-requests/{submission_id}/report.json',
        '',
        '=== Кратко из отчёта ===',
        *brief,
        '',
        'The JSON report is attached. It may contain app names, devices and paths.',
    ])
    msg = EmailMessage()
    msg['From'] = 'Diagnorium form <support@diagnorium.com>'
    msg['To'] = 'support@diagnorium.com'
    msg['Subject'] = f'[Diagnorium] Report request {submission_id}' + (f' — {computer}' if computer else '')
    msg['Date'] = formatdate(localtime=True)
    msg['Message-ID'] = make_msgid(domain='diagnorium.com')
    if email:
        msg['Reply-To'] = email
    msg['X-Diagnorium-Request-ID'] = submission_id
    msg.set_content(body)
    msg.add_attachment(raw, maintype='application', subtype='json', filename='diagnorium-report.json')
    try:
        with smtplib.SMTP('127.0.0.1', 25, timeout=20) as smtp:
            smtp.send_message(msg)
        return True
    except Exception as exc:  # keep the uploaded report even if mail is temporarily down
        print(f'notify failed for {submission_id}: {exc}', file=sys.stderr)
        return False


def notify_submitter(submission_id: str, email: str, lang: str, raw: bytes, digest: str) -> bool:
    """Send the submitter a receipt and a copy of their JSON report."""
    russian = lang == 'ru'
    if russian:
        subject = f'[Diagnorium] Отчёт получен — {submission_id}'
        body = '\n'.join([
            'Здравствуйте!',
            '',
            f'Ваш отчёт Diagnorium получен. Номер заявки: {submission_id}.',
            'Копия вашего JSON-отчёта приложена к письму: diagnorium-report.json.',
            '',
            'Что дальше:',
            '- Ответ придёт на этот адрес.',
            '- Отчёт и контактные данные хранятся на сервере до 30 дней, затем удаляются.',
            '- Если вы не отправляли этот отчёт, просто удалите письмо.',
            '',
            'Проверить отчёт локально: https://diagnorium.ru/report/',
            'Это автоматическое подтверждение; чтобы связаться с поддержкой, ответьте на письмо.',
            '',
            '--',
            'Diagnorium · support@diagnorium.com',
        ])
    else:
        subject = f'[Diagnorium] Report received — {submission_id}'
        body = '\n'.join([
            'Hello,',
            '',
            f'Your Diagnorium report was received. Request ID: {submission_id}.',
            'A copy of your JSON report is attached: diagnorium-report.json.',
            '',
            'What happens next:',
            '- A reply will be sent to this address.',
            '- The report and contact details are stored on the server for up to 30 days, then deleted.',
            '- If you did not send this report, just delete this email.',
            '',
            'View the report locally: https://diagnorium.com/en/report/',
            'This is an automated confirmation; reply to this message to contact support.',
            '',
            '--',
            'Diagnorium · support@diagnorium.com',
        ])
    msg = EmailMessage()
    msg['From'] = 'Diagnorium <support@diagnorium.com>'
    msg['To'] = email
    msg['Reply-To'] = 'support@diagnorium.com'
    msg['Subject'] = subject
    msg['Date'] = formatdate(localtime=True)
    msg['Message-ID'] = make_msgid(domain='diagnorium.com')
    msg['Auto-Submitted'] = 'auto-replied'
    msg['X-Diagnorium-Request-ID'] = submission_id
    msg['X-Diagnorium-Kind'] = 'submission-receipt'
    msg.set_content(body)
    msg.add_attachment(raw, maintype='application', subtype='json', filename='diagnorium-report.json')
    try:
        with smtplib.SMTP('127.0.0.1', 25, timeout=20) as smtp:
            smtp.send_message(msg)
        return True
    except Exception as exc:
        print(f'submitter receipt failed for {submission_id}: {exc}', file=sys.stderr)
        return False


class Handler(BaseHTTPRequestHandler):
    server_version = 'DiagnoriumIntake/1'

    def log_message(self, fmt, *args):
        sys.stderr.write('%s - %s\n' % (self.address_string(), fmt % args))

    def send_json(self, status: int, payload: dict, extra_headers: dict | None = None) -> None:
        body = json.dumps(payload, ensure_ascii=False).encode('utf-8')
        self.send_response(status)
        self.send_header('Content-Type', 'application/json; charset=utf-8')
        self.send_header('Content-Length', str(len(body)))
        self.send_header('Cache-Control', 'no-store')
        self.send_header('X-Content-Type-Options', 'nosniff')
        for name, value in (extra_headers or {}).items():
            self.send_header(name, str(value))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == '/api/report-request/health':
            self.send_json(200, {'ok': True})
        else:
            self.send_json(404, {'ok': False, 'error': 'not_found'})

    def do_POST(self):
        if self.path.split('?', 1)[0] != '/api/report-request':
            self.send_json(404, {'ok': False, 'error': 'not_found'})
            return

        origin = self.headers.get('Origin')
        if origin and origin.rstrip('/') not in ALLOWED_ORIGINS:
            self.send_json(403, {'ok': False, 'error': 'origin'})
            return

        try:
            length = int(self.headers.get('Content-Length', '0'))
        except ValueError:
            self.send_json(400, {'ok': False, 'error': 'content_length'})
            return
        if length <= 0:
            self.send_json(400, {'ok': False, 'error': 'empty'})
            return
        if length > MAX_BODY:
            self.send_json(413, {'ok': False, 'error': 'too_large'})
            return

        ctype = self.headers.get('Content-Type', '')
        if not ctype.startswith('multipart/form-data'):
            self.send_json(415, {'ok': False, 'error': 'content_type'})
            return

        ip = self.headers.get('X-Real-IP', self.client_address[0])

        try:
            body = self.rfile.read(length)
            if len(body) != length:
                raise ValueError('short body')
            form = FieldStorage(
                fp=BytesIO(body),
                environ={'REQUEST_METHOD': 'POST', 'CONTENT_TYPE': ctype, 'CONTENT_LENGTH': str(length)},
                keep_blank_values=True,
            )

            def scalar(name: str) -> str:
                field = form[name] if name in form else None
                if field is None:
                    return ''
                if isinstance(field, list) or getattr(field, 'filename', None):
                    raise ValueError('scalar field has file')
                return str(field.value or '').strip()

            if scalar('website'):
                # Honeypot: pretend success, store nothing.
                self.send_json(200, {'ok': True, 'id': ''})
                return

            file_field = form['report'] if 'report' in form else None
            if file_field is None or isinstance(file_field, list) or not getattr(file_field, 'file', None):
                raise ValueError('report file is missing')
            filename = (getattr(file_field, 'filename', '') or 'diagnorium-report.json')
            filename = Path(filename).name[:200]
            if not filename.lower().endswith('.json'):
                raise ValueError('report must be .json')

            raw = file_field.file.read(MAX_FILE + 1)
            if len(raw) > MAX_FILE:
                self.send_json(413, {'ok': False, 'error': 'too_large'})
                return
            if not raw:
                raise ValueError('empty report')

            report = json.loads(raw.decode('utf-8-sig'))
            if not isinstance(report, dict) or 'schema_version' not in report or 'diagnostics' not in report:
                raise ValueError('not a Diagnorium report')

            email = scalar('email')
            message = scalar('message')
            lang = scalar('lang')
            if scalar('consent') != 'yes':
                raise ValueError('consent is required')
            if scalar('personal_consent') != 'yes':
                raise ValueError('personal-data consent is required')
            if not email:
                raise ValueError('email is required')
            if len(email) > MAX_EMAIL or not EMAIL_RE.fullmatch(email):
                raise ValueError('invalid email')
            if len(message) > MAX_MESSAGE:
                raise ValueError('message too long')
            if lang not in ALLOWED_LANGS:
                lang = ''

            digest = hashlib.sha256(raw).hexdigest()
            duplicate = find_duplicate(digest, email)
            if duplicate:
                duplicate_id = duplicate['id']
                duplicate_path = STORAGE / duplicate_id / 'meta.json'
                if duplicate.get('notified') is not True:
                    duplicate['notified'] = notify(duplicate_id, email, message, raw, digest)
                if duplicate.get('confirmation_sent') is not True:
                    duplicate['confirmation_sent'] = notify_submitter(duplicate_id, email, lang, raw, digest)
                try:
                    duplicate_path.write_text(json.dumps(duplicate, ensure_ascii=False, indent=2), encoding='utf-8')
                    os.chmod(duplicate_path, 0o600)
                except OSError as exc:
                    print(f'duplicate meta update failed for {duplicate_id}: {exc}', file=sys.stderr)
                self.send_json(200, {
                    'ok': True,
                    'id': duplicate_id,
                    'confirmation_sent': duplicate.get('confirmation_sent') is True,
                    'duplicate': True,
                })
                print(f'duplicate submission {duplicate_id} from {ip}', file=sys.stderr)
                return

            allowed, retry_after, reason = rate_reserve(ip)
            if not allowed:
                if reason == 'rate_store_error':
                    self.send_json(503, {'ok': False, 'error': 'rate_store_unavailable'}, {'Retry-After': '60'})
                else:
                    self.send_json(
                        429,
                        {'ok': False, 'error': 'rate_limited', 'retry_after': retry_after},
                        {'Retry-After': str(retry_after)},
                    )
                print(f'submission throttled ({reason}) retry_after={retry_after}', file=sys.stderr)
                return

            submission_id = uuid.uuid4().hex
            target = STORAGE / submission_id
            STORAGE.mkdir(parents=True, exist_ok=True, mode=0o700)
            target.mkdir(mode=0o700)
            (target / 'report.json').write_bytes(raw)
            os.chmod(target / 'report.json', 0o600)

            received_at = iso_now()
            meta = {
                'id': submission_id,
                'received_at': received_at,
                'consent_at': received_at,
                'consent_version': CONSENT_VERSION,
                'locale': lang or None,
                'reply_email': email or None,
                'message': message or None,
                'original_filename': filename,
                'report_bytes': len(raw),
                'report_sha256': digest,
            }
            (target / 'meta.json').write_text(json.dumps(meta, ensure_ascii=False, indent=2), encoding='utf-8')
            os.chmod(target / 'meta.json', 0o600)

            notified = notify(submission_id, email, message, raw, digest)
            meta['notified'] = notified
            confirmation_sent = notify_submitter(submission_id, email, lang, raw, digest) if email else False
            meta['confirmation_sent'] = confirmation_sent
            (target / 'meta.json').write_text(json.dumps(meta, ensure_ascii=False, indent=2), encoding='utf-8')
            os.chmod(target / 'meta.json', 0o600)

            self.send_json(200, {'ok': True, 'id': submission_id, 'confirmation_sent': confirmation_sent, 'duplicate': False})
        except (ValueError, json.JSONDecodeError, UnicodeDecodeError) as exc:
            self.send_json(400, {'ok': False, 'error': 'invalid_request'})
            print(f'bad submission from {ip}: {exc}', file=sys.stderr)
        except Exception as exc:
            self.send_json(500, {'ok': False, 'error': 'server_error'})
            print(f'intake error: {exc}', file=sys.stderr)


def main() -> None:
    STORAGE.mkdir(parents=True, exist_ok=True, mode=0o700)
    init_rate_store()
    cleanup_old()
    retry_pending_notifications()
    threading.Thread(target=cleanup_loop, daemon=True).start()
    server = ThreadingHTTPServer((HOST, PORT), Handler)
    server.daemon_threads = True
    print(f'Diagnorium report intake listening on {HOST}:{PORT}; storage={STORAGE}', flush=True)
    server.serve_forever()


if __name__ == '__main__':
    main()
