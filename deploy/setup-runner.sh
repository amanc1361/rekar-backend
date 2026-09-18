#!/usr/bin/env bash
#
# نصب یک رانر self-hosted گیت‌هاب روی این سرور.
#
#   setup-runner.sh <owner/repo> <registration-token>
#
# توکن ثبت‌نام کوتاه‌عمر است و از این مسیر گرفته می‌شود:
#   GitHub → repo → Settings → Actions → Runners → New self-hosted runner
#   (بخش Configure، مقدار جلوی --token)
#
# چون حساب amanc1361 یک User است و نه Organization، رانرها فقط در سطح مخزن
# ثبت می‌شوند؛ برای همین این اسکریپت برای هر دو مخزن جدا اجرا می‌شود.
set -euo pipefail

REPO="${1:?usage: $0 <owner/repo> <registration-token>}"
TOKEN="${2:?usage: $0 <owner/repo> <registration-token>}"
NAME="$(basename "$REPO")"
USER_NAME=github-runner
BASE="/opt/actions-runner/${NAME}"

# ── کاربر اختصاصی ────────────────────────────────────────────────
if ! id -u "$USER_NAME" >/dev/null 2>&1; then
  useradd -r -m -d /home/"$USER_NAME" -s /bin/bash "$USER_NAME"
fi
usermod -aG docker "$USER_NAME"

# رانر باید بتواند tag فعلی را در .env بنویسد و راز‌ها را برای compose بخواند.
getent group rekar-deploy >/dev/null || groupadd rekar-deploy
usermod -aG rekar-deploy "$USER_NAME"
install -d -o "$USER_NAME" -g rekar-deploy -m 775 /opt/rekar/deploy
# فایل‌های موجود هم باید مال رانر شوند، وگرنه مرحله‌ی «Sync deploy files»
# نمی‌تواند روی نسخه‌ی root-ownedِ قبلی بنویسد.
chown -R "$USER_NAME":rekar-deploy /opt/rekar/deploy
chgrp rekar-deploy /opt/platform/secrets/rekar.env /opt/platform/secrets/rekar-frontend.env
chmod 640          /opt/platform/secrets/rekar.env /opt/platform/secrets/rekar-frontend.env
chgrp rekar-deploy /opt/platform/secrets
chmod 750          /opt/platform/secrets

# ── دانلود رانر ──────────────────────────────────────────────────
install -d -o "$USER_NAME" -g "$USER_NAME" -m 755 "$BASE"
# آرشیو یک‌بار در /opt/actions-runner/runner.tar.gz کش می‌شود تا نصبِ رانر
# دوم دوباره ۲۱۶ مگابایت دانلود نکند — توکن ثبت‌نام فقط ۶۰ دقیقه اعتبار دارد.
CACHE=/opt/actions-runner/runner.tar.gz
if [ ! -f "$BASE/config.sh" ]; then
  if [ ! -f "$CACHE" ]; then
    VERSION="$(curl -fsSL https://api.github.com/repos/actions/runner/releases/latest | jq -r .tag_name)"
    curl -fsSL -o "$CACHE" \
      "https://github.com/actions/runner/releases/download/${VERSION}/actions-runner-linux-x64-${VERSION#v}.tar.gz"
  fi
  tar xzf "$CACHE" -C "$BASE"
  chown -R "$USER_NAME":"$USER_NAME" "$BASE"
fi

# رانر روی .NET اجرا می‌شود و بدون این کتابخانه‌ها config.sh شکست می‌خورد.
if [ -x "$BASE/bin/installdependencies.sh" ]; then
  "$BASE/bin/installdependencies.sh" >/dev/null 2>&1 || true
fi

# ── ثبت و اجرا به‌صورت سرویس ─────────────────────────────────────
# برچسب rekar همان چیزی است که در workflow با runs-on خواسته شده.
sudo -u "$USER_NAME" -- "$BASE/config.sh" \
  --unattended --replace \
  --url "https://github.com/${REPO}" \
  --token "$TOKEN" \
  --name "rekar-server-${NAME}" \
  --labels rekar \
  --work _work

# svc.sh حتماً باید از داخل پوشه‌ی خود رانر اجرا شود، وگرنه
# «Must run from runner root or install is corrupt» می‌دهد.
cd "$BASE"
./svc.sh install "$USER_NAME"
./svc.sh start
./svc.sh status
