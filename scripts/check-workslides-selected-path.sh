#!/usr/bin/env bash
# Exercise the pinned producer and mapper with an entirely fictional deck.
set -euo pipefail
umask 077
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
source_repo=${WORKSLIDES_SOURCE:-"$repo/../workslides"}
pin=e3367d9d81985572cde893c67d3bb2ce56016b2f
runtime=$(mktemp -d "$repo/.jjparallel-map-workslides.XXXXXXXX")
trap 'rm -r -- "$runtime"' EXIT

producer="$runtime/producer"
deck="$runtime/deck"
mkdir "$producer" "$deck" "$deck/exported files"
git -C "$source_repo" archive "$pin" | tar -x -C "$producer"
export GOPROXY=off
(cd "$producer" && go build -o "$runtime/workslides" .)
(cd "$repo" && go build -o "$runtime/dtmap" ./cmd/dtmap)
printf '%s\n' '# Fictional deck' '<!-- workslides-metadata' 'meeting_context:' \
    '  source_type: mcp' '  source_name: mcp-fictional-selected-path' '-->' >"$deck/README.md"
printf '%s\n' '%PDF-1.4 fictional selected bytes' >"$deck/exported files/talk deck.pdf"
printf '%s\n' '%PDF-1.4 different conventional bytes' >"$deck/presentation.pdf"
printf '%s\n' '<p>Selected audience page</p>' >"$deck/exported files/talk page.html"
printf '%s\n' '<p>Different conventional page</p>' >"$deck/index.html"
jq -n '{
    title:"Fictional reviewed title", presenters:["Fictional presenter"],
    summary:"Fictional reviewed abstract.", summary_status:"human-approved",
    artifacts:{pdf:"exported files/talk deck.pdf",html:"exported files/talk page.html"}
}' >"$deck/presentation.json"
printf '%s\n' '{"source_name":"mcp-fictional-selected-path","target":{"base_url":"http://127.0.0.1:18746","group":"fictional","meeting":"fictional-meeting","session":"260924"}}' >"$runtime/targets.jsonl"

selected=$(sha256sum "$deck/exported files/talk deck.pdf" | cut -d ' ' -f1)
fallback=$(sha256sum "$deck/presentation.pdf" | cut -d ' ' -f1)
html=$(sha256sum "$deck/exported files/talk page.html" | cut -d ' ' -f1)
[[ $selected != "$fallback" ]]
"$runtime/workslides" metadata "$deck/README.md"
"$runtime/workslides" metadata --validate "$deck/README.md"
jq -e --arg selected "$selected" --arg html "$html" '
    .artifacts.pdf == "exported files/talk deck.pdf" and
    .artifacts.html == "exported files/talk page.html" and
    .artifact_sha256.pdf == $selected and .artifact_sha256.html == $html and
    .meeting_context == {source_type:"mcp",source_name:"mcp-fictional-selected-path"}
' "$deck/presentation.json" >/dev/null
cp "$deck/presentation.json" "$runtime/validated.json"

plan() {
    "$runtime/dtmap" plan --manifest "$deck/presentation.json" --kind slides \
        --target-map "$runtime/targets.jsonl" --output-dir "$runtime/$1"
}

plan accepted
jq -e --arg selected "$selected" --arg path "$deck/exported files/talk deck.pdf" '
    .eligible_for_upload and (.target.verified_online | not) and
    .artifact.path == $path and .artifact.sha256 == $selected and
    .artifact.declared_hash_verified and
    .target.meeting == "fictional-meeting" and .target.session == "260924" and
    .target_map.record.source_name == "mcp-fictional-selected-path" and
    .mapping.title == "Fictional reviewed title" and (.mapping | has("presenters") | not) and
    .retained_metadata.presenters == ["Fictional presenter"] and
    .retained_metadata.meeting_context == {source_type:"mcp",source_name:"mcp-fictional-selected-path"}
' "$runtime/accepted/submission-plan.json" >/dev/null

rejected() {
    local label=$1 expected=$2 code=0
    plan "$label" >"$runtime/output" 2>"$runtime/error" || code=$?
    if [[ $code != 2 || -e "$runtime/$label/submission-plan.json" ]] ||
        ! rg -qi -- "$expected" "$runtime/error"; then
        printf 'Unexpected result for %s (exit %s)\n' "$label" "$code" >&2
        cat "$runtime/error" >&2
        return 1
    fi
    printf '%s: exit %s, no plan\n' "$label" "$code"
}

cp "$deck/exported files/talk deck.pdf" "$runtime/selected.pdf"
cp "$deck/presentation.pdf" "$deck/exported files/talk deck.pdf"
rejected stale-pdf 'hash|sha-256'
cp "$runtime/selected.pdf" "$deck/exported files/talk deck.pdf"
printf '%s\n' '<p>Changed HTML after manifest validation</p>' >"$deck/exported files/talk page.html"
rejected stale-html 'hash|sha-256'
cmp "$runtime/validated.json" "$deck/presentation.json"
printf 'producer=%s selected_pdf_sha256=%s default_pdf_sha256=%s\n' "$pin" "$selected" "$fallback"
