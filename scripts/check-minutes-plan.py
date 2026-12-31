#!/usr/bin/env python3
"""Check mapping-only Minutes plans with a real binary and fictional inputs."""

import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import zipfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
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

    def digest(path):
        return hashlib.sha256(path.read_bytes()).hexdigest()

    with tempfile.TemporaryDirectory(prefix="dtmap-minutes-cli-") as temporary:
        root = Path(temporary)
        source = root / "MCP sources with spaces"
        source.mkdir(mode=0o700)
        document = source / "mcp-fixture.docx"
        with zipfile.ZipFile(document, "w", compression=zipfile.ZIP_DEFLATED) as archive:
            xml = '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>'
            for text in ["Name: mcp-fixture", "Title: Fictional workshop", "Date: 2026-12-18", "Participants: Alice; Bob"]:
                xml += "<w:p><w:r><w:t>" + text + "</w:t></w:r></w:p>"
            archive.writestr("word/document.xml", xml + "</w:body></w:document>")
        source_hash = digest(document)
        inventory = root / "inventory"
        initial = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(inventory))
        check("real_inventory_setup_passed", initial.returncode == 0)
        catalog = inventory / "catalog.jsonl"
        original_catalog = catalog.read_bytes()
        mapping = root / "reviewed minutes map.jsonl"
        target = {"source_name": "mcp-fixture", "material_kind": "minutes", "target": {"base_url": "http://127.0.0.1:8000/", "group": "cswg", "meeting": "fictional-meeting", "session": "123"}}
        mapping.write_text(json.dumps(target) + "\n", encoding="utf-8")
        original_map = mapping.read_bytes()

        def command(output, name="mcp-fixture"):
            return invoke("minutes", "plan", "--mcp-root", str(source), "--catalog", str(catalog), "--mapping", str(mapping), "--source-name", name, "--output-dir", str(output))

        output = root / "first plan"
        result = command(output)
        check("mapping_only_plan_succeeds", result.returncode == 0)
        check("successful_stderr_empty", result.stderr == "")
        summary = json.loads(result.stdout)
        check("stdout_is_one_result_object", set(summary) == {"plan_json", "plan_markdown", "source_evidence"})
        check("exactly_three_final_files", sorted(path.name for path in output.iterdir()) == ["minutes-plan.json", "minutes-plan.md", "source-evidence.json"])
        plan_path = Path(summary["plan_json"])
        plan_raw = plan_path.read_bytes()
        plan = json.loads(plan_raw)
        sidecar = Path(summary["source_evidence"])
        check("mapped_exact_source_and_session", plan["source"]["source_name"] == "mcp-fixture" and plan["target"]["session"] == "123")
        check("explicit_minutes_operation", plan["operation"] == "minutes-plan" and plan["material_kind"] == "minutes")
        check("not_eligible_for_upload", plan["eligible_for_upload"] is False)
        check("uploader_exists_but_preparation_does_not_convert_or_publish", plan["upload_implemented"] is True and plan["conversion_implemented"] is False)
        check("target_not_claimed_verified", plan["target_verified_online"] is False)
        check("all_three_future_blockers_visible", set(plan["blockers"]) == {"minutes_derivatives_not_prepared", "minutes_upload_requires_separate_plan", "target_not_verified_online"})
        check("origin_uses_existing_normalization", plan["target"]["base_url"] == "http://127.0.0.1:8000")
        check("source_hash_bound", plan["source"]["sha256"] == source_hash)
        check("whole_catalog_hash_bound", plan["catalog"]["sha256"] == digest(catalog))
        check("whole_mapping_hash_bound", plan["mapping"]["sha256"] == digest(mapping))
        check("sidecar_hash_bound", plan["source_evidence"] == {"path": "source-evidence.json", "sha256": digest(sidecar)})
        check("people_only_in_private_context", b"Alice" not in plan_raw and json.loads(sidecar.read_text())["participant_evidence"][0]["value"] == "Alice; Bob")
        check("private_directory", output.stat().st_mode & 0o777 == 0o700)
        check("private_plan_files", all(path.stat().st_mode & 0o777 == 0o600 for path in output.iterdir()))
        repeat = root / "second plan"
        repeated = command(repeat)
        check("repeat_plan_byte_deterministic", repeated.returncode == 0 and (repeat / "minutes-plan.json").read_bytes() == plan_raw)
        refused = command(output)
        check("existing_output_refused", refused.returncode == 3 and refused.stdout == "" and plan_path.read_bytes() == plan_raw)
        forbidden = source / "forbidden plan"
        refused = command(forbidden)
        check("source_tree_output_refused", refused.returncode == 3 and not forbidden.exists())
        refused = command(root / "missing-source", "not-in-catalog")
        check("missing_source_refused_without_output", refused.returncode == 2 and not (root / "missing-source").exists())
        refused = command(root / "wrong-case", "MCP-FIXTURE")
        check("source_matching_is_case_sensitive", refused.returncode == 2 and not (root / "wrong-case").exists())
        mapping.write_bytes(original_map + original_map)
        refused = command(root / "duplicate-map")
        check("duplicate_mapping_refused", refused.returncode == 2 and not (root / "duplicate-map").exists())
        mapping.write_bytes(original_map)
        altered = json.loads(original_catalog)
        altered["participant_evidence"][0]["value"] = "Tampered people"
        catalog.write_text(json.dumps(altered) + "\n")
        refused = command(root / "stale-evidence")
        check("tampered_source_evidence_refused", refused.returncode == 2 and not (root / "stale-evidence").exists())
        catalog.write_bytes(original_catalog)
        check("source_bytes_unchanged_by_planning", digest(document) == source_hash)
        document.write_bytes(b"changed source")
        refused = command(root / "changed-source")
        check("changed_docx_refused", refused.returncode == 2 and not (root / "changed-source").exists())
        check("refused_plan_leaves_changed_fixture_untouched", document.read_bytes() == b"changed source")
        help_result = invoke("minutes", "plan", "--help")
        check("help_is_stderr_only", help_result.returncode == 0 and help_result.stdout == "" and "source-name" in help_result.stderr)
        refused = invoke("minutes", "upload")
        check("incomplete_minutes_upload_refused", refused.returncode == 2 and refused.stdout == "")
        refused = invoke("minutes", "plan", "--minutes-format", "markdown")
        check("incomplete_conversion_invocation_refused", refused.returncode == 2 and refused.stdout == "")
        check("catalog_and_mapping_inputs_unchanged_by_commands", catalog.read_bytes() == original_catalog and mapping.read_bytes() == original_map)
        check("previous_valid_plan_stays_unchanged", plan_path.read_bytes() == plan_raw)
    check("temporary_workspace_removed", not root.exists())
    report = {"successful": True, "checks": checks, "check_count": len(checks), "scope": "Real offline inventory and mapping-only Minutes CLI; fictional DOCX/targets; no credentials, Datatracker, converters, or uploads"}
    text = json.dumps(report, indent=2) + "\n"
    if args.output:
        args.output.write_text(text, encoding="utf-8")
    print(text, end="")


if __name__ == "__main__":
    main()
