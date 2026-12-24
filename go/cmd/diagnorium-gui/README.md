# Diagnorium GUI (Windows preview)

Native fallback (`walk`) требует application manifest с Common Controls v6.
Манифест лежит в `diagnorium.manifest`; встроенные версии —
`rsrc_windows_amd64.syso` и `rsrc_windows_arm64.syso`. Если меняете манифест,
пересоберите их:

```sh
GOBIN=/tmp/gobin go install github.com/akavel/rsrc@latest
cd go/cmd/diagnorium-gui
/tmp/gobin/rsrc -manifest diagnorium.manifest -o rsrc_windows_amd64.syso
/tmp/gobin/rsrc -arch arm64 -manifest diagnorium.manifest -o rsrc_windows_arm64.syso
```

Сборка x64:

```sh
cd go
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags='-s -w -H=windowsgui' -o dist/diagnorium-gui-preview.exe ./cmd/diagnorium-gui
```

Сборка ARM64 (для нативной Windows 11 ARM):

```sh
cd go
GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -trimpath \
  -ldflags='-s -w -H=windowsgui' -o dist/diagnorium-gui-preview-arm64.exe ./cmd/diagnorium-gui
```

`go-webview2` вендорен в `go/third_party/go-webview2`; его COM STA
инициализируется в `NewChromium()`, а не в `init()` пакета — иначе worker
процессы получают STA и WMI падает с `RPC_E_CHANGED_MODE`.

**WebView2 + HTML/CSS — основной GUI (с 23.12.2026).** Без аргументов
запускается `runSupervisor()`: он поднимает `--webview-ui` (WebView2), ждёт
handshake `uiReady()` (шрифты + кадр), а при отсутствии Runtime, отказе
установить его, ошибке child или тайм-ауте 25 с запускает native Walk fallback.
`--native` / `DIAGNORIUM_FORCE_NATIVE=1` — принудительно Walk. `--report-window`
— отдельный WebView2 без JS–Go bridge; `--worker`, `--security-run` — внутренние
режимы. `--smoke-quick` / `--smoke-security` — внутренние smoke-флаги для
Windows-гейта (вызывают тот же Go-метод, что и кнопка).

**WebView2 Runtime не встраивается в EXE** (это ~220 МБ в архиве / ~560 МБ на
диске). Если Runtime уже установлен — используется он; если нет — сразу
открывается native Walk fallback. Приложение само ничего не скачивает и не
устанавливает: кнопка «Открыть страницу WebView2 (Microsoft)» открывает
официальную страницу Microsoft в браузере. EXE остаётся ~8 МБ.
`DIAGNORIUM_NO_RUNTIME_INSTALL=1` скрывает эту кнопку (тесты/офлайн).

Вкладка «Полезное» содержит карточку «Открытый код и проверка»: исходники, сайт,
тесты и сборка — в публичном https://github.com/martiyanov/diagnorium-go
(Apache-2.0); SmartScreen для неподписанной сборки можно не проходить.

**Белое окно WebView2 (дефект 23.12.2026) исправлено:** `NavigateToString`
создаёт `data:text/html;charset=utf-8;base64,…`, который отменялся нашим же
navigation guard (разрешал только about:blank/about:srcdoc). Теперь разрешён
только этот data-html источник; внешние переходы по-прежнему отменяются.
`uiReady()` вызывается страницей только после fonts.ready и двух кадров;
готовность больше не пишется сразу после SetHtml.

Дизайн — `docs/GUI-REDESIGN-2026-12-23.md` (концепция ChatGPT «Протокол
исследования», 2 режима, состояния idle/running/result/error, Literata +
IBM Plex, палитра сайта). Шрифты — `fonts/` (WOFF2 + OFL).

## ARM64 и native fallback

`runSupervisor()` определяет Windows ARM64 через `IsWow64Process2`: x64-сборка
на ARM и ARM64-сборка идут в native fallback (WebView2 под Prism/UTM не
используется). Windows x64 использует WebView2 UI, если Runtime доступен;
иначе — native Walk fallback (Quick Scan + Security Scan; отчёты в браузере).
`DIAGNORIUM_FORCE_NATIVE=1` / `--native` — принудительный fallback.
