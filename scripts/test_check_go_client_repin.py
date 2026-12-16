"""Unit tests for scripts/check_go_client_repin.py."""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
import unittest
import urllib.error

import check_go_client_repin as repin


OLD_SHORT_SHA = "111111111111"
NEW_SHORT_SHA = "222222222222"
OLD_FULL_SHA = OLD_SHORT_SHA + "a" * 28
NEW_FULL_SHA = NEW_SHORT_SHA + "b" * 28
OLD_TREE_SHA = "3" * 40
NEW_TREE_SHA = "4" * 40
API_TREE_SHA = "5" * 40
AUTH_TREE_SHA = "a" * 40
GOMOD_BLOB_SHA = "6" * 40
GOSUM_BLOB_SHA = "7" * 40

OLD_VERSION = f"v2.68.1-0.20261215100137-{OLD_SHORT_SHA}"
NEW_VERSION = f"v2.68.1-0.20261215101500-{NEW_SHORT_SHA}"

REPO = "DataDog/terraform-provider-datadog"
BRANCH = "datadog-api-spec/generated/4587"
API_URL = "https://api.github.com"


def make_go_mod(version: str = OLD_VERSION, extra_line: str = "", eol: str = "\n") -> str:
    lines = [
        "module github.com/terraform-providers/terraform-provider-datadog",
        "",
        "require (",
        f"\tgithub.com/DataDog/datadog-api-client-go/v2 {version}",
        "\tgithub.com/stretchr/testify v1.10.0",
        ")",
    ]
    if extra_line:
        lines.append(extra_line)
    return eol.join(lines) + eol


def make_go_sum(
    versions: list[str],
    *,
    include_mod: bool = True,
    include_zip: bool = True,
    extra_before: list[str] | None = None,
    extra_after: list[str] | None = None,
    eol: str = "\n",
) -> str:
    lines: list[str] = list(
        extra_before
        if extra_before is not None
        else [
            "github.com/DataDog/aaa v1.0.0 h1:AAAA=",
            "github.com/DataDog/aaa v1.0.0/go.mod h1:BBBB=",
        ]
    )
    for version in versions:
        tag = version.split("-")[-1]
        if include_zip:
            lines.append(
                f"github.com/DataDog/datadog-api-client-go/v2 {version} h1:ZIP{tag}hash+/="
            )
        if include_mod:
            lines.append(
                f"github.com/DataDog/datadog-api-client-go/v2 {version}/go.mod h1:MOD{tag}hash+/="
            )
    lines.extend(
        extra_after
        if extra_after is not None
        else [
            "github.com/stretchr/testify v1.10.0 h1:CCCC=",
            "github.com/stretchr/testify v1.10.0/go.mod h1:DDDD=",
        ]
    )
    return eol.join(lines) + eol


def make_passing_parent_jobs() -> list[dict]:
    return [
        {"id": 1, "name": "pre-commit", "status": "completed", "conclusion": "success"},
        {"id": 2, "name": "linter-checks", "status": "completed", "conclusion": "success"},
        {"id": 3, "name": "unit-tests", "status": "completed", "conclusion": "success"},
        {"id": 4, "name": "test (1.1.5, 0, ubuntu-latest)", "status": "completed", "conclusion": "success"},
        {"id": 5, "name": "test (1.13.1, 1, ubuntu-latest)", "status": "completed", "conclusion": "success"},
        {"id": 6, "name": "test-tofu (1.10.5, 0)", "status": "completed", "conclusion": "success"},
        {"id": 7, "name": "test-tofu (1.11.2, 1)", "status": "completed", "conclusion": "success"},
        {"id": 8, "name": "all-checks", "status": "completed", "conclusion": "success"},
        {"id": 9, "name": "report", "status": "completed", "conclusion": "success"},
    ]


class GitRepoFixture:
    def __init__(self, root: Path):
        self.root = root
        self._git("init", "-b", "main")
        self._git("config", "user.name", "Test User")
        self._git("config", "user.email", "test@example.com")
        self._git("config", "commit.gpgsign", "false")

    def _git(self, *args: str) -> str:
        proc = subprocess.run(
            ["git", *args],
            cwd=self.root,
            capture_output=True,
            text=True,
            check=True,
        )
        return proc.stdout.strip()

    def write(self, rel_path: str, content: str, mode: int | None = None) -> None:
        path = self.root / rel_path
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(content.encode("utf-8"))
        if mode is not None:
            path.chmod(mode)

    def commit(self, message: str) -> str:
        self._git("add", "-A")
        self._git("commit", "-m", message)
        return self._git("rev-parse", "HEAD")


