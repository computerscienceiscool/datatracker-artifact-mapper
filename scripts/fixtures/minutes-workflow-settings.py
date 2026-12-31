from ietf.settings_test import *
DATABASES = {"default": {"ENGINE":"django.db.backends.postgresql", "HOST":"/proof/socket", "PORT":"5432", "NAME":"dtmap_fixture", "USER":"dtmap_fixture", "PASSWORD":"fictional-local-only", "TEST":{"NAME":"test_dtmap_minutes_jaicrm67"}}}
BLOBDB_DATABASE = "default"
DATABASE_ROUTERS = []
BLOBDB_REPLICATION = {"ENABLED":False}
SERVER_MODE = "test"
ALLOWED_HOSTS = ["testserver", "localhost", "127.0.0.1"]
IDTRACKER_BASE_URL = "https://testserver"
EMAIL_BACKEND = "django.core.mail.backends.locmem.EmailBackend"
CACHES = {"default":{"BACKEND":"django.core.cache.backends.locmem.LocMemCache"}}
DJANGO_VITE = {"default":{"dev_mode":True}}
MEETING_MATERIALS_SERVE_LOCALLY = True
AGENDA_PATH = "/proof/materials"
