# Diagnorium Go

Open-source Go core for Diagnorium — a local, read-only Windows diagnostics tool.

**Status: `1.8.0` — public release (30.12.2026).**
This release adds the battery check (`battery.health`) and the local cleaned
"second opinion" summary for an external AI (TXT preview, copy/save, link to
Google AI Mode opened only by the user; nothing is sent automatically and no AI
API is used). The GUI build (WebView2 window when available, native Walk
fallback; progress, cancel, standalone HTML/JSON reports, next-step links) is
built from `cmd/diagnorium-gui`. The CLI remains in `cmd/diagnorium` for
scripts. This repository is for people who want to inspect the engine, try the
CLI or the GUI, or contribute.

## What it does

The collector reads Windows data through WMI/Win32 and writes one JSON report.
It covers 16 modules: system, BIOS, OS, CPU, memory, GPU, volumes, storage health,
startup items, processes, events summary, display/network drivers, antivirus, ACPI
thermal zones, battery health (`battery.health`) and optional cleanup sizes. On a
desktop or VM without a battery the module is `ok` and the section says
`present:false`; when Windows cannot tell whether a battery exists (for example,
the power-status call failed and WMI returned nothing), the section says
`present:false, data_unavailable:true` and the app shows "could not get battery
information" instead of "no battery". Runtime figures are estimates; the
new-battery figure is a calculation at the current load, not the manufacturer's
claimed battery life. The battery section is optional in schema 0.2 (see
`prototype/schema/diagnostic-report.schema.json`): old reports without it stay
valid. The GUI also builds a cleaned plain-text
summary for an external AI from an allowlist; it excludes computer/user names,
serial numbers, program/startup names, network addresses and personal file paths.

- Windows 10/11 x64. Portable EXE; no installation, no PATH changes, no administrator rights.
- No network imports. The report is read locally and is not uploaded.
- The collector only writes the requested report file and its own temporary files.
- Every module runs in its own short-lived worker process with a Job Object limit,
  timeout and cancellation. Up to four workers run by default.
- The JSON uses schema 0.2 and opens in the web report at
  <https://diagnorium.ru/report/> (English: <https://diagnorium.com/en/report/>).

## Run without installation

1. Download `Diagnorium.exe` from <https://diagnorium.ru/download/>
   (English: <https://diagnorium.com/en/download/>) or from
   [Releases](https://github.com/martiyanov/diagnorium-go/releases).
2. Double-click the EXE. It runs the quick scan, shows the result in the app and
   writes a short HTML report with a JSON sidecar to the user's local
   application data folder (`Diagnorium/Reports`).
3. The saved JSON can also be opened in the web report at
   <https://diagnorium.ru/report/>. Old links to `diagnorium-go-preview.exe` and
   `diagnorium-go-preview.zip` now redirect (301) to the download page.

The CLI's portable report flow puts the report JSON in the URL fragment
(`#reportz=…`) so the page can show it immediately. The fragment is not sent to
the server, analytics is not started on that pageview, and the address is cleaned
after rendering.

For scripts, run only the scan (no browser):

```powershell
go build -trimpath -o diagnorium.exe ./cmd/diagnorium
.\diagnorium.exe quick -out diagnorium-report.json
```

Flags: `-force` (replace the output file), `-timeout 90s` (overall), `-workers 4`,
`-include-cleanup-sizes` (optional TEMP / update-cache measurement, bounded to
5000 files and 3 s per folder). By default cleanup sizes are not collected, so
`cleanup.sizes` is skipped and coverage is `good_with_gaps`. A skipped module does
not mean "checked and fine".

The ZIP (with README and SHA-256 sums) remains an optional fallback on the
download page: <https://diagnorium.ru/download/>.

## GUI (23.12.2026)

`cmd/diagnorium-gui` is a pure-Go WebView2 window (`CGO_ENABLED=0`,
`-H=windowsgui`): no console, no localhost server and no installation. It runs
the same quick scan with progress and Cancel, then:

- writes a self-contained **`diagnorium-report-<timestamp>-*.html`** to the
  user's local application-data folder under `Diagnorium\Reports` (unique name;
  fallback to the temporary folder). The report has inline CSS, JS, analyzer,
  fonts and data, a CSP that blocks external resources, and needs no internet.
  The GUI saves a concise HTML report and a JSON copy next to it; site forms accept both. JSON remains the CLI format;
- opens the report in a **separate Diagnorium WebView2 window without any
  JavaScript-to-Go bindings** (or in the default browser / shows the folder).
  The dashboard itself never renders report content;
- shows next steps: **Open Windows Security** (`ms-settings:windowsdefender`)
  and official links to Microsoft Safety Scanner, Kaspersky Virus Removal
  Tool, Dr.Web CureIt! and ESET Online Scanner. The GUI does **not** download
  or run third-party scanners itself and does not accept their EULAs;
- if WebView2 Runtime is missing or WebView2 fails to initialise, a simple
  native `walk` window still lets the user start the scan, see progress, cancel,
  open the standalone HTML and open Windows Security (no runtime download; the
  diagnostic is never blocked). The WebView2 UI runs in a supervised child
  process so the library's `log.Fatal` paths cannot kill the whole app.

### Extended security scan (first slice, 23.12.2026)

After a quick scan the GUI offers a separate voluntary **«Расширенная проверка
безопасности»**: read-only inventory of Windows services, system drivers, root
certificates (`CurrentUser\Root`, `LocalMachine\Root`) and TCP/UDP endpoints
with process links. It writes a separate self-contained
`diagnorium-security-report-*.html` (CSP, no scripts, no network) and opens it
in the same isolated report window. It is **not an antivirus** and does not
assign a safe/infected verdict or a security score.

Not in this slice: file signatures, protection/firewall status, proxy settings,
tasks/extended autostart, WFP/NDIS filters and Performance Scan. The first
slice has unit tests and a Windows cross-build only; a real Windows run is
still required. The full plan is in
[`docs/SECURITY-SCAN-PLAN.md`](../docs/SECURITY-SCAN-PLAN.md).

The previous GUI plan and architecture are in
[`docs/GUI-PLAN.md`](../docs/GUI-PLAN.md).

Build the GUI:

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags="-s -w -H=windowsgui" -o dist/diagnorium-gui-preview.exe ./cmd/diagnorium-gui
```

It has only been cross-compiled and its HTML/JS was checked in Chrome on macOS;
it still needs the manual Windows 10/11 gate (WebView2 present/absent, worker
processes in a GUI-subsystem EXE, paths with Cyrillic/spaces, Windows Security
button, close/cancel, SmartScreen). The GUI is not on the website until that
gate and the ChatGPT review are done.

**Report assets:** `internal/reporthtml/assets/` is a copy of the browser
report. After changing `report/index.html`, `report.css`, `report.js`,
`analyzer.js`, the logo or fonts, run `node scripts/sync-go-report-assets.mjs`
from the repository root. `prototype/tests/test_go_report_assets.mjs` fails if
the copies drift.

## Build and test

Requires Go 1.27.

```bash
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/diagnorium-cli-win-x64.exe ./cmd/diagnorium
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/diagnorium-gui-preview.exe ./cmd/diagnorium-gui
```

The prototype still uses schema 0.2 because the 0.3 contract is not frozen.
The rules version written into the JSON is `0.2.1` (it was updated separately from
the JSON schema version).

## Known gaps before a final release

1. Manual Windows 10/11 verification of the GUI preview; publishing it on the
   site; complaint selection; English UI. Security Scan P0 (certificates,
   services, drivers, TCP/UDP, signatures) is the next feature.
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
