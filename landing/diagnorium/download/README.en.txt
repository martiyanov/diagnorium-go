Diagnorium 0.5.10 — Windows 10 / 11 x64
======================================

Free local Windows diagnostics: no installer, no system changes, no uploads
(the network test runs only when you press its button).

Run
---
1. Unpack the folder anywhere (Cyrillic and spaces are fine).
2. Run Diagnorium.exe. No administrator rights are required.
3. On the home screen choose:
   • Computer → Check — 15 short checks;
   • Observation (Watch) → Start observation — record a slowdown episode;
   • Internet → Check — speed, latency, loss, bufferbloat.
   A normal check takes under a minute.

Report and saving
-----------------
The report is saved locally and opened with "Open report". In the result window:
• "To Downloads" — one click, copies the HTML report (and its JSON sidecar) to Downloads;
• "Save as…" — choose any folder and file name (HTML or JSON);
• "Open report" / "In browser" — view the report now.
No hidden system folders to hunt for: the buttons put the file in Downloads or
wherever you choose.

What is new in 0.5.6–0.5.10
--------------------------
• Report saving: "To Downloads" and "Save as…" to any folder.
• Observation (English: Watch): live status in the main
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
Computer: memory, disks and free space, startup, event logs and drivers, sensors.
Extended diagnostics: services, drivers, root certificates, TCP/UDP. Network:
ICMP ping/loss, DNS, TCP:443, download/upload, latency under load (up to ~40 MB,
only on the button). Observation (Watch): ±60 seconds around "It's slow now".
Diagnorium is not an antivirus and does not change settings.

Interface and WebView2
----------------------
WebView2 is the primary UI; without the Runtime the native fallback opens with
the same actions. The app never downloads or installs anything itself. The
fallback supports keyboard, High Contrast and DPI; a screen reader is not
supported in the fallback.

Limitations
-----------
• Unsigned build: SmartScreen warns. "More info" → "Run anyway" is optional; if
  you do not trust it, inspect the source/SHA-256 or build it yourself.
• SMART counters and temperatures are not read yet (in development; the report
  links to HWiNFO and CrystalDiskInfo).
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

SHA-256 Diagnorium.exe: 44b9e7634a10676749bf9c9e92d633e501574708b90d32204c5fc4b4cfda0e0c
