import pathlib
import sys
import tempfile
import time
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "core/lib"))
from owned_worker import run


class OwnedWorkerTests(unittest.TestCase):
    def command(self, code):
        return [sys.executable, "-I", "-c", code]

    def test_exit_code_and_devnull(self):
        code = run(self.command("raise SystemExit(7)"), pathlib.Path.cwd(),
                   time.monotonic() + 5, lambda: False)
        self.assertEqual(code, 7)

    def test_timeout_kills_grandchild(self):
        with tempfile.TemporaryDirectory() as folder:
            marker = pathlib.Path(folder) / "late"
            child = "import pathlib,time; time.sleep(.4); pathlib.Path(%r).write_text('late')" % str(marker)
            parent = "import subprocess,sys,time; subprocess.Popen([sys.executable,'-I','-c',%r]); time.sleep(30)" % child
            with self.assertRaises(TimeoutError):
                run(self.command(parent), folder, time.monotonic() + .15, lambda: False)
            time.sleep(.55)
            self.assertFalse(marker.exists())

    def test_cancel_kills_tree(self):
        with tempfile.TemporaryDirectory() as folder:
            marker = pathlib.Path(folder) / "late"
            child = "import pathlib,time; time.sleep(.3); pathlib.Path(%r).write_text('late')" % str(marker)
            parent = "import subprocess,sys,time; subprocess.Popen([sys.executable,'-I','-c',%r]); time.sleep(30)" % child
            started = time.monotonic()
            with self.assertRaises(InterruptedError):
                run(self.command(parent), folder, started + 5, lambda: time.monotonic() - started > .1)
            time.sleep(.45)
            self.assertFalse(marker.exists())

    def test_parent_exit_still_kills_grandchild(self):
        with tempfile.TemporaryDirectory() as folder:
            marker = pathlib.Path(folder) / "late"
            child = "import pathlib,time; time.sleep(.3); pathlib.Path(%r).write_text('late')" % str(marker)
            parent = "import subprocess,sys; subprocess.Popen([sys.executable,'-I','-c',%r])" % child
            self.assertEqual(run(self.command(parent), folder, time.monotonic() + 5, lambda: False), 0)
            time.sleep(.45)
            self.assertFalse(marker.exists())


if __name__ == "__main__":
    unittest.main()
