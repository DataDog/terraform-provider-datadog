"""Exercise the schema cache through its command-line entry point."""

import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


SCRIPT = Path(__file__).with_name("cache-provider-schema.py").resolve()

# The fake tools record builds and implement the external Go and Terraform interfaces.
TOOLS = r"""
import json
import os
import sys
from pathlib import Path

env = os.environ
tool = Path(sys.argv[0]).name
command = sys.argv[1]
root = Path.cwd()
if (tool, command) == ("go", "env"):
    print(json.dumps({
        "GOMOD": str(root / "go.mod"), "GOWORK": env.get("TEST_GOWORK", ""),
        "GOOS": "linux", "GOHOSTOS": "linux", "GOARCH": "amd64", "GOHOSTARCH": "amd64",
        "GOVERSION": env.get("TEST_GO_VERSION", "go1.26.10"), "GOFLAGS": "", "CGO_ENABLED": "0",
    }))
elif (tool, command) == ("go", "list"):
    print(json.dumps({
        "Dir": str(root), "Module": {"Main": True}, "GoFiles": ["main.go"],
        "EmbedFiles": ["embedded.txt"],
    }))
elif (tool, command) == ("go", "build"):
    Path(sys.argv[sys.argv.index("-o") + 1]).touch()
    with Path(env["TEST_BUILDS"]).open("a") as builds:
        builds.write("build\n")
elif (tool, command) == ("terraform", "version"):
    print(json.dumps({
        "terraform_version": env.get("TEST_TF_VERSION", "1.13.1"), "platform": "linux_amd64",
    }))
elif (tool, command) == ("terraform", "init"):
    assert Path("provider.tf").exists()
    assert list(root.glob("plugins/**/terraform-provider-datadog"))
elif (tool, command) == ("terraform", "providers"):
    if "TEST_FAIL_SCHEMA" in env:
        print("partial output")
        sys.exit(1)
    print('{"provider_schemas":{"registry.terraform.io/hashicorp/datadog":{"provider":{"block":{}}}}}')
else:
    sys.exit(f"Unexpected command: {sys.argv}")
"""


class SchemaCacheTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        directory = Path(temporary.name)
        self.checkout = directory / "provider"
        self.checkout.mkdir()
        (self.checkout / "go.mod").write_text("module example.com/provider\n")
        (self.checkout / "main.go").write_text("package main\n")
        (self.checkout / "embedded.txt").write_text("first\n")
        self.cache = directory / "schema cache"
        self.builds = directory / "builds"
        self.builds.touch()
        self.env = {
            **os.environ,
            "PATH": f"{directory}{os.pathsep}{os.environ['PATH']}",
            "TEST_BUILDS": str(self.builds),
        }
        for name in ("go", "terraform"):
            executable = directory / name
            executable.write_text(f"#!{sys.executable}\n{TOOLS}")
            executable.chmod(0o755)

    def run_cache(self, **env):
        return subprocess.run(
            [sys.executable, str(SCRIPT), str(self.cache)],
            cwd=self.checkout,
            env={**self.env, **env},
            text=True,
            capture_output=True,
        )

    def schema(self, **env):
        result = self.run_cache(**env)
        self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout.strip()

    def test_docs_changes_reuse_schema_and_build_inputs_invalidate_it(self):
        original = self.schema()
        (self.checkout / "templates").mkdir()
        (self.checkout / "templates" / "index.md.tmpl").write_text("Updated template")
        (self.checkout / "examples").mkdir()
        (self.checkout / "examples" / "provider.tf").write_text("Updated example")
        self.checkout = self.checkout.rename(
            self.checkout.with_name("another checkout")
        )
        self.assertEqual(self.schema(), original)
        self.assertEqual(len(self.builds.read_text().splitlines()), 1)

        (self.checkout / "main.go").write_text("package main\n// Changed source\n")
        source_changed = self.schema()
        (self.checkout / "embedded.txt").write_text("Second\n")
        embed_changed = self.schema()
        (self.checkout / "go.mod").write_text(
            "module example.com/provider\nrequire github.com/DataDog/datadog-api-client-go/v2 v2.1.0\n"
        )
        sdk_changed = self.schema()
        go_changed = self.schema(TEST_GO_VERSION="go1.26.11")
        terraform_changed = self.schema(TEST_TF_VERSION="1.13.2")
        self.assertEqual(
            len(
                {
                    original,
                    source_changed,
                    embed_changed,
                    sdk_changed,
                    go_changed,
                    terraform_changed,
                }
            ),
            6,
        )
        self.assertEqual(len(self.builds.read_text().splitlines()), 6)

    def test_failed_extraction_does_not_publish_partial_schema(self):
        self.assertNotEqual(self.run_cache(TEST_FAIL_SCHEMA="1").returncode, 0)
        self.assertEqual(list(self.cache.iterdir()), [])
        path = Path(self.schema())
        self.assertTrue(path.is_file())
        path.write_text("invalid json")
        self.assertEqual(Path(self.schema()), path)
        self.assertEqual(len(self.builds.read_text().splitlines()), 3)

    def test_unsupported_workspace_leaves_schema_extraction_to_tfplugindocs(self):
        self.assertEqual(self.schema(TEST_GOWORK="/somewhere/go.work"), "")
        self.assertFalse(self.cache.exists())
        self.assertEqual(self.builds.read_text(), "")


if __name__ == "__main__":
    unittest.main()
