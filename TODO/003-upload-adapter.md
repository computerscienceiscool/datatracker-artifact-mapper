# TODO 003 - Add configurable Minutes derivatives, user documentation, and tests

**Status:** Complete for local derivative preparation, December 30, 2026.

- [x] Support repeatable `--minutes-format` values for PDF, Markdown, HTML, and text.
- [x] Preserve an explicit `--publish-minutes-format` selection and refuse an
  unrequested format; never default it. Preparation may leave it unset with a
  blocker. The uploader requires one reviewed selection. This conversion
  command does not upload; the later
  [confirmed adapter](../docs/minutes-upload.md) is separate.
- [x] Write derivatives outside the MCP root and record their hashes in plans,
  including extracted images, converter identity/version, size and status.
- [x] Maintain `docs/user-guide.md` and deterministic offline conversion/plan tests.

PDF uses a private LibreOffice profile; Markdown/HTML/text use Pandoc. Missing
or failed tools remain explicit blockers, partial artifacts are removed, and
successful formats stay reviewable. The source copy is hash-checked and scratch
space is removed. Human review and target verification remain separate gates.

Full Go tests, race, vet and build passed. The real converter proof passed
39 CLI checks using fictional DOCX with a table, Unicode, hyperlink and image.
Pandoc 3.1.11.1 was temporary for qualification, not installed into normal PATH;
the existing LibreOffice was 24.2.7.2. Real conversion bytes are not promised
deterministic; fixed-converter unit tests verify stable plan content.

No actual archive import, upload, adoption decision or execution/review by JJ
is claimed. Future Minutes uploader implementation is a separate milestone.

[Contract, dependencies and reproduction](../docs/minutes-derivatives.md) ·
[Real CLI proof](../docs/evidence/minutes-derivatives-cli.json).
