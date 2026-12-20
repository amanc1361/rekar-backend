#!/usr/bin/env bash
set -euo pipefail
mfg_repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
mfg_container="rekar-mfg-tests-$$"
mfg_port="${MFG_TEST_PORT:-55440}"
mfg_image="${MFG_TEST_POSTGRES_IMAGE:-docker.arvancloud.ir/library/postgres:16}"
cleanup() { docker rm -f "$mfg_container" >/dev/null 2>&1 || true; }
trap cleanup EXIT INT TERM
# Only this script's uniquely named disposable container is created/removed.
docker run --name "$mfg_container" --label rekar.task=manufacturing-tests \
  --tmpfs /var/lib/postgresql/data -e POSTGRES_PASSWORD=mfg-local-test \
  -e POSTGRES_DB=rekar_mfg_test -p "127.0.0.1:${mfg_port}:5432" -d "$mfg_image" >/dev/null
mfg_ready=false
for mfg_attempt in {1..60}; do
  if docker exec "$mfg_container" pg_isready -h 127.0.0.1 -U postgres -d rekar_mfg_test >/dev/null 2>&1; then mfg_ready=true; break; fi
  sleep 1
done
if [[ "$mfg_ready" != true ]]; then printf '%s\n' 'Temporary PostgreSQL did not become ready' >&2; exit 1; fi
export REKAR_TEST_DB="postgres://postgres:mfg-local-test@127.0.0.1:${mfg_port}/rekar_mfg_test?sslmode=disable"
export MIGRATE_TEST_ADMIN="postgres://postgres:mfg-local-test@127.0.0.1:${mfg_port}/postgres?sslmode=disable"
export GOCACHE="${GOCACHE:-/tmp/rekar-go-cache}"
cd "$mfg_repo_root"
go run ./dev/manufacturing-test
go test -race -count=1 -timeout=120s ./internal/manufacturing/... ./internal/accounting/posting ./internal/inventory/usecase/transactions ./internal/migrate

go test -race -count=1 -timeout=120s -run TestSaleRespectsOpenOnlineOrderReservations ./internal/store/sale
