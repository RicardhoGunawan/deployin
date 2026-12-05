#!/bin/sh
# Installs the panel on this Linux server: Docker (if missing), then the panel's compose stack.
# Run from a checkout of this repository:  sudo ./install.sh
# To serve the panel at a domain (point its DNS here first):  sudo PANEL_DOMAIN=panel.example.com ./install.sh
set -eu

die() { echo "error: $*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || die "run as root (sudo ./install.sh)"
[ "$(uname -s)" = "Linux" ] || die "the installer supports Linux only"

cd "$(dirname "$0")/deploy"

if ! command -v docker >/dev/null 2>&1; then
    echo "Installing Docker..."
    curl -fsSL https://get.docker.com | sh
fi
docker compose version >/dev/null 2>&1 || die "docker compose plugin is missing"

for port in 80 443; do
    if command -v ss >/dev/null 2>&1 && ss -ltn "sport = :$port" | grep -q LISTEN; then
        echo "warning: port $port is already in use; the proxy needs it for your apps' domains" >&2
    fi
done

echo "Building the panel image..."
docker compose build

if [ ! -f .env ]; then
    umask 077
    ip=$(curl -fsS4 --max-time 5 https://api.ipify.org 2>/dev/null || hostname -I 2>/dev/null | awk '{print $1}')
    key=$(docker run --rm deployin:local key:generate --show | tail -n 1)
    case "$key" in base64:*) ;; *) die "could not generate APP_KEY" ;; esac
    cat > .env <<ENV
APP_NAME=Deployin
APP_KEY=$key
APP_URL=http://${ip:-localhost}:3000
POSTGRES_PASSWORD=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
ENV
    echo "Wrote deploy/.env (keep it private; it holds the encryption key for every stored secret)."
fi

# The proxy network exists before the panel joins it; the panel's own Traefik route needs it.
docker network inspect paas-proxy >/dev/null 2>&1 || docker network create --label paas.managed=true paas-proxy >/dev/null

set_env() {
    grep -v "^$1=" .env > .env.tmp || true
    printf '%s=%s\n' "$1" "$2" >> .env.tmp
    mv .env.tmp .env
    chmod 600 .env
}
if [ -n "${PANEL_DOMAIN:-}" ]; then
    case "$PANEL_DOMAIN" in *[!a-zA-Z0-9.-]*|"") die "PANEL_DOMAIN must be a plain host name" ;; esac
    set_env PANEL_DOMAIN "$PANEL_DOMAIN"
    set_env PANEL_PROXY true
    set_env PANEL_BIND 127.0.0.1
    set_env APP_URL "https://$PANEL_DOMAIN"
    set_env PAAS_TRUSTED_PROXIES "172.16.0.0/12,10.0.0.0/8,192.168.0.0/16"
fi

docker compose up -d --wait

. ./.env
echo
echo "The panel is running at ${APP_URL}"
echo "Open it and create the first admin; the reverse proxy for your apps (ports 80 and 443) starts right after."
if [ -z "${PANEL_DOMAIN:-}" ]; then
    echo "If a firewall is on, allow ports 3000, 80 and 443 (for example: ufw allow 3000,80,443/tcp)."
    echo "The panel is served over plain HTTP. To give it HTTPS later:  sudo PANEL_DOMAIN=panel.example.com ./install.sh"
fi
