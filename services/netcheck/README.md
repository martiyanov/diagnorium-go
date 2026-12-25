# Diagnorium netcheck endpoint

Собственный минимальный HTTPS-endpoint для опционального сетевого теста
Diagnorium (`diagnorium netcheck` / `--netcheck`). Развёрнут на нашем VPS за
nginx: `https://diagnorium.ru/netcheck/`.

- `GET /netcheck/down?bytes=N` — отдаёт N байт (1 байт…16 МиБ) из
  детерминированного несекретного паттерна; `Cache-Control: no-store`.
- `POST /netcheck/up` — принимает и **отбрасывает** тело до 4 МиБ, отвечает 204;
  тело не сохраняется и не логируется.
- `GET/HEAD /netcheck/ping` — 204.
- Сервис слушает только `127.0.0.1:8792`; наружу — только через nginx
  `/netcheck/` с `limit_req` 30 r/s burst 40 и `limit_conn` 4.
- Запуск: `systemctl enable --now diagnorium-netcheck`.
- Ключей/аккаунтов/сторонних API нет; Cloudflare measurement endpoints не
  используются (их анонимная доступность не гарантируется).
- IP-адреса клиентов видят обычные логи nginx; тела запросов не пишутся.
- Лимиты и время теста — в `internal/netcheck` (до ~32 МиБ download + 8 МиБ
  upload, общий тайм-аут 90 с). Это не DDoS-инструмент и не средство обхода
  ограничений: только явный запрос пользователя, один тест за раз.

Nginx-сниппет (оба server-блока diagnorium.ru/.com):

```nginx
location ^~ /netcheck/ {
    limit_req zone=diag_netcheck burst=40 nodelay;
    limit_conn diag_netcheck_conn 4;
    limit_req_status 429;
    limit_conn_status 429;
    client_max_body_size 4m;
    proxy_pass http://127.0.0.1:8792;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_buffering off;
    proxy_request_buffering off;
    proxy_read_timeout 30s;
    proxy_send_timeout 30s;
    add_header Cache-Control "no-store" always;
}
```
