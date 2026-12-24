@echo off
setlocal
cd /d "%~dp0"
echo.
echo  Diagnorium - diagnostic test
echo  Read-only Windows diagnostic. Fast scan. No installation, no remote access.
echo.
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0diagnose-windows.ps1" -OutputPath "%~dp0diagnorium-report.json" -Force
if errorlevel 1 (
  echo.
  echo The script finished with an error. See the message above.
  pause
  exit /b 1
)
echo.
echo Report file: %~dp0diagnorium-report.json
echo Opening the report page. Select that JSON file there.
start "" "https://diagnorium.com/en/report/"
pause
