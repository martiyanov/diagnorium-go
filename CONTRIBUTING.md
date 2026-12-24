# Contributing

Thanks for looking at Diagnorium. Small, testable pull requests are welcome.

1. For a new check or behavior change, open an issue first and describe the
   diagnostics question it answers.
2. Run `./scripts/check.sh` (or the manual commands in README.md) and build for
   Windows before opening a PR. The Windows manual gate (WebView2/fallback,
   SmartScreen, DPI, screen reader) is separate from Linux/macOS tests — say
   which Windows version you tested and whether you ran as administrator.
3. Keep the collector read-only: no installs, registry or system setting changes,
   no file deletion. Only the requested report and the project's own temporary
   files may be written.
4. Do not add network calls or upload report data. The report is local by
   default; external sites open only after an explicit user click.
5. Do not put real computer names, usernames, report files, keys or other
   personal data in issues, tests or fixtures. Use synthetic data.
6. New checks need tests for the normal and the missing/unavailable data case.
   A skipped module must never be presented as "checked and fine".
7. By contributing, you agree that your contribution is licensed under Apache-2.0.
