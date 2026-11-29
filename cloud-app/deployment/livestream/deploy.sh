#!/usr/bin/env bash
set -Eeuo pipefail

if [[ $# -lt 3 ]]; then
  echo "Usage: $0 <release_dir> <image_ref> <git_sha> [target_dir]" >&2
  exit 1
fi

RELEASE_DIR=$1
IMAGE_REF=$2
GIT_SHA=$3
TARGET_DIR=${4:-/opt/apps/kicau-livestream}

if [[ -z "${DOCKER_CONFIG:-}" && -d /opt/apps/kicau-mania/config/docker ]]; then
  export DOCKER_CONFIG=/opt/apps/kicau-mania/config/docker
fi

if [[ ! -d "$TARGET_DIR" ]]; then
  echo "Target directory does not exist: $TARGET_DIR" >&2
  exit 1
fi
if [[ ! -f "$TARGET_DIR/.env" || ! -f "$TARGET_DIR/livestream.env" ]]; then
  echo "Missing .env or livestream.env in $TARGET_DIR" >&2
  exit 1
fi

cp "$RELEASE_DIR/compose.yml" "$TARGET_DIR/compose.yml"
cp "$RELEASE_DIR/compose.multiarena.yml" "$TARGET_DIR/compose.multiarena.yml"
cp "$RELEASE_DIR/mediamtx.multiarena.yml" "$TARGET_DIR/mediamtx.multiarena.yml"

tmp_env=$(mktemp)
trap 'rm -f -- "$tmp_env"' EXIT
grep -v '^LIVESTREAM_IMAGE=' "$TARGET_DIR/.env" > "$tmp_env" || true
printf 'LIVESTREAM_IMAGE=%s\n' "$IMAGE_REF" >> "$tmp_env"
chmod 600 "$tmp_env"
mv "$tmp_env" "$TARGET_DIR/.env"

cd "$TARGET_DIR"
docker compose -f compose.yml -f compose.multiarena.yml config --quiet
docker compose -f compose.yml -f compose.multiarena.yml pull catalog
docker compose -f compose.yml -f compose.multiarena.yml up -d --no-build --force-recreate

printf '%s livestream-deploy %s %s\n' "$(date -u +%FT%TZ)" "$GIT_SHA" "$IMAGE_REF" >> "$TARGET_DIR/deployments.log"
