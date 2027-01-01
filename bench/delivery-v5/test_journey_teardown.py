"""Deterministic teardown contract tests; native proof remains journey.py."""

import runpy
import subprocess
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import Mock


class Clock:
    def __init__(self):
        self.now = 0.0

    def monotonic(self):
        return self.now

    def sleep(self, seconds):
        self.now += seconds


class WindowsFixtureTeardown(unittest.TestCase):
    def setUp(self):
        self.ns = runpy.run_path(str(Path(__file__).with_name("journey.py")))
        self.wait = self.ns["wait_windows_fixture_exit"]
        self.clock = Clock()
        self.query = Mock()
        self.db = Mock()
        self.binary = Path("fixture-legion.exe")
        self.coordinator = Path("fixture-state")
        self.wait.__globals__.update(
            os=SimpleNamespace(name="nt"), time=self.clock,
            windows_supervisors=self.query, windows_db_released=self.db)

    def test_terminal_state_waits_for_owned_process_and_db_release(self):
        self.query.side_effect = [[{"pid": 7}], [], []]
        self.db.side_effect = [False, True]
        self.wait(self.binary, "run-id", self.coordinator)
        self.assertEqual(self.query.call_count, 3)
        self.assertEqual(self.db.call_count, 2)
        for call in self.query.call_args_list:
            self.assertEqual(call.args, (self.binary, "run-id", self.coordinator))
            self.assertEqual(call.kwargs["verbs"], ("watch", "supervise"))
            self.assertGreater(call.kwargs["timeout"], 0)
            self.assertLessEqual(call.kwargs["timeout"], 10)
        self.db.assert_called_with(self.coordinator / "delivery.db")
        self.assertLess(self.clock.now, 10)

    def test_live_process_cannot_pass_or_probe_db(self):
        self.query.return_value = [{"pid": 7}]
        with self.assertRaises(self.ns["JourneyError"]):
            self.wait(self.binary, "run-id", self.coordinator)
        self.db.assert_not_called()
        self.assertAlmostEqual(self.clock.now, 10)

    def test_retained_db_handle_cannot_pass(self):
        self.query.return_value = []
        self.db.return_value = False
        with self.assertRaises(self.ns["JourneyError"]):
            self.wait(self.binary, "run-id", self.coordinator)
        self.assertAlmostEqual(self.clock.now, 10)

    def test_identity_inspection_timeout_is_failure(self):
        self.query.side_effect = subprocess.TimeoutExpired("fixture-query", 10)
        with self.assertRaises(self.ns["JourneyError"]):
            self.wait(self.binary, "run-id", self.coordinator)
        self.db.assert_not_called()


if __name__ == "__main__":
    unittest.main()
