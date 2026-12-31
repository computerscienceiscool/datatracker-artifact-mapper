"""Functional Minutes probe. Run only in the documented disposable runtime."""
import codecs
import hashlib
import json
import os
from pathlib import Path
import sys
import unittest
from unittest.mock import patch

os.environ.setdefault("DJANGO_SETTINGS_MODULE", "dtmap_settings")
import django
django.setup()
from django.conf import settings
from django.core.files.uploadedfile import SimpleUploadedFile
from django.db import connection
from django.test import Client
from django.test.utils import setup_databases, teardown_databases, setup_test_environment, teardown_test_environment
from django.urls import reverse
from pyquery import PyQuery
from ietf.doc.models import NewRevisionDocEvent
from ietf.doc.storage_utils import retrieve_bytes
from ietf.meeting.factories import SessionFactory
from ietf.meeting.test_collaborative_notes_navigation import CollaborativeNotesNavigationTests
from ietf.person.factories import PersonFactory
from ietf.group.factories import RoleFactory
from ietf.meeting.tests_views import make_group_sessions
from ietf.utils.test_runner import load_and_run_fixtures

observations = {}


class MinutesProbe(CollaborativeNotesNavigationTests):
    def client_for(self, person):
        client = Client(enforce_csrf_checks=True)
        client.force_login(person.user)
        return client

    def path(self, session, num=None):
        return reverse("ietf.meeting.views.upload_session_minutes", kwargs={
            "num": num or session.meeting.number, "session_id": session.pk})

    def upload(self, client, session, content, filename="fixture.md", mime="text/plain", num=None, **fields):
        path = self.path(session, num)
        page = client.get(path, secure=True)
        self.assertEqual(page.status_code, 200)
        token = PyQuery(page.content)('input[name="csrfmiddlewaretoken"]').attr("value")
        self.assertTrue(token)
        return client.post(path, {"csrfmiddlewaretoken": token,
            "file": SimpleUploadedFile(filename, content, content_type=mime), **fields},
            secure=True, HTTP_ORIGIN="https://testserver", HTTP_IDEMPOTENCY_KEY="fictional-fixed-key")

    def saved_minutes(self, session):
        return session.presentations.get(document__type_id="minutes").document

    def test_revisions_retries_and_route(self):
        session = self.make_session(0)
        client = self.client_for(self.chair)
        content = b"# Fictional minutes\nOriginal text.\n"
        # CSRF must be enforced, not bypassed by Django's default test client.
        rejected = client.post(self.path(session), {"file": SimpleUploadedFile("fixture.md", content)}, secure=True)
        self.assertEqual(rejected.status_code, 403)
        self.assertFalse(session.presentations.filter(document__type_id="minutes").exists())
        self.assertEqual(self.upload(client, session, content).status_code, 302)
        doc = self.saved_minutes(session)
        original_id, original_name, original_file = doc.pk, doc.name, doc.uploaded_filename
        self.assertEqual(doc.rev, "00")
        self.assertEqual(doc.get_state_slug(), "active")
        self.assertEqual(retrieve_bytes("minutes", original_file), content)
        revised = b"# Fictional minutes\nLate correction.\n"
        self.assertEqual(self.upload(client, session, revised).status_code, 302)
        doc.refresh_from_db()
        self.assertEqual((doc.pk, doc.name, doc.rev), (original_id, original_name, "01"))
        self.assertEqual(retrieve_bytes("minutes", original_file), content)
        self.assertEqual(retrieve_bytes("minutes", doc.uploaded_filename), revised)
        actor = NewRevisionDocEvent.objects.filter(doc=doc, rev="01").get().by_id
        self.assertEqual(actor, self.chair.pk)
        # Same bytes and same Idempotency-Key are deliberately retried.
        self.assertEqual(self.upload(client, session, revised).status_code, 302)
        doc.refresh_from_db()
        self.assertEqual(doc.rev, "02")
        # The route meeting segment is not independently validated by this view.
        self.assertEqual(self.upload(client, session, revised, num="999999").status_code, 302)
        doc.refresh_from_db()
        self.assertEqual(doc.rev, "03")
        self.assertEqual(session.presentations.filter(document=doc).count(), 1)
        observations["revisions"] = {"csrf_missing":403, "initial_revision":"00", "next_revision":"01",
            "document_identity_preserved":True, "old_bytes_preserved":True, "actor_is_authenticated_person":True,
            "identical_retry_with_same_idempotency_key_creates_revision":"02",
            "wrong_meeting_segment_with_correct_session_accepted":True, "single_session_link":True,
            "state":"active", "upload_path_template":"/meeting/{meeting}/session/{session_id}/minutes"}

    def test_permissions_and_inactive(self):
        session = self.make_session(0)
        outsider = self.client_for(PersonFactory())
        self.assertEqual(outsider.get(self.path(session), secure=True).status_code, 403)
        outsider.cookies["csrftoken"] = "a" * 32
        self.assertEqual(outsider.post(self.path(session), {"csrfmiddlewaretoken":"a" * 32},
            secure=True, HTTP_ORIGIN="https://testserver").status_code, 403)
        self.assertFalse(session.presentations.filter(document__type_id="minutes").exists())
        anonymous = Client()
        response = anonymous.get(self.path(session), secure=True)
        self.assertIn(response.status_code, (302, 403))
        chair = self.client_for(self.chair)
        canceled = SessionFactory(group=self.group, meeting=session.meeting, status_id="canceled")
        self.assertEqual(chair.get(self.path(canceled), secure=True).status_code, 403)
        old = self.make_session(-400)
        self.assertTrue(old.is_material_submission_cutoff())
        self.assertEqual(chair.get(self.path(old), secure=True).status_code, 403)
        observations["permissions"] = {"unprivileged_get":403, "unprivileged_post":403,
            "anonymous_get":response.status_code, "canceled_chair_get":403,
            "past_cutoff_chair_get":403, "unauthorized_created_no_minutes":True}

    def test_shared_revision_and_replace(self):
        first, second = make_group_sessions(["sched", "sched"])
        RoleFactory(name_id="chair", group=first.group, person=self.chair)
        client = self.client_for(self.chair)
        self.assertEqual(self.upload(client, first, b"Shared fictional minutes.\n", apply_to_sessions=[second.pk]).status_code, 302)
        shared = self.saved_minutes(first)
        self.assertEqual(self.saved_minutes(second).pk, shared.pk)
        self.assertEqual(self.upload(client, first, b"Shared correction.\n", scope="revise").status_code, 302)
        self.assertEqual(self.saved_minutes(first).rev, "01")
        self.assertEqual(self.saved_minutes(second).rev, "01")
        self.assertEqual(second.presentations.get(document=shared).rev, "01")
        self.assertEqual(self.upload(client, first, b"Only first session.\n", scope="replace").status_code, 302)
        own = self.saved_minutes(first)
        self.assertNotEqual(own.pk, shared.pk)
        self.assertEqual(own.rev, "00")
        self.assertEqual(self.saved_minutes(second).pk, shared.pk)
        self.assertEqual(self.saved_minutes(second).rev, "01")
        observations["sharing"] = {"apply_to_sessions_shares_one_document":True,
            "revision_updates_both_links":"01", "replace_creates_different_document":"00",
            "replace_preserves_other_session_shared_document":"01"}

    def test_interim_replace_reclaims_session_name(self):
        import datetime
        from ietf.meeting.factories import TimeSlotFactory
        first = self.make_session(0)
        second = SessionFactory(group=self.group, meeting=first.meeting, add_to_schedule=False)
        slot = first.official_timeslotassignment().timeslot
        other_slot = TimeSlotFactory(meeting=first.meeting, time=slot.time + datetime.timedelta(days=1))
        second.timeslotassignments.create(timeslot=other_slot, schedule=first.meeting.schedule)
        client = self.client_for(self.chair)
        original = b"Shared interim fictional minutes.\n"
        self.assertEqual(self.upload(client, first, original, apply_to_sessions=[second.pk]).status_code, 302)
        shared = self.saved_minutes(first)
        self.assertEqual(self.upload(client, first, b"Only first interim session.\n", scope="replace").status_code, 302)
        own, copied = self.saved_minutes(first), self.saved_minutes(second)
        self.assertEqual(own.pk, shared.pk)
        self.assertEqual(own.rev, "01")
        self.assertNotEqual(copied.pk, shared.pk)
        self.assertEqual(retrieve_bytes("minutes", copied.uploaded_filename), original)
        observations["interim_replace"] = {"own_name_reused":True, "own_revision":"01",
            "other_session_relinked_to_copy":True, "other_session_old_bytes_preserved":True}

    def test_text_transformations(self):
        client = self.client_for(self.chair)
        cases = [
            ("lf", b"# Fictional minutes\nPlain text.\n", "fixture.md", "text/plain", False),
            ("crlf", b"# Fictional minutes\r\nPlain text.\r\n", "fixture.md", "text/plain", False),
            ("bom", codecs.BOM_UTF8 + b"# Fictional minutes\nPlain text.\n", "fixture.md", "text/plain", True),
            ("html", b"<html><body><p class='fictional'>Fictional minutes.</p></body></html>", "fixture.html", "text/html", True),
        ]
        result = {}
        for name, raw, filename, mime, expected_change in cases:
            with self.subTest(name=name):
                session = self.make_session(0)
                response = self.upload(client, session, raw, filename, mime)
                self.assertEqual(response.status_code, 302, response.content[:500])
                stored = retrieve_bytes("minutes", self.saved_minutes(session).uploaded_filename)
                self.assertEqual(stored != raw, expected_change)
                if name == "bom": self.assertEqual(stored, raw[len(codecs.BOM_UTF8):])
                result[name] = {"input_sha256":hashlib.sha256(raw).hexdigest(),
                    "stored_sha256":hashlib.sha256(stored).hexdigest(),
                    "input_bytes":len(raw), "stored_bytes":len(stored), "changed":stored != raw}
        observations["text_formats"] = result


