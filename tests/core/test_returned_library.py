import importlib.util
import json
import os
import sys
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
LIBRARY_ROOT = os.path.join(ROOT, "skill-library")
MANIFEST_PATH = os.path.join(LIBRARY_ROOT, "library", "manifest.json")
COMMANDS_DIR = os.path.join(ROOT, "skills")


def load_manifest_module():
    path = os.path.join(LIBRARY_ROOT, "tools", "manifest.py")
    spec = importlib.util.spec_from_file_location("legion_returned_library_manifest", path)
    mod = importlib.util.module_from_spec(spec)
    previous = sys.dont_write_bytecode
    sys.dont_write_bytecode = True
    try:
        spec.loader.exec_module(mod)
    finally:
        sys.dont_write_bytecode = previous
    return mod


def read_bytes(path):
    with open(path, "rb") as f:
        return f.read()


def command_ids():
    ids = set()
    for name in os.listdir(COMMANDS_DIR):
        if os.path.isfile(os.path.join(COMMANDS_DIR, name, "SKILL.md")):
            ids.add(name)
    return ids


class ReturnedLibraryTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_manifest_module()
        cls.checked_in = read_bytes(MANIFEST_PATH)
        cls.parsed = json.loads(cls.checked_in.decode("utf-8"))

    def test_source_tree_is_present(self):
        for rel in ("package.json", os.path.join("tools", "manifest.py"), os.path.join("library", "manifest.json")):
            self.assertTrue(os.path.isfile(os.path.join(LIBRARY_ROOT, rel)), rel)
        self.assertTrue(os.path.isdir(COMMANDS_DIR))

    def test_checked_in_manifest_bytes_recompute(self):
        manifest, _warnings = self.module.build_manifest(LIBRARY_ROOT)
        data = self.module.render(manifest)
        self.assertEqual(self.checked_in, data)

    def test_checked_in_manifest_is_normalized(self):
        self.assertNotIn(b"\r", self.checked_in)
        self.assertTrue(self.checked_in.endswith(b"\n"))
        self.assertEqual(self.parsed["schema"], 1)
        self.assertEqual(self.parsed["package"]["kind"], "skill-library")

    def test_manifest_lists_skills_sorted_and_unique(self):
        ids = [s["id"] for s in self.parsed["skills"]]
        self.assertTrue(ids)
        self.assertEqual(ids, sorted(ids))
        self.assertEqual(len(ids), len(set(ids)))

    def test_every_entry_digest_follows_its_files(self):
        for entry in self.parsed["skills"]:
            self.assertEqual(entry["digest"], self.module.files_digest(entry["files"]), entry["id"])
            self.assertIn("SKILL.md", [f["path"] for f in entry["files"]], entry["id"])

    def test_skill_ids_are_disjoint_from_agent_command_entries(self):
        commands = command_ids()
        self.assertTrue(commands)
        ids = {s["id"] for s in self.parsed["skills"]}
        self.assertEqual(sorted(ids & commands), [])

    def test_recomputed_skill_ids_are_disjoint_from_agent_command_entries(self):
        errors = []
        entries, names = self.module.scan_library(LIBRARY_ROOT, errors, [])
        self.assertEqual(errors, [])
        recomputed = {e["id"] for e in entries}
        self.assertEqual(recomputed, {s["id"] for s in self.parsed["skills"]})
        self.assertEqual(sorted(set(names) & command_ids()), [])


if __name__ == "__main__":
    unittest.main()
