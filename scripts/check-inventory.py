#!/usr/bin/env python3
"""Exercise the real inventory CLI using only disposable fictional DOCX files."""

import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import zipfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    binary = args.binary.resolve()
    checks = {}

    def check(name, condition):
        checks[name] = bool(condition)
        if not condition:
            raise AssertionError(name)

    def invoke(*arguments):
        return subprocess.run([str(binary), *arguments], capture_output=True, text=True, timeout=15)

    def docx(path, paragraphs):
        content = '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>'
        content += "".join("<w:p><w:r><w:t>" + text + "</w:t></w:r></w:p>" for text in paragraphs)
        content += "</w:body></w:document>"
        with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
            archive.writestr("word/document.xml", content)

    with tempfile.TemporaryDirectory(prefix="dtmap-inventory-cli-") as temporary:
        root = Path(temporary)
        source = root / "MCP inputs with spaces"
        source.mkdir(mode=0o700)
        good = source / "mcp-001-example.docx"
        docx(good, ["Name: mcp-001-example", "Title: Fictional workshop", "Date: 2026-12-18", "Time: 15:00 PST", "Participants: Alice; Bob"])
        docx(source / "mcp-002-ambiguous.docx", ["Name: first-name", "Name: second-name"])
        (source / "mcp-003-broken.docx").write_bytes(b"Not a DOCX ZIP")
        outside = root / "outside.docx"
        docx(outside, ["Name: outside-must-not-be-read"])
        (source / "outside-link.docx").symlink_to(outside)
        before = {path.name: hashlib.sha256(path.read_bytes()).hexdigest() for path in source.iterdir() if not path.is_symlink()}
        first = root / "first catalog"
        result = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(first))
        check("inventory_succeeds", result.returncode == 0)
        check("successful_stderr_empty", result.stderr == "")
        summary = json.loads(result.stdout)
        check("stdout_is_one_json_object", isinstance(summary, dict))
        check("three_regular_docx_records", summary["records"] == 3)
        check("ambiguous_and_broken_require_review", summary["review_required"] == 2)
        check("symlink_reported_as_skipped", summary["skipped_entries"] == 1)
        catalog = first / "catalog.jsonl"
        data = catalog.read_bytes()
        records = [json.loads(line) for line in data.splitlines()]
        check("jsonl_sorted_by_relative_path", [record["relative_path"] for record in records] == sorted(record["relative_path"] for record in records))
        check("embedded_identity_preserved", records[0]["source_name"] == "mcp-001-example")
        check("source_hash_matches", records[0]["sha256"] == before[good.name])
        check("participant_text_is_unresolved_evidence", records[0]["participant_evidence"][0]["value"] == "Alice; Bob")
        check("different_date_time_labels_are_not_conflicts", not records[0]["review_required"])
        check("ambiguous_identity_left_empty", records[1]["source_name"] == "" and "ambiguous_embedded_source_name" in records[1]["warnings"])
        check("corrupt_docx_retained_with_warning", "docx_extraction_failed" in records[2]["warnings"])
        check("private_output_directory", first.stat().st_mode & 0o777 == 0o700)
        check("private_output_files", all(path.stat().st_mode & 0o777 == 0o600 for path in first.iterdir()))
        check("only_final_pair_written", sorted(path.name for path in first.iterdir()) == ["catalog.jsonl", "inventory-report.md"])
        second = root / "second catalog"
        repeated = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(second))
        check("repeat_is_byte_deterministic", repeated.returncode == 0 and (second / "catalog.jsonl").read_bytes() == data)
        refused = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(first))
        check("existing_output_refused_without_stdout", refused.returncode == 3 and refused.stdout == "")
        check("existing_catalog_unchanged", catalog.read_bytes() == data)
        inside = source / "forbidden output"
        refused = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(inside))
        check("archive_output_refused", refused.returncode == 3 and not inside.exists())
        alias = root / "archive-alias"
        alias.symlink_to(source, target_is_directory=True)
        refused = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(alias / "forbidden"))
        check("symlinked_archive_output_refused", refused.returncode == 3 and not (source / "forbidden").exists())
        help_result = invoke("inventory", "--help")
        check("help_is_stderr_only", help_result.returncode == 0 and help_result.stdout == "" and "inventory" in help_result.stderr)
        refused = invoke("inventory", "--unknown")
        check("unknown_flag_refused", refused.returncode == 2 and refused.stdout == "")
        missing = root / "no-such-input"
        refused = invoke("inventory", "--mcp-root", str(missing), "--output-dir", str(root / "not-created"))
        check("missing_root_creates_no_output", refused.returncode == 2 and not (root / "not-created").exists())
        after = {path.name: hashlib.sha256(path.read_bytes()).hexdigest() for path in source.iterdir() if not path.is_symlink()}
        check("all_source_bytes_unchanged", before == after)
        check("source_directory_entries_unchanged", sorted(path.name for path in source.iterdir()) == sorted([*before, "outside-link.docx"]))
    check("temporary_workspace_removed", not root.exists())
    report = {"successful": True, "checks": checks, "check_count": len(checks), "scope": "Real local CLI, fictional DOCX only; no Datatracker, credentials, converter, or network service"}
    output = json.dumps(report, indent=2) + "\n"
    if args.output:
        args.output.write_text(output, encoding="utf-8")
    print(output, end="")


if __name__ == "__main__":
    main()
