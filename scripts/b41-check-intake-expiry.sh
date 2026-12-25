#!/bin/bash
# B41: run on/after 20.01.2027. Read-only check of the retired report-intake.
# Expected: 4 old submissions removed after RETENTION_DAYS=30; no new requests.
set -u
HOST="${B41_HOST:-root@179.253.70.107}"
ssh -o BatchMode=yes "$HOST" '
  echo "date: $(date -Is)"
  echo "service:"; systemctl is-active diagnorium-report-intake || true
  echo "submissions:";
  find /var/lib/diagnorium/audit-requests -mindepth 1 -maxdepth 1 -type d -printf "%f %TY-%Tm-%Td %TH:%TM\n" 2>/dev/null || true
  echo "count: $(find /var/lib/diagnorium/audit-requests -mindepth 1 -maxdepth 1 -type d 2>/dev/null | wc -l)"
'
echo "Expected after 20.01.2027: count 0. If count > 0, investigate cleanup_old(); then stop/disable diagnorium-report-intake."
