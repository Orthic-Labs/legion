import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "ci" / "core_tests.py"
sys.path.insert(0, str(SCRIPT.parent))
import core_tests

CASES = '''import unittest


class T(unittest.TestCase):
    def test_breaks(self):
        self.assertEqual(1, 2)

    def test_holds(self):
        self.assertEqual(1, 1)

    def test_sub(self):
        for k in ("a", "b"):
            with self.subTest(k=k):
                self.assertEqual(k, "a")
'''


class CoreTestsList(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        (self.root / "tests" / "core").mkdir(parents=True)
        (self.root / "tests" / "core" / "test_x.py").write_text(CASES)
        (self.root / "ci" / "expected-failures").mkdir(parents=True)

    def tearDown(self):
        self.tmp.cleanup()

    def listed(self, names, issue="Orthic-Labs/legion#168"):
        doc = {"tests": [{"name": n, "issue": issue} for n in names]}
        (self.root / "ci" / "expected-failures" / f"{sys.platform}.json").write_text(json.dumps(doc))

    def run_it(self):
        return subprocess.run([sys.executable, "-I", str(SCRIPT), str(self.root)], capture_output=True, text=True)

    BREAKS = "test_breaks (test_x.T.test_breaks)"
    SUB_B = "test_sub (test_x.T.test_sub) (k='b')"
    HOLDS = "test_holds (test_x.T.test_holds)"

    def test_no_list_fails_on_any_failure(self):
        r = self.run_it()
        self.assertEqual(r.returncode, 1, r.stderr)

    def test_every_failure_listed_passes(self):
        self.listed([self.BREAKS, self.SUB_B])
        r = self.run_it()
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("2 expected failure(s) of 2 listed", r.stdout)

    def test_a_failure_not_listed_fails(self):
        self.listed([self.BREAKS])
        r = self.run_it()
        self.assertEqual(r.returncode, 1)
        self.assertIn("not on the expected-failure list: " + self.SUB_B, r.stderr)

    def test_a_listed_test_that_passes_fails(self):
        self.listed([self.BREAKS, self.SUB_B, self.HOLDS])
        r = self.run_it()
        self.assertEqual(r.returncode, 1)
        self.assertIn("listed as an expected failure but passed", r.stderr)
        self.assertIn(self.HOLDS, r.stderr)

    def test_an_entry_without_an_issue_is_refused(self):
        self.listed([self.BREAKS, self.SUB_B], issue="")
        r = self.run_it()
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("entries without an issue", r.stderr)

    def test_the_windows_list_cites_its_issue_and_only_names(self):
        doc = json.loads((ROOT / "ci" / "expected-failures" / "win32.json").read_text(encoding="utf-8"))
        self.assertEqual(len(doc["tests"]), 17)
        self.assertTrue(all(t["issue"] == "Orthic-Labs/legion#168" for t in doc["tests"]))
        self.assertEqual(len({t["name"] for t in doc["tests"]}), 17)

    def test_verdict(self):
        self.assertEqual(core_tests.verdict(["a", "b"], ["a", "c"]), (["b"], ["c"]))


if __name__ == "__main__":
    unittest.main()
