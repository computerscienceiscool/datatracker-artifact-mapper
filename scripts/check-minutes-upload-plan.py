#!/usr/bin/env python3
"""Exercise the real CLI with fictional prepared files and loopback API fixtures.

The API fixture is not a deployed Datatracker or Grid Editor. Converter evidence
is deliberately fictional; no converter, real meeting or account is used.
"""
import argparse
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
from urllib.parse import parse_qs, urlsplit
import zipfile


def digest(data):
    return hashlib.sha256(data).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    binary = args.binary.resolve()
    checks, requests = [], []
    state = {"mode": "create"}
    selected = "# Selected fictional notes\r\n\r\n- [x] café\r\n".encode()
    frozen = b"# Frozen selected correction\n"
    old = b"# Current fictional minutes\n"

    def check(name, condition):
        if not condition:
            raise AssertionError(name)
        checks.append(name)

    class Fixture(BaseHTTPRequestHandler):
        def log_message(self, *unused):
            pass

        def reply(self, data, status=200):
            raw = data if isinstance(data, bytes) else json.dumps(data).encode()
            self.send_response(status)
            self.end_headers()
            self.wfile.write(raw)

        def do_POST(self):
            requests.append((self.command, self.path, bool(self.headers.get("Cookie"))))
            raw = self.rfile.read(int(self.headers.get("Content-Length", 0)))
            if self.path != "/api/documents":
                self.reply(b"No writes accepted", 405)
                return
            data = json.loads(raw)
            content = data["content"].encode()
            self.reply({"document_id": "doc-fixture", "title": data["title"],
                        "format": "markdown", "bytes": len(content),
                        "content_sha256": digest(content), "created": True,
                        "editor_url": f"http://{self.headers['Host']}/?doc=doc-fixture"}, 201)

        def do_GET(self):
            requests.append((self.command, self.path, bool(self.headers.get("Cookie"))))
            url = urlsplit(self.path)
            query = parse_qs(url.query)
            if url.path == "/api/snapshots/snapshot-fixture":
                self.reply({"snapshot_id": "snapshot-fixture", "document_id": "doc-fixture",
                            "label": "Fictional frozen correction", "created_at": "2026-12-30T12:00:00Z",
                            "bytes": len(frozen), "content_sha256": digest(frozen),
                            "text_cid": "opaque-text", "replica_cid": "opaque-replica"})
                return
            if self.path == "/api/snapshots/snapshot-fixture/export?format=markdown":
                self.reply(frozen)
                return
            if state["mode"] == "redirect":
                self.send_response(302)
                self.send_header("Location", "https://example.invalid/")
                self.end_headers()
                return
            if state["mode"] == "forbidden":
                self.reply(b"private server detail", 403)
                return
            doc = "/api/v1/doc/document/minutes-fictional-cswg/"
            links = [{"id": 9, "document": doc, "session": "/api/v1/meeting/session/41/", "rev": "00"}]
            rows = []
            if url.path == "/api/v1/meeting/session/":
                rows = [{"id": int(query["id"][0]), "meeting": "/api/v1/meeting/meeting/2/", "group": "/api/v1/group/group/3/"}]
            elif url.path == "/api/v1/meeting/meeting/":
                rows = [{"id": 2, "number": "different" if state["mode"] == "wrong-meeting" else "fictional"}]
            elif url.path == "/api/v1/group/group/":
                rows = [{"id": 3, "acronym": "other" if state["mode"] == "wrong-group" else "cswg"}]
            elif url.path == "/api/v1/group/group/3/":
                self.reply({"acronym": "cswg"})
                return
            elif url.path == "/api/v1/meeting/sessionpresentation/":
                rows = links if state["mode"] != "create" else []
                if not query.get("session") and state["mode"] == "shared":
                    rows = links + [{"id": 10, "document": doc, "session": "/api/v1/meeting/session/42/", "rev": "00"}]
            elif url.path == "/api/v1/doc/document/":
                rows = [{"id": 8, "name": "minutes-fictional-cswg", "title": "Fictional minutes", "rev": "00",
                         "group": "/api/v1/group/group/3/", "type": "/api/v1/name/doctypename/minutes/",
                         "uploaded_filename": "minutes-fictional-cswg-00.md"}]
            elif url.path == "/meeting/fictional/materials/minutes-fictional-cswg-00.md":
                self.reply(old)
                return
            else:
                self.reply(b"Unexpected route", 404)
                return
            self.reply({"meta": {"total_count": len(rows), "next": None}, "objects": rows})

    server = ThreadingHTTPServer(("127.0.0.1", 0), Fixture)
    worker = threading.Thread(target=server.serve_forever, daemon=True)
    worker.start()
    origin = f"http://127.0.0.1:{server.server_port}"
    try:
        with tempfile.TemporaryDirectory(prefix="dtmap-minutes-upload-plan-cli-") as temporary:
            root = Path(temporary)
            source = root / "MCP source with spaces"
            source.mkdir(mode=0o700)
            document = source / "mcp-fictional.docx"
            with zipfile.ZipFile(document, "w") as archive:
                archive.writestr("word/document.xml", '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Name: mcp-fictional</w:t></w:r></w:p></w:body></w:document>')
            env = os.environ.copy()
            env["PATH"] = str(root / "no-converters-or-browser")

            def invoke(*command):
                return subprocess.run([str(binary), *command], capture_output=True, text=True, env=env, timeout=20)

            result = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(root / "catalog"))
            check("inventory_setup", result.returncode == 0)
            catalog = Path(json.loads(result.stdout)["catalog_jsonl"])
            mapping = root / "map.jsonl"
            mapping.write_text(json.dumps({"source_name": "mcp-fictional", "material_kind": "minutes", "target": {"base_url": origin, "group": "cswg", "meeting": "fictional", "session": "41"}}) + "\n")
            result = invoke("minutes", "plan", "--mcp-root", str(source), "--catalog", str(catalog), "--mapping", str(mapping), "--source-name", "mcp-fictional", "--output-dir", str(root / "prepared"))
            check("minutes_preparation_setup", result.returncode == 0)
            path = Path(json.loads(result.stdout)["plan_json"])
            base = json.loads(path.read_text())
            md = path.parent / "derivatives/markdown/minutes.md"
            md.parent.mkdir(parents=True, mode=0o700)

            def seed(data=selected):
                md.write_bytes(data)
                plan = dict(base)
                plan.update(requested_formats=["markdown"], conversion_implemented=True,
                            publish_minutes_format="markdown",
                            derivatives=[{"format": "markdown", "status": "prepared",
                                          "converter": {"name": "pandoc", "path": "/fictional/pandoc", "version": "fixture; not executed"},
                                          "files": [{"path": "derivatives/markdown/minutes.md", "sha256": digest(data), "bytes": len(data)}]}])
                path.write_text(json.dumps(plan) + "\n")

            seed()

            def command(name, input_path=path, input_flag="--minutes-plan", *extra):
                return invoke("minutes", "upload-plan", input_flag, str(input_path), "--publish-minutes-format", "markdown", "--output-dir", str(root / name), *extra)

            original = {p: p.read_bytes() for p in (document, catalog, mapping, path, md)}
            for mode in ("create", "revise", "shared"):
                state["mode"] = mode
                before = len(requests)
                result = command(mode)
                check(mode + "_plan_succeeds", result.returncode == 0 and result.stderr == "")
                summary = json.loads(result.stdout)
                plan = json.loads(Path(summary["plan_json"]).read_text())
                check(mode + "_GET_only_no_credentials", all(method == "GET" and not cookie for method, _, cookie in requests[before:]))
                check(mode + "_target_and_exact_input_bound", plan["target_verified_online"] and plan["input"]["artifact"]["sha256"] == digest(selected) and plan["input"]["binding"]["sha256"] == digest(path.read_bytes()))
                check(mode + "_uploader_requires_separate_confirmation", plan["upload_implemented"] and not any(plan[k] for k in ("eligible_for_upload", "permissions_checked", "authenticated", "actor_verified", "team_approval_verified", "server_mutation_attempted")))
                directory = Path(summary["plan_json"]).parent
                check(mode + "_private_output", directory.stat().st_mode & 0o777 == 0o700 and all(p.stat().st_mode & 0o777 == 0o600 for p in directory.iterdir()))
                if mode == "create":
                    check("absent_minutes_proposes_create_00", plan["current_minutes"] is None and plan["proposed_action"] == "create" and plan["expected_next_revision"] == "00")
                else:
                    current = plan["current_minutes"]
                    check(mode + "_existing_revision_and_bytes_bound", current["revision"] == "00" and current["sha256"] == digest(old) and plan["expected_next_revision"] == "01")
                    check(mode + "_canonical_relative_link", current["document_url"] == "/doc/minutes-fictional-cswg/")
                    if mode == "shared":
                        check("shared_sessions_visible_and_blocked", len(current["linked_sessions"]) == 2 and "shared_minutes_scope_requires_separate_review" in plan["blockers"])
            check("all_input_files_unchanged", all(p.read_bytes() == data for p, data in original.items()))
            for mode in ("wrong-group", "wrong-meeting", "redirect", "forbidden"):
                state["mode"] = mode
                result = command(mode)
                check(mode + "_refused_without_output", result.returncode == 2 and result.stdout == "" and not (root / mode).exists())
            state["mode"] = "create"
            for name, data in (("bom", b"\xef\xbb\xbftext"), ("nul", b"text\x00"), ("empty", b"")):
                seed(data)
                before = len(requests)
                result = command(name)
                check(name + "_refused_before_HTTP", result.returncode == 2 and len(requests) == before)
            seed()
            before = len(requests)
            check("existing_output_refused_before_HTTP", command("create").returncode == 2 and len(requests) == before)
            check("prepared_subdirectory_refused_before_HTTP", command("prepared/nested").returncode == 2 and len(requests) == before)
            md.write_bytes(b"changed after preparation")
            check("changed_derivative_refused_before_HTTP", command("changed").returncode == 2 and len(requests) == before)
            seed()
            editor = invoke("editor", "plan", "--minutes-plan", str(path), "--editor-url", origin, "--title", "Fictional editing", "--output-dir", str(root / "editor"))
            check("editor_plan_setup", editor.returncode == 0)
            editor_path = json.loads(editor.stdout)["plan_json"]
            imported = invoke("editor", "import", "--plan", editor_path, "--confirm-import")
            check("confirmed_import_fixture_setup", imported.returncode == 0)
            association = json.loads(imported.stdout)["association_json"]
            received = invoke("editor", "receive", "--association", association, "--snapshot", "snapshot-fixture", "--output-dir", str(root / "received"))
            check("snapshot_receive_fixture_setup", received.returncode == 0)
            receipt = root / "received/snapshot-receipt.json"
            before = len(requests)
            result = command("snapshot-plan", receipt, "--snapshot-receipt")
            check("received_snapshot_upload_plan_succeeds", result.returncode == 0)
            plan = json.loads(Path(json.loads(result.stdout)["plan_json"]).read_text())
            check("received_bytes_and_receipt_bound", plan["input"]["kind"] == "received-snapshot" and plan["input"]["artifact"]["sha256"] == digest(frozen) and plan["input"]["binding"]["sha256"] == digest(receipt.read_bytes()))
            check("snapshot_plan_only_queries_Datatracker", all(method == "GET" and route.startswith("/api/v1/") for method, route, _ in requests[before:]))
            (receipt.parent / "received-snapshot.md").write_bytes(b"changed")
            before = len(requests)
            result = command("changed-snapshot", receipt, "--snapshot-receipt")
            check("changed_received_snapshot_refused_before_HTTP", result.returncode == 2 and len(requests) == before)
            check("only_editor_fixture_import_used_POST", [route for method, route, _ in requests if method == "POST"] == ["/api/documents"])
    finally:
        server.shutdown()
        server.server_close()
        worker.join(timeout=5)
    report = {"successful": True, "checks_passed": len(checks), "checks": checks,
              "fixture_scope": "real mapper CLI; fictional converter evidence and loopback API fixtures; not a deployed Datatracker/editor qualification",
              "datatracker_posts": 0, "cleanup_verified": not root.exists() and not worker.is_alive()}
    raw = json.dumps(report, indent=2) + "\n"
    if args.output:
        args.output.write_text(raw)
    print(raw, end="")


if __name__ == "__main__":
    main()
