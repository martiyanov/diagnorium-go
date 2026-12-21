# Diagnorium Go

Open-source Go core for Diagnorium — a local, read-only Windows diagnostics tool.

**Status: `0.3.0-go-preview` — public preview.** This is the active Diagnorium
collector: a CLI with no GUI yet. The site ships this Go build. This repository
is for people who want to inspect the engine, try the CLI, or contribute.

## What it does

The collector reads Windows data through WMI/Win32 and writes one JSON report.
It covers 15 modules: system, BIOS, OS, CPU, memory, GPU, volumes, storage health,
startup items, processes, events summary, display/network drivers, antivirus, ACPI
thermal zones and optional cleanup sizes.

- Windows 10/11 x64. Portable EXE; no installation, no PATH changes, no administrator rights.
- No network imports. The report is read locally and is not uploaded.
- The collector only writes the requested report file and its own temporary files.
- Every module runs in its own short-lived worker process with a Job Object limit,
  timeout and cancellation. Up to four workers run by default.
- The JSON uses schema 0.2 and opens in the web report at
  <https://diagnorium.ru/report/> (English: <https://diagnorium.com/en/report/>).

## Run without installation

1. Download `diagnorium-go-preview.exe` from
   <https://diagnorium.ru/download/diagnorium-go-preview.exe> or from
   [Releases](https://github.com/martiyanov/diagnorium-go/releases).
2. Double-click the EXE. It scans the PC, saves `diagnorium-go-preview.json` next
   to itself and opens the finished report in the browser. The report page is
   chosen by the Windows UI language: Russian or English.
3. If the browser did not open, go to the report page and choose the saved JSON.

The portable EXE puts the report JSON in the URL fragment (`#reportz=…`) so the
page can show it immediately. The fragment is not sent to the server, analytics is
not started on that pageview, and the address is cleaned after rendering.

For scripts, run only the scan (no browser):

```powershell
.\diagnorium-go-preview.exe quick -out diagnorium-report.json
```

Flags: `-force` (replace the output file), `-timeout 90s` (overall), `-workers 4`,
`-include-cleanup-sizes` (optional TEMP / update-cache measurement, bounded to
5000 files and 3 s per folder). By default cleanup sizes are not collected, so
`cleanup.sizes` is skipped and coverage is `good_with_gaps`. A skipped module does
not mean "checked and fine".

The ZIP (with README) remains an optional fallback:
<https://diagnorium.ru/download/diagnorium-go-preview.zip>.

## Build and test

Requires Go 1.27.

```bash
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/diagnorium-go-preview.exe ./cmd/diagnorium
```

The prototype still uses schema 0.2 because the 0.3 contract is not frozen.
The rules version written into the JSON is `0.2.1` (it was updated separately from
the JSON schema version).

## Known gaps before a final release

1. GUI/WebView2 shell, complaint selection, in-app progress and a Cancel button.
   Ctrl+C already uses the same context-cancel path as timeout.
2. Moving to schema 0.3 while still reading 0.2 files.
3. WMI is not suitable for per-second sampling: Performance Scan will use PDH.
4. A wider Windows hardware matrix.

## Safety, contributions and license

- [SECURITY.md](SECURITY.md) — how to report a vulnerability privately.
- [CONTRIBUTING.md](CONTRIBUTING.md) — scope, tests and pull-request rules.
- Licensed under [Apache-2.0](LICENSE). The license covers the code; it does not
  grant rights to the Diagnorium name or logo.
- Reading the code and building it yourself is encouraged. Open source is not a
  promise of absolute security.
