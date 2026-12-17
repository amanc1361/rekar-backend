#!/usr/bin/env bash
# Build the current local backend source, publish an immutable GHCR tag, and
# deploy only the Rekar API through the server's rollback-capable deploy.sh.
# Usage: REKAR_DEPLOY_TARGET=github-runner@87.107.129.23 ./deploy/manual-deploy.sh [tag]
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "${SCRIPT_DIR}/.." && pwd)"
IMAGE="${REKAR_API_IMAGE:-ghcr.io/amanc1361/rekar-backend}"
DEPLOY_TARGET="${REKAR_DEPLOY_TARGET:-github-runner@87.107.129.23}"
REMOTE_DEPLOY_DIR="${REKAR_REMOTE_DEPLOY_DIR:-/opt/rekar/deploy}"
GHCR_USER="${GHCR_USER:-amanc1361}"
GOPROXY_VALUE="${GOPROXY:-https://proxy.golang.org,direct}"
GOSUMDB_VALUE="${GOSUMDB:-sum.golang.org}"

command -v docker >/dev/null || { echo 'docker is required' >&2; exit 1; }
command -v ssh >/dev/null || { echo 'ssh is required' >&2; exit 1; }
command -v scp >/dev/null || { echo 'scp is required' >&2; exit 1; }
docker buildx version >/dev/null 2>&1 || { echo 'docker buildx is required' >&2; exit 1; }

commit="$(git -C "$REPO_ROOT" rev-parse --short=12 HEAD)"
tag="${1:-manual-${commit}-$(date -u +%Y%m%dT%H%M%SZ)}"
if [[ ! "$tag" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then
  echo "Invalid Docker tag: $tag" >&2
  exit 2
fi
if [[ ! "$GHCR_USER" =~ ^[A-Za-z0-9._-]+$ ]]; then
  echo 'GHCR_USER contains unsupported characters' >&2
  exit 2
fi
if [[ ! "$REMOTE_DEPLOY_DIR" =~ ^/[A-Za-z0-9_./-]+$ || "$REMOTE_DEPLOY_DIR" == *'..'* ]]; then
  echo 'REKAR_REMOTE_DEPLOY_DIR must be a simple absolute path' >&2
  exit 2
fi

echo "Backend source revision: $commit"
if [[ -n "$(git -C "$REPO_ROOT" status --porcelain)" ]]; then
  echo 'Working tree has local changes; the Docker build will include them:'
  git -C "$REPO_ROOT" status --short
fi
echo "Image: ${IMAGE}:${tag}"
echo "Server: ${DEPLOY_TARGET}"
echo 'This will build locally, push to GHCR, then update only rekar-api.'
read -r -p 'Continue? [y/N] ' answer
[[ "$answer" == [yY] || "$answer" == [yY][eE][sS] ]] || { echo 'Cancelled.'; exit 0; }

# Fail before spending time on a build if SSH trust/access or server paths are
# not ready. SSH uses the user's normal key and known_hosts; host checking stays on.
ssh -T -o BatchMode=yes "$DEPLOY_TARGET" \
  "test -d '$REMOTE_DEPLOY_DIR' && test -w '$REMOTE_DEPLOY_DIR' && test -f '$REMOTE_DEPLOY_DIR/rekar.compose.yml' && test -x '$REMOTE_DEPLOY_DIR/deploy.sh'"
remote_arch="$(ssh -T -o BatchMode=yes "$DEPLOY_TARGET" 'uname -m')"
[[ "$remote_arch" == 'x86_64' ]] || { echo "Expected x86_64 server, found: $remote_arch" >&2; exit 1; }

LOCAL_DOCKER_CONFIG="$(mktemp -d "${TMPDIR:-/tmp}/rekar-local-docker.XXXXXX")"
REMOTE_TMP=''
cleanup() {
  if [[ -n "$REMOTE_TMP" ]]; then
    ssh -T -o BatchMode=yes "$DEPLOY_TARGET" "rm -rf -- '$REMOTE_TMP'" >/dev/null 2>&1 || true
  fi
  DOCKER_CONFIG="$LOCAL_DOCKER_CONFIG" docker logout ghcr.io >/dev/null 2>&1 || true
  rm -rf -- "$LOCAL_DOCKER_CONFIG"
}
trap cleanup EXIT
chmod 700 "$LOCAL_DOCKER_CONFIG"
export DOCKER_CONFIG="$LOCAL_DOCKER_CONFIG"

if [[ -z "${GHCR_TOKEN:-}" ]]; then
  read -r -s -p 'GHCR PAT (read:packages + write:packages): ' GHCR_TOKEN
  printf '\n'
fi
[[ -n "$GHCR_TOKEN" ]] || { echo 'GHCR_TOKEN is required' >&2; exit 1; }

printf '%s' "$GHCR_TOKEN" | docker login ghcr.io --username "$GHCR_USER" --password-stdin
docker buildx build \
  --platform linux/amd64 \
  --pull \
  --build-arg "GOPROXY=${GOPROXY_VALUE}" \
  --build-arg "GOSUMDB=${GOSUMDB_VALUE}" \
  --tag "${IMAGE}:${tag}" \
  --push \
  "$REPO_ROOT"

# Credentials for the remote pull live in a unique temporary Docker config.
# This avoids racing with GitHub Actions or another manual deploy's docker login/logout.
REMOTE_TMP="$(ssh -T -o BatchMode=yes "$DEPLOY_TARGET" 'umask 077; mktemp -d /tmp/rekar-manual-deploy.XXXXXX')"
REMOTE_DOCKER_CONFIG="${REMOTE_TMP}/docker"
ssh -T -o BatchMode=yes "$DEPLOY_TARGET" "mkdir -m 700 '$REMOTE_DOCKER_CONFIG'"
printf '%s' "$GHCR_TOKEN" | ssh -T -o BatchMode=yes "$DEPLOY_TARGET" \
  "DOCKER_CONFIG='$REMOTE_DOCKER_CONFIG' docker login ghcr.io --username '$GHCR_USER' --password-stdin"
unset GHCR_TOKEN

scp -q -p "$SCRIPT_DIR/deploy.sh" "$SCRIPT_DIR/rekar.compose.yml" \
  "${DEPLOY_TARGET}:${REMOTE_TMP}/"
ssh -T -o BatchMode=yes "$DEPLOY_TARGET" bash -s -- \
  "$REMOTE_TMP" "$REMOTE_DOCKER_CONFIG" "$REMOTE_DEPLOY_DIR" "$tag" <<'REMOTE'
set -Eeuo pipefail
staging="$1"
docker_config="$2"
deploy_dir="$3"
tag="$4"
cleanup() {
  DOCKER_CONFIG="$docker_config" docker logout ghcr.io >/dev/null 2>&1 || true
  rm -rf -- "$staging"
}
trap cleanup EXIT
install -m 644 "$staging/rekar.compose.yml" "$deploy_dir/rekar.compose.yml"
install -m 755 "$staging/deploy.sh" "$deploy_dir/deploy.sh"
export DOCKER_CONFIG="$docker_config"
"$deploy_dir/deploy.sh" api "$tag"
REMOTE

REMOTE_TMP=''
echo "Deployment finished: ${IMAGE}:${tag}"
echo "Server check: ssh ${DEPLOY_TARGET} 'docker inspect -f \"{{.Config.Image}} {{.State.Health.Status}}\" rekar-api'"
