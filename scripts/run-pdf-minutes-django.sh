#!/usr/bin/env bash
# TODO 022. Use a pinned source archive and private network namespaces.
set -euo pipefail
umask 077
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
source_repo=${DTMAP_DATATRACKER_SOURCE:-"$repo/../datatracker"}
revision=${DTMAP_DATATRACKER_REVISION:-dc80ea9dd0847da0eedc375bed22884a6439379f}
[[ $revision =~ ^[0-9a-f]{40}$ ]]
[[ $(git -C "$source_repo" rev-parse --verify "$revision^{commit}") == "$revision" ]]
binary=$(realpath -- "${1:?Pass a freshly built dtmap binary}")
mode=${2:-native}
[[ $mode == native || $mode == adapter || $mode == native-formats || $mode == adapter-formats || $mode == impact || $mode == guarded || $mode == transition || $mode == guard-locks || $mode == shared-pdf || $mode == one-peer-replacement ]]
if [[ $mode == guarded || $mode == transition || $mode == guard-locks || $mode == shared-pdf ]]; then
    : "${DTMAP_DATATRACKER_REVISION:?Pass the full implemented guarded Minutes commit explicitly}"
    command -v pandoc >/dev/null
fi
if [[ $mode == one-peer-replacement ]]; then
    : "${DTMAP_DATATRACKER_REVISION:?Pass the full implemented one-peer replacement commit explicitly}"
fi
app_image=$(docker image inspect -f '{{.Id}}' "${DTMAP_APP_IMAGE:-datatracker-app:latest}")
pg_image=$(docker image inspect -f '{{.Id}}' "${DTMAP_POSTGRES_IMAGE:-postgres:17-alpine}")
runtime=$(mktemp -d /tmp/jjparallel-map.XXXXXXXX)
pg="jjparallel-map-db-${runtime##*.}"
app="jjparallel-map-app-${runtime##*.}"
pg_id=

cleanup() {
    status=$?
    trap - EXIT
    cleanup_ok=yes
    if [[ -n $pg_id ]]; then
        docker rm -f "$pg_id" >/dev/null || cleanup_ok=no
    fi
    if docker container inspect "$app" >/dev/null 2>&1; then
        cleanup_ok=no
    fi
    if [[ $cleanup_ok == yes ]]; then
        rm -r -- "$runtime" || cleanup_ok=no
    fi
    printf 'runtime=%s cleanup=%s status=%s\n' "$runtime" "$cleanup_ok" "$status" >&2
    [[ $cleanup_ok == yes ]] || exit 1
    exit "$status"
}
trap cleanup EXIT

mkdir "$runtime/source" "$runtime/proof" "$runtime/proof"/{socket,tmp,materials,home,MCP}
chmod 777 "$runtime/proof/socket"
git -C "$source_repo" archive "$revision" | tar -x -C "$runtime/source"
cp "$repo/scripts/fixtures/pdf-minutes-settings.py" "$runtime/proof/settings_pdf_minutes.py"
cp "$repo/scripts/probe-pdf-minutes-django.py" "$runtime/proof/probe.py"
if [[ $mode == native-formats || $mode == impact ]]; then
    cp "$repo/scripts/probe-minutes-native-formats.py" "$runtime/proof/native_formats_probe.py"
fi
if [[ $mode == adapter || $mode == adapter-formats ]]; then
    cp "$repo/scripts/probe-pdf-minutes-adapter.py" "$runtime/proof/pdf_adapter_probe.py"
    cp "$binary" "$runtime/proof/dtmap"
fi
if [[ $mode == impact ]]; then
    cp "$binary" "$runtime/proof/dtmap"
fi
if [[ $mode == guarded || $mode == transition || $mode == guard-locks || $mode == shared-pdf || $mode == one-peer-replacement ]]; then
    cp "$repo/scripts/probe-minutes-guarded.py" "$runtime/proof/guarded_probe.py"
    cp "$binary" "$runtime/proof/dtmap"
fi
if [[ $mode == transition ]]; then
    cp "$repo/scripts/probe-minutes-transition.py" "$runtime/proof/transition_probe.py"
fi
if [[ $mode == guard-locks ]]; then
    cp "$repo/scripts/probe-minutes-guard-locks.py" "$runtime/proof/guard_locks_probe.py"
fi
if [[ $mode == shared-pdf ]]; then
    cp "$repo/scripts/probe-minutes-shared-pdf.py" "$runtime/proof/shared_pdf_probe.py"
fi
if [[ $mode == one-peer-replacement ]]; then
    cp "$repo/scripts/probe-minutes-one-peer-replacement.py" "$runtime/proof/replacement_probe.py"
fi

