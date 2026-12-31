#!/usr/bin/env python3
"""Import one fictional document through an archived real Grid Editor API."""
import argparse
import base64
import hashlib
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import tarfile
import tempfile
import threading
import time
from urllib.parse import urlsplit
import zipfile

PINNED_EDITOR = "e4acdc4f0e61736079089e79ba36e457ce8cfe05"

HARNESS = r'''package main
import (
 "context"
 "encoding/json"
 "flag"
 "log"
 "net"
 "net/http"
 "os"
 "os/signal"
 "syscall"
 "time"
 "github.com/computerscienceiscool/grid-examples/ex3.5-grid-editor-dtls/service"
)
func main() {
 listen:=flag.String("listen","127.0.0.1:0", "private HTTP listener")
 data:=flag.String("data-root","", "private state")
 ready:=flag.String("ready-file","", "private readiness file")
 flag.Parse()
 app,err:=service.NewApp(*data);if err!=nil{log.Fatal(err)}
 ln,err:=net.Listen("tcp",*listen);if err!=nil{log.Fatal(err)}
 srv:=&http.Server{Handler:service.NewServer(app).Handler(),ReadHeaderTimeout:5*time.Second}
 raw,_:=json.Marshal(map[string]any{"origin":"http://"+ln.Addr().String(),"pid":os.Getpid()})
 if err:=os.WriteFile(*ready,raw,0600);err!=nil{log.Fatal(err)}
 done:=make(chan os.Signal,1);signal.Notify(done,syscall.SIGTERM,syscall.SIGINT)
 go func(){<-done;ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel();_ = srv.Shutdown(ctx)}()
 if err:=srv.Serve(ln);err!=nil && err!=http.ErrServerClosed{log.Fatal(err)}
}
'''


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--editor-root", required=True, type=Path)
    parser.add_argument("--go", required=True, type=Path)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--with-snapshot-intake", action="store_true", help="Also qualify read-only intake after real live edits, freeze and restart")
    args = parser.parse_args()
    binary, editor_root, go = args.binary.resolve(), args.editor_root.resolve(), args.go.resolve()
    tool_env=os.environ.copy()
    tool_env.update(GOROOT=str(go.parent.parent), GOTOOLCHAIN="local")
    tool_version=subprocess.check_output([str(go), "version"], env=tool_env, text=True).strip()
    checks = []
    processes = []
    current = {"origin": ""}
    observed = []
    observed_gets = []
    accepted, release, handler_done = threading.Event(), threading.Event(), threading.Event()

    def check(name, condition):
        if not condition:
            raise AssertionError(name)
        checks.append(name)

    def api(path):
        target = urlsplit(current["origin"])
        conn = http.client.HTTPConnection(target.hostname, target.port, timeout=8)
        try:
            conn.request("GET", path)
            response = conn.getresponse()
            if response.status != 200:
                raise AssertionError(f"fixture API status {response.status}")
            return json.loads(response.read())
        finally:
            conn.close()

    with tempfile.TemporaryDirectory(prefix="dtmap-editor-import-proof-") as temporary:
        root = Path(temporary)
        source_archive = root / "editor.tar"
        with source_archive.open("wb") as out:
            subprocess.run(["git", "-C", str(editor_root.parent), "archive", PINNED_EDITOR, "ex3.5-grid-editor-dtls"], stdout=out, check=True)
        with tarfile.open(source_archive) as archive:
            archive.extractall(root / "archive", filter="data")
        code = root / "archive" / "ex3.5-grid-editor-dtls"
        deps = editor_root / "cmd/grid-nvim-sidecar/node_modules"
        installed = json.loads((deps / "@automerge/automerge/package.json").read_text())["version"]
        pinned = json.loads((code / "cmd/grid-nvim-sidecar/package-lock.json").read_text())["packages"]["node_modules/@automerge/automerge"]["version"]
        check("installed_initializer_dependency_matches_lock", installed == pinned)
        (code / "cmd/grid-nvim-sidecar/node_modules").symlink_to(deps, target_is_directory=True)
        harness = code / "cmd" / "dtmap-import-proof"
        harness.mkdir()
        (harness / "main.go").write_text(HARNESS)
        env = os.environ.copy()
        env.update(GOROOT=str(go.parent.parent), GOTOOLCHAIN="local", GOPROXY="off", GOSUMDB="off", GOCACHE=str(root / "go-cache"))
        env["PATH"] = str(go.parent) + os.pathsep + env.get("PATH", "")
        fixture_binary = root / "editor-api"
        print("Building the pinned editor's actual lifecycle API with cached dependencies.", flush=True)
        subprocess.run([str(go), "build", "-mod=readonly", "-o", str(fixture_binary), "./cmd/dtmap-import-proof"], cwd=code, env=env, check=True, timeout=180)
        check("real_editor_api_built_from_pinned_archive", fixture_binary.exists())
        ready, data = root / "ready.json", root / "node"
        log = (root / "editor.log").open("ab")

        def start_editor(listen="127.0.0.1:0"):
            ready.unlink(missing_ok=True)
            process = subprocess.Popen([str(fixture_binary), "--data-root", str(data), "--ready-file", str(ready), "--listen", listen], cwd=code, env=env, stdout=log, stderr=log)
            processes.append(process)
            deadline = time.monotonic() + 15
            while time.monotonic() < deadline:
                if process.poll() is not None:
                    raise AssertionError("fixture editor exited before readiness")
                if ready.exists():
                    info = json.loads(ready.read_text())
                    if info["pid"] == process.pid:
                        current["origin"] = info["origin"]
                        return process
                time.sleep(0.03)
            raise AssertionError("fixture editor readiness deadline")

        class Relay(BaseHTTPRequestHandler):
            def do_POST(self):
                body = self.rfile.read(int(self.headers["Content-Length"]))
                entry = {"key": self.headers.get("Idempotency-Key"), "request_sha256": sha(body), "credentials_present": bool(self.headers.get("Cookie") or self.headers.get("Authorization"))}
                observed.append(entry)
                upstream = urlsplit(current["origin"])
                conn = http.client.HTTPConnection(upstream.hostname, upstream.port, timeout=8)
                try:
                    # Preserve the intended public authority as an ordinary
                    # reverse proxy, so the real service returns its own URL.
                    conn.request("POST", self.path, body, {"Content-Type": "application/json", "Idempotency-Key": entry["key"], "Host": self.headers["Host"]})
                    response = conn.getresponse()
                    raw = response.read()
                    entry["status"] = response.status
                    if len(observed) == 1:
                        entry["document_id"] = json.loads(raw)["document_id"]
                        accepted.set()
                        release.wait(timeout=20)
                        self.close_connection = True
                        handler_done.set()
                        return
                    self.send_response(response.status)
                    self.send_header("Content-Type", "application/json")
                    self.send_header("Content-Length", str(len(raw)))
                    self.end_headers()
                    self.wfile.write(raw)
                finally:
                    conn.close()

            def do_GET(self):
                observed_gets.append({"method": self.command, "path": self.path, "credentials_present": bool(self.headers.get("Cookie") or self.headers.get("Authorization"))})
                upstream = urlsplit(current["origin"])
                conn = http.client.HTTPConnection(upstream.hostname, upstream.port, timeout=8)
                try:
                    conn.request("GET", self.path, headers={"Host": self.headers["Host"], "Accept": self.headers.get("Accept", "application/json")})
                    response = conn.getresponse()
                    raw = response.read()
                    self.send_response(response.status)
                    self.send_header("Content-Type", response.getheader("Content-Type", "application/octet-stream"))
                    self.send_header("Content-Length", str(len(raw)))
                    self.end_headers()
                    self.wfile.write(raw)
                finally:
                    conn.close()

            def log_message(self, *args):
                pass

        proxy = ThreadingHTTPServer(("127.0.0.1", 0), Relay)
        thread = threading.Thread(target=proxy.serve_forever, daemon=True)
        thread.start()
        origin = f"http://127.0.0.1:{proxy.server_port}"
        source = root / "MCP source"
        source.mkdir()
        document = source / "mcp-fictional.docx"
        with zipfile.ZipFile(document, "w") as archive:
            archive.writestr("word/document.xml", '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Name: mcp-fictional</w:t></w:r></w:p></w:body></w:document>')

        def invoke(*command):
            return subprocess.run([str(binary), *command], capture_output=True, text=True, timeout=20)

        try:
            editor = start_editor()
            first_origin = current["origin"]
            check("disposable_real_editor_started", len(api("/api/documents")["documents"]) == 0)
            result = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(root / "inventory"))
            check("real_inventory_succeeds", result.returncode == 0)
            catalog = Path(json.loads(result.stdout)["catalog_jsonl"])
            mapping = root / "mapping.jsonl"
            mapping.write_text(json.dumps({"source_name": "mcp-fictional", "material_kind": "minutes", "target": {"base_url": "http://127.0.0.1:8000", "group": "cswg", "meeting": "fictional", "session": "123"}}) + "\n")
            result = invoke("minutes", "plan", "--mcp-root", str(source), "--catalog", str(catalog), "--mapping", str(mapping), "--source-name", "mcp-fictional", "--output-dir", str(root / "minutes"))
            check("real_minutes_plan_succeeds", result.returncode == 0)
            minutes_path = Path(json.loads(result.stdout)["plan_json"])
            minutes = json.loads(minutes_path.read_text())
            content = "# Fictional import\n\n- [x] exact source café — preserved\n".encode()
            md = root / "minutes/derivatives/markdown/minutes.md"
            md.parent.mkdir(parents=True, mode=0o700)
            md.write_bytes(content)
            minutes.update(conversion_implemented=True, requested_formats=["markdown"], derivatives=[{"format": "markdown", "status": "prepared", "converter": {"name": "pandoc", "path": "/fictional-tools/pandoc", "version": "prepared fixture; not executed"}, "files": [{"path": "derivatives/markdown/minutes.md", "bytes": len(content), "sha256": sha(content)}]}])
            minutes_path.write_text(json.dumps(minutes) + "\n")
            result = invoke("editor", "plan", "--minutes-plan", str(minutes_path), "--editor-url", origin, "--title", "Fictional import for verification", "--output-dir", str(root / "editor-plan"))
            check("real_editor_plan_succeeds", result.returncode == 0)
            summary = json.loads(result.stdout)
            plan_path = Path(summary["plan_json"])
            plan = json.loads(plan_path.read_text())
            originals = {p: p.read_bytes() for p in (document, catalog, mapping, minutes_path, md, plan_path, Path(summary["request_json"]))}
            result = invoke("editor", "import", "--plan", str(plan_path))
            check("confirmation_required_before_any_request", result.returncode == 4 and not observed)
            child = subprocess.Popen([str(binary), "editor", "import", "--plan", str(plan_path), "--confirm-import"], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            processes.append(child)
            check("real_editor_accepted_before_lost_response", accepted.wait(timeout=12))
            document_id = observed[0]["document_id"]
            attempt = json.loads((plan_path.parent / "editor-import-attempt.json").read_text())
            check("durable_pending_checkpoint_before_response", attempt["idempotency_key"] == plan["idempotency_key"] and attempt["runs"][0]["state"] == "outcome-unknown")
            child.kill()
            child.communicate(timeout=5)
            check("import_process_killed_before_response", child.returncode == -signal.SIGKILL)
            check("no_success_association_after_kill", not (plan_path.parent / "editor-association.json").exists())
            release.set()
            check("lost_response_proxy_handler_finished", handler_done.wait(timeout=5))
            documents = api("/api/documents")["documents"]
            check("one_real_document_exists_before_retry", len(documents) == 1 and documents[0]["document_id"] == document_id)
            editor.terminate()
            editor.wait(timeout=5)
            check("editor_stopped_cleanly", editor.returncode == 0)
            editor = start_editor(urlsplit(first_origin).netloc)
            check("editor_restarted_same_state_and_endpoint", current["origin"] == first_origin and len(api("/api/documents")["documents"]) == 1)
            result = invoke("editor", "import", "--plan", str(plan_path), "--confirm-import")
            check("new_import_process_resumes_saved_intent", result.returncode == 0 and result.stderr == "")
            imported = json.loads(result.stdout)
            check("retry_returns_original_document", imported["document_id"] == document_id and imported["classification"] == "imported")
            check("same_request_and_key_retried", len(observed) == 2 and all(x["key"] == plan["idempotency_key"] and x["request_sha256"] == plan["request"]["sha256"] for x in observed))
            check("server_returns_created_then_idempotent_retry", [x["status"] for x in observed] == [201, 200])
            check("no_cookie_or_bearer_sent", not any(x["credentials_present"] for x in observed))
            documents = api("/api/documents")["documents"]
            check("exactly_one_document_after_retry", len(documents) == 1 and documents[0]["document_id"] == document_id)
            state = api(f"/api/local/documents/{document_id}/state")
            check("actual_saved_text_matches_source", base64.b64decode(state["text_base64"]) == content)
            check("actual_automerge_replica_present", bool(base64.b64decode(state["replica_base64"])))
            association_path = Path(imported["association_json"])
            association_raw = association_path.read_bytes()
            association = json.loads(association_raw)
            check("association_binds_source_target_and_document", association["source"]["sha256"] == sha(document.read_bytes()) and association["target_context"]["session"] == "123" and association["document_id"] == document_id and association["imported_content_sha256"] == sha(content) and not association["published"])
            attempt = json.loads((plan_path.parent / "editor-import-attempt.json").read_text())
            check("crash_and_verified_attempts_retained", [x["state"] for x in attempt["runs"]] == ["outcome-unknown", "verified"])
            result = invoke("editor", "import", "--plan", str(plan_path), "--confirm-import")
            check("known_success_makes_no_more_requests", result.returncode == 0 and json.loads(result.stdout)["classification"] == "already-imported" and len(observed) == 2)
            check("association_stays_unchanged", association_path.read_bytes() == association_raw)
            (plan_path.parent / "editor-import-result.json").unlink()
            result = invoke("editor", "import", "--plan", str(plan_path), "--confirm-import")
            check("missing_result_recovered_without_post", result.returncode == 0 and (plan_path.parent / "editor-import-result.json").exists() and len(observed) == 2)
            check("all_receipts_private", all((p.stat().st_mode & 0o777) == 0o600 for p in plan_path.parent.iterdir() if p.is_file()))
            check("all_source_and_plan_bytes_unchanged", all(p.read_bytes() == raw for p, raw in originals.items()))
            check("no_files_created_in_archive_root", sorted(p.name for p in source.iterdir()) == [document.name])
            if args.with_snapshot_intake:
                def mutate(path, payload):
                    target = urlsplit(current["origin"])
                    conn = http.client.HTTPConnection(target.hostname, target.port, timeout=8)
                    try:
                        conn.request("POST", path, json.dumps(payload).encode(), {"Content-Type": "application/json"})
                        response = conn.getresponse()
                        raw = response.read()
                        if response.status not in (200, 201):
                            raise AssertionError(f"fixture user action returned HTTP {response.status}")
                        return json.loads(raw)
                    finally:
                        conn.close()

                edit_script = code / "cmd/grid-nvim-sidecar/src/dtmap-receive-proof.mjs"
                edit_script.write_text("""import * as A from '@automerge/automerge';
const chunks=[];for await (const c of process.stdin) chunks.push(c);
const input=JSON.parse(Buffer.concat(chunks).toString('utf8'));
const before=Buffer.from(input.text_base64,'base64').toString('utf8');
const loaded=A.load(Buffer.from(input.replica_base64,'base64'));
const changed=A.change(A.clone(loaded),(draft)=>{A.next.splice(draft,['content'],before.length,0,input.append);});
process.stdout.write(JSON.stringify({participant_id:'receive-proof',recipient_id:'',embodiment:'browser',message_base64:Buffer.from(A.getLastLocalChange(changed)).toString('base64'),replica_base64:Buffer.from(A.save(changed)).toString('base64'),text_base64:Buffer.from(before+input.append,'utf8').toString('base64')}));
""")

                def live_edit(addition):
                    state = api(f"/api/local/documents/{document_id}/state")
                    output = subprocess.run([shutil.which("node"), str(edit_script)], input=json.dumps({**state, "append": addition}), text=True, capture_output=True, check=True, timeout=20, cwd=code, env=env)
                    mutate(f"/api/local/documents/{document_id}/sync", json.loads(output.stdout))
                    return base64.b64decode(api(f"/api/local/documents/{document_id}/state")["text_base64"])

                frozen_content = live_edit("\nFictional edit before review freeze.\n")
                check("real_live_edit_accepted_before_freeze", frozen_content != content and b"before review freeze" in frozen_content)
                frozen = mutate(f"/api/documents/{document_id}/snapshots", {"label": "Fictional review snapshot"})["snapshot"]
                snapshot_id = frozen["snapshot_id"]
                check("real_immutable_snapshot_created_by_fixture", frozen["document_id"] == document_id and frozen["content_sha256"] == sha(frozen_content))
                destination = root / "received-one"
                response = invoke("editor", "receive", "--association", str(association_path), "--snapshot", snapshot_id, "--output-dir", str(destination))
                check("real_snapshot_receive_succeeds", response.returncode == 0 and response.stderr == "")
                received = json.loads(response.stdout)
                received_path, receipt_path = Path(received["markdown"]), Path(received["receipt_json"])
                receipt_raw = receipt_path.read_bytes()
                receipt = json.loads(receipt_raw)
                check("received_bytes_match_frozen_edited_document", received_path.read_bytes() == frozen_content and receipt["received_markdown"]["sha256"] == sha(frozen_content))
                check("receipt_connects_original_import_and_snapshot", receipt["source"]["sha256"] == sha(document.read_bytes()) and receipt["imported_markdown"]["sha256"] == sha(content) and receipt["snapshot"]["snapshot_id"] == snapshot_id and receipt["snapshot"]["document_id"] == document_id)
                check("receipt_does_not_claim_approval_or_upload", not any(receipt[k] for k in ("server_mutation_attempted", "team_approval_verified", "eligible_for_upload")))
                check("raw_snapshot_metadata_hash_bound", sha(Path(received["metadata_json"]).read_bytes()) == receipt["snapshot_metadata"]["sha256"])
                check("first_receive_uses_only_selected_metadata_and_export", [g["path"] for g in observed_gets] == [f"/api/snapshots/{snapshot_id}", f"/api/snapshots/{snapshot_id}/export?format=markdown"])
                later_content = live_edit("\nLater live edit after freeze 🧪.\n")
                check("actual_live_document_changes_after_freeze", later_content != frozen_content and b"after freeze" in later_content)
                check("first_saved_artifact_unchanged_after_live_edit", received_path.read_bytes() == frozen_content and receipt_path.read_bytes() == receipt_raw)
                response = invoke("editor", "receive", "--association", str(association_path), "--snapshot", snapshot_id, "--output-dir", str(root / "received-two"))
                check("same_frozen_snapshot_received_after_live_edit", response.returncode == 0 and Path(json.loads(response.stdout)["markdown"]).read_bytes() == frozen_content)
                editor.terminate()
                editor.wait(timeout=5)
                editor = start_editor(urlsplit(first_origin).netloc)
                response = invoke("editor", "receive", "--association", str(association_path), "--snapshot", snapshot_id, "--output-dir", str(root / "received-after-restart"))
                check("frozen_snapshot_received_after_real_editor_restart", response.returncode == 0 and Path(json.loads(response.stdout)["markdown"]).read_bytes() == frozen_content)
                check("later_live_content_also_survives_restart", base64.b64decode(api(f"/api/local/documents/{document_id}/state")["text_base64"]) == later_content)
                before_gets = len(observed_gets)
                response = invoke("editor", "receive", "--association", str(association_path), "--snapshot", snapshot_id, "--output-dir", str(destination))
                check("existing_receive_output_refused_without_get", response.returncode == 3 and len(observed_gets) == before_gets and receipt_path.read_bytes() == receipt_raw)
                response = invoke("editor", "receive", "--association", str(association_path), "--snapshot", "https://outside.invalid/snapshot", "--output-dir", str(root / "invalid-snapshot"))
                check("snapshot_url_refused_without_get", response.returncode == 2 and len(observed_gets) == before_gets and not (root / "invalid-snapshot").exists())
                check("all_intake_requests_are_get_and_without_credentials", len(observed_gets) == 6 and all(g["method"] == "GET" and not g["credentials_present"] for g in observed_gets) and len(observed) == 2)
                check("snapshot_outputs_private", (destination.stat().st_mode & 0o777) == 0o700 and all((p.stat().st_mode & 0o777) == 0o600 for p in destination.iterdir()))
                check("source_association_and_old_receipt_unchanged", all(p.read_bytes() == raw for p, raw in originals.items()) and association_path.read_bytes() == association_raw and receipt_path.read_bytes() == receipt_raw)

        finally:
            release.set()
            proxy.shutdown()
            proxy.server_close()
            thread.join(timeout=5)
            for process in reversed(processes):
                if process.poll() is None:
                    process.terminate()
                    try:
                        process.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        process.wait(timeout=5)
            log.close()
            check("owned_processes_and_proxy_stopped", not thread.is_alive() and all(p.poll() is not None for p in processes))
    check("private_runtime_removed", not root.exists())
    report = {"successful": True, "checks": checks, "check_count": len(checks), "editor_revision": PINNED_EDITOR, "editor_go_version": tool_version, "initializer_dependency_version": installed, "create_statuses": [x["status"] for x in observed], "snapshot_intake_qualified": args.with_snapshot_intake, "receive_http_methods": [g["method"] for g in observed_gets], "scope": "Real pinned Grid Editor lifecycle API and real Node/Automerge initializer, one fictional document, killed importer then editor restart and exact-key retry; no browser/DTLS qualification rerun, account, shared service, actual MCP, Datatracker upload, snapshot intake or publication"}
    if args.with_snapshot_intake:
        report["scope"] = "Real pinned editor API, fictional prepared Markdown, import crash/restart retry plus actual Automerge live edits and explicit fixture freeze; mapper intake used only GET and preserved the snapshot after later edits/restart; no actual MCP, shared service, account, Datatracker upload or publication."
    text = json.dumps(report, indent=2) + "\n"
    if args.output:
        args.output.write_text(text)
    print(text, end="")


if __name__ == "__main__":
    main()
