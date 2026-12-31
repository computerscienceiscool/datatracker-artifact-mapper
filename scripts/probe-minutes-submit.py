"""Qualify confirmed Minutes publication and GET-only recovery using fictional records."""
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
    guard={"directory":None,"lose_response":False,"armed_posts":0,"backend_redirect_replaced":False}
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
            if environ["REQUEST_METHOD"]=="POST":
                marker=guard["directory"]/"minutes-upload-attempt.json"
                attempt=json.loads(marker.read_text())
                assert attempt["state"]=="uncertain" and attempt["post_may_have_occurred"]
                assert str(attempt["actor"]["person_id"])==str(person.pk)
                guard["armed_posts"]+=1
                import io
                body=environ["wsgi.input"].read(int(environ["CONTENT_LENGTH"]))
                assert b'name="apply_to_sessions"' not in body and b'name="scope"' not in body
                assert b'name="csrfmiddlewaretoken"' in body and b'filename="minutes.md"' in body
                assert environ.get("HTTP_ORIGIN")==origin
                environ["wsgi.input"]=io.BytesIO(body)
            def capture(status, headers, exc_info=None):
                entry["status"] = int(status.split()[0])
                if environ["REQUEST_METHOD"]=="POST" and guard["lose_response"]:
                    assert entry["status"]==302
                    guard["backend_redirect_replaced"]=True
                    return start_response("503 Service Unavailable",[("Content-Length","0")],exc_info)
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
        # Each pipeline is a new explicitly reviewed intent. Earlier bundles
        # remain unchanged so their recovery evidence can still be validated.
        def pipeline(label, target_session, data):
            target_map = root / (label + "-map.jsonl")
            target_map.write_text(json.dumps({"source_name":"mcp-fictional","material_kind":"minutes","target":{
                "base_url":origin,"group":group.acronym,"meeting":target_session.meeting.number,"session":str(target_session.pk)}})+"\n")
            prep_path = Path(invoke("minutes","plan","--mcp-root",source,"--catalog",catalog,"--mapping",target_map,
                "--source-name","mcp-fictional","--output-dir",root/(label+"-prepared"))["plan_json"])
            artifact = prep_path.parent / "derivatives/markdown/minutes.md"
            artifact.parent.mkdir(parents=True,mode=0o700)
            artifact.write_bytes(data)
            prep = json.loads(prep_path.read_text())
            prep.update(requested_formats=["markdown"],conversion_implemented=True,publish_minutes_format="markdown",
                derivatives=[{"format":"markdown","status":"prepared","converter":{"name":"pandoc","path":"/fictional/pandoc","version":"fixture; not executed"},
                    "files":[{"path":"derivatives/markdown/minutes.md","bytes":len(data),"sha256":hashlib.sha256(data).hexdigest()}]}])
            prep_path.write_text(json.dumps(prep)+"\n")
            plan_path = Path(invoke("minutes","upload-plan","--minutes-plan",prep_path,
                "--publish-minutes-format","markdown","--output-dir",root/(label+"-plan"))["plan_json"])
            preflight_path = Path(invoke("minutes","preflight","--plan",plan_path,
                "--output-dir",root/(label+"-preflight"))["preflight_json"])
            return plan_path, preflight_path

        def submit(preflight_path, label, confirm=True):
            args=["/proof/dtmap","minutes","upload","--preflight",str(preflight_path)]
            if confirm: args.append("--confirm-upload")
            result=subprocess.run(args,capture_output=True,text=True,timeout=45)
            return result

        def post_count():
            return sum(entry["method"]=="POST" for entry in traffic)

        plan_path, preflight_path = pipeline("submit-revision", session, b"# New fictional correction from mapper\n")
        before = post_count()
        result = submit(preflight_path,"no-confirm",False)
        check("missing_confirmation_refused_without_POST",result.returncode==2 and post_count()==before and
              not (plan_path.parent/"minutes-upload-attempt.json").exists())
        result = submit(root/"shared-preflight/minutes-preflight.json","shared-refused")
        check("shared_execution_refused_without_POST",result.returncode==2 and post_count()==before)
        result = submit(root/"single-preflight/minutes-preflight.json","stale-refused")
        check("stale_execution_refused_without_POST",result.returncode==2 and post_count()==before)

        # Revoke only the fictional chair role after reviewing the preflight.
        # The real form must refuse the fresh check before any attempt is armed.
        from ietf.group.models import Role
        Role.objects.filter(person=person,group=group,name_id="chair").delete()
        result = submit(preflight_path,"revoked-role")
        check("revoked_role_rechecked_before_POST",result.returncode==2 and post_count()==before and
              not (plan_path.parent/"minutes-upload-attempt.json").exists())
        RoleFactory(name_id="chair",group=group,person=person)

        guard["directory"] = plan_path.parent
        result = submit(preflight_path,"revision")
        assert result.returncode==0,(result.returncode,result.stderr)
        paths=json.loads(result.stdout)
        receipt=json.loads(Path(paths["receipt_json"]).read_text())
        after=session.presentations.get(document__type_id="minutes").document
        check("actual_revision_uploaded_once",paths["verified"] and post_count()==before+1)
        check("actual_revision_preserves_document_identity",after.pk==minutes.pk and after.name==minutes.name)
        check("actual_previous_revision_bytes_verified",receipt["outcome"]["old_file_required"] and receipt["outcome"]["old_file_verified"])
        check("actual_new_revision_actor_and_active_state",receipt["outcome"]["active_state_verified"] and
              receipt["outcome"]["revision_event"]["by"]==f"/api/v1/person/person/{person.pk}/")
        check("other_session_not_implicitly_linked",not second.presentations.filter(document__type_id="minutes").exists())
        result=submit(preflight_path,"duplicate")
        check("same_intent_cannot_POST_twice",result.returncode==2 and post_count()==before+1)
        recon=invoke("minutes","reconcile","--plan",plan_path)
        check("verified_intent_reconciles_without_POST",recon["verified"] and post_count()==before+1)

        new_session=SessionFactory(group=group,meeting__type_id="interim",meeting__date=date_today())
        new_plan,new_preflight=pipeline("submit-create",new_session,b"# Fictional new Minutes from mapper\n")
        guard["directory"]=new_plan.parent
        result=submit(new_preflight,"create")
        assert result.returncode==0,(result.returncode,result.stderr)
        new_paths=json.loads(result.stdout)
        new_doc=new_session.presentations.get(document__type_id="minutes").document
        check("actual_creation_is_single_revision_00",new_paths["verified"] and new_doc.rev=="00" and
              new_session.presentations.filter(document__type_id="minutes").count()==1)

        uncertain_plan,uncertain_preflight=pipeline("submit-uncertain",session,b"# Later fictional correction for response-loss proof\n")
        guard["directory"]=uncertain_plan.parent
        guard["lose_response"]=True
        before=post_count()
        result=submit(uncertain_preflight,"response-lost")
        check("post_commit_response_failure_stays_uncertain",result.returncode==4 and post_count()==before+1 and
              json.loads(result.stdout)["state"]=="uncertain")
        guard["lose_response"]=False
        result=submit(uncertain_preflight,"uncertain-repeat")
        check("uncertain_intent_cannot_repeat_POST",result.returncode==2 and post_count()==before+1)
        recon=invoke("minutes","reconcile","--plan",uncertain_plan)
        check("accepted_uncertain_revision_recovered_by_GET",recon["verified"] and post_count()==before+1)
        check("all_mapper_POSTs_had_durable_marker",guard["armed_posts"]==post_count()==3)
        check("normal_response_lost_after_actual_backend_commit",guard["backend_redirect_replaced"])
        check("all_original_sources_and_cookie_remain_unchanged",saved_cookie.read_bytes()==saved_cookie_before and
              all(path.read_bytes()==raw for path,raw in protected.items()))
        Path("/proof/submit-results.json").write_text(json.dumps({
            "successful":True,"checks_passed":len(checks),"checks":checks,
            "datatracker_revision":"c621538b3203774adab8a202930e237c247ad43c",
            "mapper_GETs":sum(e["method"]=="GET" for e in traffic),"mapper_POSTs":post_count(),
            "scope":"real mapper CLI against disposable actual Datatracker, PostgreSQL and material storage; fictional data and converter evidence",
            "loss_fixture":"WSGI wrapper substitutes HTTP 503 for the backend redirect after the actual database commit; it changes no Datatracker source",
            "fixture_mutations":"preflight setup only, including role revocation/restore; three actual mapper POSTs performed the tested publication operations"
        },indent=2)+"\n")
        print(json.dumps({"successful":True,"checks_passed":len(checks),"POSTs":post_count()}))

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
