#!/usr/bin/env python3
"""Qualify real local converters with fictional DOCX only; no server or login."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def docx(path, external=False, revised=False, embedded_image=True):
    prefix = "http://schemas.openxmlformats.org/"
    rel = prefix + "officeDocument/2006/relationships/"
    document = '''<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
      xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
      xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
      xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
      xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><w:body>
      <w:p><w:r><w:t>Name: mcp-fictional</w:t></w:r></w:p>
      <w:p><w:r><w:t>Title: Fictional minutes</w:t></w:r></w:p>
      <w:p><w:r><w:t>Participants: Alice; Bob</w:t></w:r></w:p>
      <w:p><w:r><w:rPr><w:b/></w:rPr><w:t>Fictional decision approved for testing — café.</w:t></w:r></w:p>
      <w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="3000"/><w:gridCol w:w="3000"/></w:tblGrid>
      <w:tr><w:tc><w:p><w:r><w:t>Topic</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Status</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:r><w:t>Fictional table</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Reviewed</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
      <w:p><w:hyperlink r:id="link1"><w:r><w:t>Fictional reference</w:t></w:r></w:hyperlink></w:p>
      {fixture_image}
      <w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>
      </w:body></w:document>'''
    drawing = '''<w:p><w:r><w:drawing><wp:inline><wp:extent cx="914400" cy="914400"/><wp:docPr id="1" name="Fictional image"/>
      <a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>
      <pic:nvPicPr><pic:cNvPr id="0" name="fixture.png"/><pic:cNvPicPr/></pic:nvPicPr>
      <pic:blipFill><a:blip r:embed="image1"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>
      <pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="914400" cy="914400"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>
      </pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>'''
    document = document.replace("{fixture_image}", drawing if embedded_image else "")
    if revised:
        document = document.replace("Fictional decision approved for testing",
                                    "Fictional final decision revised for testing")
    relationships = f'<Relationships xmlns="{prefix}package/2006/relationships">'
    if embedded_image:
        relationships += f'<Relationship Id="image1" Type="{rel}image" Target="media/fixture.png"/>'
    relationships += f'<Relationship Id="link1" Type="{rel}hyperlink" Target="https://example.invalid/reference" TargetMode="External"/>'
    if external:
        relationships += f'<Relationship Id="external1" Type="{rel}image" Target="https://example.invalid/image.png" TargetMode="External"/>'
    relationships += '</Relationships>'
    with zipfile.ZipFile(path, "w") as archive:
        archive.writestr("[Content_Types].xml", f'<Types xmlns="{prefix}package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>')
        archive.writestr("_rels/.rels", f'<Relationships xmlns="{prefix}package/2006/relationships"><Relationship Id="main" Type="{rel}officeDocument" Target="word/document.xml"/></Relationships>')
        archive.writestr("word/document.xml", document)
        archive.writestr("word/_rels/document.xml.rels", relationships)
        if embedded_image:
            archive.writestr("word/media/fixture.png", base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl6RXQAAAAASUVORK5CYII="))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--pandoc", required=True, type=Path)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    binary, pandoc = args.binary.resolve(), args.pandoc.resolve()
    libreoffice = shutil.which("libreoffice")
    pdftotext = shutil.which("pdftotext")
    if not libreoffice or not pdftotext:
        parser.error("real qualification requires libreoffice and pdftotext")
    checks = []

    def check(name, value):
        if not value:
            raise AssertionError(name)
        checks.append(name)

    with tempfile.TemporaryDirectory(prefix="dtmap-derivatives-cli-") as temporary:
        root = Path(temporary)
        source = root / "MCP source with spaces"
        source.mkdir()
        document = source / "mcp-fictional.docx"
        docx(document)
        before = sha(document)
        tools = root / "tools"
        tools.mkdir()
        (tools / "pandoc").symlink_to(pandoc)
        env = os.environ.copy()
        env["PATH"] = str(tools) + os.pathsep + env.get("PATH", "")

        def invoke(*command, environment=env):
            return subprocess.run([str(binary), *command], capture_output=True, text=True, env=environment, timeout=150)

        def inventory(name):
            result = invoke("inventory", "--mcp-root", str(source), "--output-dir", str(root / name))
            check(name + "_succeeds", result.returncode == 0)
            return Path(json.loads(result.stdout)["catalog_jsonl"])

        catalog = inventory("inventory")
        mapping = root / "minutes-map.jsonl"
        mapping.write_text(json.dumps({"source_name": "mcp-fictional", "material_kind": "minutes", "target": {"base_url": "http://127.0.0.1:8000", "group": "cswg", "meeting": "fictional", "session": "123"}}) + "\n")

        def prepare(name, *flags, environment=env, selected_catalog=catalog):
            return invoke("minutes", "plan", "--mcp-root", str(source), "--catalog", str(selected_catalog), "--mapping", str(mapping), "--source-name", "mcp-fictional", "--output-dir", str(root / name), *flags, environment=environment)

        flags = [item for fmt in ("pdf", "markdown", "html", "text") for item in ("--minutes-format", fmt)]
        result = prepare("prepared", *flags, "--publish-minutes-format", "markdown")
        check("all_formats_command_succeeds", result.returncode == 0 and result.stderr == "")
        summary = json.loads(result.stdout)
        output = root / "prepared"
        plan = json.loads(Path(summary["plan_json"]).read_text())
        check("four_formats_prepared", len(plan["derivatives"]) == 4 and all(d["status"] == "prepared" for d in plan["derivatives"]))
        check("explicit_publication_format_retained", plan["publish_minutes_format"] == "markdown")
        check("no_upload_or_online_verification", plan["conversion_implemented"] and plan["upload_implemented"] and not any(plan[key] for key in ("eligible_for_upload", "target_verified_online")))
        check("human_review_remains_required", "derivatives_require_human_review" in plan["blockers"])
        check("copied_source_hash_matches", plan["source"]["sha256"] == before)
        for derivative in plan["derivatives"]:
            fmt = derivative["format"]
            check(fmt + "_converter_version_recorded", bool(derivative["converter"]["path"] and derivative["converter"]["version"]))
            check(fmt + "_all_files_hash_bound", all(sha(output / f["path"]) == f["sha256"] and (output / f["path"]).stat().st_size == f["bytes"] for f in derivative["files"]))
            if fmt in ("markdown", "html"):
                check(fmt + "_extracted_image_bound", any(f["path"].endswith(".png") for f in derivative["files"]))
            extension = {"markdown": "md", "html": "html", "text": "txt", "pdf": "pdf"}[fmt]
            artifact = output / "derivatives" / fmt / ("minutes." + extension)
            if fmt == "pdf":
                text = subprocess.run([pdftotext, str(artifact), "-"], capture_output=True, text=True, check=True).stdout
            else:
                text = artifact.read_text()
            check(fmt + "_decision_and_table_content_survive", "Fictional decision" in text and "Fictional table" in text and "café" in text)
        check("all_output_permissions_private", all((p.stat().st_mode & 0o777) == (0o700 if p.is_dir() else 0o600) for p in [output, *output.rglob("*")]))
        check("no_converter_scratch_or_input_copy_retained", not any(p.name.startswith(".conversion-") or p.suffix == ".docx" for p in output.rglob("*")))
        original_plan = (output / "minutes-plan.json").read_bytes()
        refused = prepare("prepared", *flags)
        check("existing_output_refused_and_preserved", refused.returncode == 3 and (output / "minutes-plan.json").read_bytes() == original_plan)
        for name, extra in (("duplicate", ("--minutes-format", "pdf", "--minutes-format", "pdf")), ("unknown", ("--minutes-format", "docx")), ("unrequested-publish", ("--minutes-format", "pdf", "--publish-minutes-format", "markdown")), ("publish-without-formats", ("--publish-minutes-format", "pdf"))):
            refused = prepare(name, *extra)
            check(name + "_refused_before_output", refused.returncode == 2 and not (root / name).exists() and refused.stdout == "")
        missing_env = env.copy()
        missing_env["PATH"] = str(root / "absent-tools")
        missing = prepare("missing", *flags, environment=missing_env)
        missing_plan = json.loads((root / "missing" / "minutes-plan.json").read_text())
        check("missing_converters_keep_reviewable_blocked_plan", missing.returncode == 0 and all(d["status"] == "blocked" and d["issue"] == "converter_missing" and not d["files"] for d in missing_plan["derivatives"]))
        check("missing_converter_never_substitutes_format", len(list((root / "missing" / "derivatives").iterdir())) == 0)
        check("publication_selection_never_defaults", "publish_minutes_format" not in missing_plan and "publish_minutes_format_not_selected" in missing_plan["blockers"])
        noformats = prepare("noformats", environment=missing_env)
        noformats_plan = json.loads((root / "noformats" / "minutes-plan.json").read_text())
        check("mapping_only_needs_no_converter", noformats.returncode == 0 and not noformats_plan["conversion_implemented"] and "derivatives" not in noformats_plan)
        fake = root / "failed-tools"
        fake.mkdir()
        failed_converter = fake / "pandoc"
        failed_converter.write_text('#!/bin/sh\nif [ "$1" = "--version" ]; then printf "pandoc fictional failure fixture\\n"; exit 0; fi\nprintf partial > minutes.md\nprintf "private contents" >&2\nexit 7\n')
        failed_converter.chmod(0o700)
        failure_env = env.copy()
        failure_env["PATH"] = str(fake)
        failure = prepare("failed", "--minutes-format", "markdown", environment=failure_env)
        failed_plan = json.loads((root / "failed" / "minutes-plan.json").read_text())
        check("failed_converter_reported_without_partial_file", failure.returncode == 0 and failed_plan["derivatives"][0]["issue"] == "conversion_failed" and not (root / "failed" / "derivatives" / "markdown").exists())
        check("private_converter_output_not_echoed", "private contents" not in json.dumps(failed_plan) + failure.stdout + failure.stderr)
        check("original_source_unchanged", sha(document) == before and sorted(p.name for p in source.iterdir()) == [document.name])
        docx(document, external=True)
        external_catalog = inventory("external-inventory")
        blocked = prepare("external", "--minutes-format", "markdown", selected_catalog=external_catalog)
        external_plan = json.loads((root / "external" / "minutes-plan.json").read_text())
        check("external_asset_blocked_before_converter", blocked.returncode == 0 and external_plan["derivatives"][0]["issue"] == "external_resource_requires_review")
        check("minutes_upload_still_unimplemented", invoke("minutes", "upload", "--publish-minutes-format", "markdown").returncode == 2)
    check("temporary_workspace_removed", not root.exists())
    report = {"successful": True, "checks": checks, "check_count": len(checks), "pandoc_version": subprocess.run([str(pandoc), "--version"], capture_output=True, text=True, check=True).stdout.splitlines()[0], "libreoffice_version": subprocess.run([libreoffice, "--version"], capture_output=True, text=True, check=True).stdout.strip(), "scope": "Real offline CLI; fictional DOCX with table, Unicode, hyperlink, embedded image; no account, Datatracker, actual MCP archive, upload, or human content approval"}
    text = json.dumps(report, indent=2) + "\n"
    if args.output:
        args.output.write_text(text)
    print(text, end="")


if __name__ == "__main__":
    main()
