#!/usr/bin/env bash
#
# بکاپ شبانه‌ی همه‌ی دیتابیس‌های postgres مشترک.
#
# چرا لازم است: ماژول backup خودِ برنامه per-tenant و دستی است (خروجی zip
# برای یک شرکت) — یک قابلیت محصول است، نه بازیابی از فاجعه. اگر دیسک یا
# سرور از دست برود، آن به درد نمی‌خورد.
#
# بکاپ اول روی دیسک محلی نوشته می‌شود و بعد — اگر تنظیمات S3 موجود باشد —
# به باکت هم می‌رود. بکاپی که فقط روی همان دیسکِ دیتابیس باشد دقیقاً در
# سناریویی که برایش ساخته شده بی‌فایده است.
set -euo pipefail

BACKUP_DIR=/var/backups/postgres
RETENTION_DAYS=14
CONTAINER=platform-postgres
S3_ENV=/opt/platform/secrets/rekar.env
S3_PREFIX=platform-backups

log() { printf '%s %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*"; }

command -v docker >/dev/null || { log "خطا: docker پیدا نشد"; exit 1; }
docker inspect "$CONTAINER" >/dev/null 2>&1 || { log "خطا: کانتینر $CONTAINER نیست"; exit 1; }

mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

ADMIN="$(docker exec "$CONTAINER" printenv POSTGRES_USER)"
STAMP="$(date +%Y%m%d-%H%M%S)"

mapfile -t DBS < <(docker exec "$CONTAINER" psql -U "$ADMIN" -d postgres -tAc \
  "select datname from pg_database where not datistemplate and datname <> 'postgres'")

[ "${#DBS[@]}" -gt 0 ] || { log "خطا: هیچ دیتابیسی پیدا نشد"; exit 1; }

failed=0
made=()
for db in "${DBS[@]}"; do
  out="${BACKUP_DIR}/${db}-${STAMP}.sql.gz"
  # به tmp می‌نویسیم و بعد rename می‌کنیم تا اگر وسط کار قطع شد، فایل
  # نیمه‌کاره به‌عنوان بکاپ سالم جا نماند.
  if docker exec "$CONTAINER" pg_dump -U "$ADMIN" --no-owner --no-acl "$db" 2>/dev/null \
       | gzip -9 > "${out}.tmp"; then
    mv "${out}.tmp" "$out"
    chmod 600 "$out"
    made+=("$out")
    log "✓ ${db} → $(du -h "$out" | cut -f1)"
  else
    rm -f "${out}.tmp"
    log "✗ بکاپ ${db} شکست خورد"
    failed=1
  fi
done

# ── ارسال به S3 (اختیاری) ────────────────────────────────────────
if [ -r "$S3_ENV" ] && [ "${#made[@]}" -gt 0 ]; then
  v() { sed -n "s/^$1=//p" "$S3_ENV" | tail -1; }
  ENDPOINT="$(v STORAGE_S3_ENDPOINT)"; BUCKET="$(v STORAGE_S3_BUCKET)"
  if [ -n "$ENDPOINT" ] && [ -n "$BUCKET" ]; then
    CREDS="$(mktemp)"; chmod 600 "$CREDS"
    trap 'rm -f "$CREDS"' EXIT
    { echo "AWS_ACCESS_KEY_ID=$(v STORAGE_S3_ACCESS_KEY)"
      echo "AWS_SECRET_ACCESS_KEY=$(v STORAGE_S3_SECRET_KEY)"
      echo "AWS_DEFAULT_REGION=$(v STORAGE_S3_REGION)"; } > "$CREDS"
    for f in "${made[@]}"; do
      key="${S3_PREFIX}/$(date +%Y/%m)/$(basename "$f")"
      if docker run --rm --env-file "$CREDS" -v "$f":/dump.gz:ro amazon/aws-cli:latest \
           --endpoint-url "$ENDPOINT" s3api put-object \
           --bucket "$BUCKET" --key "$key" --body /dump.gz >/dev/null 2>&1; then
        log "✓ ارسال به S3: ${key}"
      else
        log "✗ ارسال ${key} به S3 شکست خورد"
        failed=1
      fi
    done
  fi
fi

# ── پاک‌سازی نسخه‌های قدیمی محلی ─────────────────────────────────
deleted="$(find "$BACKUP_DIR" -name '*.sql.gz' -mtime "+${RETENTION_DAYS}" -print -delete | wc -l)"
[ "$deleted" -gt 0 ] && log "پاک‌سازی: ${deleted} بکاپ قدیمی‌تر از ${RETENTION_DAYS} روز حذف شد"

log "حجم کل بکاپ‌های محلی: $(du -sh "$BACKUP_DIR" | cut -f1)"
exit "$failed"
