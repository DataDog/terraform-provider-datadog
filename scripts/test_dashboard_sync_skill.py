"""Exercise the sync skill's input/output handoff without a model or API keys."""

from contextlib import contextmanager
import json
import os
from pathlib import Path
import shlex
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).parent / "dashboard-terraform-sync"))
from skill_handoff import collect, prepare


@contextmanager
def working_directory(path):
    previous = Path.cwd()
    os.chdir(path)
    try:
        yield
    finally:
        os.chdir(previous)


class SkillHandoffTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name).resolve()
        self.repo = self.root / "provider"
        mapping = self.repo / "datadog/dashboardmapping"
        mapping.mkdir(parents=True)
        (mapping / "widgets.go").write_text("package dashboardmapping\n")
        hooks = self.root / "empty-hooks"
        hooks.mkdir()
        for args in (
            ("init", "-q"), ("config", "user.name", "Test"),
            ("config", "user.email", "test@example.invalid"),
            ("config", "commit.gpgsign", "false"),
            ("config", "core.hooksPath", str(hooks)),
            ("add", "."), ("commit", "-qm", "baseline"),
        ):
            subprocess.check_call(["git", "-C", str(self.repo), *args])
        self.skill = self.root / "private-skill"
        (self.skill / "references").mkdir(parents=True)
        (self.skill / "SKILL.md").write_text("private skill fixture\n")
        (self.skill / "references/unattended.md").write_text("fixture reference\n")
        self.out = self.repo / "out/skill"
        self.spec = self.repo / "out/openapi.yaml"
        self.spec.parent.mkdir()
        self.spec.write_text("components: {}\n")
        self.gaps = self.repo / "out/gaps.json"
        self.gaps.write_text(json.dumps({"prs": [{
            "id": "design-journey_map", "kind": "design",
            "widgets": ["journey_map"],
        }]}))
        self.source = self.repo / "out/source.json"
        self.source.write_text(json.dumps({
            "sha": "a" * 40,
            "commit": {"message": "Regenerate client from commit abc1234 of spec repo"},
        }))

    def prepare(self):
        with working_directory(self.repo):
            return prepare(self.skill, self.spec, self.gaps, self.source, self.out)

    def result(self, status="done", reason=""):
        manifest = json.loads((self.out / "invocation.json").read_text())
        (self.out / "sync-report.json").write_text(json.dumps({
            "spec": {"path": str(self.spec), "commit": manifest["spec_commit"]},
            "gaps": [{"id": "journey_map", "status": status, "reason": reason,
                      "decisions": [], "tests": ["TestJourneyMap"]}],
        }))
        (self.out / "pr-body.md").write_text("Added the selected widget.\n")

    def collect(self):
        with working_directory(self.repo):
            collect(self.out, self.repo / "design")

    def test_invokes_selected_gap_and_preserves_supporting_references(self):
        prompt = self.prepare()
        command = shlex.split(prompt.splitlines()[0])
        self.assertEqual(command[0], "/dashboard-terraform-openapi-sync")
        self.assertEqual(command[1], "unattended")
        args = dict(arg.split("=", 1) for arg in command[2:])
        self.assertEqual(args["scope"], "design-journey_map")
        self.assertEqual(args["spec"], str(self.spec))
        self.assertEqual(args["out"], str(self.out))
        self.assertEqual(args["spec_commit"], f"client={'a' * 40},spec=abc1234")
        installed = self.out / "runtime/.claude/skills/dashboard-terraform-openapi-sync"
        self.assertEqual((installed / "references/unattended.md").read_text(),
                         "fixture reference\n")

    def test_missing_updated_skill_fails_before_staging(self):
        (self.skill / "references/unattended.md").unlink()
        with self.assertRaisesRegex(ValueError, "Updated skill is missing"):
            self.prepare()
        self.assertFalse(self.out.exists())

    def test_multiple_candidates_cannot_expand_the_scope(self):
        self.gaps.write_text(json.dumps({"prs": [
            {"id": "design-a", "kind": "design"},
            {"id": "design-b", "kind": "design"},
        ]}))
        with self.assertRaisesRegex(ValueError, "one design PR"):
            self.prepare()

    def test_collect_includes_new_test_files_but_not_the_private_skill(self):
        self.prepare()
        self.result()
        new_test = self.repo / "datadog/dashboardmapping/journey_map_test.go"
        new_test.write_text("package dashboardmapping\n// new test fixture\n")
        self.collect()
        patch = (self.repo / "design/design.patch").read_text()
        self.assertIn("journey_map_test.go", patch)
        self.assertNotIn("private skill fixture", patch)
        self.assertNotIn("references/unattended.md", patch)
        self.assertEqual((self.repo / "design/report.md").read_text(),
                         "Added the selected widget.\n")
        self.assertTrue((self.repo / "design/sync-report.json").is_file())

    def test_stopped_gap_cannot_be_published(self):
        self.prepare()
        self.result("stopped", "needs engine support")
        with self.assertRaisesRegex(ValueError, "No gap completed.*needs engine support"):
            self.collect()
        self.assertFalse((self.repo / "design/design.patch").exists())

    def test_completed_claim_without_a_patch_is_rejected(self):
        self.prepare()
        self.result()
        with self.assertRaisesRegex(ValueError, "produced no patch"):
            self.collect()

    def test_engine_changes_are_rejected_before_artifact_creation(self):
        self.prepare()
        self.result()
        (self.repo / "datadog/dashboardmapping/engine.go").write_text("package dashboardmapping\n")
        with self.assertRaisesRegex(ValueError, "disallowed path.*engine.go"):
            self.collect()
        self.assertFalse((self.repo / "design/design.patch").exists())

    def test_mismatched_source_is_rejected(self):
        self.prepare()
        self.result()
        path = self.out / "sync-report.json"
        report = json.loads(path.read_text())
        report["spec"]["commit"] = "a different source"
        path.write_text(json.dumps(report))
        with self.assertRaisesRegex(ValueError, "supplied spec commit"):
            self.collect()


if __name__ == "__main__":
    unittest.main()
