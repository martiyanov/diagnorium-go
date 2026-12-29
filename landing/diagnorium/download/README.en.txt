Diagnorium 1.7.3 — Windows 10 / 11 x64
======================================

What is new in 1.7.3 — clearer errors and answers next to the numbers
---------------------------------------------------------------------
• Errors in the app now read like a person wrote them: what happened, what to do and, when needed, “Details” with technical text and a “Try again” button. A raw error message is no longer the main text.
• Above the result tiles there is now a “Key point” block — the first conclusion of the check. The Processor, Memory, System drive and Stability tiles get a short “What it means” line and a “What to do →” button that jumps to the matching “What to do next” item. No new scores, grades or thresholds.
• Capture a slowdown: while recording, empty dashes are shown as “…” and “No episodes yet” is replaced by a hint about when an episode will appear. If collecting data is interrupted, the app says so in words.
• About now explains how to apply a language change: close and reopen Diagnorium; Capture a slowdown keeps running in the tray.
• The built-in fallback also shows human messages; raw details go to the local log only with DIAGNORIUM_DEBUG=1.
• Diagnostics, report schema 0.2, reports and the site are unchanged: 1.7.3 is a patch on top of 1.7.2.

What is new in 1.7.2 — “Terms in plain words” removed
------------------------------------------------------
• At the owner's request, the redundant “Terms in plain words” section has been removed from the result screen in the app (both Computer and Internet) and from the short HTML report. The “What to do next” section stays.
• Diagnostics, schema 0.2 and other features are unchanged: 1.7.2 is a patch on top of 1.7.1.

What is new in 1.7.1 — rebuild after a Defender false positive
-------------------------------------------------------------
• 1.7.0 (28.12.2026) received a false positive from Microsoft Defender on Windows 11 with updated signatures (Trojan:Win32/Wacatac.C!ml); on Windows 10 the same file was reported clean. Functionality is unchanged: 1.7.1 is a rebuild of the same code with a new SHA-256.
• 1.7.0 is marked revoked in the update manifest: the update check reports this and offers 1.7.1. If you downloaded 1.7.0, download 1.7.1 and verify the SHA-256.
• 1.7.1 was checked with a Microsoft Defender Custom Scan on Windows 10 and Windows 11 with signatures 1.469.17.0 (EXE/ZIP/CLI) — no threats detected; launching 1.7.1 in WebView2 on Windows 11 — no detections. VirusTotal was not checked.

What was in 1.7.0 — “Updates and clarity”
-----------------------------------------
• Update check: “More” → “About Diagnorium” → “Check for updates”. Diagnorium shows whether a newer stable version exists and offers the official download page or release notes. The check runs only when you click the button; there are no automatic or background checks, and a new version is never downloaded, installed or run automatically. Works in both WebView2 and the built-in fallback.
• HWiNFO: “Check cooling from an HWiNFO log…” now opens a clear step first — why HWiNFO is needed, that Diagnorium does not install or run it, and which phases to record — with “How to get a CSV”, “Choose CSV…” and “Cancel”. New guide: https://diagnorium.com/en/guides/hwinfo-cooling/ (RU: https://diagnorium.ru/guides/hwinfo-cooling/).
• The update check and the internet check run only when you act; diagnostic data and telemetry are not sent. The report schema remains 0.2.

What was in 1.6.0 — “Diagnostics at a glance”
---------------------------------------------
• The Computer result in the app: a six-tile dashboard — CPU load during the check (chart, average and maximum; labelled “includes Diagnorium”), memory, system drive, startup, stability and check completeness. The verdict is in the headline.
• Startup: “Open startup apps” (Task Manager, Startup apps tab) and “How to disable” (official Microsoft instructions). Diagnorium never disables anything by itself.
• Internet check: the connection chain and live readings during the test, then a compact dashboard — download, upload, latency, loss and latency under load. The browser no longer opens by itself after the test; the report opens with a button.
• Full report: the first screen is the key signal and six tiles; the device passport and technical details are in collapsible sections. The balance wheel is removed, the “Confidence” row is gone; “Network: not measured in this check” and the startup instructions are present. The user-facing text is about half as long.
• “Capture a slowdown” (formerly Watch): three steps, a large “It’s slow now” button, and after the recording a short in-app summary with four deltas and a button to the detailed report. The report shows “Before the mark / Around the mark / After”, charts for CPU, memory, commit, page swapping, disk latency and disk queue; when there is no notable change it honestly says “No notable changes found” and what to check next.
• “How it works” and “Example report” links in the app; a demo episode on the website.
• The report schema remains 0.2; old reports still open. UI and reports are available in Russian and English. Quick Scan does not touch the network; the internet test and the update check start only by a button.

