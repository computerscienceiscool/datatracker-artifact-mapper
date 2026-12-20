# TODO 001 - Build a read-only MCP inventory and catalog

- Walk only an explicit MCP root and never write inside it.
- Extract canonical source name, filename, SHA-256, title/date/participant evidence.
- Emit deterministic JSONL catalog records outside the source archive.
- Flag missing and ambiguous source metadata for review without inventing values.
