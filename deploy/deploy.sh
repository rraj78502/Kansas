#!/usr/bin/env bash
# Update the live site from GitHub: pull, build the API and website, restart, check.
#
#   ~/Kansas/deploy/deploy.sh            deploy the main branch
#   BRANCH=feature/x ~/Kansas/deploy/deploy.sh
#
# Database migrations run automatically when the API starts.
set -euo pipefail

REPO="$(cd "$(dirname "$0")/.." && pwd)"
BRANCH="${BRANCH:-main}"
export PATH="$HOME/.local/go/bin:/usr/local/bin:$PATH"

step() { printf '\n\033[1;36m==> %s\033[0m\n' "$*"; }

cd "$REPO"
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
  echo "There are uncommitted changes in $REPO; commit or stash them first." >&2
  exit 1
fi

step "Updating code ($BRANCH)"
git fetch --quiet origin
git checkout --quiet "$BRANCH"
git pull --ff-only --quiet origin "$BRANCH"
git log -1 --format='%h %s'

step "Building API"
tmp="$(mktemp)"
(cd backend && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$tmp" ./cmd/server)

step "Building website"
(cd frontend && npm ci --no-audit --no-fund --loglevel=error && npm run build)

step "Installing and restarting"
sudo install -m 755 "$tmp" /opt/kansas/kansas-api
rm -f "$tmp"
sudo install -m 755 deploy/backup.sh /opt/kansas/backup.sh
sudo systemctl restart kansas-api
sudo systemctl restart kansas-web

step "Checking"
for i in $(seq 1 30); do
  if curl -fsS -o /dev/null http://127.0.0.1:8080/healthz && curl -fsS -o /dev/null http://127.0.0.1:3000/; then
    echo "API and website are up."
    exit 0
  fi
  sleep 1
done
echo "Something didn't come back up. Check: sudo journalctl -u kansas-api -u kansas-web -n 50" >&2
exit 1