What was in 1.5.4
-----------------
• Russian homepage rewritten by an editor: “Three diagnostic modes”, clearer hero, slides, cards, steps and FAQ.

What was in 1.5.3
-----------------
• News is split into separate stories with permanent links: each story has its own URL, RSS item and feed card; old daily issues remain as archives.
• The home slider is updated: a realistic blue screen, Watch, the internet chain, drive wear and the result slide.
• Russian copy on the site is cleaned up; FAQ adds AIDA64/HWiNFO and PC technicians.

What was in 1.5.2
-----------------
• Watch: the report now has a “Key point” block; the site has a detailed “How Watch works” page with an example result, report contents and FAQ.
• The app more clearly explains what you get after “It’s slow now”.
--------------------
• B42 audit: stable disk matching by DeviceId, hidden PowerShell without a console window, timeout/cleanup, missing data is never substituted.
• B46: “Check cooling…” now also in native fallback.
• B35: final wording audit for SMART/temperature advice.
--------------------
• B46 (experimental): passive thermal analysis from an HWiNFO CSV via "Check cooling…" in the result; chart and HTML report.
• Quick shows ACPI thermal zones with their source; the load test remains in the CLI.
--------------------
• B42 (experimental): storage health in the computer check — wear, power-on hours, read/write errors, drive temperature when reported; no full SMART catalog or lifetime forecast.
--------------------
• B35: measurement-driven "What to do next" — what was found → what it means → what to do → how to check; Quick GUI/HTML, Internet, Watch, Security.
• B44: site home shortened to 450–650 words, capabilities updated.
• B41: old request auto-delete verified; expiry control 19–20.01.2027.
--------------------
• B45: full RU/EN localization — WebView2, native fallback, tray, notifications, dialogs and HTML reports.
• Auto language from Windows or manual choice in About (after restart).
--------------------
• B35: “What to do next” on the result and internet screens.
--------------------
• Native fallback now shows the real D/Scan instead of the old D-in-a-square.
• B68: Internet check shows Computer → Router → External network → DNS chain and skips speed when offline.
--------------------
• Inner D block shifted 6 units left so it does not merge with the D arc at small sizes.
--------------------
• New D/Scan mark and icon in Protocol palette: dark D, coral window, light backing; ICO, favicon and site icons updated.
• Previously in 1.1.0
--------------------
• A "Protocol" redesign: Golos Text + JetBrains Mono, cool palette, white cards,
  dark active Watch panel.
• Home: white icon cards; in-app "Lagging now" button.
• Result: compact summary; fixed CPU headline (100% at 90%); clearer OK wording.
• Internet: real stages, live measurements, cancel, result; fixed progress events.
• HTML reports, native fallback and the site now share the Protocol style.

Free local Windows diagnostics: no installer, no system changes, no diagnostic
data or telemetry is sent. The program uses the internet only when you act: for
the internet check and for the update check. Automatic and background update
checks do not run; a new version is not downloaded, installed or run automatically.

How to update Diagnorium
------------------------
1. Download the new version from the official website (or GitHub Releases).
2. Compare the SHA-256 of the downloaded file with the value on the download page.
3. Close Diagnorium and stop “Capture a slowdown” if it is running: the separate
   Watch process may hold the EXE.
4. Replace the old EXE with the new one or unpack the ZIP into the program folder.
5. Start the new version. Reinstalling Windows, administrator rights and deleting
   old reports are not required; write access to the program folder is needed.

