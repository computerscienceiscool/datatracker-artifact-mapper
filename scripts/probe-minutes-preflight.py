"""Qualify Minutes preflight against disposable actual Datatracker; GET only."""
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
            entry = {"method": environ["REQUEST_METHOD"], "path": environ["PATH_INFO"],
                     "cookie": bool(environ.get("HTTP_COOKIE"))}
            traffic.append(entry)
            def capture(status, headers, exc_info=None):
                entry["status"] = int(status.split()[0])
                return start_response(status, headers, exc_info)
            return application(environ, capture)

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
        # The planner's existing nine checks above remain separate from these
        # authenticated preflight checks. All fixture mutations use test setup.
        import datetime
        from ietf.meeting.models import SchedulingEvent

        def cookie_file(local_client, label, default=False, value=None):
            if default:
                cfg = Path(os.environ["XDG_CONFIG_HOME"])
                for directory in (cfg, cfg / "dtmap", cfg / "dtmap/sessions"):
                    directory.mkdir(mode=0o700, exist_ok=True)
                cookie_path = cfg / "dtmap/sessions" / (hashlib.sha256(origin.encode()).hexdigest() + ".cookies")
            else:
                cookie_path = root / (label + ".cookies")
            session_value = value if value is not None else local_client.cookies["sessionid"].value
            cookie_path.write_text("# Netscape HTTP Cookie File\n# dtmap origin: " + origin +
                                   "\n127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t" + session_value + "\n")
            cookie_path.chmod(0o600)
            return cookie_path

        saved_cookie = cookie_file(client, "chair", default=True)
        saved_cookie_before = saved_cookie.read_bytes()
        protected = {p: p.read_bytes() for p in (prepared, md, mapping, source / "mcp-fictional.docx")}
        preflight_results = []

        def run_preflight(label, proposal, cookie=None):
            arguments = ["/proof/dtmap", "minutes", "preflight", "--plan", str(proposal),
                         "--output-dir", str(root / label)]
            if cookie is not None:
                arguments.extend(["--cookie-jar", str(cookie)])
            return subprocess.run(arguments, capture_output=True, text=True, timeout=45)

        def successful_preflight(label, proposal, cookie=None):
            result = run_preflight(label, proposal, cookie)
            assert result.returncode == 0, (label, result.returncode, result.stderr)
            paths = json.loads(result.stdout)
            receipt = json.loads(Path(paths["preflight_json"]).read_text())
            preflight_results.append(receipt)
            check(label + "_authenticated_actor_and_form", receipt["authenticated"] and
                  receipt["actor_verified"] and receipt["permissions_checked"] and
                  str(receipt["actor"]["person_id"]) == str(person.pk) and
                  receipt["actor"]["username"] == person.user.username and receipt["form"]["csrf_present"])
            check(label + "_no_submission_or_team_approval", receipt["upload_implemented"] and not any(receipt[key] for key in
                  ("eligible_for_upload", "server_mutation_attempted", "team_approval_verified")))
            check(label + "_no_added_sessions", receipt["form"]["proposed_additional_sessions"] == [])
            for key in ("preflight_json", "preflight_markdown"):
                artifact = Path(paths[key])
                raw = artifact.read_bytes()
                check(label + "_" + key + "_private_without_credentials",
                      artifact.stat().st_mode & 0o777 == 0o600 and
                      client.cookies["sessionid"].value.encode() not in raw and
                      b"csrfmiddlewaretoken" not in raw and b"<form" not in raw and
                      str(saved_cookie).encode() not in raw)
            return receipt

        shared_receipt = successful_preflight("shared-preflight", root / "shared/minutes-upload-plan.json")
        check("shared_scope_stays_blocked", shared_receipt["form"]["shared_scope_available"] and
              "shared_minutes_scope_requires_separate_review" in shared_receipt["blockers"])

        second.presentations.filter(document=minutes).delete()
        observe("unshared")
        unshared_plan = root / "unshared/minutes-upload-plan.json"
        explicit_cookie = cookie_file(client, "explicit-chair")
        single_receipt = successful_preflight("single-preflight", unshared_plan, explicit_cookie)
        check("other_session_option_not_implicitly_selected", str(second.pk) in
              single_receipt["form"]["additional_session_options"] and
              not single_receipt["form"]["shared_scope_available"])

        def refused_preflight(label, proposal, cookie=None, form_denied=False):
            before = len(traffic)
            result = run_preflight(label, proposal, cookie)
            check(label + "_refused_without_receipt", result.returncode == 2 and not result.stdout and
                  not (root / label).exists())
            if form_denied:
                check(label + "_actual_form_403", any(entry["path"] == route and entry.get("status") == 403
                      for entry in traffic[before:]))

        refused_preflight("stale-links", root / "shared/minutes-upload-plan.json")
        outsider = PersonFactory()
        outsider_client = Client()
        outsider_client.force_login(outsider.user)
        outsider_cookie = cookie_file(outsider_client, "outsider")
        refused_preflight("unprivileged", unshared_plan, outsider_cookie, form_denied=True)
        expired_cookie = cookie_file(client, "expired", value="fictional-invalid-session")
        refused_preflight("expired", unshared_plan, expired_cookie)

        SchedulingEvent.objects.create(session=session, status_id="canceled", by=person)
        refused_preflight("canceled", unshared_plan, form_denied=True)
        SchedulingEvent.objects.create(session=session, status_id="sched", by=person)
        original_date = session.meeting.date
        session.meeting.date = date_today() - datetime.timedelta(days=400)
        session.meeting.save(update_fields=["date"])
        refused_preflight("past-cutoff", unshared_plan, form_denied=True)
        session.meeting.date = original_date
        session.meeting.save(update_fields=["date"])

        check("preflight_left_revision_00", session.presentations.get(document__type_id="minutes").document.rev == "00")
        with base.patch("ietf.utils.mail.send_smtp"):
            changed = client.post(route, {"file":SimpleUploadedFile("fixture.md", b"# Fixture revision after preflight\n")})
        assert changed.status_code == 302
        refused_preflight("stale-revision", unshared_plan)
        check("preflight_left_setup_revision_01", session.presentations.get(document__type_id="minutes").document.rev == "01")
        check("preflight_kept_sources_and_saved_cookie", saved_cookie.read_bytes() == saved_cookie_before and
              all(path.read_bytes() == raw for path, raw in protected.items()))
        check("all_preflight_http_was_GET", all(entry["method"] == "GET" for entry in traffic))
        Path("/proof/preflight-results.json").write_text(json.dumps({
            "successful":True,"checks_passed":len(checks),"checks":checks,
            "datatracker_revision":"c621538b3203774adab8a202930e237c247ad43c",
            "http_GETs":len(traffic),"http_POSTs_from_mapper":0,
            "scope":"real CLI against disposable actual Datatracker WSGI/DB/storage; fictional content and converter evidence",
            "fixture_mutations":"setup only: original upload, shared-link removal, status/date changes and one revision; mapper sent GET only"
        },indent=2)+"\n")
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
