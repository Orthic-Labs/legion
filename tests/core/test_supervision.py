import json
import os
import pathlib
import subprocess
import sys
import tempfile
import time
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[2]
TASK = ROOT / "bin" / "lg-task"
HOOK = ROOT / "core" / "hooks" / "run.py"


class SupervisionIntegrationTests(unittest.TestCase):
    """Exercise supervision through real CLI processes in isolated projects."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.project = pathlib.Path(self.tmp.name) / "project"
        self.home = pathlib.Path(self.tmp.name) / "home"
        self.project.mkdir()
        self.home.mkdir()
        subprocess.run(["git", "init", "-q"], cwd=self.project, check=True,
                       capture_output=True)
        self.env = dict(os.environ)
        for key in ("CLAUDE_PROJECT_DIR", "CLAUDE_PLUGIN_ROOT", "LEGION_PROJECT_DIR", "GIT_DIR", "GIT_WORK_TREE"):
            self.env.pop(key, None)
        self.env.update({"HOME": str(self.home), "USERPROFILE": str(self.home),
                         "LEGION_HOME": str(self.home / "legion"),
                         "PYTHONNOUSERSITE": "1"})
        self.worker = self._script("worker.py", """
import pathlib, sys, time
mode, artifact = sys.argv[1], pathlib.Path(sys.argv[2])
if mode == 'slow': time.sleep(1.0)
if mode == 'missing': sys.exit(0)
artifact.write_text('ok', encoding='utf-8')
""")
        self.reject = self._script("reject.py", """
import pathlib, sys
pathlib.Path(sys.argv[1]).write_text('rejected', encoding='utf-8')
""")
        self.verify = self._script("verify.py", """
