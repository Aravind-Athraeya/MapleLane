#!/bin/sh
# Waits for Postgres, runs the migrations, then starts the service.
#
# Used as the container entrypoint, following Brahmi's scripts/migrate.sh.
# Running it by hand works too, as long as goose is on PATH.
set -e

HOST="${MAPLELANE_DB_HOST:-localhost}"
PORT="${MAPLELANE_DB_PORT:-5432}"
USER="${MAPLELANE_DB_USER:-postgres}"
NAME="${MAPLELANE_DB_NAME:-maplelane}"

echo "waiting for postgres at $HOST:$PORT"
until pg_isready -h "$HOST" -p "$PORT" -U "$USER" >/dev/null 2>&1; do
    sleep 1
done

echo "running migrations"
goose -dir ./pkg/db/migration postgres \
    "host=$HOST port=$PORT user=$USER password=$MAPLELANE_DB_PASSWORD dbname=$NAME sslmode=disable" \
    up

echo "starting maplelane"
exec ./main
