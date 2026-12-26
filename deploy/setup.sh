#!/usr/bin/env bash
# Run on the Ubuntu VM:  sudo bash deploy/setup.sh <name>.<region>.cloudapp.azure.com
set -euo pipefail
cd "$(dirname "$0")"

SITE="${1:?Usage: sudo bash deploy/setup.sh <dns-name-of-the-vm>}"

if ! command -v docker >/dev/null; then
  apt-get update
  apt-get install -y docker.io docker-compose-v2 openssl
fi

# Small VMs have about 1 GB of RAM; swap stops the build and MySQL running out.
if ! swapon --show | grep -q .; then
  fallocate -l 2G /swapfile
  chmod 600 /swapfile
  mkswap /swapfile
  swapon /swapfile
  echo '/swapfile none swap sw 0 0' >> /etc/fstab
fi

if [ ! -f .env ]; then
  umask 077
  APP_PASSWORD="$(openssl rand -base64 18)"
  APP_PASSWORD_HASH="$(docker run --rm caddy:2-alpine caddy hash-password --plaintext "$APP_PASSWORD")"
  cat > .env <<ENV
SITE_ADDRESS=$SITE
APP_USER=saket
APP_PASSWORD_HASH='$APP_PASSWORD_HASH'
MYSQL_PASSWORD=$(openssl rand -hex 24)
MYSQL_ROOT_PASSWORD=$(openssl rand -hex 24)
ENV
  echo
  echo "Login name: saket"
  echo "Password:   $APP_PASSWORD"
  echo "Save the password now. It is not stored and is not shown again."
  echo
fi

docker compose up -d --build
docker compose ps
