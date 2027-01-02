"""Settings for the isolated TODO 022 native-form qualification."""
import os

if os.environ.get("DTMAP_PDF_MINUTES_PROOF") != "1":
    raise RuntimeError("Explicit isolated PDF Minutes qualification required")

from ietf.settings_test import *  # noqa: F401,F403

DATABASES = {"default": {
    "ENGINE": "django.db.backends.postgresql",
    "HOST": "/proof/socket",
    "NAME": "jjparallel_map",
    "USER": "jjparallel_map",
    "TEST": {"NAME": "test_jjparallel_map_pdf"},
}}
BLOBDB_DATABASE = "default"
DATABASE_ROUTERS = []
BLOBDB_REPLICATION = {"ENABLED": False}
SERVER_MODE = "test"
ALLOWED_HOSTS = ["127.0.0.1"]
IDTRACKER_BASE_URL = "http://127.0.0.1:18746"
EMAIL_BACKEND = "django.core.mail.backends.locmem.EmailBackend"
CACHES = {"default": {"BACKEND": "django.core.cache.backends.locmem.LocMemCache"}}
DJANGO_VITE = {"default": {"dev_mode": True}}
MEETING_MATERIALS_SERVE_LOCALLY = True
AGENDA_PATH = "/proof/materials"