def main():
    db = settings.DATABASES["default"]
    assert os.environ.get("DTMAP_DISPOSABLE_PROBE") == "1"
    assert settings.SETTINGS_MODULE == "dtmap_settings" and settings.SERVER_MODE == "test"
    assert db["HOST"] == "/proof/socket" and db["TEST"]["NAME"] == "test_dtmap_minutes_jaicrm67"
    assert settings.BLOBDB_DATABASE == "default" and not settings.DATABASE_ROUTERS
    assert not settings.BLOBDB_REPLICATION["ENABLED"]
    setup_test_environment()
    old_config = None
    result = None
    try:
        old_config = setup_databases(verbosity=0, interactive=False, aliases={"default"}, serialized_aliases=set())
        assert connection.settings_dict["NAME"] == "test_dtmap_minutes_jaicrm67"
        load_and_run_fixtures(verbosity=1)
        suite = unittest.TestSuite(MinutesProbe(name) for name in (
            "test_revisions_retries_and_route", "test_permissions_and_inactive",
            "test_shared_revision_and_replace", "test_interim_replace_reclaims_session_name", "test_text_transformations"))
        with patch("ietf.utils.mail.send_smtp"):
            result = unittest.TextTestRunner(verbosity=2).run(suite)
    finally:
        if old_config is not None: teardown_databases(old_config, verbosity=0)
        teardown_test_environment()
        Path("/proof/results.json").write_text(json.dumps({"schema_version":1,
            "datatracker_revision":"c621538b3203774adab8a202930e237c247ad43c",
            "django":django.get_version(), "network":"none; private Unix-socket PostgreSQL",
            "tests_run":result.testsRun if result else 0,
            "successful":bool(result and result.wasSuccessful()), "observations":observations}, indent=2)+"\n")
    return 0 if result and result.wasSuccessful() else 1


if __name__ == "__main__":
    sys.exit(main())
