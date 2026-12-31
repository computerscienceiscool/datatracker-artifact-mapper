"""Real mapper CLI against a disposable Datatracker WSGI/DB instance."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import threading
import zipfile
from wsgiref.simple_server import make_server, WSGIRequestHandler

import minutes_workflow_probe as base
from django.core.wsgi import get_wsgi_application
from django.core.files.uploadedfile import SimpleUploadedFile
from django.test import Client
from django.urls import reverse
from ietf.group.factories import GroupFactory, RoleFactory
from ietf.meeting.factories import SessionFactory
from ietf.person.factories import PersonFactory
from ietf.utils.timezone import date_today


def main():
    assert os.environ.get("DTMAP_DISPOSABLE_PROBE") == "1"
    assert base.settings.DATABASES["default"]["HOST"] == "/proof/socket"
    assert base.settings.DATABASES["default"]["TEST"]["NAME"] == "test_dtmap_minutes_jaicrm67"
    base.setup_test_environment()
    config = base.setup_databases(verbosity=0, interactive=False, aliases={"default"}, serialized_aliases=set())
    assert base.connection.settings_dict["NAME"] == "test_dtmap_minutes_jaicrm67"
    checks, traffic = [], []
    server = worker = None
    try:
        base.load_and_run_fixtures(verbosity=1)
        group = GroupFactory(type_id="wg", state_id="active")
        person = PersonFactory()
        RoleFactory(name_id="chair", group=group, person=person)
        session = SessionFactory(group=group, meeting__type_id="interim", meeting__date=date_today())

        class Quiet(WSGIRequestHandler):
            def log_message(self, *unused):
                pass

        application = get_wsgi_application()

        def observed(environ, start_response):
            traffic.append({"method": environ["REQUEST_METHOD"], "path": environ["PATH_INFO"],
                            "cookie": bool(environ.get("HTTP_COOKIE"))})
            return application(environ, start_response)

        server = make_server("127.0.0.1", 0, observed, handler_class=Quiet)
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        origin = f"http://127.0.0.1:{server.server_port}"
        root = Path("/proof/cli")
        root.mkdir(mode=0o700)
        source = root / "MCP"
        source.mkdir(mode=0o700)
        with zipfile.ZipFile(source / "mcp-fictional.docx", "w") as archive:
            archive.writestr("word/document.xml", '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Name: mcp-fictional</w:t></w:r></w:p></w:body></w:document>')

        def invoke(*args):
            result = subprocess.run(["/proof/dtmap", *map(str, args)], capture_output=True, text=True, timeout=30)
            assert result.returncode == 0, (args, result.returncode, result.stderr)
            return json.loads(result.stdout)

        def check(name, condition):
            assert condition, name
            checks.append(name)

        catalog = invoke("inventory", "--mcp-root", source, "--output-dir", root / "catalog")["catalog_jsonl"]
        mapping = root / "mapping.jsonl"
        mapping.write_text(json.dumps({"source_name":"mcp-fictional", "material_kind":"minutes", "target":{
            "base_url":origin, "group":group.acronym,"meeting":session.meeting.number,"session":str(session.pk)}})+"\n")
        prepared = Path(invoke("minutes", "plan", "--mcp-root", source, "--catalog", catalog,
            "--mapping", mapping, "--source-name", "mcp-fictional", "--output-dir", root / "prepared")["plan_json"])
        content = b"# Selected fictional correction\n"
        md = prepared.parent / "derivatives/markdown/minutes.md"
        md.parent.mkdir(parents=True, mode=0o700)
        md.write_bytes(content)
        plan = json.loads(prepared.read_text())
        plan.update(requested_formats=["markdown"], conversion_implemented=True, publish_minutes_format="markdown",
            derivatives=[{"format":"markdown","status":"prepared","converter":{"name":"pandoc","path":"/fictional/pandoc","version":"fixture; not executed"},
                "files":[{"path":"derivatives/markdown/minutes.md","bytes":len(content),"sha256":hashlib.sha256(content).hexdigest()}]}])
        prepared.write_text(json.dumps(plan)+"\n")

        def observe(name):
            paths = invoke("minutes", "upload-plan", "--minutes-plan", prepared,
                "--publish-minutes-format", "markdown", "--output-dir", root / name)
            return json.loads(Path(paths["plan_json"]).read_text())

        created = observe("create")
        check("real_API_absent_minutes_detected", created["current_minutes"] is None and created["proposed_action"] == "create")
        client = Client()
        client.force_login(person.user)
        route = reverse("ietf.meeting.views.upload_session_minutes", kwargs={"num":session.meeting.number,"session_id":session.pk})
        original = b"# Original fictional Minutes\n"
        with base.patch("ietf.utils.mail.send_smtp"):
            response = client.post(route, {"file":SimpleUploadedFile("fixture.md",original)})
        assert response.status_code == 302, response.status_code
        minutes = session.presentations.get(document__type_id="minutes").document
        revised = observe("revise")
        current = revised["current_minutes"]
        check("real_API_minutes_filter_and_identity", current["name"] == minutes.name and str(current["id"]) == str(minutes.pk))
        check("real_revision_and_download_bytes_bound", current["revision"] == "00" and current["sha256"] == hashlib.sha256(original).hexdigest())
        check("real_target_relationships_verified", revised["target_verified_online"] and revised["input"]["target"]["group"] == group.acronym)
        second = SessionFactory(group=group, meeting=session.meeting)
        second.presentations.create(document=minutes, rev=minutes.rev)
        shared = observe("shared")
        check("real_shared_associations_observed", len(shared["current_minutes"]["linked_sessions"]) == 2)
        check("real_shared_scope_blocked", "shared_minutes_scope_requires_separate_review" in shared["blockers"])
        minutes.refresh_from_db()
        check("planner_did_not_revise_minutes", minutes.rev == "00")
        check("planner_HTTP_only_GET_no_cookie", bool(traffic) and all(x["method"] == "GET" and not x["cookie"] for x in traffic))
        check("no_authority_or_team_approval_claim", not any(shared[x] for x in ("authenticated","actor_verified","permissions_checked","team_approval_verified","server_mutation_attempted","eligible_for_upload")))
        Path("/proof/django-plan-results.json").write_text(json.dumps({"successful":True,"checks_passed":len(checks),"checks":checks,
            "datatracker_revision":"c621538b3203774adab8a202930e237c247ad43c", "HTTP_GETs":len(traffic),"HTTP_POSTs_from_planner":0,
            "scope":"real CLI against disposable Django WSGI, PostgreSQL and storage; prepared converter evidence fictional"},indent=2)+"\n")
        print(json.dumps({"successful":True,"checks_passed":len(checks),"GETs":len(traffic)}))
    finally:
        if server is not None:
            server.shutdown()
            server.server_close()
        if worker is not None:
            worker.join(timeout=5)
        base.teardown_databases(config, verbosity=0)
        base.teardown_test_environment()


if __name__ == "__main__":
    main()
