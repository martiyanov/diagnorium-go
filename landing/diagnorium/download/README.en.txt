Diagnorium 1.6.0 — Windows 10 / 11 x64
======================================

What is new in 1.6.0 — “Diagnostics at a glance”
------------------------------------------------
• The Computer result in the app: a six-tile dashboard — CPU load during the check (chart, average and maximum; labelled “includes Diagnorium”), memory, system drive, startup, stability and check completeness. The verdict is in the headline.
• Startup: “Open startup apps” (Task Manager, Startup apps tab) and “How to disable” (official Microsoft instructions). Diagnorium never disables anything by itself.
• Internet check: the connection chain and live readings during the test, then a compact dashboard — download, upload, latency, loss and latency under load. The browser no longer opens by itself after the test; the report opens with a button.
• Full report: the first screen is the key signal and six tiles; the device passport and technical details are in collapsible sections. The balance wheel is removed, the “Confidence” row is gone; “Network: not measured in this check” and the startup instructions are present. The user-facing text is about half as long.
• “Capture a slowdown” (formerly Watch): three steps, a large “It’s slow now” button, and after the recording a short in-app summary with four deltas and a button to the detailed report. The report shows “Before the mark / Around the mark / After”, charts for CPU, memory, commit, page swapping, disk latency and disk queue; when there is no notable change it honestly says “No notable changes found” and what to check next.
• “How it works” and “Example report” links in the app; a demo episode on the website.
• The report schema remains 0.2; old reports still open. UI and reports are available in Russian and English. Quick Scan does not touch the network; the internet test starts only by a button.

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
• B35: “What to do next” and “Terms in plain words” on the result and internet screens.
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

Free local Windows diagnostics: no installer, no system changes, no uploads
(the network test runs only when you press its button).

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
logs, drivers and processes. Reports include “What to do next” and “Terms in
plain words”. Extended diagnostics: services, drivers, root certificates,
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

Checks on 25.12.2026
--------------------
• Windows 11 and Windows 10: Defender Custom Scan of the current EXE — no
  threats detected (threat log empty). VirusTotal was not checked.
• Go tests and 15 Node regressions: OK; Watch tray/pause/resume/report manual
  run: PASS; left tray click / "Open Diagnorium" and "Delete history" were not
  manually tested.

Project: https://diagnorium.com/en/ · source: https://github.com/martiyanov/diagnorium-go
(Apache-2.0; code, site, tests and build)

SHA-256 Diagnorium.exe: f7907614bcac32c398e9e09518447b5c4b6f505bff5b49c63ce208fec3975020