class StubApi:
    def __init__(
        self,
        parent_sha: str,
        *,
        old_full_sha: str = OLD_FULL_SHA,
        new_full_sha: str = NEW_FULL_SHA,
        old_tree_entries: list[dict] | None = None,
        new_tree_entries: list[dict] | None = None,
        old_tree_truncated: bool = False,
        new_tree_truncated: bool = False,
        parent_runs: list[dict] | None = None,
        parent_job_pages: dict[int, dict] | None = None,
        fail_url_substring: str | None = None,
        fail_exc: Exception | None = None,
    ):
        self.parent_sha = parent_sha
        default_entries = [
            {"path": "api", "type": "tree", "mode": "040000", "sha": API_TREE_SHA},
            {"path": "auth", "type": "tree", "mode": "040000", "sha": AUTH_TREE_SHA},
            {"path": "go.mod", "type": "blob", "mode": "100644", "sha": GOMOD_BLOB_SHA},
            {"path": "go.sum", "type": "blob", "mode": "100644", "sha": GOSUM_BLOB_SHA},
            {"path": "README.md", "type": "blob", "mode": "100644", "sha": "8" * 40},
        ]
        self.old_full_sha = old_full_sha
        self.new_full_sha = new_full_sha
        self.old_tree_entries = old_tree_entries if old_tree_entries is not None else list(default_entries)
        self.new_tree_entries = new_tree_entries if new_tree_entries is not None else list(default_entries)
        self.old_tree_truncated = old_tree_truncated
        self.new_tree_truncated = new_tree_truncated
        self.parent_runs = (
            parent_runs
            if parent_runs is not None
            else [
                {
                    "id": 500,
                    "head_branch": BRANCH,
                    "head_sha": parent_sha,
                    "event": "push",
                    "status": "completed",
                    "conclusion": "success",
                }
            ]
        )
        if parent_job_pages is not None:
            self.parent_job_pages = parent_job_pages
        else:
            jobs = make_passing_parent_jobs()
            self.parent_job_pages = {1: {"total_count": len(jobs), "jobs": jobs}}
        self.fail_url_substring = fail_url_substring
        self.fail_exc = fail_exc
        self.calls: list[str] = []

    def __call__(self, url: str):
        self.calls.append(url)
        if self.fail_url_substring and self.fail_url_substring in url:
            raise (self.fail_exc or urllib.error.URLError("simulated network error"))

        if url == f"{API_URL}/repos/DataDog/datadog-api-client-go/commits/{OLD_SHORT_SHA}":
            return {"sha": self.old_full_sha, "commit": {"tree": {"sha": OLD_TREE_SHA}}}
        if url == f"{API_URL}/repos/DataDog/datadog-api-client-go/commits/{NEW_SHORT_SHA}":
            return {"sha": self.new_full_sha, "commit": {"tree": {"sha": NEW_TREE_SHA}}}
        if url == f"{API_URL}/repos/DataDog/datadog-api-client-go/git/trees/{OLD_TREE_SHA}":
            return {"sha": OLD_TREE_SHA, "truncated": self.old_tree_truncated, "tree": self.old_tree_entries}
        if url == f"{API_URL}/repos/DataDog/datadog-api-client-go/git/trees/{NEW_TREE_SHA}":
            return {"sha": NEW_TREE_SHA, "truncated": self.new_tree_truncated, "tree": self.new_tree_entries}
        if url == (
            f"{API_URL}/repos/{REPO}/actions/workflows/test.yml/runs"
            f"?event=push&head_sha={self.parent_sha}&per_page=100"
        ):
            return {"workflow_runs": self.parent_runs}
        if "/actions/runs/" in url and "/jobs?" in url:
            page = 1
            if "&page=" in url:
                page = int(url.split("&page=")[1])
            return self.parent_job_pages[page]
        raise AssertionError(f"unexpected API URL: {url}")


