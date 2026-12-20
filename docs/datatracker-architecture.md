# Datatracker architecture: meetings, sessions, agendas, materials, and people

## Purpose

This paper explains the structure of the Datatracker source installed at
`~/lab/cswg/datatracker` and how that structure applies to a CSWG migration.
The source originates from an IETF-oriented application, so some internal
names retain that terminology. The architecture itself is useful as a general
system for organizing meetings, scheduled sessions, people, and materials.

The most important idea is that the Datatracker separates the **overall event**
from the **scheduled work inside it**.

```text
Meeting -> official schedule -> timeslots -> sessions -> materials
```

## The meeting is the container

A `Meeting` is the overall event. It can represent a weekly CSWG call, a
workshop, or a multi-day conference. The meeting model carries the event-level
facts: unique meeting number, meeting type, start date, number of days, time
zone, location fields, meeting-wide agenda notes/warnings, and the selected
official schedule.

The installed model does **not** have one simple general-purpose `title` field
on `Meeting`. A human-facing topic normally belongs on a session, while
meeting-wide explanatory text belongs in agenda/overview-style fields.

For an ordinary weekly CSWG call, the natural target shape is small:

```text
Weekly CSWG meeting
  -> one session
```

For a conference or workshop with independently scheduled tracks or blocks,
one meeting can contain many sessions:

```text
CSWG workshop
  -> opening session
  -> demonstration session
  -> roadmapping session
  -> closing session
```

There are no nested sessions. A session is always a direct child of a meeting.

## Schedule, timeslots, and sessions

A `Session` is a unit of scheduled work within a meeting. It belongs to both a
meeting and a group. Its important fields include a session name, short name,
purpose, type, requested duration, agenda note, remote instructions, visibility
on the agenda, and comments.

The session itself is not the full schedule placement. The system uses three
linked records:

1. `Schedule` — a named agenda/schedule for the meeting; the selected official
   schedule is the one used for the public agenda.
2. `TimeSlot` — a start time, duration, slot type, and optional location.
3. `SchedTimeSessAssignment` — the link that places a session in a timeslot on
   a particular schedule.

This separation supports alternate schedules, rescheduling, rooms, breaks, and
multi-day events. It means a migration config must not put only a date on a
session and assume it will appear on the agenda: it must create or identify a
timeslot and assign the session to the official schedule.

For a normal weekly call, a single timeslot and single session are sufficient.
The agenda for that session can list one to three speakers/topics without
turning each speaker into a separate session.

## Agenda, Minutes, and slide decks

Materials are `Document` records associated with sessions through
`SessionPresentation`. Different material types have different cardinalities.

```text
One normal session
  -> one agenda document/revision chain
  -> one Minutes document/revision chain
  -> zero or more slide decks
```

This distinction is important for CSWG meetings with multiple speakers. Three
speakers can use one session with one agenda, one shared Minutes record, and
three separate slide decks:

```text
Weekly CSWG meeting
  -> one session
      -> agenda: speaker order and topics
      -> minutes: shared notes for the whole call
      -> slides: Speaker A deck
      -> slides: Speaker B deck
      -> slides: Speaker C deck
```

The installed source confirms this directly: `Session.minutes()` requests one
material, while `Session.slides()` requests a list of slide materials. A new
Minutes upload creates a revision of the current Minutes document; it is not a
second alternative Minutes link. Multiple slide decks are normal and are listed
individually on the session material view.

A session agenda can be stored as an agenda document. The meeting-wide agenda
page is primarily the official schedule assembled from the sessions and their
timeslots. In other words, the schedule answers *when does each session occur?*
and a session agenda answers *what happens within that session?*

## People and participants

The source has a `Person` model and an `Attended` record that links one person
to one session. Attendance is therefore distinct from a plain name in meeting
notes. The installed `Attended` model stores person, session, time, and origin;
it does not by itself preserve every role found in historical notes.

For migration, participant names and roles extracted from MCPs should first be
kept as source evidence. A plan must not silently create target people or guess
that a source name matches an existing person. A reviewed mapping is needed
before creating people or attendance records. This avoids merging distinct
people with similar names and avoids publishing unnecessary personal data.

## Minutes migration through a collaboration editor

MCP files are archival DOCX source documents. The mapper must leave them
unchanged. The intended flow is:

```text
MCP DOCX (immutable)
  -> mapper extracts metadata and converts a working copy to Markdown
  -> script imports Markdown into collab-editor
  -> team edits the imported document
  -> reviewed Markdown snapshot becomes session Minutes
  -> Minutes link appears on the meeting page
```

The collaboration editor is the editable working stage. Its needed capability
is generic scriptable Markdown import, so the mapper can create a normal
editable document without UI automation. The editor does not need to know MCP,
meeting, group, or Datatracker-specific fields.

The Datatracker Minutes workflow accepts Markdown, text, HTML, or PDF, but not
DOCX. A Markdown Minutes artifact is exposed by a Minutes link on the meeting
page. Following the link in a browser renders the Markdown as readable HTML;
the text is not embedded inline on the meeting page.

## What the mapper config must create

The mapper's reviewable configuration must eventually describe the linked
records needed to make a meeting visible and usable:

```text
meeting
  -> official schedule
      -> timeslot
          -> session
              -> agenda document
              -> participant/attendance records where resolved
              -> Minutes document from reviewed Markdown
              -> optional separate slide decks
```

At minimum, the config needs meeting type/date/duration/time-zone information;
schedule visibility/ownership; each session's group, purpose, type, title,
duration, and agenda placement; and reviewed source-to-person mappings where
attendance is to be created. The mapper should validate allowed target values
against the running site before applying any change.

## Implications for a CSWG weekly meeting

The default case should be simple:

```text
one weekly meeting
  -> one official schedule
  -> one timeslot
  -> one CSWG session
  -> one agenda
  -> one shared Minutes record
  -> any number of slide decks
```

Only introduce more sessions when the event genuinely contains separately
scheduled blocks, separately managed Minutes, or conference/workshop tracks.
