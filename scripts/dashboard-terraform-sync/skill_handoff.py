#!/usr/bin/env python3
"""Prepare the sync skill's unattended call and collect its patch-only result."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import uuid


SKILL_NAME = "dashboard-terraform-openapi-sync"
DEFAULT_SKILL = Path(".claude/skills") / SKILL_NAME


def read_json(path):
    return json.loads(Path(path).read_text())


def git(*args):
    return subprocess.check_output(["git", *args])


def prepare(skill_dir, spec, gap_report, source, out):
    skill_dir, spec, gap_report, out = map(
        lambda path: Path(path).resolve(), (skill_dir, spec, gap_report, out)
    )
    if not Path("datadog/dashboardmapping").is_dir():
        raise ValueError("Run from the Terraform provider checkout")
    for name in ("SKILL.md", "references/unattended.md"):
        if not (skill_dir / name).is_file():
            raise ValueError(
                f"Updated skill is missing {name} in {skill_dir}. "
                "Install the approved skill copy before calling Claude."
            )
    if not spec.is_file():
        raise ValueError(f"Spec file does not exist: {spec}")
    report = read_json(gap_report)
    prs = report.get("prs", [])
    if len(prs) != 1 or prs[0].get("kind") != "design":
        raise ValueError("Expected a gap report narrowed to one design PR")
    scope = prs[0]["id"]
    if not re.fullmatch(r"[a-zA-Z0-9_-]+", scope):
        raise ValueError("Invalid gap-script PR id")
    provenance = read_json(source)
    client_sha = provenance.get("sha", "")
    if not re.fullmatch(r"[0-9a-f]{40}", client_sha):
        raise ValueError("Source must record the resolved public client commit")
    match = re.search(
        r"Regenerate client from commit ([0-9a-f]+) of spec repo",
        provenance.get("commit", {}).get("message", ""),
    )
    spec_commit = f"client={client_sha},spec={match[1] if match else 'unknown'}"

    # Stage the entire skill, including references, under out/. The workflow
    # excludes this directory from patch artifacts; private local copies must
    # never accidentally become part of the generated provider change.
    runtime = out / "runtime"
    installed = runtime / ".claude/skills" / SKILL_NAME
    if installed.exists():
        raise ValueError(f"Use a fresh output directory: {out}")
    shutil.copytree(skill_dir, installed)
    manifest = {
        "scope": scope,
        "provider_sha": git("rev-parse", "HEAD").decode().strip(),
        "spec": str(spec),
        "spec_commit": spec_commit,
        "spec_sha256": hashlib.sha256(spec.read_bytes()).hexdigest(),
    }
    (out / "invocation.json").write_text(json.dumps(manifest, indent=2) + "\n")
    arguments = ["unattended", f"spec={spec}", f"spec_commit={spec_commit}",
                 f"scope={scope}", f"out={out}"]
    prompt = f"/{SKILL_NAME} " + shlex.join(arguments) + "\n\n"
    prompt += (
        f"The selected gap report is {gap_report}. Implement only that PR's gaps.\n"
        "Follow the skill and references/unattended.md; produce pr-body.md and "
        "sync-report.json in the requested output directory.\n"
        "CI scope excludes engine/schema-generator changes, removals, HCL renames "
        "and deprecations. Stop and report those gaps.\n"
        "Use repository Make targets for tests. Do not record cassettes, run "
        "real-org checks, create commits, push branches or open PRs.\n"
    )
    (out / "prompt.md").write_text(prompt)
    return prompt


def collect(out, destination):
    out, destination = Path(out), Path(destination)
    manifest = read_json(out / "invocation.json")
    report = read_json(out / "sync-report.json")
    body = (out / "pr-body.md").read_text()
    if not body.strip():
        raise ValueError("The skill did not produce a PR body")
    if git("rev-parse", "HEAD").decode().strip() != manifest["provider_sha"]:
        raise ValueError("The builder changed HEAD; it must not create commits")
    if report.get("spec", {}).get("commit") != manifest["spec_commit"]:
        raise ValueError("The skill report does not match the supplied spec commit")
    gaps = report.get("gaps")
    if not isinstance(gaps, list) or not gaps:
        raise ValueError("The skill report must list gap outcomes")
    for gap in gaps:
        if not isinstance(gap, dict) or gap.get("status") not in {
            "done", "deferred", "stopped"
        }:
            raise ValueError("Invalid gap outcome in the skill report")
    if not any(gap["status"] == "done" for gap in gaps):
        reasons = "; ".join(str(gap.get("reason", "")) for gap in gaps)
        raise ValueError(f"No gap completed; do not publish this run. {reasons}")

    git("add", "-A", "--", ".", ":(exclude)out", ":(exclude)design")
    paths = git("diff", "--cached", "--name-only", "-z").decode().split("\0")
    for path in filter(None, paths):
        allowed = (
            path.startswith("datadog/dashboardmapping/")
            or path == "datadog/tests/provider_test.go"
            or (path.startswith("datadog/tests/resource_datadog_dashboard_v2_")
                and path.endswith("_test.go"))
            or path in {f"docs/resources/{name}.md" for name in
                        ("dashboard", "dashboard_v2", "powerpack_v2")}
        )
        if not allowed or path in {
            "datadog/dashboardmapping/engine.go",
            "datadog/dashboardmapping/schema_gen.go",
        }:
            raise ValueError(f"Skill patch changes a disallowed path: {path}")
    patch = git("diff", "--cached", "--binary")
    if not patch.strip():
        raise ValueError("The skill reported completed work but produced no patch")
    destination.mkdir(parents=True, exist_ok=True)
    (destination / "design.patch").write_bytes(patch)
    (destination / "report.md").write_text(body)
    shutil.copyfile(out / "sync-report.json", destination / "sync-report.json")
    shutil.copyfile(out / "invocation.json", destination / "invocation.json")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    prep = commands.add_parser("prepare")
    prep.add_argument("--skill-dir", default=DEFAULT_SKILL)
    prep.add_argument("--spec", required=True)
    prep.add_argument("--gap-report", required=True)
    prep.add_argument("--source", required=True)
    prep.add_argument("--out", default="out/skill")
    result = commands.add_parser("collect")
    result.add_argument("--out", default="out/skill")
    result.add_argument("--destination", default="design")
    args = parser.parse_args()
    try:
        if args.command == "prepare":
            prompt = prepare(args.skill_dir, args.spec, args.gap_report,
                             args.source, args.out)
            if os.environ.get("GITHUB_OUTPUT"):
                delimiter = "PROMPT_" + uuid.uuid4().hex
                with open(os.environ["GITHUB_OUTPUT"], "a") as output:
                    output.write(f"prompt<<{delimiter}\n{prompt}{delimiter}\n")
            else:
                print(prompt, end="")
        else:
            collect(args.out, args.destination)
    except (ValueError, OSError, KeyError, subprocess.CalledProcessError) as error:
        print(f"Sync skill handoff failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