Run
---
1. Unpack the folder anywhere (Cyrillic and spaces are fine).
2. Run Diagnorium.exe. No administrator rights are required.
3. On the home screen choose:
   • Computer → Check — 15 short checks;
   • Watch → Start Watch — record a slowdown episode;
   • Internet → Check — speed, latency, loss, bufferbloat.
   A normal check takes under a minute.

Report and saving
-----------------
The report is saved locally and opened with "Open report". In the result window:
• "Save as…" — choose any folder and file name (HTML or JSON); the dialog opens in Downloads;
• "Open report" / "In browser" — view the report now.
No hidden system folders to hunt for: the buttons put the file in Downloads or
wherever you choose.

What is new in 0.5.6–1.0.1
--------------------------
• Report saving: "Save as…" to any folder (dialog starts in Downloads).
• Watch: live status in the main
  window — progress, CPU, memory, disk, top process, episode count and the last
  report. The tray icon opens the main window; the menu has "It's slow now",
  "Open Diagnorium", pause/resume, "Settings" (autostart, delete history), "Exit".
• The report's balance wheel shows stability margin by column height: long green
  = strong side, short red = constraint; start with the constraint. It is a
  priority from the snapshot, not a diagnosis.
• 0.5.4: one tab-free home screen; 0.5.3: clearer strong/weak sides; 0.5.1–0.5.2:
  removed individual review, remote help and third-party antivirus links; FAQ 4.

What it checks
--------------
Computer: memory and page file, CPU load, disks and free space, startup, event
logs, drivers and processes. Reports include “What to do next”. Extended
diagnostics: services, drivers, root certificates,
TCP/UDP. Network: the chain Computer → Router → External network → DNS, then
ICMP ping/loss, DNS, TCP:443, download/upload, latency under load (up to ~40 MB,
only on the button). Watch: ±60 seconds around “It’s slow now”.
Diagnorium is not an antivirus and does not change settings.

Interface and WebView2
----------------------
WebView2 is the primary UI; without the Runtime the native fallback opens with
the same actions. The app never downloads or installs anything itself. The
fallback supports keyboard, High Contrast and DPI; a screen reader is not
supported in the fallback.
The interface and reports are in Russian and English; the app follows the
Windows UI language or lets you choose Russian / English in About (after restart).

Limitations
-----------
• Unsigned build: SmartScreen warns. "More info" → "Run anyway" is optional; if
  you do not trust it, inspect the source/SHA-256 or build it yourself.
• SMART counters and temperatures are not read directly: ACPI readings, where
  available, are not CPU core temperature; the report links to HWiNFO and
  CrystalDiskInfo.
• Tested on Windows 11 x64 and Windows 10 x64; ARM64 and a wide hardware matrix
  are not covered.
• Not an antivirus, no "infected" verdict, no automatic fixes.

Checks on 29.12.2026
--------------------
• Windows 11 x64: the final 1.7.3 EXE was launched in WebView2. Quick Scan produced the “Key point” block, tile hints and “What to do →” jumping to the matching “What to do next” item. With the report file temporarily unavailable, the app showed a human error with “Details” and “Try again”; after restoring the file, “Try again” opened the report. Update check against the final manifest — “You have the latest version of Diagnorium.”
• Windows 10 x64 and Windows 11 x64: the final 1.7.3 EXE, ZIP and CLI were checked with a Microsoft Defender Custom Scan with signatures 1.469.17.0 on Windows 11 and 1.469.20.0 on Windows 10 — no threats detected. VirusTotal was not checked.
• Go tests and Node regressions (20/20): OK. Manual 1.7.3 checks on Windows 11: main screen, Quick Scan, result, “What to do →”, the report-open error and “Try again”.
• Not re-tested manually on 1.7.3: DPI 100–200%, keyboard and High Contrast, screen reader, Security Scan, Watch on Windows 10, ARM64 and a wide hardware matrix. The new Watch and error states were also checked in a local WebView2/Chromium preview. The built-in fallback does not expose screen-reader names.

Project: https://diagnorium.com/en/ · source: https://github.com/martiyanov/diagnorium-go
(Apache-2.0; code, site, tests and build)

SHA-256 Diagnorium.exe: 8e0760e3f37b7c42d7835bb529c568136d7bf979203cfaf81e95012e21713903