printf 'datatracker=%s app_image=%s postgres_image=%s\n' "$revision" "$app_image" "$pg_image" >&2
export PROOF_ROOT="$runtime/proof"
export FIXTURE_SCRIPT="$repo/scripts/check-minutes-derivatives.py"
python3 -c 'import os, runpy, sys; from pathlib import Path; runpy.run_path(os.environ["FIXTURE_SCRIPT"])["docx"](Path(os.environ["PROOF_ROOT"]) / "MCP/mcp-fictional.docx", embedded_image=sys.argv[1] != "guarded")' "$mode"
printf '%s\n' '{"source_name":"mcp-fictional","material_kind":"minutes","target":{"base_url":"http://127.0.0.1:18746","group":"map-pdf","meeting":"interim-2027-map-pdf-01","session":"260922"}}' >"$runtime/proof/map.jsonl"
"$binary" inventory --mcp-root "$runtime/proof/MCP" --output-dir "$runtime/proof/catalog" >&2
if [[ $mode == guarded ]]; then
    printf '%s\n' '{"source_name":"mcp-fictional","material_kind":"minutes","target":{"base_url":"http://127.0.0.1:18746","group":"map-pdf","meeting":"interim-2027-map-htm-01","session":"260923"}}' >"$runtime/proof/map-guarded-htm.jsonl"
    mkdir "$runtime/proof/MCP-revised"
    python3 -c 'import os, runpy; from pathlib import Path; runpy.run_path(os.environ["FIXTURE_SCRIPT"])["docx"](Path(os.environ["PROOF_ROOT"]) / "MCP-revised/mcp-fictional.docx", revised=True, embedded_image=False)'
    "$binary" inventory --mcp-root "$runtime/proof/MCP-revised" --output-dir "$runtime/proof/catalog-revised" >&2
    for variant in original revised; do
        source_bundle=MCP
        catalog_bundle=catalog
        if [[ $variant == revised ]]; then
            source_bundle=MCP-revised
            catalog_bundle=catalog-revised
        fi
        for extension in html htm; do
            mapping=map.jsonl
            output="prepared-guarded-$extension-$variant"
            if [[ $extension == htm ]]; then
                mapping=map-guarded-htm.jsonl
            elif [[ $variant == original ]]; then
                output=prepared
            fi
            "$binary" minutes plan --mcp-root "$runtime/proof/$source_bundle" \
                --catalog "$runtime/proof/$catalog_bundle/catalog.jsonl" --mapping "$runtime/proof/$mapping" \
                --source-name mcp-fictional --minutes-format html --publish-minutes-format html \
                --output-dir "$runtime/proof/$output" >&2
        done
    done
else
    "$binary" minutes plan --mcp-root "$runtime/proof/MCP" \
        --catalog "$runtime/proof/catalog/catalog.jsonl" --mapping "$runtime/proof/map.jsonl" \
        --source-name mcp-fictional --minutes-format pdf --publish-minutes-format pdf \
        --output-dir "$runtime/proof/prepared" >&2
fi
if [[ $mode == transition || $mode == guard-locks ]]; then
    "$binary" minutes plan --mcp-root "$runtime/proof/MCP" \
        --catalog "$runtime/proof/catalog/catalog.jsonl" --mapping "$runtime/proof/map.jsonl" \
        --source-name mcp-fictional --minutes-format text --publish-minutes-format text \
        --output-dir "$runtime/proof/prepared-transition-txt" >&2
fi
if [[ $mode == impact ]]; then
    printf '%s\n' '{"source_name":"mcp-fictional","material_kind":"minutes","target":{"base_url":"http://127.0.0.1:18746","group":"map-pdf","meeting":"interim-2027-map-shared","session":"260925"}}' >"$runtime/proof/map-impact-shared.jsonl"
    printf '%s\n' '{"source_name":"mcp-fictional","material_kind":"minutes","target":{"base_url":"http://127.0.0.1:18746","group":"map-pdf","meeting":"interim-2027-map-txt","session":"260926"}}' >"$runtime/proof/map-impact-format.jsonl"
    for case_id in shared format; do
        "$binary" minutes plan --mcp-root "$runtime/proof/MCP" \
            --catalog "$runtime/proof/catalog/catalog.jsonl" --mapping "$runtime/proof/map-impact-$case_id.jsonl" \
            --source-name mcp-fictional --minutes-format pdf --publish-minutes-format pdf \
            --output-dir "$runtime/proof/prepared-impact-$case_id" >&2
    done
fi
if [[ $mode == adapter || $mode == adapter-formats || $mode == shared-pdf || $mode == one-peer-replacement ]]; then
    if [[ $mode == adapter || $mode == adapter-formats ]]; then
        printf '%s\n' '{"source_name":"mcp-fictional","material_kind":"minutes","target":{"base_url":"http://127.0.0.1:18746","group":"map-pdf","meeting":"interim-2027-map-pdf-02","session":"260923"}}' >"$runtime/proof/map-lost.jsonl"
        "$binary" minutes plan --mcp-root "$runtime/proof/MCP" \
            --catalog "$runtime/proof/catalog/catalog.jsonl" --mapping "$runtime/proof/map-lost.jsonl" \
            --source-name mcp-fictional --minutes-format pdf --publish-minutes-format pdf \
            --output-dir "$runtime/proof/prepared-lost" >&2
    fi
    mkdir "$runtime/proof/MCP-revised"
    python3 -c 'import os, runpy; from pathlib import Path; runpy.run_path(os.environ["FIXTURE_SCRIPT"])["docx"](Path(os.environ["PROOF_ROOT"]) / "MCP-revised/mcp-fictional.docx", revised=True)'
    "$binary" inventory --mcp-root "$runtime/proof/MCP-revised" --output-dir "$runtime/proof/catalog-revised" >&2
    for case_id in first lost; do
        mapping=map.jsonl
        if [[ $case_id == lost ]]; then
            [[ $mode == adapter || $mode == adapter-formats ]] || continue
            mapping=map-lost.jsonl
        fi
        "$binary" minutes plan --mcp-root "$runtime/proof/MCP-revised" \
            --catalog "$runtime/proof/catalog-revised/catalog.jsonl" --mapping "$runtime/proof/$mapping" \
            --source-name mcp-fictional --minutes-format pdf --publish-minutes-format pdf \
            --output-dir "$runtime/proof/prepared-revised-$case_id" >&2
    done
