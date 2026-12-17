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

- Windows 10/11 x64. Portable EXE; optional one-command per-user install.
- No network imports; the report is saved locally and is not uploaded.
- The collector only writes the requested report file and its own temporary files.
  The optional install script adds the install directory to your user PATH.
- The JSON uses the existing 0.2 schema and opens in the local web report at
  <https://diagnorium.ru/report/> (English: <https://diagnorium.com/en/report/>).
- Every module runs in its own short-lived worker process with a Job Object limit,
  timeout and cancellation. Up to four workers run by default.

## Quick install and run

On Windows 10/11 x64, open PowerShell and run:

```powershell
irm https://diagnorium.com/install.ps1 | iex
```

The installer downloads the site ZIP, verifies its SHA-256 (the archive and the
extracted EXE), installs into `%LOCALAPPDATA%\Programs\Diagnorium`, adds a
`diagnorium` command to your user PATH, runs a quick scan and opens the report
page. The JSON report is saved to
`Documents\Diagnorium\diagnorium-report.json`. No administrator rights are needed.
The installer source is [install.ps1](install.ps1).

After installation:

```powershell
diagnorium quick -out diagnorium-report.json -force
```

To uninstall, delete `%LOCALAPPDATA%\Programs\Diagnorium` and remove that directory
from your user PATH.

Without installing, download `diagnorium-go-preview.exe` from
[Releases](../../releases) and run it in `cmd.exe`:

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

## Known gaps before a final release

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
