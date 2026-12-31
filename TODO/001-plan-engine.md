# TODO 001 - Build a read-only MCP inventory and catalog

**Status:** Complete for the bounded offline DOCX inventory, December 30, 2026.


- [x] Walk only an explicit MCP root and never write inside it.
- [x] Extract canonical source name, filename, SHA-256, title/date/participant evidence.
- [x] Emit deterministic JSONL catalog records outside the source archive.
- [x] Flag missing and ambiguous source metadata for review without inventing values.

Implemented `dtmap inventory --mcp-root ROOT --output-dir NEW-DIR` with no
server calls, conversion, or source writes. Explicit labels/Word Title style
are supported; other layouts stay flagged rather than inferred. Duplicate
names and conflicting metadata remain visible review evidence.

[Implementation contract and limits](../docs/mcp-inventory.md) ·
[27-check real CLI proof](../docs/evidence/inventory-cli.json).
Full Go tests, race, vet, and build passed with matching Go 1.26.9 settings.
All test archives were fictional and disposable. No real MCP archive, personal
review by JJ, Datatracker mutation, or wider migration is claimed.

Mapping-only Minutes planning is now separately complete under local TODO 002.
Configurable derivatives and the collaboration handoff remain TODOs 003–004;
Minutes upload was outside this inventory milestone. The later separate
[confirmed adapter](../docs/minutes-upload.md) now supports unshared Markdown.
