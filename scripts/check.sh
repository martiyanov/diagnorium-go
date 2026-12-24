#!/usr/bin/env bash
# Diagnorium local verification. No GitHub Actions and no network access are
# required for the tests themselves; Go may download modules listed in go.sum.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "== Node regressions =="
n=0
for f in prototype/tests/test_*.mjs; do
  echo "-- $f"
  node "$f"
  n=$((n + 1))
done
echo "Node regressions: $n passed"

echo "== Go tests =="
( cd go && go test ./... )

echo "== Windows x64 cross-builds =="
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
( cd go && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
    -ldflags='-s -w -H=windowsgui' -o "$TMP/diagnorium-gui-preview.exe" ./cmd/diagnorium-gui )
( cd go && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
    -o "$TMP/diagnorium-go-preview.exe" ./cmd/diagnorium )
echo "Windows x64 GUI and CLI builds: OK"

echo "== Intake API regression =="
PY=""
for cand in "${PYTHON:-}" python3.12 python3.11 python3.10 python3.9 /usr/bin/python3 python3; do
  [ -n "$cand" ] || continue
  if command -v "$cand" >/dev/null 2>&1 && "$cand" -c 'import cgi' >/dev/null 2>&1; then
    PY="$cand"
    break
  fi
done
if [ -n "$PY" ]; then
  "$PY" prototype/tests/test_intake.py
else
  echo "SKIP intake test: Python 3.9–3.12 with the cgi module was not found (set PYTHON=...)."
fi

echo "== SHA-256 of published files =="
if command -v shasum >/dev/null 2>&1; then
  ( cd landing/diagnorium/download && shasum -a 256 -c SHA256SUMS.txt )
else
  ( cd landing/diagnorium/download && sha256sum -c SHA256SUMS.txt )
fi

echo "== PowerShell helper tests (optional) =="
if command -v pwsh >/dev/null 2>&1; then
  pwsh -NoProfile -File prototype/tests/test_powershell_helpers.ps1
  pwsh -NoProfile -File prototype/tests/test_install_parser.ps1
else
  echo "SKIP PowerShell helper tests: pwsh not found."
fi

echo
echo "Automated checks passed. The manual Windows 10/11 GUI gate is separate."