fi
if [[ $mode == one-peer-replacement ]]; then
    printf '%s\n' '{"source_name":"mcp-fictional","material_kind":"minutes","target":{"base_url":"http://127.0.0.1:18746","group":"map-pdf","meeting":"interim-2027-map-pdf-01","session":"260923"}}' >"$runtime/proof/map-replacement-peer.jsonl"
    "$binary" minutes plan --mcp-root "$runtime/proof/MCP-revised" \
        --catalog "$runtime/proof/catalog-revised/catalog.jsonl" --mapping "$runtime/proof/map-replacement-peer.jsonl" \
        --source-name mcp-fictional --minutes-format pdf --publish-minutes-format pdf \
        --output-dir "$runtime/proof/prepared-replacement-peer" >&2
fi
if [[ $mode == adapter-formats ]]; then
    command -v pandoc >/dev/null
    printf '%s\n' '{"source_name":"mcp-fictional","material_kind":"minutes","target":{"base_url":"http://127.0.0.1:18746","group":"map-pdf","meeting":"interim-2027-map-txt-01","session":"260924"}}' >"$runtime/proof/map-text.jsonl"
    for variant in original revised; do
        source_bundle=MCP
        catalog_bundle=catalog
        if [[ $variant == revised ]]; then
            source_bundle=MCP-revised
            catalog_bundle=catalog-revised
        fi
        "$binary" minutes plan --mcp-root "$runtime/proof/$source_bundle" \
            --catalog "$runtime/proof/$catalog_bundle/catalog.jsonl" --mapping "$runtime/proof/map-text.jsonl" \
            --source-name mcp-fictional --minutes-format text --publish-minutes-format text \
            --output-dir "$runtime/proof/prepared-text-$variant" >&2
    done
fi

pg_id=$(docker run -d --name "$pg" --network none \
    --tmpfs /var/lib/postgresql/data:rw,size=384m \
    --mount "type=bind,source=$runtime/proof/socket,target=/fixture-socket" \
    -e POSTGRES_USER=jjparallel_map -e POSTGRES_DB=jjparallel_map \
    -e POSTGRES_HOST_AUTH_METHOD=trust "$pg_image" -c listen_addresses= \
    -c unix_socket_directories=/var/run/postgresql,/fixture-socket -c shared_buffers=32MB)
ready=0
for ((i=0; i<60; i++)); do
    if docker exec "$pg_id" sh -c '[ "$(cat /proc/1/comm)" = postgres ] && pg_isready -h /fixture-socket -U jjparallel_map -d jjparallel_map' >/dev/null 2>&1; then
        ready=1
        break
    fi
    sleep 0.5
done
[[ $ready == 1 ]]
docker exec "$pg_id" psql -U jjparallel_map -d template1 -v ON_ERROR_STOP=1 \
    -c 'CREATE EXTENSION IF NOT EXISTS citext; CREATE EXTENSION IF NOT EXISTS hstore; CREATE EXTENSION IF NOT EXISTS pg_trgm;' >&2

# Create local Django settings in the disposable source copy only.
printf '%s\n' "SECRET_KEY = 'fictional-disposable-pdf-proof-only'" "SERVER_MODE = 'test'" 'TEST_CODE_COVERAGE_CHECKER = None' >"$runtime/source/ietf/settings_local.py"
docker run --rm --name "$app" --network none --user "$(id -u):$(id -g)" \
    --mount "type=bind,source=$runtime/source,target=/workspace,readonly" \
    --mount "type=bind,source=$runtime/proof,target=/proof" \
    --mount "type=bind,source=$runtime/proof,target=$runtime/proof" \
    --workdir /workspace --entrypoint python \
    -e DTMAP_PDF_MINUTES_PROOF=1 -e DJANGO_SETTINGS_MODULE=settings_pdf_minutes \
    -e DTMAP_PDF_MODE="$mode" -e DTMAP_BUNDLE_ROOT="$runtime/proof" \
    -e PYTHONPATH=/proof:/workspace:/workspace/ietf:/home/dev/.local/lib/python3.12/site-packages \
    -e PYTHONDONTWRITEBYTECODE=1 -e HOME=/proof/home -e TMPDIR=/proof/tmp \
    "$app_image" /proof/probe.py