class CheckGoClientRepinTest(unittest.TestCase):
    def _build_repin_repo(
        self,
        tmp_dir: str,
        *,
        old_mod: str | None = None,
        new_mod: str | None = None,
        old_sum: str | None = None,
        new_sum: str | None = None,
        extra_files: dict[str, str] | None = None,
        mod_mode: int | None = None,
    ) -> tuple[GitRepoFixture, str]:
        repo = GitRepoFixture(Path(tmp_dir))
        repo.write("go.mod", old_mod if old_mod is not None else make_go_mod(OLD_VERSION))
        repo.write("go.sum", old_sum if old_sum is not None else make_go_sum([OLD_VERSION]))
        repo.write("README.md", "initial\n")
        parent_sha = repo.commit("parent commit")

        if new_mod is not None:
            repo.write("go.mod", new_mod, mode=mod_mode)
        else:
            repo.write("go.mod", make_go_mod(NEW_VERSION), mode=mod_mode)

        if new_sum is not None:
            repo.write("go.sum", new_sum)
        else:
            repo.write("go.sum", make_go_sum([NEW_VERSION]))

        for path, content in (extra_files or {}).items():
            repo.write(path, content)

        repo.commit("repin go client")
        return repo, parent_sha

    def _verify(self, repo_root: Path, api: StubApi, **overrides):
        kwargs = {
            "github_repository": REPO,
            "head_branch": BRANCH,
            "github_token": "test-token",
            "github_api_url": API_URL,
            "repo_root": str(repo_root),
            "api_get": api,
        }
        kwargs.update(overrides)
        return repin.verify_repin(**kwargs)

    def test_verified_repin_with_old_sum_removed_passes(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertTrue(skip, reason)
            self.assertIn(OLD_VERSION, reason)
            self.assertIn(NEW_VERSION, reason)

    def test_verified_repin_with_old_sum_retained_passes(self):
        # Covers go get without go mod tidy, both inserting after and before old lines.
        for order in ([OLD_VERSION, NEW_VERSION], [NEW_VERSION, OLD_VERSION]):
            with self.subTest(order=order):
                with tempfile.TemporaryDirectory() as tmp:
                    repo, parent_sha = self._build_repin_repo(
                        tmp, new_sum=make_go_sum(order)
                    )
                    api = StubApi(parent_sha)
                    skip, reason = self._verify(repo.root, api)
                    self.assertTrue(skip, reason)

    def test_verified_repin_supports_prerelease_and_base_pseudoversions(self):
        cases = [
            (
                f"v2.0.0-20261215100137-{OLD_SHORT_SHA}",
                f"v2.0.0-20261215101500-{NEW_SHORT_SHA}",
            ),
            (
                f"v2.68.1-alpha.1.0.20261215100137-{OLD_SHORT_SHA}",
                f"v2.68.1-alpha.1.0.20261215101500-{NEW_SHORT_SHA}",
            ),
        ]
        for old_v, new_v in cases:
            with self.subTest(old_v=old_v, new_v=new_v):
                with tempfile.TemporaryDirectory() as tmp:
                    repo, parent_sha = self._build_repin_repo(
                        tmp,
                        old_mod=make_go_mod(old_v),
                        new_mod=make_go_mod(new_v),
                        old_sum=make_go_sum([old_v]),
                        new_sum=make_go_sum([new_v]),
                    )
                    api = StubApi(parent_sha)
                    skip, reason = self._verify(repo.root, api)
                    self.assertTrue(skip, reason)

    def test_root_commit_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo = GitRepoFixture(Path(tmp))
            repo.write("go.mod", make_go_mod(NEW_VERSION))
            repo.write("go.sum", make_go_sum([NEW_VERSION]))
            sha = repo.commit("initial root commit")
            api = StubApi(sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("exactly 1 parent", reason)

    def test_merge_commit_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo = GitRepoFixture(Path(tmp))
            repo.write("go.mod", make_go_mod(OLD_VERSION))
            repo.write("go.sum", make_go_sum([OLD_VERSION]))
            base = repo.commit("base")

            repo._git("checkout", "-b", "side")
            repo.write("go.mod", make_go_mod(NEW_VERSION))
            repo.write("go.sum", make_go_sum([NEW_VERSION]))
            repo.commit("side repin")

            repo._git("checkout", "main")
            repo.write("README.md", "main change\n")
            repo.commit("main change")
            repo._git("merge", "--no-ff", "side", "-m", "merge side")

            api = StubApi(base)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("exactly 1 parent", reason)

    def test_extra_changed_file_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(
                tmp, extra_files={"README.md": "edited\n"}
            )
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("exactly 2 changed files", reason)

    def test_only_go_mod_changed_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(
                tmp, new_sum=make_go_sum([OLD_VERSION])
            )
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("exactly 2 changed files", reason)

    def test_mode_change_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp, mod_mode=0o755)
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("unexpected mode/status", reason)

    def test_extra_go_mod_edit_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            new_mod = make_go_mod(NEW_VERSION).replace("v1.10.0", "v1.11.0")
            repo, parent_sha = self._build_repin_repo(tmp, new_mod=new_mod)
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("exactly 1 changed line", reason)

    def test_go_mod_line_count_change_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(
                tmp, new_mod=make_go_mod(NEW_VERSION, extra_line="// note")
            )
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("line count changed", reason)

    def test_go_mod_line_ending_change_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            new_mod = make_go_mod(NEW_VERSION).replace(
                f"{NEW_VERSION}\n", f"{NEW_VERSION}\r\n"
            )
            repo, parent_sha = self._build_repin_repo(tmp, new_mod=new_mod)
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("line ending changed", reason)

    def test_go_mod_non_require_block_edit_rejected(self):
        old_mod = (
            "module example.com/test\n\n"
            "replace (\n"
            f"\tgithub.com/DataDog/datadog-api-client-go/v2 {OLD_VERSION}\n"
            ")\n"
        )
        new_mod = old_mod.replace(OLD_VERSION, NEW_VERSION)
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(
                tmp, old_mod=old_mod, new_mod=new_mod
            )
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("require", reason)

    def test_go_mod_non_pseudoversion_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(
                tmp,
                new_mod=make_go_mod("v2.68.1"),
                new_sum=make_go_sum(["v2.68.1"]),
            )
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("pseudo-version", reason)

    def test_go_sum_unrelated_edit_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            bad_sum = make_go_sum(
                [NEW_VERSION],
                extra_after=[
                    "github.com/stretchr/testify v1.10.0 h1:TAMPERED=",
                    "github.com/stretchr/testify v1.10.0/go.mod h1:DDDD=",
                ],
            )
            repo, parent_sha = self._build_repin_repo(tmp, new_sum=bad_sum)
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("go.sum", reason)

    def test_go_sum_reordered_lines_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            reordered = make_go_sum(
                [NEW_VERSION],
                extra_after=[
                    "github.com/stretchr/testify v1.10.0/go.mod h1:DDDD=",
                    "github.com/stretchr/testify v1.10.0 h1:CCCC=",
                ],
            )
            repo, parent_sha = self._build_repin_repo(tmp, new_sum=reordered)
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("go.sum", reason)

    def test_go_sum_missing_mod_entry_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            missing_mod = make_go_sum([NEW_VERSION], include_mod=False)
            repo, parent_sha = self._build_repin_repo(tmp, new_sum=missing_mod)
            api = StubApi(parent_sha)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("missing required entries", reason)

    def test_upstream_entry_changes_rejected(self):
        for changed_path in ("api", "auth", "go.mod", "go.sum"):
            with self.subTest(changed_path=changed_path):
                with tempfile.TemporaryDirectory() as tmp:
                    repo, parent_sha = self._build_repin_repo(tmp)
                    new_entries = [
                        {"path": "api", "type": "tree", "mode": "040000", "sha": API_TREE_SHA},
                        {"path": "auth", "type": "tree", "mode": "040000", "sha": AUTH_TREE_SHA},
                        {"path": "go.mod", "type": "blob", "mode": "100644", "sha": GOMOD_BLOB_SHA},
                        {"path": "go.sum", "type": "blob", "mode": "100644", "sha": GOSUM_BLOB_SHA},
                    ]
                    for entry in new_entries:
                        if entry["path"] == changed_path:
                            entry["sha"] = "f" * 40
                    api = StubApi(parent_sha, new_tree_entries=new_entries)
                    skip, reason = self._verify(repo.root, api)
                    self.assertFalse(skip)
                    self.assertIn(changed_path, reason)

    def test_upstream_sha_prefix_mismatch_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)
            api = StubApi(parent_sha, new_full_sha="9" * 40)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("does not match expected prefix", reason)

    def test_upstream_truncated_tree_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)
            api = StubApi(parent_sha, new_tree_truncated=True)
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("truncated", reason)

    def test_api_network_error_fails_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)
            api = StubApi(parent_sha, fail_url_substring="/commits/")
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("verification error", reason)

    def _run_http_verify(self, repo_root: Path, parent_sha: str, handler_fn):
        received: list[tuple[str, str | None]] = []

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                auth = self.headers.get("Authorization")
                received.append((self.path, auth))
                status, body = handler_fn(self.path, auth)
                payload = json.dumps(body).encode("utf-8")
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)

            def log_message(self, format, *args):
                pass

        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        port = server.server_address[1]
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            skip, reason = repin.verify_repin(
                github_repository=REPO,
                head_branch=BRANCH,
                github_token="repo-scoped-token",
                github_api_url=f"http://127.0.0.1:{port}",
                repo_root=str(repo_root),
            )
            return skip, reason, received
        finally:
            server.shutdown()
            server.server_close()
            thread.join(timeout=5)

    def test_upstream_403_and_404_fall_back_to_unauthenticated(self):
        for reject_status in (403, 404):
            with self.subTest(reject_status=reject_status):
                with tempfile.TemporaryDirectory() as tmp:
                    repo, parent_sha = self._build_repin_repo(tmp)
                    stub = StubApi(parent_sha)

                    def handle(path: str, auth: str | None):
                        if path.startswith("/repos/DataDog/datadog-api-client-go/"):
                            if auth is not None:
                                return reject_status, {"message": "Resource not accessible by integration"}
                            return 200, stub(f"{API_URL}{path}")
                        if auth != "Bearer repo-scoped-token":
                            return 401, {"message": "Unauthorized"}
                        return 200, stub(f"{API_URL}{path}")

                    skip, reason, received = self._run_http_verify(repo.root, parent_sha, handle)
                    self.assertTrue(skip, reason)
                    upstream_calls = [
                        (p, a) for p, a in received if p.startswith("/repos/DataDog/datadog-api-client-go/")
                    ]
                    self.assertTrue(any(a == "Bearer repo-scoped-token" for _, a in upstream_calls))
                    self.assertTrue(any(a is None for _, a in upstream_calls))
                    actions_calls = [
                        (p, a) for p, a in received if p.startswith(f"/repos/{REPO}/actions/")
                    ]
                    self.assertTrue(actions_calls)
                    self.assertTrue(all(a == "Bearer repo-scoped-token" for _, a in actions_calls))

    def test_upstream_unauthenticated_fallback_failure_fails_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)

            def handle(path: str, auth: str | None):
                if auth is not None:
                    return 403, {"message": "Forbidden"}
                return 429, {"message": "API rate limit exceeded"}

            skip, reason, received = self._run_http_verify(repo.root, parent_sha, handle)
            self.assertFalse(skip)
            self.assertIn("verification error", reason)
            self.assertEqual(len(received), 2)
            self.assertEqual(received[0][1], "Bearer repo-scoped-token")
            self.assertIsNone(received[1][1])

    def test_actions_endpoints_do_not_fall_back_to_unauthenticated(self):
        for reject_status in (403, 404):
            with self.subTest(reject_status=reject_status):
                with tempfile.TemporaryDirectory() as tmp:
                    repo, parent_sha = self._build_repin_repo(tmp)
                    stub = StubApi(parent_sha)

                    def handle(path: str, auth: str | None):
                        if path.startswith(f"/repos/{REPO}/actions/"):
                            return reject_status, {"message": "Forbidden"}
                        return 200, stub(f"{API_URL}{path}")

                    skip, reason, received = self._run_http_verify(repo.root, parent_sha, handle)
                    self.assertFalse(skip)
                    self.assertIn("verification error", reason)
                    actions_calls = [
                        (p, a) for p, a in received if p.startswith(f"/repos/{REPO}/actions/")
                    ]
                    self.assertEqual(len(actions_calls), 1)
                    self.assertEqual(actions_calls[0][1], "Bearer repo-scoped-token")

    def test_parent_ci_missing_or_wrong_branch_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)
            api = StubApi(
                parent_sha,
                parent_runs=[
                    {
                        "id": 500,
                        "head_branch": "datadog-api-spec/generated/other",
                        "head_sha": parent_sha,
                        "event": "push",
                    }
                ],
            )
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("no push test.yml workflow run", reason)

    def test_parent_ci_in_progress_or_failed_job_rejected(self):
        cases = [
            ("in_progress unit-tests", "unit-tests", "in_progress", None),
            ("failed linter-checks", "linter-checks", "completed", "failure"),
            ("failed matrix shard", "test (1.13.1, 1, ubuntu-latest)", "completed", "failure"),
            ("fast-path skipped pre-commit", "pre-commit", "completed", "skipped"),
        ]
        for label, target_name, status, conclusion in cases:
            with self.subTest(label=label):
                with tempfile.TemporaryDirectory() as tmp:
                    repo, parent_sha = self._build_repin_repo(tmp)
                    jobs = make_passing_parent_jobs()
                    for job in jobs:
                        if job["name"] == target_name:
                            job["status"] = status
                            job["conclusion"] = conclusion
                    api = StubApi(
                        parent_sha,
                        parent_job_pages={1: {"total_count": len(jobs), "jobs": jobs}},
                    )
                    skip, reason = self._verify(repo.root, api)
                    self.assertFalse(skip)
                    self.assertIn("did not succeed", reason)

    def test_parent_ci_skipped_matrix_job_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)
            jobs = [
                {"id": 1, "name": "pre-commit", "status": "completed", "conclusion": "success"},
                {"id": 2, "name": "linter-checks", "status": "completed", "conclusion": "success"},
                {"id": 3, "name": "unit-tests", "status": "completed", "conclusion": "success"},
                {"id": 4, "name": "test", "status": "completed", "conclusion": "skipped"},
                {"id": 5, "name": "test-tofu", "status": "completed", "conclusion": "skipped"},
                {"id": 6, "name": "all-checks", "status": "completed", "conclusion": "success"},
            ]
            api = StubApi(
                parent_sha,
                parent_job_pages={1: {"total_count": len(jobs), "jobs": jobs}},
            )
            skip, reason = self._verify(repo.root, api)
            self.assertFalse(skip)
            self.assertIn("non-matrix", reason)

    def test_parent_ci_failed_report_job_still_passes(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)
            jobs = make_passing_parent_jobs()
            for job in jobs:
                if job["name"] == "report":
                    job["conclusion"] = "failure"
            api = StubApi(
                parent_sha,
                parent_job_pages={1: {"total_count": len(jobs), "jobs": jobs}},
            )
            skip, reason = self._verify(repo.root, api)
            self.assertTrue(skip, reason)

    def test_parent_ci_paginated_jobs_and_rerun_dedup_passes(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo, parent_sha = self._build_repin_repo(tmp)
            page1_jobs = [
                {"id": 1, "name": "pre-commit", "status": "completed", "conclusion": "failure"},
                {"id": 2, "name": "linter-checks", "status": "completed", "conclusion": "success"},
                {"id": 3, "name": "unit-tests", "status": "completed", "conclusion": "success"},
                {"id": 4, "name": "test (1.1.5, 0, ubuntu-latest)", "status": "completed", "conclusion": "success"},
            ]
            page2_jobs = [
                {"id": 10, "name": "pre-commit", "status": "completed", "conclusion": "success"},
                {"id": 11, "name": "test-tofu (1.10.5, 0)", "status": "completed", "conclusion": "success"},
                {"id": 12, "name": "all-checks", "status": "completed", "conclusion": "success"},
            ]
            total = len(page1_jobs) + len(page2_jobs)
            api = StubApi(
                parent_sha,
                parent_job_pages={
                    1: {"total_count": total, "jobs": page1_jobs},
                    2: {"total_count": total, "jobs": page2_jobs},
                },
            )
            skip, reason = self._verify(repo.root, api)
            self.assertTrue(skip, reason)
            self.assertTrue(any("&page=2" in call for call in api.calls), api.calls)

    def test_cli_writes_skip_false_on_missing_env_and_exits_zero(self):
        script = Path(__file__).with_name("check_go_client_repin.py")
        with tempfile.TemporaryDirectory() as tmp:
            output_file = Path(tmp) / "github_output.txt"
            env = {
                "PATH": os.environ["PATH"],
                "GITHUB_OUTPUT": str(output_file),
            }
            proc = subprocess.run(
                ["python3", str(script)],
                cwd=tmp,
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertEqual(output_file.read_text(), "skip=false\n")
            self.assertIn("skip=false", proc.stdout)

    def test_main_writes_skip_true_to_github_output(self):
        with tempfile.TemporaryDirectory() as tmp:
            output_file = Path(tmp) / "github_output.txt"
            orig_verify = repin.verify_repin
            orig_env = dict(os.environ)
            try:
                repin.verify_repin = lambda **kwargs: (True, "ok")
                os.environ["GITHUB_OUTPUT"] = str(output_file)
                rc = repin.main()
            finally:
                repin.verify_repin = orig_verify
                os.environ.clear()
                os.environ.update(orig_env)
            self.assertEqual(rc, 0)
            self.assertEqual(output_file.read_text(), "skip=true\n")


if __name__ == "__main__":
    unittest.main()
