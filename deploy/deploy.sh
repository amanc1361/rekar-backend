#!/usr/bin/env bash
#
# استقرار یک کامپوننت rekar با تگ مشخص.
#
#   deploy.sh api      <tag>
#   deploy.sh frontend <tag>
#
# تگ فعلیِ هر کامپوننت در /opt/rekar/deploy/.env نگه داشته می‌شود تا اجرای
# دوباره‌ی compose، کامپوننتِ دیگر را به latest برنگرداند. اگر کانتینر جدید
# سالم نشد، به تگ قبلی برمی‌گردیم — یعنی یک build خراب سایت را پایین نمی‌آورد.
set -euo pipefail

DEPLOY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="${DEPLOY_DIR}/.env"
COMPOSE_FILE="${DEPLOY_DIR}/rekar.compose.yml"
HEALTH_TIMEOUT=240

compose() { docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" "$@"; }

component="${1:-}"
tag="${2:-}"

case "$component" in
  api)      var=REKAR_API_TAG;      service=rekar-api ;;
  frontend) var=REKAR_FRONTEND_TAG; service=rekar-frontend ;;
  *) echo "usage: $0 {api|frontend} <tag>" >&2; exit 2 ;;
esac
[[ -n "$tag" ]] || { echo "usage: $0 {api|frontend} <tag>" >&2; exit 2; }

touch "$ENV_FILE"
previous="$(sed -n "s/^${var}=//p" "$ENV_FILE" | tail -1)"

set_tag() {
  local value="$1" tmp
  tmp="$(mktemp)"
  grep -v "^${var}=" "$ENV_FILE" > "$tmp" || true
  echo "${var}=${value}" >> "$tmp"
  mv "$tmp" "$ENV_FILE"
}

# منتظر می‌مانیم تا healthcheck خودِ ایمیج سبز شود. کانتینری که بدون
# healthcheck است بلافاصله قبول می‌شود.
wait_healthy() {
  local name="$1" deadline=$((SECONDS + HEALTH_TIMEOUT)) state health
  while (( SECONDS < deadline )); do
    state="$(docker inspect -f '{{.State.Status}}' "$name" 2>/dev/null || echo missing)"
    health="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$name" 2>/dev/null || echo none)"
    case "$state/$health" in
      running/healthy|running/none) return 0 ;;
      exited/*|dead/*) return 1 ;;
    esac
    sleep 3
  done
  return 1
}

echo "→ استقرار ${component} با تگ ${tag} (تگ قبلی: ${previous:-<ندارد>})"
set_tag "$tag"
compose pull "$service"
compose up -d --remove-orphans

if wait_healthy "$service"; then
  echo "✓ ${service} سالم است."
  # دیسک سرور ۴۰ گیگ آزاد دارد و هر deploy یک ایمیج جا می‌گذارد.
  docker image prune -f --filter "until=168h" >/dev/null 2>&1 || true
  exit 0
fi

echo "✗ ${service} سالم نشد. آخرین لاگ‌ها:" >&2
docker logs --tail 80 "$service" 2>&1 >&2 || true

if [[ -n "$previous" && "$previous" != "$tag" ]]; then
  echo "→ بازگشت به تگ ${previous}" >&2
  set_tag "$previous"
  compose up -d --remove-orphans
  wait_healthy "$service" && echo "✓ بازگشت انجام شد؛ نسخه‌ی قبلی بالاست." >&2
else
  echo "! تگ قبلی‌ای برای بازگشت وجود ندارد." >&2
fi
exit 1
