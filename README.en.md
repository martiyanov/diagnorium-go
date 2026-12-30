# Diagnorium

> **Public release 1.8.0 — published 30.12.2026** at
> https://diagnorium.com/en/ and https://diagnorium.ru/. A WebView2 +
> native-fallback GUI, short reports, security check and Useful tab. **1.8.0
> adds the Battery check** (16th quick check: capacity, retention vs design and
> wear, charge, cycles, power and three runtime estimates; no tile on a desktop
> or VM without a battery; a separate “Could not get battery information” state;
> the new-battery figure is not the manufacturer’s claimed battery life) and
> **“Get a second opinion”** (a local cleaned TXT summary from an allowlist with
> preview, copy/save and a link to Google AI Mode; nothing is sent automatically
> and no AI API is used). Report schema stays 0.2 with an optional `battery`
> field. **1.7.3 brings human-readable errors** with “Details” and “Try again”, a **“Key point”**
> block above the result tiles, “What it means” hints and a “What to do →” jump to
> the matching next step, cleaner empty states in Capture a slowdown and a more
> specific language-restart instruction; diagnostics and schema 0.2 are unchanged.
> **1.7.2 removed the redundant “Terms in plain words” section** from the result
> screen and the short HTML report; the “What to do next” section stays. **1.7.1 is a rebuild of 1.7.0** with no functional
> changes: 1.7.0 received a Microsoft Defender false positive
> (Trojan:Win32/Wacatac.C!ml) on Windows 11 with updated signatures; Windows 10
> reported the same file clean. 1.7.0 is revoked in the update manifest. **1.7.0 “Updates and clarity”** adds a manual update check under More → About
> Diagnorium (only on a button press; no automatic or background checks and no
> automatic download, installation or launch), a clear HWiNFO step before
> choosing a CSV log and the guide “How to record an HWiNFO CSV log and check
> cooling”. The report schema stays 0.2. The build
> is unsigned (SmartScreen warns) and the built-in fallback does not expose
> screen-reader names; both limitations are stated on the download pages.
> Store was deferred; the SignPath Foundation application (submitted 25.12.2026)
> was declined on 26.12.2026 because the project does not yet have enough public
> visibility; SignPath invited a re-application after broader recognition or a
> paid subscription (see [CODE_SIGNING_POLICY.md](CODE_SIGNING_POLICY.md)). The build
> stays unsigned for now; the app (Useful → Open source and verification) and the
> download README say you do not have to click through SmartScreen: the source,
> tests and build are open at https://github.com/martiyanov/diagnorium-go
> (Apache-2.0; updated 24.12.2026 with the full app, site and tests). See
> `docs/RELEASE-0.3.0-PREVIEW.md` and `docs/DEFENDER-SMARTSCREEN-2026-12-23.md`.

**Diagnorium** is a free local Windows check. The GUI reads technical data and writes a short local HTML report: only problems and what to do, then "Everything else is OK" and "What was not checked". The app interface and local report are currently in Russian.

Website: **https://diagnorium.com/en/**  
Telegram channel: **https://t.me/diagnorium**  
Example report: **https://diagnorium.com/en/report/?demo=1**

Long-lived product, editorial and brand decisions for humans and AI agents are in
[AGENTS.md](AGENTS.md) (in Russian).

Status: **public release 1.8.0**, published 30.12.2026 at https://diagnorium.com/en/ and https://diagnorium.ru/. Go tests, 20 Node regressions and a Microsoft Defender Custom Scan on Windows 11 and Windows 10 (signatures 1.469.35.0) passed; see `docs/TEST-REPORT-1.8.0.md` in the private project. Store and code signing are deferred (24.12.2026). The old 0.2 release is kept in `landing/diagnorium/archive/0.2/` and is no longer supported.

## Contents

- `landing/diagnorium/` — static Russian site; `landing/diagnorium/en/` — English version.
  - `assets/analyzer.js` and `assets/analyzer.en.js` — rules 0.2.1 (RU / EN copy).
  - `report/` — local browser viewer; `en/report/` — its English version.
  - `download/` — Go collector, both READMEs, ZIP, EXE and SHA-256.
