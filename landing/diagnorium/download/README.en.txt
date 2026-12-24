Diagnorium 0.3.0-go-preview — Windows 10 / 11 x64
=================================================

Limited preview. No public release yet.
Free local Windows diagnostics: no installation, no system changes, no report
upload.

Run
---
1. Unpack the folder anywhere (Cyrillic and spaces are fine).
2. Run Diagnorium.exe. No installer and no administrator rights are required.
3. On the Diagnostics tab click "Start scan". It usually takes under a minute.
   Reports are saved locally under %LOCALAPPDATA%\Diagnorium\Reports and open
   with the "Open report" button.

If Windows SmartScreen says "Windows protected your PC": this is expected
for an unsigned build, and you do not have to click through it. If you do not
trust the EXE, do not run it: the source, tests and build instructions are open
at https://github.com/martiyanov/diagnorium-go (Apache-2.0). Check the code and
SHA-256 or build the app yourself. If you do run it: "More info" → "Run anyway".
Defender scan of this EXE on Windows 11 (23.12.2026): no threats.

What is inside
--------------
• Diagnostics: 15 checks — memory, disks, startup, crash logs, drivers, sensors.
  The report is short: only problems and what to do, then "Everything else is
  OK", "What was not checked" and collapsed technical measurements.
• Services & network: services, drivers, root certificates, TCP/UDP connections.
  This is not an antivirus and not a replacement for Windows Security; file
  signatures, antivirus and firewall are not checked.
• Useful: official pages for Kaspersky Virus Removal Tool, Dr.Web CureIt!,
  Microsoft Safety Scanner, Windows Security; remote help — RuDesktop,
  LiteManager Free, Getscreen.me, RustDesk. Diagnorium does not download or run
  them; it opens the vendor site. The Useful tab also has an "Open source and
  verification" section linking to the public repository with source, tests and
  build instructions.

Interface and WebView2
----------------------
The main UI is a WebView2 window. If Microsoft Edge WebView2 Runtime is already
installed (Windows 11 and most Windows 10), it is used without downloads.
If the runtime is absent, the built-in native UI opens immediately; all scans,
reports and the Useful tab work there. An optional "Open WebView2 page (Microsoft)"
button opens the official Microsoft page in the browser; Diagnorium never
downloads or executes an installer itself. The 220 MB runtime is not bundled.
The built-in UI supports keyboard (Tab/arrows, Enter/Space, Esc), visible focus,
High Contrast and DPI scaling. It does not expose screen-reader names — use the
WebView2 UI with a screen reader.

Preview limitations
-------------------
• The build is unsigned: SmartScreen warns about a downloaded file (see above).
  Signing is not part of this preview; if you do not trust the unsigned EXE,
  inspect the source and SHA-256 or build it from the repository.
• Screen reader: the WebView2 UI exposes a full UIA tree; the built-in fallback
  does not (one custom canvas). Known preview limitation.
• Verified on Windows 11 x64 and Windows 10 x64; ARM64 and a wide hardware
  matrix are not covered.
• Diagnorium is not an antivirus, does not diagnose "infected", does not remove
  programs and does not change settings.

Checks, 23.12.2026
------------------
WIN11-GATE (KVM, Windows 11 Home x64 26100): Quick 13/15 (thermal.acpi — no
sensor in KVM), Security 4/4; WebView2 UI and native fallback; cancel, repeat,
timeouts; close/window/worker checks; >2000 network records; Cyrillic/space
path; DPI 150% (fallback), High Contrast, keyboard focus. Defender: no threats.
SmartScreen: warning confirmed for a MOTW copy.
WIN10-GATE (KVM, Windows 10 Home x64 19045): WebView2 UI; Quick 13/15,
Security 4/4.

Project: https://diagnorium.com/en/ · source: https://github.com/martiyanov/diagnorium-go
(Apache-2.0; code, site, tests and build)
