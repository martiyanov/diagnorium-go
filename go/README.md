# Diagnorium Go

Go 1.27 module for Diagnorium — a local, read-only Windows diagnostics tool. The
public entry point with repository structure, verification and build steps is
[`../README.md`](../README.md).

## Packages

- `cmd/diagnorium` — CLI: 15 quick modules, JSON report, optional browser opening
  via a `#reportz=` URL fragment.
- `cmd/diagnorium-gui` — Windows GUI: WebView2 window plus a native `walk`
  fallback, progress, cancel, standalone HTML report, separate security scan.
- `internal/wincollect`, `internal/quickrun`, `internal/scheduler` — collector
  and worker orchestration.
- `internal/reportmodel`, `internal/reporthtml`, `internal/concisehtml` — report
  model and local HTML generation.
- `internal/securityscan` — read-only services, drivers, root certificates and
  TCP/UDP inventory (not an antivirus).
- `third_party/go-webview2` — vendored fork; its license is next to the code.

## Build and test

```bash
cd go
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags='-s -w -H=windowsgui' -o dist/diagnorium-gui-preview.exe ./cmd/diagnorium-gui
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -o dist/diagnorium-go-preview.exe ./cmd/diagnorium
```

The GUI uses the bundled manifest (`cmd/diagnorium-gui/rsrc_windows_*.syso`);
rebuild those with `rsrc` if the manifest changes. `go test ./...` runs on
macOS/Linux; a real Windows 10/11 run is a separate manual gate. The quick scan
accepts `-timeout 90s`, `-force`, `-workers` and optional `-include-cleanup-sizes`.

Analyzer rules version is `0.2.1`; the JSON schema is still `0.2`. Do not put
real report data into tests or issues. Licensed under Apache-2.0; the name and
logo are not licensed (see `../LICENSE`, `../NOTICE`).