- `prototype/agent/` — archived collector from the previous version; not used by the active product.
- `prototype/schema/diagnostic-report.schema.json` — strict JSON Schema 0.2.
- `prototype/tests/` — JS, English and helper regression tests.
- `audit/` — original 0.1 audit, 36 scenarios and `REMEDIATION-0.2.md`.
- `docs/SOCIAL-CONTENT.md` — current posts, short-video scripts and a publishing plan.
- `docs/VIRAL-GROWTH.md` — how the free version spreads: a privacy-safe result card, “check a friend”, before/after and metrics.
- `docs/post-diagnorium.md`, `docs/post-diagnorium.en.md` — earlier short Telegram texts (updated for the current launch flow).
- `DIAGNOSTIC_SCENARIOS.md` — registry of 26 scenarios and the honest 0.2 coverage status.
- `go/` — Go GUI (WebView2 + native fallback, Quick scan, network test, Observation, services check) and CLI (`cmd/diagnorium`).
- `docs/GO-PROTOTYPE-0.3.md` — results, comparison with the previous version and known gaps.
- `docs/WINDOWS-GATE-0.2.md` — first real Windows 11 run and the defect it found.
- `docs/PLAN-0.3.md` — critical review, architecture, stages, estimates and acceptance criteria (for approval).
- `docs/ECONOMICS.md` — pricing policy and unit economics (proposal to the owner).
- `docs/COMPETITORS.md` — competitor landscape and positioning brief (Russian).
- `docs/PAYMENTS.md` — payment rails research: cards, SBP, international cards, crypto, API confirmation, PDF/service fulfilment (mostly Russian).
- `docs/BACKLOG.md` — RICE backlog.
- `docs/SEO.md` — SEO state, sitemap/robots/JSON-LD and remaining Search Console, Yandex Webmaster and Bing checks.

## Quick start on Windows

Windows 10/11 x64 is required. No installation is needed.

1. Download `Diagnorium.exe` from https://diagnorium.com/en/ (fallback ZIP: `landing/diagnorium/download/Diagnorium-1.8.0-win-x64.zip`; SHA-256 EXE `6b2408d2cc95945a1f1bba68a3618495e6ac5ec7c588c0e91909c7cbc69eae12`, ZIP `131d21131a051af7367fa462681c87129f344d3ac6766d53fb3230c08469f596`; CLI `diagnorium-cli-1.8.0-win-x64.exe` is in GitHub Releases).
2. Run it. The tab-free home screen has Computer, Internet and a wide “Capture a slowdown” (Watch) panel, plus links to Extended diagnostics and About. Click Check computer; it usually takes under a minute.
3. The report is saved locally and opens from the app; the result window offers "Save as…" to any folder (the dialog starts in Downloads). It lists only problems and what to do, then "Everything else is OK" and "What was not checked".

If Windows SmartScreen warns about an unknown publisher, this is expected for an unsigned build and you do not have to click through it. If you do not trust the EXE, do not run it: the source, tests, SHA-256 and build are open at https://github.com/martiyanov/diagnorium-go (Apache-2.0). If you do run it: "More info" → "Run anyway". On 30.12.2026 the final 1.8.0 EXE (plus ZIP and CLI) was checked with a Microsoft Defender Custom Scan on Windows 11 and Windows 10 (signatures 1.469.35.0) — no threats detected; on Windows 11 the Quick Scan, the Battery tile (synthetic worn-battery data), the “Could not get battery information” state, no tile on a VM without a battery, the short HTML report and the AI summary were checked. 1.7.0 received a Defender ML false positive on Windows 11 (details: `docs/DEFENDER-1.7.1-2026-12-29.md`). The 1.8.0 file was not uploaded to VirusTotal; the previous 1.5.4 build had 1/69 (Trapmine, Malicious.high.ml.score heuristic), 68 other engines clean. ZIP and CLI were not uploaded to VirusTotal. See Useful → Open source and verification inside the app.

