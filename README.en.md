# Diagnorium

Open source for a local Windows diagnostics tool: a Go engine, GUI (WebView2 + native fallback), local HTML reports, website and tests.

**Status:** public release `1.5.4` (25.12.2026). The build is unsigned, so Windows SmartScreen warns about an unknown publisher; free SignPath Foundation code signing was applied for on 25.12.2026 — see [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md) and [verify your download](https://diagnorium.com/en/download/). This is expected, and **you do not have to click through the warning**. If you do not trust the unsigned EXE, do not run it: the source, tests, SHA-256 and build instructions are open here. Inside the app this is shown under Useful → Open source and verification.

- Website: <https://diagnorium.com/en/> · Russian: <https://diagnorium.ru/>
- Telegram channel: <https://t.me/diagnorium>
- Example report: <https://diagnorium.com/en/report/?demo=1>
- License: [Apache-2.0](LICENSE). The Diagnorium name and logo are not covered by the license.
- Verify your download and code signing: <https://diagnorium.com/en/download/> · [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md)

## What is new in 0.3.3 (24.12.2026)

- The program's HTML report can now be uploaded to the site: it embeds JSON and a `.json` sidecar is saved next to it. The viewer and form accept HTML and JSON; an old 0.3.0 HTML without data must be regenerated.
- Result screen buttons: Open folder and Save as… (HTML or JSON).
- At CPU ≥90% the report shows the top five programs by average load over 15 s.
- At 10+ startup entries there is a short guide for disabling unnecessary ones; Diagnorium never changes them itself.
- When SMART/temperature are unavailable, the report links to official HWiNFO and CrystalDiskInfo pages.
- A Bottlenecks section lists candidates from current data (CPU, memory, HDD/pagefile, startup) with confidence and an explicit list of missing measurements. No benchmarks, no upgrade promises.
- CLI sources include `diagnorium thermal` (mock profiles and HWiNFO CSV import with an HTML graph), `diagnorium stress`, and `diagnorium smart -from DiskInfo.txt` (CrystalDiskInfo). These commands are not part of the 0.3.3 GUI release yet.

## What is new in 0.5.1 (25.12.2026)

- **Experimental Diagnorium Watch** — slowdown episode recorder: Useful → Start Diagnorium Watch. Tray icon; “It is slow now” saves 60 s before and after into local JSON + HTML. No autostart, no automatic bottleneck diagnosis and no upgrade advice.
- Feedback links in the site footer and the app (email to support@diagnorium.com).
- All 0.3.3 features: HTML upload, Save as…, CPU top, startup guide, HWiNFO/CrystalDiskInfo links, bottlenecks section.
- Public CLI 0.4.0 includes `watch-probe`, `thermal`, `stress`, `smart`.

## Contents

- `go/` — Go 1.27: collector and checks (`internal/`), CLI (`cmd/diagnorium`), GUI (`cmd/diagnorium-gui`), vendored `go-webview2` and fonts with their licenses.
- `go/dist/diagnorium-gui-preview.exe` — built x64 GUI EXE; equals `landing/diagnorium/download/Diagnorium.exe`.
- `landing/diagnorium/` — website and local report viewer sources, 9 locales, `download/` with published EXE/ZIP/SHA-256, `archive/` — the old 0.2.
- `prototype/` — report schema, examples, regressions and PowerShell helpers.
- `services/report-intake/` — individual-review request intake (HTTPS form, mail, rate limit).
- `scripts/` — asset sync and `check.sh`.
- `docs/post-diagnorium*.md` — publication texts; `docs/SIGNING-PROCESS.md` — public signing process. Other internal notes are not part of this public snapshot.

## Verify and build

Requirements: Go 1.27+, Node.js 24+ (tested on 26), Python 3.9–3.12 for the intake test (Python 3.13+ removed `cgi`; `check.sh` picks a suitable interpreter if one is available). PowerShell 7 is optional for the PowerShell helpers. A real GUI/fallback run requires Windows 10/11 x64.

Run all available automated checks:

```bash
./scripts/check.sh
```

It runs 16 Node regressions, Go tests, the intake API regression, checks SHA-256 of published files, cross-builds the Windows x64 GUI and CLI, and runs PowerShell helpers when `pwsh` is found. The tests do not use the network for diagnostics; Go may download modules listed in `go.sum`.

Manual commands:

```bash
for f in prototype/tests/test_*.mjs; do node "$f"; done

cd go
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags='-s -w -H=windowsgui' -o dist/diagnorium-gui-preview.exe ./cmd/diagnorium-gui
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -o dist/diagnorium-go-preview.exe ./cmd/diagnorium

python3 prototype/tests/test_intake.py
```

Published hashes and sizes are in [`landing/diagnorium/download/SHA256SUMS.txt`](landing/diagnorium/download/SHA256SUMS.txt); verify: `cd landing/diagnorium/download && shasum -a 256 -c SHA256SUMS.txt`. SHA-256 only confirms that a file matches what was published; it is not a substitute for reading the code.

Checks on real Windows (WebView2, fallback, SmartScreen, DPI, screen reader, cancel/timeout) are a separate manual gate; automated tests on macOS/Linux do not replace it.

## What the app does

- **Diagnostics:** 15 modules — system, BIOS, OS, CPU, memory, GPU, volumes, storage health, startup items, processes, event logs, drivers, antivirus, ACPI sensors, cleanup sizes. The report is local and short: problems and what to do, then "Everything else is OK" and "What was not checked".
- **Services & network:** services, drivers, root certificates, TCP/UDP endpoints. Not an antivirus: file signatures, antivirus and firewall are not checked.
- **Useful:** official pages for antivirus scanners and remote help, plus an "Open source and verification" section.
- Diagnostics are read-only: no installs, no setting changes, no report upload. The only network activity is user-clicked external pages and an explicitly submitted individual-review request.

## Limitations

- Limited preview; the GUI and local report are currently in Russian (the site and report have an English version; the GUI is Russian for now).
- The build is unsigned and SmartScreen warns. Open code is not a promise of absolute security.
- WebView2 Runtime is not bundled. Without it the native fallback opens: keyboard, High Contrast and DPI are supported, but a screen reader does not announce it.
- Windows 10/11 x64; ARM64 and a broad hardware matrix are untested. The ACPI sensor is not the CPU core temperature; there is no stress test.
- Analyzer rules version — `0.2.1`; JSON schema — `0.2`.

## License and security

Code is [Apache-2.0](LICENSE), © 2026 Stepan Martyanov. See [NOTICE](NOTICE), [SECURITY.md](SECURITY.md) and [CONTRIBUTING.md](CONTRIBUTING.md). Do not publish real reports: they contain paths, computer names, services and IP addresses.
