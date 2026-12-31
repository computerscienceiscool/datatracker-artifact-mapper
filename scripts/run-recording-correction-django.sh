#!/usr/bin/env bash
# Native fork tests only: private archive/database; no shared app start or media upload.
set -euo pipefail
repo=/home/jj/lab/cswg/datatracker
revision=3c2e694501f4e159ea3241ed37180eaedce45747
evidence=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
binary=$(realpath -- "${1:?Pass the compiled dtmap binary path}")
[[ -x $binary ]]
docker image inspect datatracker-app:latest postgres:17-alpine >/dev/null
runtime=$(mktemp -d /tmp/dtmap-recording-correction-django.XXXXXXXX)
pg=dtmap-recording-correction-$(basename "$runtime" | tr '[:upper:]' '[:lower:]')
app=$pg-app
pg_created=0

cleanup() {
    status=$?
    trap - EXIT
    docker rm -f "$app" >/dev/null 2>&1 || true
    if [[ $pg_created == 1 ]]; then
        docker rm -f "$pg" >/dev/null
    fi
    # Keep the private directory for result collection by the coordinator.
    printf 'PROOF_RUNTIME=%s\nPROOF_STATUS=%s\n' "$runtime" "$status"
    exit "$status"
}
trap cleanup EXIT

mkdir "$runtime/source" "$runtime/proof" "$runtime/proof/socket" "$runtime/proof/tmp" "$runtime/proof/materials" "$runtime/proof/home"
chmod 777 "$runtime/proof/socket"
git -C "$repo" archive "$revision" | tar -x -C "$runtime/source"
cat > "$runtime/source/ietf/settings_local.py" <<'PY'
SECRET_KEY = 'fictional-disposable-recording-correction-proof-only'
SERVER_MODE = 'test'
TEST_CODE_COVERAGE_CHECKER = None
PY
cp "$evidence/fixtures/recording-correction-settings.py" "$runtime/proof/settings_dtmap_recording_correction.py"
cp "$evidence/probe-recording-correction-django.py" "$runtime/proof/probe.py"
cp "$binary" "$runtime/proof/dtmap"
chmod 755 "$runtime/proof/dtmap"
docker run -d --name "$pg" --network none \
    --tmpfs /var/lib/postgresql/data:rw,size=384m \
    --mount "type=bind,source=$runtime/proof/socket,target=/fixture-socket" \
    -e POSTGRES_USER=recording_correction -e POSTGRES_DB=recording_correction \
    -e POSTGRES_HOST_AUTH_METHOD=trust \
    postgres:17-alpine -c listen_addresses= \
    -c unix_socket_directories=/var/run/postgresql,/fixture-socket \
    -c shared_buffers=32MB >/dev/null
pg_created=1
ready=0
for ((i=0; i<60; i++)); do
    # The image briefly runs a temporary server before execing the final one.
    if docker exec "$pg" sh -c \
        '[ "$(cat /proc/1/comm)" = postgres ] && pg_isready -h /fixture-socket -U recording_correction -d recording_correction' >/dev/null 2>&1; then
        ready=1
        break
    fi
    sleep 0.5
done
[[ $ready == 1 ]]
docker exec "$pg" psql -U recording_correction -d template1 -v ON_ERROR_STOP=1 \
    -c 'CREATE EXTENSION IF NOT EXISTS citext; CREATE EXTENSION IF NOT EXISTS hstore; CREATE EXTENSION IF NOT EXISTS pg_trgm;' >/dev/null

run_probe() {
    docker run --rm --name "$app" --network none --user "$(id -u):$(id -g)" \
        --mount "type=bind,source=$runtime/source,target=/workspace,readonly" \
        --mount "type=bind,source=$runtime/proof,target=/proof" \
        --workdir /workspace --entrypoint python \
        -e DTMAP_RECORDING_CORRECTION_PROOF=1 \
        -e DJANGO_SETTINGS_MODULE=settings_dtmap_recording_correction \
        -e PYTHONPATH=/proof:/workspace:/workspace/ietf:/home/dev/.local/lib/python3.12/site-packages \
        -e PYTHONDONTWRITEBYTECODE=1 -e HOME=/proof/home -e TMPDIR=/proof/tmp \
        datatracker-app:latest /proof/probe.py "$@"
}
run_probe --native-tests > "$runtime/proof/native-tests.log" 2>&1
run_probe > "$runtime/proof/django.log" 2>&1
printf 'RECORDING_CORRECTION_DJANGO_COMPLETE\n'
