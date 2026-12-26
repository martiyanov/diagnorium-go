#!/usr/bin/env bash
# Build, deploy and commit the Diagnorium news section. Runs on the Finnish VDS
# from the public repo clone: /home/openclaw/workspace/diagnorium-news/repo.
# Since 26.12.2026 the news cron runs on the Finnish server itself; local
# deployment is used there. Remote SSH deployment is kept only as a fallback
# for running the script from another host.
# Local dry runs: DIAGNORIUM_NEWS_NO_DEPLOY=1 DIAGNORIUM_NEWS_NO_PUSH=1.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
FIN_HOST="${DIAGNORIUM_FIN_HOST:-root@100.97.97.32}"
FIN_KEY="${DIAGNORIUM_FIN_SSH_KEY:-/home/openclaw/.ssh/id_diag_fin}"
FIN_SITE_ROOT="${DIAGNORIUM_FIN_SITE_ROOT:-/var/www/diagnorium}"
FIN_SSH=(ssh -i "$FIN_KEY" -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR)

# On the Finnish server (hostname vm2273036, user openclaw) deploy locally.
# Else use the root SSH key to the Finnish Tailscale address.
LOCAL_DEPLOY="${DIAGNORIUM_NEWS_LOCAL_DEPLOY:-auto}"
if [ "$LOCAL_DEPLOY" = "auto" ]; then
  if [ "$(hostname -s 2>/dev/null || true)" = "vm2273036" ] && [ -d "$FIN_SITE_ROOT" ]; then
    LOCAL_DEPLOY=1
  else
    LOCAL_DEPLOY=0
  fi
fi

echo "== build news =="
node scripts/news/build-news.mjs

if [ "${DIAGNORIUM_NEWS_NO_DEPLOY:-0}" != "1" ]; then
  if [ "$LOCAL_DEPLOY" = "1" ]; then
    echo "== deploy news locally to $FIN_SITE_ROOT =="
    install -d "$FIN_SITE_ROOT/news" "$FIN_SITE_ROOT/en/news"
    rsync -a --delete "$ROOT/landing/diagnorium/news/" "$FIN_SITE_ROOT/news/"
    rsync -a --delete "$ROOT/landing/diagnorium/en/news/" "$FIN_SITE_ROOT/en/news/"
    # sitemap files are owned by openclaw; overwrite in place (parent dir is root-owned)
    cat "$ROOT/landing/diagnorium/sitemap.xml" > "$FIN_SITE_ROOT/sitemap.xml"
    cat "$ROOT/landing/diagnorium/sitemap-en.xml" > "$FIN_SITE_ROOT/sitemap-en.xml"
    chmod 644 "$FIN_SITE_ROOT/sitemap.xml" "$FIN_SITE_ROOT/sitemap-en.xml"
    echo "deployed locally"
  else
    echo "== deploy news to $FIN_HOST:$FIN_SITE_ROOT =="
    "${FIN_SSH[@]}" "$FIN_HOST" "install -d '$FIN_SITE_ROOT/news' '$FIN_SITE_ROOT/en/news'"
    rsync -a --delete -e "${FIN_SSH[*]}" "$ROOT/landing/diagnorium/news/" "$FIN_HOST:$FIN_SITE_ROOT/news/"
    rsync -a --delete -e "${FIN_SSH[*]}" "$ROOT/landing/diagnorium/en/news/" "$FIN_HOST:$FIN_SITE_ROOT/en/news/"
    scp -q -i "$FIN_KEY" -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=/dev/null \
      "$ROOT/landing/diagnorium/sitemap.xml" "$ROOT/landing/diagnorium/sitemap-en.xml" "$FIN_HOST:$FIN_SITE_ROOT/"
    "${FIN_SSH[@]}" "$FIN_HOST" "chown -R root:www-data '$FIN_SITE_ROOT/news' '$FIN_SITE_ROOT/en/news' '$FIN_SITE_ROOT/sitemap.xml' '$FIN_SITE_ROOT/sitemap-en.xml'; chmod 644 '$FIN_SITE_ROOT/sitemap.xml' '$FIN_SITE_ROOT/sitemap-en.xml'"
    echo "deployed over SSH"
  fi
fi

if [ "${DIAGNORIUM_NEWS_NO_PUSH:-0}" != "1" ]; then
  echo "== commit and push public repo =="
  git add landing/diagnorium/news landing/diagnorium/en/news landing/diagnorium/sitemap.xml landing/diagnorium/sitemap-en.xml
  if git diff --cached --quiet; then
    echo "no news changes to commit"
  else
    issue="$(node -e 'const p=require("./landing/diagnorium/news/posts.json"); process.stdout.write(p.posts[0].date)')"
    git commit -m "news: daily issue ${issue}"
    git push origin main
    echo "pushed $(git rev-parse --short HEAD)"
  fi
fi

echo "news publish finished"