The main UI is a WebView2 window. If WebView2 is absent, the built-in native UI opens immediately; the Useful tab and all checks work there too. An optional button on Diagnostics opens the official Microsoft WebView2 page; Diagnorium does not download or execute installers itself.

The CLI remains in the source tree (`go/cmd/diagnorium`) for scripts; it is not the main download.

### CLI for scripts

The CLI is built from `go/cmd/diagnorium` (it is not the main download); old
`diagnorium-go-preview.exe` / `.zip` links now redirect to the download page.

```powershell
go build -trimpath -o diagnorium.exe ./cmd/diagnorium
.\diagnorium.exe quick -out diagnorium-report.json -force
```

- TEMP/folder sizes are off by default; `-include-cleanup-sizes` enables
  a bounded scan (5000 files / 3 s per folder).
- Administrator rights are optional; some counters are unavailable without them.
- The old 0.2 release is kept in `landing/diagnorium/archive/0.2/`.
- `install.ps1` is a retired deprecation stub; it no longer installs anything or
  changes PATH, only points to the direct EXE.


The free automatic report opens locally at `/report/`. The “Download the report as one HTML file” button saves a standalone HTML file: CSS is embedded, sections 8–9 and the source JSON are inside collapsed `<details>`, and no external requests are made. The file can be reopened in `/report/`; the viewer extracts the embedded JSON.


**Remote setup** is a planned paid pilot; currently only requests are being collected. A person performs the work, with AI helping to read the report and prepare a checklist. Only agreed operations are allowed: startup, verified temp files, updates and settings; no registry cleaning, disabling protection, BIOS flashing, repartitioning or OS reinstall. It requires a backup, one-time time-limited access, the client present and a change log. Price and scope are discussed after the free report.

After a request the owner gets an email at `support@diagnorium.com` with a short summary and the JSON. The sender gets an automated receipt with the request ID and a copy of the report. Failed SMTP deliveries are retried in the background. See `services/report-intake/README.md` and `docs/DESIGN.md`.
## Local tests in Docker

GitHub Actions are disabled to avoid spending the limit. Run:

```bash
./scripts/test-docker.sh
```

It runs Node 24 Alpine (17 JS regression suites and all 36 audit cases), Python 3.12 (report-intake API regression), Go 1.27 (unit tests, including the gzip report fragment and URL budget, + Windows cross-build) and PowerShell 7 (pure helper functions plus script parsing). Expected: 36 PASS / 0 FAIL and helper tests OK. A Linux container does not replace Windows PowerShell 5.1 / CIM testing.

## Privacy and safety

The script does not delete user files, install software, change the registry or make network requests. It writes one report atomically through a temporary file.

Since 0.2 the JSON no longer contains full startup commands/paths, volume labels, full event messages or exception messages. Technical fields remain: process/app/device names, driver versions, event codes. **Review the report before sending it.**


Yandex Metrica is installed with counter `115186874` for `diagnorium.ru` and
`115186892` for `diagnorium.com`. It collects visit statistics and may use
cookies; Webvisor, clickmap and form analytics are disabled. The report JSON
and the contents of the upload form are not sent to Metrica. Loader:
`landing/diagnorium/assets/metrica.js`.

## About the conclusions

- These are observations from fixed rules, not a final diagnosis.
- Windows Storage `Healthy` is not a passed SMART test; unknown is not zero and not “healthy”.
- No stress test; an ACPI sensor is not CPU core temperature.
- Specific RAM part numbers, prices and SSD models are not chosen automatically.
- If key modules fail or return incomplete data, the report says “not enough data” instead of “everything is fine”.

## Author

© 2026 Stepan Martyanov. Personal project.

The app, GUI, reports, site and tests source code is published under Apache-2.0:
[martiyanov/diagnorium-go](https://github.com/martiyanov/diagnorium-go) (commit
`3fcbb29`, 24.12.2026; a clean public repository without private history). This
working repository remains private. In-app pointer: Useful → Open source and
verification.
