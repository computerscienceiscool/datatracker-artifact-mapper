"""Guarded, disposable recording-create API qualification settings."""
import os
if os.environ.get('DTMAP_RECORDING_CREATE_PROOF') != '1':
    raise RuntimeError('Explicit isolated recording-create proof required')
from ietf.settings_test import *  # noqa: F401,F403
DATABASES = {'default': {'ENGINE': 'django.db.backends.postgresql',
    'HOST': '/proof/socket', 'PORT': '5432', 'NAME': 'recording_create',
    'USER': 'recording_create', 'TEST': {'NAME': 'test_dtmap_recording_create_20261231'}}}
BLOBDB_DATABASE = 'default'
DATABASE_ROUTERS = []
BLOBDB_REPLICATION = {'ENABLED': False}
SERVER_MODE = 'test'
ALLOWED_HOSTS = ['testserver', 'localhost', '127.0.0.1']
IDTRACKER_BASE_URL = 'https://testserver'
EMAIL_BACKEND = 'django.core.mail.backends.locmem.EmailBackend'
CACHES = {'default': {'BACKEND': 'django.core.cache.backends.locmem.LocMemCache'}}
DJANGO_VITE = {'default': {'dev_mode': True}}
MEETING_MATERIALS_SERVE_LOCALLY = True
AGENDA_PATH = '/proof/materials'
