#!/usr/bin/env bash
# Build, deploy and commit the Diagnorium news section. Runs on the VDS from the
# public repo clone: /home/openclaw/workspace/diagnorium-news/repo.
# Local dry runs: DIAGNORIUM_NEWS_NO_DEPLOY=1 DIAGNORIUM_NEWS_NO_PUSH=1.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
SITE_ROOT="${DIAGNORIUM_SITE_ROOT:-/var/www/diagnorium}"

echo "== build news =="
node scripts/news/build-news.mjs

if [ "${DIAGNORIUM_NEWS_NO_DEPLOY:-0}" != "1" ]; then
  echo "== deploy news to $SITE_ROOT =="
  sudo -n install -d "$SITE_ROOT/news" "$SITE_ROOT/en/news"
  sudo -n rsync -a --delete "$ROOT/landing/diagnorium/news/" "$SITE_ROOT/news/"
  sudo -n rsync -a --delete "$ROOT/landing/diagnorium/en/news/" "$SITE_ROOT/en/news/"
  sudo -n install -m 644 "$ROOT/landing/diagnorium/sitemap.xml" "$SITE_ROOT/sitemap.xml"
  sudo -n install -m 644 "$ROOT/landing/diagnorium/sitemap-en.xml" "$SITE_ROOT/sitemap-en.xml"
  sudo -n chown -R root:www-data "$SITE_ROOT/news" "$SITE_ROOT/en/news" "$SITE_ROOT/sitemap.xml" "$SITE_ROOT/sitemap-en.xml"
  echo "deployed"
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