import pathlib, sys
sys.exit(0 if pathlib.Path(sys.argv[1]).read_text(encoding='utf-8') == 'ok' else 1)
""")

    def tearDown(self):
        self.tmp.cleanup()

    def _script(self, name, source):
        path = self.project / name
        path.write_text(source, encoding="utf-8")
        return str(path)

    def run_task(self, *args, input_text=None):
        return subprocess.run([sys.executable, "-I", str(TASK), *map(str, args)],
                              cwd=self.project, env=self.env, input=input_text,
                              capture_output=True, text=True)

    def create(self, title="supervised", count=2):
        args = ["new", "--supervised", title]
        for i in range(count):
            args += ["--accept", "criterion-%d" % (i + 1)]
        made = self.run_task(*args)
        self.assertEqual(made.returncode, 0, made.stderr)
        shown = self.run_task("show", "--json")
        self.assertEqual(shown.returncode, 0, shown.stderr)
        return json.loads(shown.stdout)["id"]

    def command(self, mode, artifact):
        return [sys.executable, "-I", self.worker, mode, str(artifact)]

    def plan(self, task, jobs, deadline=None, slots=2):
        path = self.project / "plan.json"
        path.write_text(json.dumps({"task": task,
                                    "deadline": deadline or time.time() + 10,
                                    "slots": slots, "interval": 0.25,
                                    "jobs": jobs}), encoding="utf-8")
        return path

    def supervise(self, plan):
        result = self.run_task("supervise", plan)
        self.assertTrue(result.stdout.strip(), result.stderr)
        return result, json.loads(result.stdout)

    def job(self, ident, worker, artifact, verifier=None, timeout=1.5):
        return {"id": ident, "timeout": timeout,
                "workers": [self.command(worker, artifact)], "artifact": str(artifact),
                "verify": [sys.executable, "-I", self.verify, str(artifact)] if verifier is None else verifier}

    def test_supervision_passes_two_jobs_and_reports_started_checkpoint_passed(self):
        task = self.create()
        a, b = "a.txt", "b.txt"
        plan = self.plan(task, [self.job("ac1", "ok", a), self.job("ac2", "ok", b)])
        result, body = self.supervise(plan)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(body["state"], "passed")
        self.assertTrue({e.get("event") for e in body["events"]} >= {"started", "passed"})
        self.assertTrue((self.project / a).exists() and (self.project / b).exists())

    def test_vacancy_refill_runs_while_slowest_worker_is_active(self):
        slow, fast, third = (n for n in ("slow.txt", "fast.txt", "third.txt"))
        task = self.create(count=3)
        plan = self.plan(task, [self.job("ac1", "slow", slow, timeout=2),
                                self.job("ac2", "ok", fast), self.job("ac3", "ok", third)], slots=2)
        result, body = self.supervise(plan)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(body["state"], "passed")
        order = [(e["event"], e.get("id")) for e in body["events"]]
        self.assertLess(order.index(("passed", "ac2")), order.index(("started", "ac3")))
        self.assertLess(order.index(("started", "ac3")), order.index(("passed", "ac1")))
        self.assertIn(("checkpoint", None), order)

    def test_timeout_missing_output_and_rejected_verifier_reassign(self):
        task = self.create(count=3)
        artifact, missing, rejected = "retry.txt", "missing.txt", "rejected.txt"
        fallback = self.command("ok", artifact)
        jobs = [{"id": "ac1", "timeout": .7,
                 "workers": [self.command("slow", artifact), fallback],
                 "artifact": artifact, "verify": [sys.executable, "-I", self.verify, artifact]},
                {"id": "ac2", "timeout": 1.5,
                 "workers": [self.command("missing", missing), self.command("ok", missing)],
                 "artifact": missing, "verify": [sys.executable, "-I", self.verify, missing]},
                {"id": "ac3", "timeout": 1.5,
                 "workers": [[sys.executable, "-I", self.reject, rejected], self.command("ok", rejected)],
                 "artifact": rejected, "verify": [sys.executable, "-I", self.verify, rejected]}]
        result, body = self.supervise(self.plan(task, jobs, slots=3))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(body["state"], "passed")
        events = body["events"]
        self.assertEqual({e["id"]: e["reason"] for e in events if e["event"] == "reassigned"},
                         {"ac1": "timeout", "ac2": "missing or unchanged evidence",
                          "ac3": "verification failed (exit 1)"})
        self.assertEqual(sorted(e["id"] for e in events if e.get("attempt") == 2 and e["event"] == "passed"),
                         ["ac1", "ac2", "ac3"])

    def test_deadline_expires_without_restart(self):
        task = self.create(count=1)
        artifact = "late.txt"
        plan = self.plan(task, [self.job("ac1", "slow", artifact, timeout=2)],
                         deadline=time.time() + .7, slots=1)
        result, body = self.supervise(plan)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(body["state"], "expired")
        self.assertIn("started", [e["event"] for e in body["events"]])
        self.assertFalse((self.project / artifact).exists())
        self.assertIn("restart refused", self.run_task("supervise", plan).stderr)
        self.assertFalse(any(e.get("event") == "reassigned" for e in body["events"]))

    def test_pause_stops_without_restart(self):
        task = self.create(count=1)
        artifact = "pause.txt"
        plan = self.plan(task, [self.job("ac1", "slow", artifact, timeout=2)])
        process = subprocess.Popen([sys.executable, "-I", str(TASK), "supervise", str(plan)],
                                   cwd=self.project, env=self.env, stdout=subprocess.PIPE,
                                   stderr=subprocess.PIPE, text=True)
        self.addCleanup(process.kill)
        self.assertIn('"checkpoint"', process.stderr.readline())
        paused = self.run_task("supervision", "--pause")
        self.assertEqual(paused.returncode, 1, paused.stderr)
        process.communicate(timeout=5)
        status = self.run_task("supervision")
        body = json.loads(status.stdout)
        self.assertEqual(body["state"], "paused")
        self.assertFalse((self.project / artifact).exists())
        self.assertIn("restart refused", self.run_task("supervise", plan).stderr)
        self.assertFalse(any(e.get("event") == "reassigned" for e in body["events"]))

    def hook(self, payload, event="stop"):
        return subprocess.run([sys.executable, "-I", str(HOOK), "codex", event],
                              cwd=self.project, env=self.env, input=json.dumps(payload),
                              capture_output=True, text=True)

    def test_codex_stop_requires_receipt_and_rejects_artifact_drift(self):
        task = self.create(count=1)
        artifact = "hook.txt"
        plan = self.plan(task, [self.job("ac1", "ok", artifact)])
        missing = self.hook({"cwd": str(self.project), "session_id": "s1",
                             "last_assistant_message": "Done."})
        self.assertEqual(json.loads(missing.stdout)["decision"], "block")
        self.assertIn("supervision pending", missing.stdout)
        reentry = self.hook({"cwd": str(self.project), "session_id": "s1",
                             "last_assistant_message": "Done.", "stop_hook_active": True})
        self.assertIn("systemMessage", json.loads(reentry.stdout))
        result, body = self.supervise(plan)
        self.assertEqual(body["state"], "passed", result.stderr)
        good = self.hook({"cwd": str(self.project), "session_id": "s1", "last_assistant_message": "Done."})
        self.assertNotIn("decision", json.loads(good.stdout))
        (self.project / artifact).write_text("drift", encoding="utf-8")
        drift = self.hook({"cwd": str(self.project), "session_id": "s1",
                           "last_assistant_message": "Done."})
        self.assertEqual(json.loads(drift.stdout)["decision"], "block")
        self.assertIn("supervision stale", drift.stdout)

    def test_dispatch_without_registration_blocks_but_guide_is_exempt(self):
        payload = {"cwd": str(self.project), "session_id": "s1"}
        for prompt, expected in (("/legion:dispatch work", True), ("/dispatch guide", False),
                                 ("/legion:build --parallel", True), ("/build inline", False)):
            self.hook(dict(payload, prompt=prompt), "prompt")
            output = self.hook(dict(payload, last_assistant_message="Done."))
            self.assertEqual("No matching run" in output.stdout, expected, output.stdout)

    def test_second_dispatch_cannot_reuse_passing_run(self):
        payload = {"cwd": str(self.project), "session_id": "s1"}
        self.hook(dict(payload, prompt="/dispatch work"), "prompt")
        tid = self.create(count=1)
        _, record = self.supervise(self.plan(tid, [self.job("ac1", "ok", "work.txt")]))
        self.assertEqual(record["state"], "passed")
        self.assertNotIn("No matching run", self.hook(dict(payload, last_assistant_message="Done.")).stdout)
        self.hook(dict(payload, prompt="/dispatch more"), "prompt")
        again = self.hook(dict(payload, last_assistant_message="Done."))
        self.assertEqual(json.loads(again.stdout)["decision"], "block")
        self.assertIn("No matching run", again.stdout)

    def test_dispatch_cannot_drop_supervision_flag(self):
        payload = {"cwd": str(self.project), "session_id": "s1"}
        self.hook(dict(payload, prompt="/legion:build parallel"), "prompt")
        made = self.run_task("new", "work", "--accept", "result")
        self.assertEqual(made.returncode, 0, made.stderr)
        status = self.run_task("supervision")
        self.assertEqual(json.loads(status.stdout)["state"], "pending")

    def test_missing_criterion_does_not_start_workers(self):
        tid = self.create(count=2)
        path = self.plan(tid, [self.job("ac1", "ok", "first.txt")])
        self.assertIn("every acceptance criterion", self.run_task("supervise", path).stderr)
        self.assertFalse((self.project / "first.txt").exists())

    def test_lifecycle_refuses_unproven_verification(self):
        tid = self.create(count=1)
        status = subprocess.run([sys.executable, "-I", str(ROOT / "bin/lg-verify"), "--status",
                                 "--for", "commit", "--json"], cwd=self.project, env=self.env,
                                capture_output=True, text=True)
        self.assertEqual(status.returncode, 4, status.stderr)
        self.assertIn("supervision", json.loads(status.stdout)["invalid"])
        code = """
import sys
sys.path.insert(0, sys.argv[1])
import lifecycle
with lifecycle.open_store() as st:
    lifecycle.transition(sys.argv[2], "verifying", store=st)
    lifecycle.transition(sys.argv[2], "verified", store=st)
"""
        result = subprocess.run([sys.executable, "-I", "-c", code, str(ROOT / "core/lib"), tid],
                                cwd=self.project, env=self.env, capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("supervision pending prevents completion", result.stderr)
        self.assertEqual(json.loads(self.run_task("show", "--json").stdout)["state"], "verifying")


if __name__ == "__main__":
    unittest.main()
