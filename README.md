# Diagnorium Go

Open-source Go core for Diagnorium — a local, read-only Windows diagnostics tool.

**Status: `0.3.0-go-preview` — work in progress, not a replacement release.** The
current public site build is still the PowerShell-based 0.2. This repository is for
people who want to inspect the new engine, try the CLI, or contribute.

## What it does

The collector reads Windows data through WMI/Win32 and writes one JSON report.
It covers 15 modules: system, BIOS, OS, CPU, memory, GPU, volumes, storage health,
startup items, processes, events summary, display/network drivers, antivirus, ACPI
thermal zones and optional cleanup sizes.

- Windows 10/11 x64, no installer.
- No network imports; the report is saved locally and is not uploaded.
- It only writes the requested report file and its own temporary files. It does not
  install software or change settings.
- The JSON uses the existing 0.2 schema and opens in the local web report at
  <https://diagnorium.ru/report/> (English: <https://diagnorium.com/en/report/>).
- Every module runs in its own short-lived worker process with a Job Object limit,
  timeout and cancellation. Up to four workers run by default.

## Try the preview

Download `diagnorium-go-preview.exe` from [Releases](../../releases). In `cmd.exe`:

```bat
diagnorium-go-preview.exe quick -out diagnorium-go-preview.json
```

Optional flags: `-force`, `-timeout 30s`, `-workers 4`, `-include-cleanup-sizes`.
Run the collector a second time only into a new file, or add `-force` to replace the
previous one. A skipped module does not mean "checked and fine".

## Build and test

Requires Go 1.27.

```bash
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/diagnorium-go-preview.exe ./cmd/diagnorium
```

The prototype still uses schema 0.2 because the 0.3 contract is not frozen.

## Known gaps before this can replace PowerShell

1. The interactive GUI/WebView2 shell, complaint selection, progress, cancel and
   portable EXE workflow.
2. Moving to schema 0.3 while still reading 0.2 files.
3. WMI is not suitable for per-second sampling: Performance Scan will use PDH.
4. The full Windows gate, including non-admin, no-network and cancellation runs.

## Safety, contributions and license

- [SECURITY.md](SECURITY.md) — how to report a vulnerability privately.
- [CONTRIBUTING.md](CONTRIBUTING.md) — scope, tests and pull-request rules.
- Licensed under [Apache-2.0](LICENSE). The license covers the code; it does not
  grant rights to the Diagnorium name or logo.
- Reading the code and building it yourself is encouraged. Open source is not a
  promise of absolute security.
