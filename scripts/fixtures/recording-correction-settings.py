"""Guarded, disposable recording-correction API qualification settings."""
import os
if os.environ.get('DTMAP_RECORDING_CORRECTION_PROOF') != '1':
    raise RuntimeError('Explicit isolated recording-correction proof required')
from ietf.settings_test import *  # noqa: F401,F403
DATABASES = {'default': {'ENGINE': 'django.db.backends.postgresql',
    'HOST': '/proof/socket', 'PORT': '5432', 'NAME': 'recording_correction',
    'USER': 'recording_correction', 'TEST': {'NAME': 'test_dtmap_recording_correction_20261231'}}}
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
