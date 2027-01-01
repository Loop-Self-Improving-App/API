#!/bin/sh
# Runs on the server. Usage: deploy.sh staging|production
set -eu

cd "/opt/loop/${1:?Usage: deploy.sh staging|production}"

compose() {
    docker compose --project-directory . -f ../deploy.compose.yml "$@"
}

compose pull --quiet backend
compose up -d

# Fail the deploy if the API or database is not ready.
address=$(compose port backend 8080)
curl --fail --silent --show-error --retry 10 --retry-connrefused \
    --retry-all-errors --retry-delay 2 "http://127.0.0.1:${address##*:}/health/ready"
