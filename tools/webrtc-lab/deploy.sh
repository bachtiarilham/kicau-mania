#!/usr/bin/env bash
set -Eeuo pipefail

operation=${1:?Usage: deploy.sh deploy|rollback release_dir}
release=${2:?Missing release directory}
root=/opt/apps/kicau-webrtc-lab
active="$root/current"
gateway=/opt/infra/nginx/conf.d/frontends.conf
gateway_container=global_reverse_proxy
url=https://dev.megaallstararena.com/webrtc-lab/

case "$operation" in
  deploy|rollback) ;;
  *) echo "Unknown operation: $operation" >&2; exit 1 ;;
esac

umask 077
mkdir -p "$root"
exec 9>"$root/deployment.lock"
flock -x 9

compose() {
  docker compose -p kicau-webrtc-lab --project-directory "$active" -f "$active/compose.yml" --env-file "$active/.env" "$@"
}

gateway_edit() {
  local mode=$1 backup
  backup=$(mktemp "$root/gateway.XXXXXXXX")
  cp --preserve=mode,ownership "$gateway" "$backup"
  if ! python3 "$release/gateway.py" "$mode" "$gateway" "$release/gateway-location.conf"; then
    rm -f "$backup"
    return 1
  fi
  if ! docker exec "$gateway_container" nginx -t || ! docker exec "$gateway_container" nginx -s reload; then
    cp --preserve=mode,ownership "$backup" "$gateway"
    docker exec "$gateway_container" nginx -t && docker exec "$gateway_container" nginx -s reload || true
    rm -f "$backup"
    return 1
  fi
  rm -f "$backup"
}

firewall_active() {
  command -v ufw >/dev/null 2>&1 && ufw status | grep -q '^Status: active'
}

open_firewall() {
  if firewall_active; then
    local port status
    status=$(ufw status)
    for port in 18890 18189; do
      if ! awk -v rule="$port/udp" '$1 == rule {found=1} END {exit !found}' <<< "$status"; then
        ufw allow "$port/udp" comment 'kicau-webrtc-lab'
      fi
    done
  fi
}

close_firewall() {
  if firewall_active; then
    local rules number
    rules=$(ufw status numbered | awk '/# kicau-webrtc-lab[[:space:]]*$/ {gsub(/[][]/,"",$0); print $1}' | sort -rn)
    for number in $rules; do
      ufw --force delete "$number"
    done
  fi
}

rollback() {
  gateway_edit rollback || return 1
  if [[ -f "$active/compose.yml" && -f "$active/.env" ]]; then
    compose down || return 1
  fi
  close_firewall || return 1
  if [[ -d "$active" ]]; then
    printf '%s rollback\n' "$(date -u +%FT%TZ)" >> "$root/deployments.log"
  fi
}

if [[ $operation == rollback ]]; then
  rollback
  echo "WebRTC lab rolled back"
  exit 0
fi

IFS= read -r ice_host
IFS= read -r passphrase
[[ $ice_host =~ ^[a-zA-Z0-9.-]+$ && $passphrase =~ ^[A-Za-z0-9_-]{32,79}$ ]] || {
  echo "Invalid lab ICE host or SRT passphrase" >&2
  exit 1
}

test -f "$gateway"
docker exec "$gateway_container" nginx -t
docker network inspect web_gateway >/dev/null
mkdir -p "$active"
for file in compose.yml mediamtx.yml Dockerfile nginx.conf index.html player.js style.css publish.cjs; do
  install -m 0644 "$release/$file" "$active/$file"
done

env_tmp=$(mktemp "$active/env.XXXXXXXX")
printf 'ICE_HOST=%s\nSRT_PASSPHRASE=%s\nICE_PORT=18189\nSRT_PORT=18890\nSRT_MIN_LATENCY=120ms\nGATEWAY_NETWORK=web_gateway\n' "$ice_host" "$passphrase" > "$env_tmp"
chmod 600 "$env_tmp"
mv "$env_tmp" "$active/.env"
unset passphrase

compose config --quiet
compose build web
compose pull media

cleanup_failed_deploy() {
  local result=$?
  trap - ERR
  echo "Deploy failed; rolling back the experiment" >&2
  compose ps || true
  compose logs --no-color --tail=50 web || true
  rollback || echo "Automatic lab rollback failed; run rollback manually" >&2
  exit "$result"
}

trap cleanup_failed_deploy ERR
compose up -d --no-build
web_ready=false
for attempt in {1..10}; do
  if compose exec -T web wget -qO- http://127.0.0.1/ | grep -q '<title>WebRTC Latency Lab</title>'; then
    web_ready=true
    break
  fi
  sleep 2
done
if [[ $web_ready != true ]]; then
  echo "Lab web container did not serve index.html" >&2
  false
fi
open_firewall
gateway_edit deploy

for attempt in {1..15}; do
  if curl --silent --show-error --fail --connect-timeout 5 --max-time 10 "$url" | grep -q '<title>WebRTC Latency Lab</title>'; then
    printf '%s deploy %s\n' "$(date -u +%FT%TZ)" "$(basename "$release")" >> "$root/deployments.log"
    trap - ERR
    echo "WebRTC lab available: $url"
    exit 0
  fi
  sleep 2
done

echo "Lab endpoint did not pass readiness check" >&2
false
