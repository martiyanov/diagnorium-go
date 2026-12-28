#!/usr/bin/env bash
# Local-only Diagnorium test suite. No GitHub Actions required.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if ! docker info >/dev/null 2>&1; then
  echo "Docker daemon is not running. Start Docker Desktop or 'colima start', then retry." >&2
  exit 2
fi

NODE_IMAGE="${NODE_IMAGE:-node:24-alpine}"
if [ -z "${PWSH_IMAGE:-}" ]; then
  case "$(uname -m)" in
    arm64|aarch64) PWSH_IMAGE="mcr.microsoft.com/powershell:7.4-azurelinux-3.0-arm64" ;;
    *) PWSH_IMAGE="mcr.microsoft.com/powershell:7.4-ubuntu-22.04" ;;
  esac
fi
AUDIT_DIR="audit"
if [ ! -f "$ROOT/$AUDIT_DIR/diagnorium-audit-tests.mjs" ]; then
  AUDIT_DIR="аудит-gpt-diagnorium-2026-12-17"
fi

echo "== Node: regressions + 36 audit scenarios =="
docker run --rm --volume "$ROOT:/work:ro" --workdir /work --env "AUDIT_DIR=$AUDIT_DIR" "$NODE_IMAGE" sh -eu -c '
  node prototype/tests/test_viewer_parity.mjs
  node prototype/tests/test_collector_contract.mjs
  node prototype/tests/test_report_race.mjs
  node prototype/tests/test_english.mjs
  node prototype/tests/test_russian_style.mjs
  node prototype/tests/test_seo.mjs
  node prototype/tests/test_hero_report.mjs
  node prototype/tests/test_asset_versions.mjs
  node prototype/tests/test_locales.mjs
  node prototype/tests/test_guides.mjs
  node prototype/tests/test_cooling_guide.mjs
  node prototype/tests/test_installer.mjs
  node prototype/tests/test_update_manifest.mjs
  node prototype/tests/test_ai_audit.mjs
  node prototype/tests/test_coherence.mjs
  node prototype/tests/test_go_report_assets.mjs
  mkdir -p /tmp/diagnorium-audit-src
  cp landing/diagnorium/assets/analyzer.js /tmp/diagnorium-audit-src/analyzer.js
  cp landing/diagnorium/report/report.js /tmp/diagnorium-audit-src/report.js
  cp landing/diagnorium/demo.json /tmp/diagnorium-audit-src/demo.json
  node "$AUDIT_DIR/diagnorium-audit-tests.mjs" /tmp/diagnorium-audit-src > /tmp/audit-results.json
  node -e '\''const d=JSON.parse(require("fs").readFileSync("/tmp/audit-results.json","utf8")); console.log("audit:",JSON.stringify(d.summary)); if(d.summary.failed) process.exit(1);'\''
'

echo "== Report intake API regression =="
docker run --rm --volume "$ROOT:/work:ro" --workdir /work "${PYTHON_IMAGE:-python:3.12-slim}" \
  python3 prototype/tests/test_intake.py


echo "== Go prototype: unit tests + Windows cross-build =="
docker run --rm --volume "$ROOT/go:/src:ro" --workdir /src \
  --env GOCACHE=/tmp/gocache --env GOMODCACHE=/tmp/gomodcache \
  "${GO_IMAGE:-golang:1.27-alpine}" sh -eu -c '
  go test ./...
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o /tmp/diagnorium-go-preview.exe ./cmd/diagnorium
'

echo "== PowerShell 7 on Linux: pure helper functions =="
docker run --rm --volume "$ROOT:/work:ro" --workdir /work "$PWSH_IMAGE" \
  pwsh -NoProfile -File prototype/tests/test_powershell_helpers.ps1
docker run --rm --volume "$ROOT:/work:ro" --workdir /work "$PWSH_IMAGE" \
  pwsh -NoProfile -File prototype/tests/test_install_parser.ps1

echo
echo "Docker tests passed. Windows PowerShell 5.1 / CIM runtime is NOT covered by Linux containers."
echo "That remains a separate Windows manual/VM gate."
