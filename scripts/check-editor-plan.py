#!/usr/bin/env python3
"""Real offline CLI proof; fictional prepared Markdown, no converter or editor."""
import argparse
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import tempfile
import threading
import zipfile


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    binary = args.binary.resolve()
    checks = []
    requests = []

    def check(name, condition):
        if not condition:
            raise AssertionError(name)
        checks.append(name)

    class Observer(BaseHTTPRequestHandler):
        def do_GET(self):
            requests.append((self.command, self.path))
            self.send_error(500)

        do_POST = do_GET

        def log_message(self, *args):
            pass

    with tempfile.TemporaryDirectory(prefix="dtmap-editor-plan-cli-") as temporary:
        root = Path(temporary)
        source = root / "MCP source with spaces"
        source.mkdir()
        document = source / "mcp-fictional.docx"
        with zipfile.ZipFile(document, "w") as archive:
            archive.writestr("word/document.xml", '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Name: mcp-fictional</w:t></w:r></w:p><w:p><w:r><w:t>Participants: Alice; Bob</w:t></w:r></w:p></w:body></w:document>')
        env = os.environ.copy()
        env["PATH"] = str(root / "no-converters-or-browser")

        def invoke(*command):
            return subprocess.run([str(binary), *command], capture_output=True, text=True, env=env, timeout=20)

        inventory = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(root / "inventory"))
        check("real_inventory_succeeds", inventory.returncode == 0)
        catalog = Path(json.loads(inventory.stdout)["catalog_jsonl"])
        mapping = root / "map.jsonl"
        mapping.write_text(json.dumps({"source_name": "mcp-fictional", "material_kind": "minutes", "target": {"base_url": "http://127.0.0.1:8000", "group": "cswg", "meeting": "fictional", "session": "123"}}) + "\n")
        result = invoke("minutes", "plan", "--mcp-root", str(source), "--catalog", str(catalog), "--mapping", str(mapping), "--source-name", "mcp-fictional", "--output-dir", str(root / "prepared"))
        check("real_mapping_only_plan_succeeds", result.returncode == 0)
        prepared_path = Path(json.loads(result.stdout)["plan_json"])
        base = json.loads(prepared_path.read_text())
        md = root / "prepared" / "derivatives" / "markdown" / "minutes.md"
        md.parent.mkdir(parents=True, mode=0o700)
        content = "# Fictional notes\r\n\r\n- [x] café — ready\r\n\r\n[Reference](https://example.invalid/a?q=1#b)\r\n".encode()

        def seed(data=content):
            md.write_bytes(data)
            plan = json.loads(json.dumps(base))
            plan["requested_formats"] = ["markdown"]
            plan["conversion_implemented"] = True
            plan["blockers"] = ["minutes_upload_not_implemented", "target_not_verified_online", "derivatives_require_human_review", "publish_minutes_format_not_selected"]
            plan["derivatives"] = [{"format": "markdown", "status": "prepared", "converter": {"name": "pandoc", "path": "/fictional-tools/pandoc", "version": "fictional prepared fixture; not executed"}, "files": [{"path": "derivatives/markdown/minutes.md", "sha256": digest(data), "bytes": len(data)}]}]
            prepared_path.write_text(json.dumps(plan) + "\n")
            return plan

        seed()
        original = {p: p.read_bytes() for p in (document, catalog, mapping, prepared_path, md, root / "prepared" / "source-evidence.json")}
        server = ThreadingHTTPServer(("127.0.0.1", 0), Observer)
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        origin = f"http://127.0.0.1:{server.server_port}"

        def command(name, url=origin, title="Fictional review notes", plan=prepared_path):
            return invoke("editor", "plan", "--minutes-plan", str(plan), "--editor-url", url, "--title", title, "--output-dir", str(root / name))

        try:
            first = command("first")
            check("offline_editor_plan_succeeds", first.returncode == 0 and first.stderr == "")
            summary = json.loads(first.stdout)
            check("one_machine_readable_result", set(summary) == {"plan_json", "plan_markdown", "request_json"})
            path = Path(summary["plan_json"])
            plan = json.loads(path.read_text())
            request_raw = Path(summary["request_json"]).read_bytes()
            request = json.loads(request_raw)
            check("exact_markdown_preserved_in_request", request["content"].encode() == content)
            check("generic_request_fields_only", set(request) == {"title", "format", "content", "description", "tags", "collections"} and request["format"] == "markdown" and request["tags"] == [] and request["collections"] == [])
            check("private_context_not_in_request", all(value not in request_raw.decode() for value in (str(source), "Alice", "cswg", '"session"', plan["idempotency_key"])))
            check("source_and_prepared_plan_hashes_bound", plan["source"]["sha256"] == digest(document.read_bytes()) and plan["minutes_plan"]["sha256"] == digest(prepared_path.read_bytes()))
            check("whole_catalog_mapping_sidecar_hashes_bound", all(plan[key]["sha256"] == digest(Path(plan[key]["path"]).read_bytes()) for key in ("catalog", "mapping", "source_evidence")))
            check("request_bytes_and_hash_bound", plan["request"]["sha256"] == digest(request_raw) and plan["request"]["bytes"] == len(request_raw))
            check("readiness_not_execution_or_approval", plan["inputs_ready_for_editor_import"] and not any(plan[key] for key in ("eligible_for_editor_import", "editor_import_implemented", "eligible_for_upload", "editor_verified_online")))
            check("human_review_and_missing_import_blockers_retained", set(plan["blockers"]) == {"editor_import_not_implemented", "human_review_and_confirmation_required"})
            check("opaque_retry_key_persisted", re.fullmatch(r"dtmap-[0-9a-f]{64}", plan["idempotency_key"]) is not None)
            check("only_three_private_output_files", sorted(p.name for p in path.parent.iterdir()) == ["editor-plan.json", "editor-plan.md", "editor-request.json"] and (path.parent.stat().st_mode & 0o777) == 0o700 and all((p.stat().st_mode & 0o777) == 0o600 for p in path.parent.iterdir()))
            saved_plan = path.read_bytes()
            second = command("second")
            second_summary = json.loads(second.stdout)
            second_plan = json.loads(Path(second_summary["plan_json"]).read_text())
            check("new_plan_new_intent_same_request", second.returncode == 0 and second_plan["idempotency_key"] != plan["idempotency_key"] and Path(second_summary["request_json"]).read_bytes() == request_raw)
            check("saved_intent_unchanged_after_new_plan", path.read_bytes() == saved_plan)
            existing = command("first")
            check("existing_output_refused_without_overwrite", existing.returncode == 3 and existing.stdout == "" and path.read_bytes() == saved_plan)
            forbidden = command("MCP source with spaces/forbidden")
            check("source_tree_output_refused", forbidden.returncode == 3 and not (source / "forbidden").exists())
            forbidden = command("prepared/forbidden")
            check("prepared_bundle_output_refused", forbidden.returncode == 3 and not (prepared_path.parent / "forbidden").exists())
            with socket.socket() as s:
                s.bind(("127.0.0.1", 0))
                unavailable = f"http://127.0.0.1:{s.getsockname()[1]}"
            check("unavailable_editor_does_not_block_offline_plan", command("unavailable", url=unavailable).returncode == 0)
            for name, url in (("remote", "https://remote.invalid"), ("credentials", "http://user:secret@localhost"), ("path", origin + "/api/documents"), ("query", origin + "?token=secret"), ("fragment", origin + "#"), ("empty-origin", "")):
                result = command(name, url=url)
                check(name + "_refused_before_output", result.returncode == 2 and result.stdout == "" and not (root / name).exists())
            check("normal_planning_leaves_every_input_unchanged", all(p.read_bytes() == raw for p, raw in original.items()))
            for name, data in (("empty-content", b""), ("invalid-utf8", b"\xff"), ("oversized-content", b"a" * (512 * 1024 + 1))):
                seed(data)
                result = command(name)
                check(name + "_refused_before_output", result.returncode == 2 and not (root / name).exists())
            seed(b"a" * (512 * 1024))
            check("exact_content_limit_allowed", command("exact-limit").returncode == 0)
            seed(content)
            for name, input_path in (("changed-markdown", md), ("changed-docx", document), ("changed-catalog", catalog), ("changed-map", mapping), ("changed-evidence", root / "prepared" / "source-evidence.json")):
                previous = input_path.read_bytes()
                input_path.write_bytes(previous + b"changed")
                result = command(name)
                check(name + "_refused_before_output", result.returncode == 2 and not (root / name).exists())
                input_path.write_bytes(previous)
            clean = prepared_path.read_bytes()
            for name, raw in (("duplicate-json", b'{"schema_version":1,' + clean[1:]), ("unknown-field", b'{"unrecognized":true,' + clean[1:]), ("malformed", b'{')):
                prepared_path.write_bytes(raw)
                result = command(name)
                check(name + "_refused_before_output", result.returncode == 2 and not (root / name).exists())
            prepared_path.write_bytes(clean)
            for name, data in (("inline-image", b"![picture](media/picture.png)\n"), ("reference-image", b"![picture][asset]\n\n[asset]: media/picture.png\n"), ("relative-link", b"[slides](slides.pdf)\n"), ("html-image", b"<img src='picture.png'>\n")):
                seed(data)
                result = command(name)
                blocked = json.loads((root / name / "editor-plan.json").read_text())
                check(name + "_reported_without_mutation", result.returncode == 0 and not blocked["inputs_ready_for_editor_import"] and bool(blocked["issues"]))
                check(name + "_content_not_rewritten", json.loads((root / name / "editor-request.json").read_text())["content"].encode() == data)
            seed(b"```markdown\n![example](image.png)\n```\n\n`<img src=x>`\n")
            result = command("code-examples")
            check("code_examples_not_false_asset_references", result.returncode == 0 and json.loads((root / "code-examples" / "editor-plan.json").read_text())["inputs_ready_for_editor_import"])
            seed(content)
            check("original_inputs_unchanged_by_planner", all(p.read_bytes() == raw for p, raw in original.items()))
            check("no_editor_or_content_http_requests", requests == [])
            check("no_source_files_created", sorted(p.name for p in source.iterdir()) == [document.name])
            help_result = invoke("editor", "plan", "--help")
            check("help_is_stderr_only", help_result.returncode == 0 and help_result.stdout == "" and "offline" in help_result.stderr)
            check("editor_import_still_refused", invoke("editor", "import", "--confirm-import").returncode == 2)
            check("snapshot_intake_still_refused", invoke("editor", "receive").returncode == 2)
            check("minutes_upload_still_refused", invoke("minutes", "upload").returncode == 2)
        finally:
            server.shutdown()
            server.server_close()
            worker.join(timeout=5)
            check("observer_thread_stopped", not worker.is_alive())
    check("temporary_workspace_removed", not root.exists())
    report = {"successful": True, "checks": checks, "check_count": len(checks), "observed_http_requests": len(requests), "scope": "Actual inventory, Minutes mapping and offline editor-plan CLI with fictional DOCX and converter-independent prepared Markdown; no actual conversion, editor import, account, Datatracker, snapshot or publication"}
    text = json.dumps(report, indent=2) + "\n"
    if args.output:
        args.output.write_text(text)
    print(text, end="")


if __name__ == "__main__":
    main()
