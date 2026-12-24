# Contributing

Thanks for looking at Diagnorium Go. Small, testable pull requests are welcome.

1. For a new module or behavior change, open an issue first and describe the
   diagnostics question it answers.
2. Run `go test ./...` and build for Windows before opening a PR:
   `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath ./cmd/diagnorium`
   and the GUI preview: `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" ./cmd/diagnorium-gui`.
3. Keep the collector read-only: no installs, no registry or system setting changes,
   no file deletion. Only the requested report and the project's own temporary files
   may be written.
4. Do not add network calls or upload report data. The report is local by default.
5. Do not put real computer names, usernames, report files, keys or other personal
   data in issues, tests or fixtures. Use synthetic data.
6. New checks need tests for both the normal and the missing/unavailable data case.
   A skipped module must never be presented as "checked and fine".
7. By contributing, you agree that your contribution is licensed under Apache-2.0.

The Windows manual gate is separate from Linux tests. If you tested on real Windows,
say which version and whether you ran as administrator.
