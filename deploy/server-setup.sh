#!/usr/bin/env bash
# One-time setup of a fresh Ubuntu server (Oracle Cloud free tier or any VPS).
# deploy.sh runs it automatically the first time. Safe to run again.
#   sudo bash server-setup.sh <site-address> <login-user>
set -euo pipefail

SITE_ADDRESS="$1"
LOGIN_USER="$2"
HOME_DIR="$(getent passwd "$LOGIN_USER" | cut -d: -f6)"
ROOT="$HOME_DIR/hireready"

# Docker
if ! command -v docker >/dev/null; then
  curl -fsSL https://get.docker.com | sh
fi
usermod -aG docker "$LOGIN_USER"
systemctl enable --now docker

# Oracle's Ubuntu images reject everything but SSH in iptables, on top of the
# cloud firewall (the VCN security list). Open 80 and 443 here too.
if iptables -C INPUT -p tcp -m multiport --dports 80,443 -j ACCEPT 2>/dev/null; then
  :
else
  iptables -I INPUT -p tcp -m multiport --dports 80,443 -j ACCEPT
  iptables -I INPUT -p udp --dport 443 -j ACCEPT
  if command -v netfilter-persistent >/dev/null; then
    netfilter-persistent save
  fi
fi

# Secrets: generated once, never overwritten.
mkdir -p "$ROOT/backups"
if [ ! -f "$ROOT/.env" ]; then
  umask 077
  cat > "$ROOT/.env" <<EOF
SITE_ADDRESS=$SITE_ADDRESS
POSTGRES_USER=hireready
POSTGRES_PASSWORD=$(openssl rand -hex 24)
POSTGRES_DB=hireready
API_JWT_SECRET=$(openssl rand -hex 32)
AUTH_SECRET=$(openssl rand -hex 32)
AUTH_GOOGLE_ID=
AUTH_GOOGLE_SECRET=
RUNNER_WORKERS=3
BACKUP_DIR=$ROOT/backups
EOF
  echo "wrote $ROOT/.env"
fi
chown -R "$LOGIN_USER:$LOGIN_USER" "$ROOT"
chmod 600 "$ROOT/.env"
echo "server ready"
