import contextlib
import importlib.util
import io
import json
import os
import shutil
import tempfile
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
FIXTURES = os.path.join(ROOT, "contracts", "fixtures", "skills")


def load_manifest_module():
    path = os.path.join(ROOT, "tools", "library", "manifest.py")
    spec = importlib.util.spec_from_file_location("legion_library_manifest_test", path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


M = load_manifest_module()


def skill_text(name="example-skill", domain="engineering", tier="always", extra_meta="", extra_top="", body="Do the work.\n",
               description="Use when a change needs a plan before any edit.", effects="[source-read]",
               host="[lg-verify]", phone="false"):
    return (
        "---\n"
        "name: %s\n"
        "description: %s\n"
        "%s"
        "metadata:\n"
        "  legion:\n"
        "    domain: %s\n"
        "    tier: %s\n"
        "    version: 1.0.1\n"
        "    effects: %s\n"
        "    host_requirements: %s\n"
        "    phone_capable: %s\n"
        "%s"
        "---\n"
        "%s"
    ) % (name, description, extra_top, domain, tier, effects, host, phone, extra_meta, body)


def command_text(name, extra_meta="", tier="always", extra_top="", body="Run the role.\n"):
    return (
        "---\n"
        "name: %s\n"
        "description: Runs the role.\n"
        "%s"
        "metadata:\n"
        "  legion:\n"
        "    domain: core\n"
        "    tier: %s\n"
        "%s"
        "---\n"
        "%s"
    ) % (name, extra_top, tier, extra_meta, body)


class Tree:
    def __init__(self):
        self.root = tempfile.mkdtemp(prefix="legion-lib-")
        os.makedirs(os.path.join(self.root, "release"))
        self.write("release/version.json", json.dumps({"schemaVersion": 1, "kind": "legion-release-version", "version": "1.0.1"}))

    def write(self, rel, text, binary=False):
        path = os.path.join(self.root, *rel.split("/"))
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as f:
            f.write(text if binary else text.encode("utf-8"))
        return path

    def skill(self, domain, name, **kw):
        self.write("library/%s/%s/SKILL.md" % (domain, name), skill_text(name=name, domain=domain, **kw))

    def build(self):
        return M.build_manifest(self.root)

    def errors(self):
        try:
            self.build()
        except M.ManifestError as exc:
            return exc.errors
        return []

    def cleanup(self):
        shutil.rmtree(self.root, ignore_errors=True)


class LibraryTest(unittest.TestCase):
    def setUp(self):
        self.tree = Tree()
        self.addCleanup(self.tree.cleanup)

    def has(self, rule, fragment=""):
        return any(e.startswith(rule) and fragment in e for e in self.tree.errors())

    def test_fixture_skill_entry_matches_the_contract_fixture(self):
        with open(os.path.join(FIXTURES, "valid-skill.md"), "rb") as f:
            self.tree.write("library/engineering/example-skill/SKILL.md", f.read(), binary=True)
        manifest, _warnings = self.tree.build()
        with open(os.path.join(FIXTURES, "library-manifest.json"), encoding="utf-8") as f:
            expected = json.load(f)
        self.assertEqual(manifest["skills"], expected["skills"])
        self.assertEqual(manifest["package"], expected["package"])
        self.assertEqual(manifest["compat"], expected["compat"])
        self.assertEqual(manifest["schema"], 1)

    def test_digest_follows_the_formula(self):
        files = [{"path": "b", "sha256": "2"}, {"path": "a", "sha256": "1"}]
        self.assertEqual(M.files_digest(files), M.sha_hex(b"a\x001\nb\x002\n"))

    def test_digest_sorts_paths_bytewise(self):
        files = [{"path": "a/z.md", "sha256": "1"}, {"path": "a.md", "sha256": "2"}, {"path": "B.md", "sha256": "3"}]
        text = "B.md\x003\na.md\x002\na/z.md\x001\n"
        self.assertEqual(M.files_digest(files), M.sha_hex(text.encode("utf-8")))

    def test_output_is_deterministic_and_sorted(self):
        self.tree.skill("writing", "zeta")
        self.tree.skill("engineering", "alpha")
        self.tree.skill("design", "mid")
        first = M.render(self.tree.build()[0])
        second = M.render(self.tree.build()[0])
        self.assertEqual(first, second)
        ids = [s["id"] for s in json.loads(first.decode("utf-8"))["skills"]]
        self.assertEqual(ids, ["alpha", "mid", "zeta"])
        self.assertTrue(first.endswith(b"\n"))
        self.assertNotIn(b"\r", first)

    def test_files_list_every_file_sorted_with_forward_slashes(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("library/engineering/alpha/references/deep.md", "deep\n")
        self.tree.write("library/engineering/alpha/assets/template.py", "x = 1\n")
        manifest, _w = self.tree.build()
        paths = [f["path"] for f in manifest["skills"][0]["files"]]
        self.assertEqual(paths, ["SKILL.md", "assets/template.py", "references/deep.md"])
        entry = manifest["skills"][0]
        self.assertEqual(entry["digest"], M.files_digest(entry["files"]))
        self.assertEqual(entry["path"], "library/engineering/alpha")

    def test_crlf_files_hash_like_lf_files(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("library/engineering/alpha/references/note.md", "one\ntwo\n")
        lf = self.tree.build()[0]["skills"][0]["files"]
        self.tree.write("library/engineering/alpha/references/note.md", "one\r\ntwo\r\n")
        crlf = self.tree.build()[0]["skills"][0]["files"]
        self.assertEqual(lf, crlf)

    def test_binary_assets_are_hashed_raw(self):
        self.tree.skill("engineering", "alpha")
        data = b"\x89PNG\r\n\x1a\n\x00\x00\r\n"
        self.tree.write("library/engineering/alpha/assets/logo.png", data, binary=True)
        files = self.tree.build()[0]["skills"][0]["files"]
        png = [f for f in files if f["path"] == "assets/logo.png"][0]
        self.assertEqual(png["sha256"], M.sha_hex(data))
        self.assertEqual(png["size"], len(data))

    def test_junk_files_are_skipped(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("library/engineering/alpha/.DS_Store", "x")
        self.tree.write("library/engineering/alpha/__pycache__/a.pyc", "x")
        paths = [f["path"] for f in self.tree.build()[0]["skills"][0]["files"]]
        self.assertEqual(paths, ["SKILL.md"])

    def test_entry_copies_frontmatter_values(self):
        self.tree.skill(
            "engineering", "alpha", tier="paths",
            extra_top="paths: [\"**/*.swift\"]\ndisable-model-invocation: true\n",
            extra_meta="    triggers: [a, b]\n    roles: [alchemist]\n",
        )
        entry = self.tree.build()[0]["skills"][0]
        self.assertEqual(entry["paths"], ["**/*.swift"])
        self.assertEqual(entry["triggers"], ["a", "b"])
        self.assertEqual(entry["roles"], ["alchemist"])
        self.assertTrue(entry["disable_model_invocation"])
        self.assertEqual(entry["version"], "1.0.1")
        self.assertEqual(entry["tier"], "paths")

    def test_package_version_follows_release_version(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("release/version.json", json.dumps({"version": "1.2.3"}))
        self.assertEqual(self.tree.build()[0]["package"]["version"], "1.2.3")
        self.assertIsNone(self.tree.build()[0]["package"]["source_commit"])

    def test_phone_capable_requires_no_process_exec_and_no_host_requirement(self):
        self.tree.skill("writing", "ok", phone="true", effects="[source-read]", host="[]")
        self.assertEqual(self.tree.errors(), [])
        self.tree.skill("writing", "ok", phone="true", effects="[source-read, process-exec]", host="[]")
        self.assertTrue(self.has("C02-R14"))
        self.tree.skill("writing", "ok", phone="true", effects="[source-read]", host="[lg-verify]")
        self.assertTrue(self.has("C02-R14"))
        self.tree.skill("writing", "ok", phone="false", effects="[source-read, process-exec]", host="[lg-verify]")
        self.assertEqual(self.tree.errors(), [])

    def test_phone_capable_entries_are_taken_from_the_manifest(self):
        self.tree.skill("writing", "phone", phone="true", host="[]")
        self.tree.skill("engineering", "desk", phone="false")
        manifest, _w = self.tree.build()
        self.assertEqual([s["id"] for s in manifest["skills"] if s["phone_capable"]], ["phone"])

    def test_library_keys_are_required(self):
        text = skill_text(name="alpha").replace("    version: 1.0.1\n", "")
        self.tree.write("library/engineering/alpha/SKILL.md", text)
        self.assertTrue(self.has("C02-R12", "version"))
        text = skill_text(name="alpha").replace("    phone_capable: false\n", "")
        self.tree.write("library/engineering/alpha/SKILL.md", text)
        self.assertTrue(self.has("C02-R12", "phone_capable"))

    def test_version_and_list_formats_are_checked(self):
        text = skill_text(name="alpha").replace("version: 1.0.1", "version: 1.0")
        self.tree.write("library/engineering/alpha/SKILL.md", text)
        self.assertTrue(self.has("C02-R12", "MAJOR.MINOR.PATCH"))
        self.tree.skill("engineering", "alpha", effects="[Source_Read]")
        self.assertTrue(self.has("C02-R12", "lowercase hyphenated"))

    def test_executable_files_outside_assets_are_refused(self):
        self.tree.skill("engineering", "alpha")
        for rel in ("scripts/run.py", "run.sh", "tool.mjs", "x.ps1", "x.cmd", "a.ts", "a.js", "a.cjs"):
            path = "library/engineering/alpha/" + rel
            self.tree.write(path, "x\n")
            self.assertTrue(self.has("C02-R15", rel), rel)
            os.remove(os.path.join(self.tree.root, *path.split("/")))
        self.assertEqual(self.tree.errors(), [])

    def test_executable_files_under_assets_are_allowed(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("library/engineering/alpha/assets/render.js", "x\n")
        self.tree.write("library/engineering/alpha/references/assets/deep.py", "x\n")
        self.assertEqual(self.tree.errors(), [])

    def test_executable_in_shared_is_refused(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("library/_shared/helper.py", "x\n")
        self.assertTrue(self.has("C02-R15", "_shared"))
        os.remove(os.path.join(self.tree.root, "library", "_shared", "helper.py"))
        self.tree.write("library/_shared/notes.md", "ok\n")
        self.assertEqual(self.tree.errors(), [])

    def test_symbolic_links_are_refused(self):
        self.tree.skill("engineering", "alpha")
        link = os.path.join(self.tree.root, "library", "engineering", "alpha", "link.md")
        try:
            os.symlink(os.path.join(self.tree.root, "release", "version.json"), link)
        except (OSError, NotImplementedError, AttributeError):
            self.skipTest("symlinks are not available")
        self.assertTrue(self.has("C02-R15", "symbolic link"))

    def test_top_level_keys_outside_the_nine_are_refused(self):
        self.tree.skill("engineering", "alpha", extra_top="kind: capability\n")
        self.assertTrue(self.has("C02-R03", "kind"))

    def test_unknown_metadata_key_is_refused(self):
        self.tree.skill("engineering", "alpha", extra_meta="    provenance: imported\n")
        self.assertTrue(self.has("C02-R04", "provenance"))

    def test_name_must_equal_folder(self):
        self.tree.write("library/engineering/alpha/SKILL.md", skill_text(name="beta"))
        self.assertTrue(self.has("C02-R01"))

    def test_names_are_unique_across_domains_and_commands(self):
        self.tree.skill("engineering", "alpha")
        self.tree.skill("design", "alpha")
        self.assertTrue(self.has("C02-R01", "also used"))

    def test_library_name_cannot_repeat_a_command_name(self):
        self.tree.skill("engineering", "oracle")
        self.tree.write("skills/oracle/SKILL.md", command_text("oracle"))
        self.assertTrue(self.has("C02-R01", "also used"))

    def test_domain_must_match_the_folder(self):
        self.tree.write("library/engineering/alpha/SKILL.md", skill_text(name="alpha", domain="design"))
        self.assertTrue(self.has("C02-R10", "domain"))

    def test_unknown_domain_folder_is_refused(self):
        self.tree.write("library/misc/alpha/SKILL.md", skill_text(name="alpha"))
        self.assertTrue(self.has("C02-R10", "misc"))

    def test_description_limits_by_tier(self):
        long = "x" * 201
        self.tree.skill("engineering", "alpha", description=long)
        self.assertTrue(self.has("C02-R05"))
        self.tree.skill("engineering", "alpha", description="x" * 200)
        self.assertEqual(self.tree.errors(), [])
        self.tree.skill("engineering", "alpha", tier="domain", description="x" * 141)
        self.assertTrue(self.has("C02-R05"))
        self.tree.skill("engineering", "alpha", tier="domain", description="x" * 140)
        self.assertEqual(self.tree.errors(), [])

    def test_body_limit_is_three_kilobytes(self):
        self.tree.skill("engineering", "alpha", body="a" * 3072)
        self.assertEqual(self.tree.errors(), [])
        self.tree.skill("engineering", "alpha", body="a" * 3073)
        self.assertTrue(self.has("C02-R06"))

    def test_paths_tier_needs_paths(self):
        self.tree.skill("engineering", "alpha", tier="paths")
        self.assertTrue(self.has("C02-R08"))
        self.tree.skill("engineering", "alpha", tier="paths", extra_top="paths: [\"/abs/*.swift\"]\n")
        self.assertTrue(self.has("C02-R08", "leading slash"))

    def test_user_only_needs_disable_model_invocation(self):
        self.tree.skill("core", "alpha", tier="user-only")
        self.assertTrue(self.has("C02-R09"))
        self.tree.skill("core", "alpha", tier="user-only", extra_top="disable-model-invocation: true\n")
        self.assertEqual(self.tree.errors(), [])

    def test_allowed_tools_must_be_known(self):
        self.tree.skill("engineering", "alpha", extra_top="allowed-tools: [Read, lg-verify]\n")
        self.assertEqual(self.tree.errors(), [])
        self.tree.skill("engineering", "alpha", extra_top="allowed-tools: [lg-nothing]\n")
        self.assertTrue(self.has("C02-R03", "lg-nothing"))
        self.tree.write("bin/lg-nothing", "x\n")
        self.assertEqual(self.tree.errors(), [])
        self.tree.skill("engineering", "alpha", extra_top="allowed-tools: [read it]\n")
        self.assertTrue(self.has("C02-R03", "tool name"))

    def test_unparseable_frontmatter_is_refused(self):
        self.tree.write("library/engineering/alpha/SKILL.md", "---\nname: alpha\ndescription: a: b\n---\nbody\n")
        self.assertTrue(self.has("C02-R02", "does not parse"))
        self.tree.write("library/engineering/alpha/SKILL.md", "no frontmatter\n")
        self.assertTrue(self.has("C02-R02", "no frontmatter"))

    def test_skill_folder_without_skill_file_is_refused(self):
        self.tree.write("library/engineering/alpha/notes.md", "x\n")
        self.assertTrue(self.has("C02-R10", "no SKILL.md"))

    def test_alias_in_the_library_follows_the_alias_rules(self):
        body = "Alias of `legion:debug`. Load that skill.\n"
        text = (
            "---\nname: debugger\ndescription: Alias of legion:debug.\ndisable-model-invocation: true\n"
            "metadata:\n  legion:\n    domain: engineering\n    tier: alias\n    alias_of: debug\n"
            "    version: 1.0.1\n    effects: []\n    host_requirements: []\n    phone_capable: false\n---\n" + body
        )
        self.tree.write("library/engineering/debugger/SKILL.md", text)
        self.assertEqual(self.tree.errors(), [])
        self.tree.write("library/engineering/debugger/SKILL.md", text.replace(body, "Something else.\n"))
        self.assertTrue(self.has("C02-R07", "one line"))

    def test_agent_commands_are_checked_and_not_in_the_manifest(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("skills/oracle/SKILL.md", command_text("oracle"))
        manifest, _w = self.tree.build()
        self.assertEqual([s["id"] for s in manifest["skills"]], ["alpha"])

    def test_agent_command_with_a_library_key_is_refused(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("skills/oracle/SKILL.md", command_text("oracle", extra_meta="    version: 1.0.1\n"))
        self.assertTrue(self.has("C02-R13", "version"))

    def test_skill_folder_that_is_not_an_agent_command_is_refused(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("skills/extra/SKILL.md", command_text("extra"))
        self.assertTrue(self.has("C02-R13", "not an agent command"))

    def test_alias_command_stub_is_valid(self):
        self.tree.skill("engineering", "alpha")
        stub = (
            "---\nname: debugger\ndescription: Alias of legion:debug.\ndisable-model-invocation: true\n"
            "metadata:\n  legion:\n    domain: core\n    tier: alias\n    alias_of: debug\n---\n"
            "Alias of `legion:debug`. Load that skill.\n"
        )
        self.tree.write("skills/debugger/SKILL.md", stub)
        self.assertEqual(self.tree.errors(), [])

    def test_missing_library_is_an_error(self):
        shutil.rmtree(os.path.join(self.tree.root, "library"), ignore_errors=True)
        self.assertTrue(self.has("C02-R10", "library/"))

    def test_rights_files_are_reported_not_hidden(self):
        self.tree.skill("engineering", "alpha")
        self.tree.write("library/engineering/alpha/RIGHTS.json", "{}\n")
        manifest, warnings = self.tree.build()
        self.assertEqual(warnings, ["alpha"])
        paths = [f["path"] for f in manifest["skills"][0]["files"]]
        self.assertIn("RIGHTS.json", paths)

    def test_main_writes_and_checks(self):
        self.tree.skill("engineering", "alpha")
        out = os.path.join(self.tree.root, "library", "manifest.json")
        err = io.StringIO()
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(err):
            self.assertEqual(M.main(["--root", self.tree.root, "--check"]), 1)
            self.assertEqual(M.main(["--root", self.tree.root]), 0)
            self.assertEqual(M.main(["--root", self.tree.root, "--check"]), 0)
            self.tree.skill("engineering", "beta")
            self.assertEqual(M.main(["--root", self.tree.root, "--check"]), 1)
        with open(out, "rb") as f:
            data = f.read()
        self.assertEqual(json.loads(data.decode("utf-8"))["skills"][0]["id"], "alpha")
        self.assertNotIn(b"\r", data)

    def test_main_reports_errors_and_writes_nothing(self):
        self.tree.skill("engineering", "alpha", extra_top="kind: capability\n")
        err = io.StringIO()
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(err):
            self.assertEqual(M.main(["--root", self.tree.root]), 1)
        self.assertIn("C02-R03", err.getvalue())
        self.assertFalse(os.path.exists(os.path.join(self.tree.root, "library", "manifest.json")))

    def test_source_commit_can_be_set_for_a_release(self):
        self.tree.skill("engineering", "alpha")
        manifest, _w = M.build_manifest(self.tree.root, "1.0.1", "abc1234")
        self.assertEqual(manifest["package"]["source_commit"], "abc1234")


def load_generator():
    spec = importlib.util.spec_from_file_location("legion_generate_lock", os.path.join(ROOT, "adapters", "generate.py"))
    gen = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(gen)
    return gen


class LockTest(unittest.TestCase):
    def setUp(self):
        self.tree = Tree()
        self.addCleanup(self.tree.cleanup)
        self.gen = load_generator()

    def test_lock_pins_the_manifest_bytes(self):
        self.tree.skill("engineering", "alpha")
        self.tree.skill("writing", "beta")
        manifest, _w = self.tree.build()
        data = M.render(manifest)
        lock = self.gen.library_lock(manifest, data)
        self.assertEqual(list(lock), ["schema", "kind", "name", "source", "library_version", "manifest_sha256", "skills", "entries"])
        self.assertEqual(lock["schema"], 2)
        self.assertEqual([e["id"] for e in lock["entries"]], ["alpha", "beta"])
        self.assertEqual(sorted(lock["entries"][0]), ["digest", "domain", "id", "path", "version"])
        self.assertEqual(lock["library_version"], "1.0.1")
        self.assertEqual(lock["skills"], 2)
        self.assertEqual(lock["manifest_sha256"], M.sha_hex(data))

    def test_lock_changes_when_a_skill_file_changes(self):
        self.tree.skill("engineering", "alpha")
        first = self.tree.build()[0]
        self.tree.write("library/engineering/alpha/references/more.md", "more\n")
        second = self.tree.build()[0]
        lock_a = self.gen.library_lock(first, M.render(first))
        lock_b = self.gen.library_lock(second, M.render(second))
        self.assertNotEqual(lock_a["manifest_sha256"], lock_b["manifest_sha256"])
        self.assertEqual(lock_a["skills"], lock_b["skills"])

    def test_lock_is_stable_across_runs(self):
        self.tree.skill("engineering", "alpha")
        manifest = self.tree.build()[0]
        data = M.render(manifest)
        self.assertEqual(
            self.gen.json_bytes(self.gen.library_lock(manifest, data)),
            self.gen.json_bytes(self.gen.library_lock(self.tree.build()[0], M.render(self.tree.build()[0]))),
        )


if __name__ == "__main__":
    unittest.main()
