#!/usr/bin/env bash
set -Eeuo pipefail

if [[ $# -lt 2 ]]; then
  echo "Usage: $0 <release_dir> <git_sha> [target_dir]" >&2
  exit 1
fi

RELEASE_DIR=$1
GIT_SHA=$2
TARGET_DIR=${3:-/opt/apps/kicau-seaweedfs}

if [[ ! -d "$TARGET_DIR" ]]; then
  echo "Target directory does not exist: $TARGET_DIR" >&2
  exit 1
fi
if [[ ! -f "$TARGET_DIR/s3.json" ]]; then
  echo "Missing s3.json in $TARGET_DIR" >&2
  exit 1
fi

cp "$RELEASE_DIR/compose.yml" "$TARGET_DIR/compose.yml"

cd "$TARGET_DIR"
docker compose -f compose.yml config --quiet
docker compose -f compose.yml pull seaweedfs
docker compose -f compose.yml up -d --force-recreate

printf '%s storage-deploy %s\n' "$(date -u +%FT%TZ)" "$GIT_SHA" >> "$TARGET_DIR/deployments.log"
