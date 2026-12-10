#!/usr/bin/env python3
"""lg-evidence tests (orthic V5 E06): the evidence block comes from the gate's JSON, or nothing is written.

    python3 -I -m unittest discover -s tests/core -p test_lg_evidence.py

Each test writes a gate result in the shape `gate ci --json` prints, a stand-in gate binary and a throwaway
git repository, then runs the real script. No network, no build, no gate.
"""
import copy
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "board" / "lg_evidence.py"
sys.path.insert(0, str(SCRIPT.parent))
import lg_evidence  # noqa: E402

GIT_ENV = dict(GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@t", GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@t")
STARTED = 1796907890.0  # 10 Dec 2026 13:04:50 UTC, 18:34 IST


class LgEvidenceTests(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="lg-evidence-"))
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.repo = self.tmp / "repo"
        self.repo.mkdir()
        env = {**os.environ, **GIT_ENV}
        for args in (["init", "-q"], ["commit", "-q", "--allow-empty", "-m", "a"]):
            subprocess.run(["git", *args], cwd=self.repo, env=env, check=True, capture_output=True)
        self.sha = subprocess.run(["git", "rev-parse", "HEAD"], cwd=self.repo, capture_output=True, text=True,
                                  check=True).stdout.strip()
        self.gate = self.tmp / "gate"
        self.gate.write_bytes(b"gate binary bytes")
        self.digest = hashlib.sha256(b"gate binary bytes").hexdigest()
        self.data = {
            "commit": self.sha, "final": "pass", "status": "pass", "to": "build", "steps_from": "commit: gate.json",
            "class_a": {"status": "pass", "seconds": 72.2, "counts": {"cached": 1, "failed": 0, "ran": 1, "total": 2},
                        "checks": [{"id": "python-lint", "status": "pass", "seconds": 0.1, "why": "changed: ."},
                                   {"id": "audit-engine", "status": "cached"}]},
            "results": [{"id": "job-1", "outcome": "pass", "started": STARTED, "ended": STARTED + 9.4,
                         "steps": [{"cmd": "cargo build --workspace --locked --release", "status": "pass",
                                    "cache": {"compiled": 2, "reused": 426}}]}],
        }

    def run_cli(self, data, *extra, commit=None):
        path = self.tmp / "run.json"
        path.write_text(json.dumps(data))
        return subprocess.run([sys.executable, "-I", str(SCRIPT), "--gate-json", str(path), "--commit",
                               commit or self.sha, "--gate", str(self.gate), "--gate-source", "fcf5783",
                               "--task", "37(c)", "--repo", str(self.repo), *extra],
                              capture_output=True, text=True)

    def refused(self, r, text):
        self.assertEqual(r.returncode, 2, r.stdout + r.stderr)
        self.assertEqual(r.stdout, "")
        self.assertIn("lg-evidence: refused: " + text, r.stderr)

    def test_a_passing_run_names_the_commit_the_gate_digest_every_check_and_step(self):
        r = self.run_cli(self.data, "--ci-run", "48519060333", "--ci-conclusion", "success")
        self.assertEqual(r.returncode, 0, r.stderr)
        out = r.stdout
        self.assertIn("Gate result: pass.", out)
        self.assertIn("**Source commit:** `%s`" % self.sha, out)
        self.assertIn("binary SHA-256 `%s`, built from `fcf5783`" % self.digest, out)
        self.assertIn("- `python-lint`: pass (0.1 s, changed: .)", out)
        self.assertIn("- `audit-engine`: cached", out)
        self.assertIn("**Job `job-1`:** pass, 10 Dec 18:34 IST (13:04 UTC) to 10 Dec 18:34 IST (13:04 UTC), 9.4 s, "
                      "2 crates compiled.", out)
        self.assertIn("- pass: `cargo build --workspace --locked --release` (compiled 2, reused 426)", out)
        self.assertIn("**CI:** run 48519060333, success.", out)
        self.assertIn("**Skipped or not run:** `audit-engine` cached", out)
        self.assertIn("**Unresolved:** nothing.", out)

    def test_times_are_ist_with_utc_in_brackets(self):
        self.assertEqual(lg_evidence.stamp(STARTED), "10 Dec 18:34 IST (13:04 UTC)")

    def test_a_run_on_another_commit_is_refused(self):
        other = copy.deepcopy(self.data)
        other["commit"] = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
        self.refused(self.run_cli(other), "`4b825dc642cb6eb9a060e54bf8d69288fbee4904` is not a commit")

    def test_the_submitted_commit_must_be_the_one_the_gate_ran(self):
        env = {**os.environ, **GIT_ENV}
        subprocess.run(["git", "commit", "-q", "--allow-empty", "-m", "b"], cwd=self.repo, env=env, check=True)
        self.refused(self.run_cli(self.data, commit="HEAD"), "the gate ran %s, not the submitted commit" % self.sha)

    def test_each_missing_field_is_refused(self):
        for path in ("commit", "final", "to", "class_a.status", "class_a.counts", "class_a.counts.cached",
                     "class_a.checks", "results"):
            with self.subTest(field=path):
                data = copy.deepcopy(self.data)
                cur = data
                keys = path.split(".")
                for k in keys[:-1]:
                    cur = cur[k]
                del cur[keys[-1]]
                self.refused(self.run_cli(data), "the gate's output has no `%s`" % path)

    def test_a_job_or_step_with_a_missing_field_is_refused(self):
        data = copy.deepcopy(self.data)
        del data["results"][0]["ended"]
        self.refused(self.run_cli(data), "a gate job has no `ended`")
        data = copy.deepcopy(self.data)
        del data["results"][0]["steps"][0]["status"]
        self.refused(self.run_cli(data), "a step of job job-1 has no `status`")

    def test_a_failed_run_is_refused_unless_reported_as_a_failure(self):
        data = copy.deepcopy(self.data)
        data["final"] = "fail"
        self.refused(self.run_cli(data), "the gate's final is fail, not pass")
        r = self.run_cli(data, "--failed")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("Gate result: FAILED.", r.stdout)
        self.refused(self.run_cli(self.data, "--failed"), "--failed was given but the gate's final is pass")

    def test_an_unreadable_gate_binary_is_refused(self):
        self.gate.unlink()
        self.refused(self.run_cli(self.data), "the gate binary %s cannot be read" % self.gate)

    def test_a_run_to_check_lists_the_stages_not_run_and_a_missing_ci_run_as_unresolved(self):
        data = copy.deepcopy(self.data)
        data["to"], data["results"] = "check", []
        r = self.run_cli(data)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("stage `b` not run (the run stopped at `check`); stage `build` not run", r.stdout)
        self.assertIn("**Unresolved:** no CI run is named.", r.stdout)


if __name__ == "__main__":
    unittest.main()
