import shutil
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "tools" / "designer" / "engine" / "scripts"
MODULES = {
    "live/manual-edit-routes.mjs": ["createManualEditRoutes"],
    "lib/impeccable-paths.mjs": [],
    "context.mjs": ["loadContext", "resolveContextDir", "resolveProjectRoot"],
    "live-commit-manual-edits.mjs": ["commitManualEdits"],
}
LOADER = """
const [file, ...names] = process.argv.slice(1);
const mod = await import(file);
const missing = names.filter((n) => typeof mod[n] !== "function");
if (missing.length) { console.error("missing exports: " + missing.join(", ")); process.exit(1); }
"""


class DesignerImportTests(unittest.TestCase):
    def setUp(self):
        self.node = shutil.which("node")
        self.assertIsNotNone(self.node, "node is required to load the designer engine modules")

    def test_modules_load(self):
        for rel, names in MODULES.items():
            with self.subTest(module=rel):
                path = SCRIPTS / rel
                self.assertTrue(path.is_file(), f"{rel} is missing")
                run = subprocess.run(
                    [self.node, "--input-type=module", "-e", LOADER, path.as_uri(), *names],
                    capture_output=True, text=True, timeout=60, cwd=ROOT,
                )
                self.assertEqual(run.returncode, 0, run.stderr)

    def test_context_has_no_update_check(self):
        text = (SCRIPTS / "context.mjs").read_text(encoding="utf-8")
        for token in ("UPDATE_HOST", "UPDATE_AVAILABLE", "fetch(", "update-check.json"):
            with self.subTest(token=token):
                self.assertNotIn(token, text)


if __name__ == "__main__":
    unittest.main()
