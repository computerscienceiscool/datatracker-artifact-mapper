"""Characterize native Minutes format and association effects using fictional records."""
import datetime
import hashlib
import json
import os
from pathlib import Path
import subprocess

import bleach
from django.conf import settings
from django.urls import reverse
from pyquery import PyQuery
from ietf.doc.models import NewRevisionDocEvent
from ietf.doc.storage_utils import retrieve_bytes
from ietf.meeting.factories import SessionFactory, TimeSlotFactory
from ietf.meeting.models import SessionPresentation
from ietf.utils.html import clean_html
from ietf.utils.timezone import date_today


def qualify(report, check, public, signed_in, chair, group, first, pdf):
    origin = settings.IDTRACKER_BASE_URL
    cases = report["native_formats"] = {}
    report["bleach"] = bleach.__version__
    impact_mode = os.environ.get("DTMAP_PDF_MODE") == "impact"
    fixtures = {"shared": 260925, "txt": 260926} if impact_mode else {}

    def new_session(label):
        return SessionFactory(group=group, meeting__type_id="interim",
                              meeting__number="interim-2027-map-" + label,
                              meeting__time_zone="UTC",
                              meeting__date=date_today(datetime.UTC) - datetime.timedelta(days=1),
                              **({"id": fixtures[label]} if label in fixtures else {}))

    def inspect_impact(label, operation, fixture, expected_sessions):
        root = Path(os.environ["DTMAP_BUNDLE_ROOT"])
        jar = root / "impact.cookies"
        if not jar.exists():
            with os.fdopen(os.open(jar, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as stream:
                value = signed_in.cookies.get(settings.SESSION_COOKIE_NAME, domain="127.0.0.1", path="/")
                stream.write(f"# Netscape HTTP Cookie File\n127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t{value}\n")

        def cli(*args):
            run = subprocess.run([str(root / "dtmap"), "minutes", *map(str, args)],
                                 capture_output=True, text=True, timeout=45)
            if run.returncode:
                raise AssertionError(f"{label}: mapper exit {run.returncode}: {run.stderr.strip()}")
            return json.loads(run.stdout)

        traffic = report["traffic"]
        start = len(traffic)
        source = root / ("prepared-impact-" + label) / "minutes-plan.json"
        plan = cli("upload-plan", "--minutes-plan", source, "--publish-minutes-format",
                   "pdf", "--output-dir", root / ("impact-upload-" + operation))
        response = cli("impact-plan", "--plan", plan["plan_json"], "--operation", operation,
                       "--cookie-jar", jar, "--output-dir", root / ("impact-" + operation))
        data = json.loads(Path(response["impact_json"]).read_text())
        observed = data["observation"]
        link = fixture.presentations.get(document__type_id="minutes")
        check(operation + " observes exact existing document, actor and all linked sessions",
              observed["current_minutes"]["id"] == link.document_id
              and {int(row["session_id"]) for row in observed["observed_sessions"]} == expected_sessions
              and data["observed_actor"]["person_id"] == chair.pk
              and all(row["form_access"] == "supported_form_readable" for row in observed["observed_sessions"]))
        if operation == "replace":
            check("replacement namespace includes original document and links",
                  any(candidate["id"] == link.document_id and len(candidate["links"]) == 2
                      for candidate in observed["replacement_candidates"]))
        check(operation + " made zero POSTs and issued no write authority",
              len(traffic) > start and all(item["method"] == "GET" for item in traffic[start:])
              and not data["eligible_for_upload"] and not data["server_mutation_attempted"]
              and not data["complete_native_effects_verified"])
        report.setdefault("impact_plans", {})[operation] = {
            "document": link.document_id, "observed_sessions": sorted(expected_sessions),
            "gets": len(traffic) - start, "blockers": data["blockers"],
        }

    def post(fixture, filename, mime, content, **fields):
        path = reverse("ietf.meeting.views.upload_session_minutes", kwargs={
            "num": fixture.meeting.number, "session_id": fixture.pk,
        })
        form = signed_in.get(origin + path, timeout=15, allow_redirects=False)
        token = PyQuery(form.content)('form[enctype="multipart/form-data"] input[name="csrfmiddlewaretoken"]').val()
        check("authenticated form for " + filename, form.status_code == 200
              and form.headers.get("X-Datatracker-Is-Authenticated") == "yes" and bool(token))
        response = signed_in.post(origin + path, timeout=20, allow_redirects=False,
                                  data={"csrfmiddlewaretoken": token, **fields},
                                  files={"file": (filename, content, mime)}, headers={"Origin": origin})
        if response.status_code != 302:
            errors = [item.text() for item in PyQuery(response.content)(".errorlist li").items()]
            raise AssertionError(f"{filename}: native HTTP {response.status_code}: {errors}")

    def observe(label, fixture, rev, submitted, expected):
        link = fixture.presentations.get(document__type_id="minutes")
        doc = link.document
        event = NewRevisionDocEvent.objects.get(doc=doc, rev=rev)
        response = public.get(f"{origin}/meeting/{fixture.meeting.number}/materials/{doc.uploaded_filename}",
                              timeout=15, allow_redirects=False)
        check(label + " canonical revision and actor", doc.rev == link.rev == rev
              and event.by_id == chair.pk and doc.get_state_slug() == "active")
        check(label + " download matches expected native storage",
              response.status_code == 200 and response.content == expected
              and retrieve_bytes("minutes", doc.uploaded_filename) == expected)
        cases[label] = {"document_id": doc.pk, "document_name": doc.name,
                        "revision": doc.rev, "association_id": link.pk,
                        "actor_id": event.by_id, "filename": doc.uploaded_filename,
                        "content_type": response.headers["Content-Type"],
                        "source_sha256": hashlib.sha256(submitted).hexdigest(),
                        "stored_sha256": hashlib.sha256(expected).hexdigest(),
                        "source_bytes": len(submitted), "stored_bytes": len(expected)}
        return doc, link

    post(first, "minutes.pdf", "application/pdf", pdf)
    old, old_link = observe("pdf_initial", first, "00", pdf, pdf)
    revised_pdf = pdf + b"\n% Fictional revision marker\n"
    post(first, "minutes.pdf", "application/pdf", revised_pdf)
    new, new_link = observe("pdf_revision", first, "01", revised_pdf, revised_pdf)
    check("PDF revision retains document, sole link and old bytes",
          (new.pk, new.name, new_link.pk) == (old.pk, old.name, old_link.pk)
          and list(new.session_set.values_list("pk", flat=True)) == [first.pk]
          and retrieve_bytes("minutes", old.uploaded_filename) == pdf)

    text_session = new_session("txt")
    text = "Fictional text notes.\r\nCafé.\r\n".encode()
    post(text_session, "minutes.txt", "text/plain", text)
    old, old_link = observe("txt_initial", text_session, "00", text, text)
    revised_text = "Fictional revised text.\nCafé.\n".encode()
    post(text_session, "minutes.txt", "text/plain", revised_text)
    new, new_link = observe("txt_revision", text_session, "01", revised_text, revised_text)
    check("TXT revision retains identity, sole link, UTF-8 and old bytes",
          (new.pk, new.name, new_link.pk) == (old.pk, old.name, old_link.pk)
          and list(new.session_set.values_list("pk", flat=True)) == [text_session.pk]
          and retrieve_bytes("minutes", old.uploaded_filename) == text)
    if impact_mode:
        inspect_impact("format", "format-change", text_session, {text_session.pk})
    post(text_session, "minutes.pdf", "application/pdf", pdf)
    changed, changed_link = observe("txt_to_pdf", text_session, "02", pdf, pdf)
    check("native format change advances the same document and preserves prior TXT",
          (changed.pk, changed.name, changed_link.pk) == (new.pk, new.name, new_link.pk)
          and retrieve_bytes("minutes", new.uploaded_filename) == revised_text)

    markup = b'<!doctype html><html><body><p class="fictional">Fictional &amp; safe.</p></body></html>\r\n'
    expected = clean_html(markup.decode("utf-8")).encode("utf-8")
    check("fixture is changed by the pinned sanitizer", expected != markup)
    for ext in ("html", "htm"):
        fixture = new_session(ext)
        post(fixture, "minutes." + ext, "text/html", markup)
        observe(ext + "_normalized", fixture, "00", markup, expected)

    shared = new_session("shared")
    peer = SessionFactory(group=group, meeting=shared.meeting, add_to_schedule=False)
    schedule = shared.official_timeslotassignment()
    other_slot = TimeSlotFactory(meeting=shared.meeting, time=schedule.timeslot.time + datetime.timedelta(days=1))
    peer.timeslotassignments.create(timeslot=other_slot, schedule=schedule.schedule)
    post(shared, "minutes.pdf", "application/pdf", pdf, apply_to_sessions=[peer.pk])
    old, _ = observe("shared_initial", shared, "00", pdf, pdf)
    before = list(SessionPresentation.objects.filter(document=old).order_by("session_id").values_list("session_id", "rev"))
    check("initial shared PDF populates both fictional links", before == sorted([(shared.pk, "00"), (peer.pk, "00")]))
    if impact_mode:
        inspect_impact("shared", "shared-revise", shared, {shared.pk, peer.pk})
        inspect_impact("shared", "replace", shared, {shared.pk, peer.pk})
    post(shared, "minutes.pdf", "application/pdf", revised_pdf, scope="revise")
    revised, _ = observe("shared_revision", shared, "01", revised_pdf, revised_pdf)
    after = list(SessionPresentation.objects.filter(document=revised).order_by("session_id").values_list("session_id", "rev"))
    check("native shared revision advances both links",
          revised.pk == old.pk and after == sorted([(shared.pk, "01"), (peer.pk, "01")])
          and retrieve_bytes("minutes", old.uploaded_filename) == pdf)
    post(shared, "minutes.pdf", "application/pdf", pdf, scope="replace")
    owner_link = shared.presentations.get(document__type_id="minutes")
    peer_link = peer.presentations.get(document__type_id="minutes")
    replacement, _ = observe("shared_replacement_owner", shared, owner_link.rev, pdf, pdf)
    peer_doc, _ = observe("shared_replacement_peer", peer, peer_link.rev, revised_pdf, revised_pdf)
    check("replacement divides the shared relation and preserves peer bytes",
          replacement.pk != peer_doc.pk and retrieve_bytes("minutes", revised.uploaded_filename) == revised_pdf)
    cases["shared_link_effects"] = {"before_revision": before, "after_revision": after,
                                    "owner_session": shared.pk, "peer_session": peer.pk,
                                    "replacement_reused_original": replacement.pk == revised.pk,
                                    "peer_relinked": peer_doc.pk != revised.pk}
    report["outcome"] = "native-formats-verified"
