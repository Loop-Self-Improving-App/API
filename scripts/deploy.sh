#!/bin/sh
set -eu

: "${BACKEND_IMAGE:?Set BACKEND_IMAGE to the published image}"
export BACKEND_IMAGE

cd /opt/loop
docker compose -f compose.deploy.yaml pull backend
docker compose -f compose.deploy.yaml up -d --no-build backend

# Fail the deploy if the API or database is not ready.
curl --fail --silent --show-error --retry 10 --retry-connrefused \
    --retry-all-errors --retry-delay 2 http://127.0.0.1:8080/health/ready