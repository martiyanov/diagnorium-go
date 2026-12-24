# Diagnorium secure report intake

Form backend for the optional individual report review request. It is intentionally small and
depends only on Python 3.10+ stdlib and the already-installed Postfix.

## Endpoint

- `POST /api/report-request` — nginx proxies to `127.0.0.1:8791`.
- `GET /api/report-request/health` — local health check.

The endpoint accepts `multipart/form-data` with:

- `report` — required `.json` file, max 2 MiB; it must parse as a JSON object
  with `schema_version` and `diagnostics`.
- `email` — required, validated reply address; an automatic receipt with a copy
  of the JSON is sent to it.
- `message` — optional short comment (max 500 characters).
- `consent` — required (`yes`): consent to sending the report itself.
- `personal_consent` — required (`yes`): consent to personal-data processing.
  The server rejects a request if either consent is missing.
- `lang` and `website` — hidden locale and honeypot. A filled honeypot gets a
  generic success response and nothing is stored.

Security controls: same-origin `Origin` check; persistent SQLite submission limiter
(per IP: 60 s cooldown, 3/hour, 6/day; global: 20/hour, 80/day); nginx flood limit
(10 requests/minute, burst 4, 2 concurrent connections per IP); body limit 2 MiB +
1 MiB multipart overhead and nginx `client_max_body_size 3m`; private storage outside
the web root; no public links to uploads; 700 directories and 600 files; no uploaded
filename in any path. A limited request returns HTTP 429 with `Retry-After`; the form
shows a localized "wait N seconds" message. If the limiter DB is unavailable, the
endpoint fails closed with 503 rather than accepting unlimited uploads.

The limiter stores only a 16-byte keyed hash of the IP for up to 24 hours. The
random salt is in `.rate-salt` (mode 600) and the SQLite DB is `.rate-limits.sqlite3`
inside the private storage directory. Raw IPs are not persisted and no IP is sent
to the notification email.

## Storage

`/var/lib/diagnorium/audit-requests/<uuid>/report.json` and `meta.json` (mode 600,
owned by `diagnorium-intake`). The service deletes request directories older than
30 days at startup and every six hours. Do not put this directory under
`/var/www` and do not serve it through nginx.

The same directory also contains `.rate-limits.sqlite3` and `.rate-salt` for the
persistent anti-spam limiter. These files are not part of any 30-day report and are
created automatically. The DB removes rate events older than 24 hours on the next
submission.

A notification with the report attached is sent through local Postfix to
`support@diagnorium.com`, which forwards to the owner's Gmail. The subject
includes the computer model when it is present; the body starts with a short
summary of OS, RAM and the system volume. `notify_submitter()` sends the required email a separate receipt with the request
ID and a copy of the JSON report.

`meta.json` records `notified` and `confirmation_sent`. If either SMTP step fails,
the report remains stored and the false flag is retried at startup and every six
hours by `retry_pending_notifications()`. Delivery is at-least-once: a crash
between SMTP acceptance and the meta write can duplicate a message.

Useful commands:

```bash
sudo ls -la /var/lib/diagnorium/audit-requests/
sudo journalctl -u diagnorium-report-intake -n 50 --no-pager
curl -fsS http://127.0.0.1:8791/api/report-request/health
```

## Deploy on the VDS

```bash
sudo useradd --system --user-group --home-dir /var/lib/diagnorium \
  --shell /usr/sbin/nologin diagnorium-intake
sudo install -d -o diagnorium-intake -g diagnorium-intake -m 700 \
  /var/lib/diagnorium/audit-requests /opt/diagnorium-intake
sudo install -m 755 -o root -g root app.py /opt/diagnorium-intake/app.py
sudo install -m 644 diagnorium-report-intake.service \
  /etc/systemd/system/diagnorium-report-intake.service
sudo systemctl daemon-reload
sudo systemctl enable --now diagnorium-report-intake
```

The nginx zone declarations (http context) go into e.g.
`/etc/nginx/conf.d/diagnorium-audit-limit.conf`:

```nginx
limit_req_zone $binary_remote_addr zone=diag_audit_ip:10m rate=10r/m;
limit_conn_zone $binary_remote_addr zone=diag_audit_conn:10m;
```

The nginx location (both vhosts) is:

```nginx
location ^~ /api/report-request {
    limit_req zone=diag_audit_ip burst=4 nodelay;
    limit_conn diag_audit_conn 2;
    limit_req_status 429;
    limit_conn_status 429;
    client_max_body_size 3m;
    proxy_pass http://127.0.0.1:8791;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_read_timeout 30s;
}
```

Local test with the demo report:

```bash
curl -sS http://127.0.0.1:8791/api/report-request \
  -F report=@landing/diagnorium/demo.json \
  -F email=you@example.com -F message=test -F lang=ru
```

The response includes `confirmation_sent` (true only when the sender receipt was
accepted by SMTP). The form shows the confirmation-specific success text only for
`true`; without an email or after a mail failure it shows the ordinary success
message.
