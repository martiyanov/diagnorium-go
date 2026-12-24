Diagnorium — test version 0.2

What is this?
A small PowerShell script that reads technical data from Windows and saves one
diagnorium-report.json file. The report is then opened in a browser and built
locally — no data is sent anywhere.

Requirements
Windows 10/11 x64 and Windows PowerShell 5.1 (built in). PowerShell 7 and other
operating systems are not supported. Administrator rights are optional: without
them some counters (SMART, drivers) will be unavailable.

How to run
1. Unzip the archive into any folder.
2. Run START-HERE-EN.cmd (double-click).
   Or in PowerShell:
   powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\diagnose-windows.ps1 -Force
3. Wait for it to finish (usually seconds or a couple of minutes — depends on the PC).
   diagnorium-report.json will appear next to the script.
4. The English report page will open:
   https://diagnorium.com/en/report/
   Choose that JSON file. If the page did not open, open it manually.

Running again
By default the script will not overwrite an existing report. START-HERE.cmd and
START-HERE-EN.cmd pass -Force. When running manually without -Force choose another
name or delete the old file yourself.

Extended mode
TEMP and a few other folder sizes are NOT counted by default. If you need them:
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\diagnose-windows.ps1 -Force -IncludeCleanupSizes
The scan is limited to 5000 files and 3 seconds per folder and skips reparse points.
This is a logical size, not a promise that the same amount can be safely freed.

What the script does NOT do
- It does not delete your files or clean the registry.
- It does not install programs or drivers.
- It does not connect to your screen (no AnyDesk, Tailscale, etc.).
- It does not open document contents and does not collect passwords or browser history.
- It does not send JSON to a server. The file is saved next to the script.
- It does not run a stress test and does not promise faster performance.

What goes into the file
Technical fields: device model, versions, counters, application/device names,
event codes, page-file paths. Full event messages, startup commands and volume
labels are not saved. Review the file before sending it: process and device names
may still contain personal data.

You can open diagnose-windows.ps1 in Notepad and see what it does.
The script is not signed, so Windows SmartScreen may warn you. This is a test version.

What happens to the file later
It is a plain text JSON file. You can delete it by hand. To remove everything,
delete the folder with the archive. The script creates no services or autoruns.

Feedback: https://t.me/diagnorium
