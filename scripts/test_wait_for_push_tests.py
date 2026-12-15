"""Exercise push-run polling without credentials or GitHub API calls."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


SCRIPT = Path(__file__).with_name("wait_for_push_tests.sh")


class WaitForPushTestsTest(unittest.TestCase):
    def run_wait(
        self,
        run_responses,
        job_responses=None,
        head_sha="abc123",
        head_branch="datadog-api-spec/generated/421",
        poll_interval=30,
        fast_poll_interval=None,
        fast_poll_window_seconds=0,
        missing_grace_seconds=60,
        max_wait_seconds=90,
        fail_api=False,
        simulate_clock=True,
        api_latency_seconds=0,
        real_api_sleep_seconds=0.0,
    ):
        if job_responses is None:
            job_responses = [{"jobs": []}]
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            calls = root / "calls.jsonl"
            sleeps = root / "sleeps.jsonl"
            run_state = root / "run_index.txt"
            job_state = root / "job_index.txt"
            clock_file = root / "clock.txt"
            clock_file.write_text("1000")
            run_responses_file = root / "run_responses.json"
            job_responses_file = root / "job_responses.json"
            run_responses_file.write_text(json.dumps(run_responses))
            job_responses_file.write_text(json.dumps(job_responses))

            gh = root / "gh"
            gh.write_text(
                "#!/usr/bin/env python3\n"
                "import json, os, pathlib, sys, time\n"
                "clock_path = pathlib.Path(os.environ['CLOCK_FILE'])\n"
                "call_time = int(clock_path.read_text()) if os.environ['SIMULATE_CLOCK'] == '1' else int(time.time())\n"
                "with open(os.environ['CALLS'], 'a') as f:\n"
                "    f.write(json.dumps({'at': call_time, 'argv': sys.argv[1:]}) + '\\n')\n"
                "real_sleep = float(os.environ['REAL_API_SLEEP'])\n"
                "if real_sleep > 0:\n"
                "    time.sleep(real_sleep)\n"
                "latency = int(os.environ['API_LATENCY'])\n"
                "if latency > 0 and os.environ['SIMULATE_CLOCK'] == '1':\n"
                "    clock_path = pathlib.Path(os.environ['CLOCK_FILE'])\n"
                "    clock_path.write_text(str(int(clock_path.read_text()) + latency))\n"
                "if os.environ['FAIL_API'] == '1':\n"
                "    sys.exit(1)\n"
                "endpoint = sys.argv[2]\n"
                "if '/jobs' in endpoint:\n"
                "    state_path = pathlib.Path(os.environ['JOB_STATE_FILE'])\n"
                "    resp_path = pathlib.Path(os.environ['JOB_RESPONSES_FILE'])\n"
                "else:\n"
                "    state_path = pathlib.Path(os.environ['RUN_STATE_FILE'])\n"
                "    resp_path = pathlib.Path(os.environ['RUN_RESPONSES_FILE'])\n"
                "idx = int(state_path.read_text()) if state_path.exists() else 0\n"
                "responses = json.loads(resp_path.read_text())\n"
                "payload = responses[min(idx, len(responses) - 1)]\n"
                "state_path.write_text(str(idx + 1))\n"
                "print(json.dumps(payload))\n"
            )
            gh.chmod(0o755)

            if simulate_clock:
                fake_date = root / "date"
                fake_date.write_text(
                    "#!/usr/bin/env python3\n"
                    "import os, pathlib\n"
                    "print(pathlib.Path(os.environ['CLOCK_FILE']).read_text().strip())\n"
                )
                fake_date.chmod(0o755)

                fake_sleep = root / "sleep"
                fake_sleep.write_text(
                    "#!/usr/bin/env python3\n"
                    "import json, os, pathlib, sys\n"
                    "with open(os.environ['SLEEPS'], 'a') as f:\n"
                    "    f.write(json.dumps(sys.argv[1:]) + '\\n')\n"
                    "clock_path = pathlib.Path(os.environ['CLOCK_FILE'])\n"
                    "clock_path.write_text(str(int(clock_path.read_text()) + int(sys.argv[1])))\n"
                )
                fake_sleep.chmod(0o755)

            env = {
                **os.environ,
                "PATH": f"{root}:{os.environ['PATH']}",
                "CALLS": str(calls),
                "SLEEPS": str(sleeps),
                "RUN_STATE_FILE": str(run_state),
                "JOB_STATE_FILE": str(job_state),
                "RUN_RESPONSES_FILE": str(run_responses_file),
                "JOB_RESPONSES_FILE": str(job_responses_file),
                "CLOCK_FILE": str(clock_file),
                "SIMULATE_CLOCK": "1" if simulate_clock else "0",
                "API_LATENCY": str(api_latency_seconds),
                "REAL_API_SLEEP": str(real_api_sleep_seconds),
                "FAIL_API": "1" if fail_api else "0",
                "GH_TOKEN": "test-token",
                "GITHUB_REPOSITORY": "DataDog/terraform-provider-datadog",
                "HEAD_SHA": head_sha,
                "HEAD_BRANCH": head_branch,
                "POLL_INTERVAL": str(poll_interval),
                "MISSING_GRACE_SECONDS": str(missing_grace_seconds),
                "MAX_WAIT_SECONDS": str(max_wait_seconds),
            }
            if fast_poll_interval is not None:
                env["FAST_POLL_INTERVAL"] = str(fast_poll_interval)
            else:
                env.pop("FAST_POLL_INTERVAL", None)
            if fast_poll_window_seconds is not None:
                env["FAST_POLL_WINDOW_SECONDS"] = str(fast_poll_window_seconds)
            else:
                env.pop("FAST_POLL_WINDOW_SECONDS", None)
            result = subprocess.run(["bash", str(SCRIPT)], env=env, capture_output=True, text=True)
            raw_calls = [json.loads(line) for line in calls.read_text().splitlines()] if calls.exists() else []
            api_calls = [entry["argv"] for entry in raw_calls]
            self.last_call_times = [entry["at"] for entry in raw_calls]
            sleep_calls = [json.loads(line) for line in sleeps.read_text().splitlines()] if sleeps.exists() else []
            return result, api_calls, sleep_calls

    @staticmethod
    def _run(run_id, status, conclusion=None, branch="datadog-api-spec/generated/421"):
        return {
            "id": run_id,
            "status": status,
            "conclusion": conclusion,
            "head_branch": branch,
            "html_url": f"https://github.com/DataDog/terraform-provider-datadog/actions/runs/{run_id}",
        }

    @staticmethod
    def _job(job_id, name, status, conclusion=None, steps=None):
        job = {
            "id": job_id,
            "name": name,
            "status": status,
            "conclusion": conclusion,
        }
        if steps is not None:
            job["steps"] = steps
        return job

    @classmethod
    def _repin_job(
        cls,
        job_id=4,
        status="completed",
        conclusion="success",
        marker_status="completed",
        marker_conclusion="success",
        marker_name="Mark verified Go client repin fast path",
    ):
        steps = [
            {"name": "Checkout code", "status": "completed", "conclusion": "success"},
            {"name": "Verify Go client repin commit", "status": "completed", "conclusion": "success"},
        ]
        if marker_name is not None:
            steps.append(
                {"name": marker_name, "status": marker_status, "conclusion": marker_conclusion}
            )
        return cls._job(job_id, "check-go-client-repin", status, conclusion, steps=steps)

    def test_required_jobs_success_passes(self):
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "completed", "success")]}],
            [{"jobs": [
                self._job(1, "all-checks", "completed", "success"),
                self._job(2, "pre-commit", "completed", "success"),
                self._job(3, "report", "completed", "success"),
            ]}],
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(
            calls,
            [
                ["api", "repos/DataDog/terraform-provider-datadog/actions/workflows/test.yml/runs?event=push&head_sha=abc123&per_page=100"],
                ["api", "repos/DataDog/terraform-provider-datadog/actions/runs/10/jobs?per_page=100"],
            ],
        )
        self.assertEqual(sleeps, [])

    def test_report_failure_does_not_fail_all_checks(self):
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "completed", "failure")]}],
            [{"jobs": [
                self._job(1, "all-checks", "completed", "success"),
                self._job(2, "pre-commit", "completed", "success"),
                self._job(3, "report", "completed", "failure"),
            ]}],
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(calls), 2)
        self.assertEqual(sleeps, [])

    def test_all_checks_or_pre_commit_non_success_fails(self):
        cases = [
            ("all-checks failure", "failure", "success"),
            ("pre-commit failure", "success", "failure"),
            ("all-checks cancelled", "cancelled", "success"),
            ("pre-commit skipped", "success", "skipped"),
            ("all-checks empty conclusion", "", "success"),
        ]
        for label, ac_conclusion, pc_conclusion in cases:
            with self.subTest(label=label):
                result, calls, sleeps = self.run_wait(
                    [{"workflow_runs": [self._run(10, "completed", "failure")]}],
                    [{"jobs": [
                        self._job(1, "all-checks", "completed", ac_conclusion),
                        self._job(2, "pre-commit", "completed", pc_conclusion),
                    ]}],
                )
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(len(calls), 2)
                self.assertEqual(sleeps, [])

    def test_completed_run_with_missing_required_job_fails(self):
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "completed", "cancelled")]}],
            [{"jobs": [self._job(2, "pre-commit", "completed", "success")]}],
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(calls), 2)
        self.assertEqual(sleeps, [])

    def test_polls_until_both_required_jobs_succeed(self):
        result, calls, sleeps = self.run_wait(
            [
                {"workflow_runs": [self._run(10, "queued")]},
                {"workflow_runs": [self._run(10, "in_progress")]},
                {"workflow_runs": [self._run(10, "in_progress")]},
            ],
            [
                {"jobs": []},
                {"jobs": [
                    self._job(1, "all-checks", "in_progress"),
                    self._job(2, "pre-commit", "completed", "success"),
                ]},
                {"jobs": [
                    self._job(1, "all-checks", "completed", "success"),
                    self._job(2, "pre-commit", "completed", "success"),
                    self._job(3, "report", "queued"),
                ]},
            ],
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(calls), 6)
        self.assertEqual(sleeps, [["30"], ["30"]])

    def test_polls_until_required_job_fails(self):
        result, calls, sleeps = self.run_wait(
            [
                {"workflow_runs": [self._run(10, "in_progress")]},
                {"workflow_runs": [self._run(10, "completed", "failure")]},
            ],
            [
                {"jobs": [
                    self._job(1, "all-checks", "in_progress"),
                    self._job(2, "pre-commit", "completed", "success"),
                ]},
                {"jobs": [
                    self._job(1, "all-checks", "completed", "failure"),
                    self._job(2, "pre-commit", "completed", "success"),
                ]},
            ],
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(calls), 4)
        self.assertEqual(sleeps, [["30"]])

    def test_missing_run_waits_grace_period_then_passes(self):
        result, calls, sleeps = self.run_wait(
            [
                {"workflow_runs": []},
                {"workflow_runs": [self._run(11, "completed", "success")]},
            ],
            [{"jobs": [
                self._job(1, "all-checks", "completed", "success"),
                self._job(2, "pre-commit", "completed", "success"),
            ]}],
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(calls), 3)
        self.assertEqual(sleeps, [["30"]])

    def test_missing_run_fails_after_grace_period(self):
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": []}],
            poll_interval=30,
            missing_grace_seconds=60,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(calls), 2)
        self.assertTrue(all(t < 1060 for t in self.last_call_times), self.last_call_times)
        self.assertEqual(sleeps, [["30"], ["30"]])

    def test_in_progress_times_out(self):
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "in_progress")]}],
            [{"jobs": [self._job(1, "all-checks", "in_progress")]}],
            poll_interval=30,
            max_wait_seconds=60,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(calls), 4)
        self.assertTrue(all(t < 1060 for t in self.last_call_times), self.last_call_times)
        self.assertEqual(sleeps, [["30"], ["30"]])

    def test_slow_api_calls_do_not_start_at_or_after_deadline(self):
        # Simulated clock (start=1000, deadline=1060): each gh api call adds 20s
        # (runs + jobs = 40s), first sleep is capped to 20s reaching 1060, and no
        # second round of API calls is started at or after t=1060.
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "in_progress")]}],
            [{"jobs": [self._job(1, "all-checks", "in_progress")]}],
            poll_interval=30,
            max_wait_seconds=60,
            api_latency_seconds=20,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(calls), 2)
        self.assertEqual(self.last_call_times, [1000, 1020])
        self.assertEqual(sleeps, [["20"]])

    def test_slow_runs_call_aborts_before_jobs_call_after_deadline(self):
        # Simulated clock (start=1000, deadline=1060): runs lookup alone takes 65s,
        # so the script exits before starting the jobs API call and without sleeping.
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "in_progress")]}],
            [{"jobs": [self._job(1, "all-checks", "in_progress")]}],
            poll_interval=30,
            max_wait_seconds=60,
            api_latency_seconds=65,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(calls), 1)
        self.assertEqual(self.last_call_times, [1000])
        self.assertEqual(sleeps, [])

    def test_real_wall_clock_times_out_on_slow_api(self):
        # Uses real system date +%s (no simulated clock): a 1.1s runs API call
        # always crosses max_wait_seconds=1 and exits before the jobs call or any sleep.
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "in_progress")]}],
            [{"jobs": [self._job(1, "all-checks", "in_progress")]}],
            poll_interval=30,
            max_wait_seconds=1,
            simulate_clock=False,
            real_api_sleep_seconds=1.1,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(calls), 1)
        self.assertEqual(sleeps, [])

    def test_picks_latest_matching_branch_run(self):
        result, calls, sleeps = self.run_wait(
            [
                {
                    "workflow_runs": [
                        self._run(100, "completed", "failure", branch="datadog-api-spec/generated/421"),
                        self._run(200, "completed", "success", branch="datadog-api-spec/generated/421"),
                        self._run(300, "completed", "failure", branch="other-branch"),
                    ]
                }
            ],
            [{"jobs": [
                self._job(1, "all-checks", "completed", "success"),
                self._job(2, "pre-commit", "completed", "success"),
            ]}],
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(
            calls[1],
            ["api", "repos/DataDog/terraform-provider-datadog/actions/runs/200/jobs?per_page=100"],
        )
        self.assertEqual(sleeps, [])

    def test_zero_max_wait_makes_no_api_calls(self):
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "completed", "success")]}],
            [{"jobs": [
                self._job(1, "all-checks", "completed", "success"),
                self._job(2, "pre-commit", "completed", "success"),
            ]}],
            max_wait_seconds=0,
        )
        self.assertEqual(result.returncode, 1)
        self.assertEqual(calls, [])
        self.assertEqual(sleeps, [])

    def test_verified_repin_fast_path_passes_with_skipped_pre_commit(self):
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": [self._run(10, "completed", "success")]}],
            [{"jobs": [
                self._job(1, "all-checks", "completed", "success"),
                self._job(2, "pre-commit", "completed", "skipped"),
                self._repin_job(3),
            ]}],
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(calls), 2)
        self.assertEqual(sleeps, [])
        self.assertIn("verified Go client repin fast path", result.stdout)

    def test_skipped_pre_commit_without_verified_fast_path_marker_fails(self):
        cases = [
            ("missing repin job", None),
            ("failed repin job", self._repin_job(3, conclusion="failure")),
            ("skipped marker step", self._repin_job(3, marker_conclusion="skipped")),
            ("in-progress marker step", self._repin_job(3, marker_status="in_progress", marker_conclusion=None)),
            ("missing marker step", self._repin_job(3, marker_name=None)),
            ("wrong marker step name", self._repin_job(3, marker_name="Other step")),
        ]
        for label, repin_job in cases:
            with self.subTest(label=label):
                jobs = [
                    self._job(1, "all-checks", "completed", "success"),
                    self._job(2, "pre-commit", "completed", "skipped"),
                ]
                if repin_job is not None:
                    jobs.append(repin_job)
                result, calls, sleeps = self.run_wait(
                    [{"workflow_runs": [self._run(10, "completed", "success")]}],
                    [{"jobs": jobs}],
                )
                self.assertNotEqual(result.returncode, 0, f"{label} unexpectedly passed")
                self.assertEqual(len(calls), 2)
                self.assertEqual(sleeps, [])

    def test_fast_poll_window_transitions_to_steady_poll_interval(self):
        # Exercises real script defaults (FAST_POLL_INTERVAL=5, FAST_POLL_WINDOW_SECONDS=90)
        # across simulated clock ticks: 18 sleeps of 5s (t=1000..1090), then 30s at t=1090.
        in_progress_run = {"workflow_runs": [self._run(10, "in_progress")]}
        completed_run = {"workflow_runs": [self._run(10, "completed", "success")]}
        in_progress_jobs = {"jobs": [
            self._job(1, "all-checks", "in_progress"),
            self._job(2, "pre-commit", "in_progress"),
        ]}
        completed_jobs = {"jobs": [
            self._job(1, "all-checks", "completed", "success"),
            self._job(2, "pre-commit", "completed", "success"),
        ]}
        # 19 in-progress polls (18 fast sleeps + 1 steady sleep), then completed on 20th poll.
        result, calls, sleeps = self.run_wait(
            [in_progress_run] * 19 + [completed_run],
            [in_progress_jobs] * 19 + [completed_jobs],
            poll_interval=30,
            fast_poll_interval=None,
            fast_poll_window_seconds=None,
            max_wait_seconds=200,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(sleeps, [["5"]] * 18 + [["30"]])
        self.assertEqual(self.last_call_times[-1], 1120)

    def test_fast_poll_clamped_by_poll_interval_and_remaining_deadline(self):
        result, calls, sleeps = self.run_wait(
            [{"workflow_runs": []}],
            poll_interval=3,
            fast_poll_interval=5,
            fast_poll_window_seconds=30,
            missing_grace_seconds=8,
            max_wait_seconds=30,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(sleeps, [["3"], ["3"], ["2"]])

    def test_fast_path_marker_step_name_matches_workflow(self):
        marker = "Mark verified Go client repin fast path"
        workflow = Path(__file__).resolve().parents[1] / ".github" / "workflows" / "test.yml"
        self.assertIn(marker, workflow.read_text())
        self.assertIn(marker, SCRIPT.read_text())

    def test_api_error_fails(self):
        result, calls, sleeps = self.run_wait([{"workflow_runs": []}], fail_api=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(calls), 1)
        self.assertEqual(sleeps, [])


if __name__ == "__main__":
    unittest.main()
