import contextlib
import copy
import importlib.util
import io
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
import unittest
from importlib.machinery import SourceFileLoader
from unittest import mock

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
LIB = os.path.join(ROOT, "core", "lib")
if LIB not in sys.path:
    sys.path.insert(0, LIB)

import checks
import evidence
import ladder
import lg
import lifecycle
import repo
import seam
import store


def _load_script(name):
    path = os.path.join(ROOT, "bin", name)
    loader = SourceFileLoader("legion_" + name.replace("-", "_"), path)
    spec = importlib.util.spec_from_loader(loader.name, loader)
    mod = importlib.util.module_from_spec(spec)
    loader.exec_module(mod)
    return mod


def _load_contract_tests():
    path = os.path.join(ROOT, "contracts", "tools", "contract_tests.py")
    spec = importlib.util.spec_from_file_location("legion_contract_tests", path)
    mod = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = mod
    spec.loader.exec_module(mod)
    return mod


CT = _load_contract_tests()
VERIFY = _load_script("lg-verify")
TASK = _load_script("lg-task")

FIXTURES = os.path.join(ROOT, "contracts", "fixtures")
MANAGED_FIXTURE = json.load(open(os.path.join(FIXTURES, "config", "managed-repo.json"), encoding="utf-8"))
KEY_ID = MANAGED_FIXTURE["receipt"]["pins"]["key_id"]

FAKE_VERIFY = """import json
import sys

args = sys.argv[1:]
opts = dict(zip(args[::2], args[1::2]))
data = json.load(open(opts["--receipt"], encoding="utf-8"))
if data.get("sig") != "good" or opts.get("--key-id") != %r:
    sys.stderr.write("bad signature\\n")
    sys.exit(3)
for key in ("--nonce", "--request-digest", "--job-id", "--public-key", "--host", "--broker-digest"):
    if not opts.get(key):
        sys.exit(4)
print(json.dumps({"ok": True, "payload": data["payload"]}))
""" % KEY_ID

FAKE_CI = """import json
import subprocess

tree = subprocess.check_output(["git", "rev-parse", "HEAD^{tree}"], text=True).strip()
print("noise before")
print(json.dumps({"ok": True, "tree": tree, "run": "9001", "verified": True}))
"""


def call(mod, *argv):
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        code = mod.main(list(argv))
    return code, out.getvalue(), err.getvalue()


def ddl_of(contract, heading):
    return CT.md_fences(CT.md_section(CT.contract_text(contract), heading), "sql")[0]


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix="l03-")
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.home = os.path.join(self.tmp, "home")
        os.makedirs(self.home)
        self.proj = os.path.join(self.tmp, "repo")
        os.makedirs(self.proj)
        env = {"HOME": self.home, "USERPROFILE": self.home, "LEGION_PROJECT_DIR": self.proj,
               "CLAUDE_SESSION_ID": "s1"}
        patcher = mock.patch.dict(os.environ, env)
        patcher.start()
        self.addCleanup(patcher.stop)
        os.environ.pop("CLAUDE_PLUGIN_ROOT", None)
        lg._reset_caches()
        seam._FILES.clear()
        self.git("init", "-q", "-b", "main")
        self.write("a.py", "print(1)\n")
        self.write(".legion/.gitignore", "logs/\nhandoff/\n")
        self.commit("init")

    def git(self, *args, cwd=None):
        cmd = ["git", "-c", "user.name=legion-test", "-c", "user.email=test@example.invalid",
               "-c", "commit.gpgsign=false"] + list(args)
        r = subprocess.run(cmd, cwd=cwd or self.proj, capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)
        return r.stdout.strip()

    def write(self, rel, text, cwd=None):
        path = os.path.join(cwd or self.proj, *rel.split("/"))
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8", newline="\n") as fh:
            fh.write(text)
        return path

    def commit(self, message, cwd=None):
        self.git("add", "-A", cwd=cwd)
        self.git("commit", "-q", "-m", message, cwd=cwd)
        lg._reset_caches()
        seam._FILES.clear()
        return self.git("rev-parse", "HEAD", cwd=cwd)

    def config(self, tree, cwd=None):
        self.write(".legion/config.json", json.dumps(tree), cwd=cwd)
        lg._reset_caches()

    def cfg(self):
        lg._reset_caches()
        return lg.load_config(self.proj)

    def tree(self):
        return lg.worktree_tree(self.proj)

    def store(self, writer="lg-verify"):
        return lifecycle.open_store(self.proj, writer)

    def events(self, kind):
        with self.store() as st:
            return [json.loads(r["data_json"]) for r in st.rows("SELECT data_json FROM events WHERE kind = ?",
                                                                (kind,))]

    def state(self):
        with self.store() as st:
            task = lifecycle.active_task(st)
            return lifecycle.state_of(st, task["id"]) if task else None


class ManagedBase(Base):
    def setUp(self):
        super().setUp()
        self.verify_script = self.write_script("fake_verify.py", FAKE_VERIFY)
        self.ci_script = self.write_script("fake_ci.py", FAKE_CI)
        self.set_managed()

    def write_script(self, name, text):
        folder = os.path.join(self.tmp, "bin")
        os.makedirs(folder, exist_ok=True)
        path = os.path.join(folder, name)
        with open(path, "w", encoding="utf-8", newline="\n") as fh:
            fh.write(text)
        return path

    def managed_tree(self, **over):
        tree = copy.deepcopy(MANAGED_FIXTURE)
        tree["receipt"]["verify_cmd"] = [sys.executable, self.verify_script] + \
            tree["receipt"]["verify_cmd"][2:]
        for key, value in over.items():
            node = tree
            parts = key.split(".")
            for part in parts[:-1]:
                node = node.setdefault(part, {})
            node[parts[-1]] = value
        return tree

    def set_managed(self, **over):
        self.config(self.managed_tree(**over))
        return self.commit("config")

    def verdict(self, commit=None, status="pass", scans=None, tree=None):
        commit = commit or self.git("rev-parse", "HEAD")
        body = {"schema": "rightkit.class-a-verdict/1", "commit": commit,
                "tree": tree or self.git("rev-parse", commit + "^{tree}"), "repoKey": "k", "workspace": "w",
                "status": status, "scans": scans if scans is not None else [{"id": "AA01", "status": "pass"}]}
        self.write(".gate/verdicts/%s.json" % commit, json.dumps(body))

    def receipt(self, name, tree=None, sig="good", status="SUCCEEDED", exit_code=0, job="job-1", age=None):
        tree = tree or self.tree()
        body = {"sig": sig, "receipt": {"provenance": {"payload": {"jobId": job, "nonce": "n-" + job,
                                                                  "requestDigest": "d-" + job}}},
                "payload": {"result": {"status": status, "exitCode": exit_code},
                            "descendants": {"status": "tree-contained"}, "inputBoundary": {"status": "intact"},
                            "gate": {"tree": tree}}}
        path = self.write(".gate/receipts/%s.json" % name, json.dumps(body))
        if age:
            old = time.time() - age
            os.utime(path, (old, old))
        return ".gate/receipts/%s.json" % name

    def run_row(self, **fields):
        row = {"repo_key": lifecycle.repo_key(self.proj), "kind": "gate:compile", "dedupe_key": "dk",
               "commit_sha": self.git("rev-parse", "HEAD"), "tree": self.tree(), "status": "submitted",
               "source": "submission", "submitted_at": int(time.time())}
        row.update(fields)
        with self.store("run_halt") as st:
            return st.insert("runs", row)

    def feature_branch(self, depth_lines=1):
        self.git("checkout", "-q", "-b", "feature")
        self.write("a.py", "print(1)\n" + "print(2)\n" * depth_lines)
        sha = self.commit("change")
        return sha

    def verify(self, *argv):
        lg._reset_caches()
        return call(VERIFY, *argv)

    def rung(self, code_out, name):
        return json.loads(code_out)["evidence"]["rungs"][name]


class TableTests(unittest.TestCase):
    def test_table_equals_c14_seed(self):
        con = CT.new_db(ddl_of("C14", "Shape: repository DDL"))
        seeded = set(con.execute("SELECT from_state, to_state FROM lifecycle_allowed").fetchall())
        self.assertEqual(set(lifecycle.TABLE), seeded)
        self.assertEqual(len(lifecycle.TABLE), 30)

    def test_every_pair_enumerated(self):
        con = CT.new_db(ddl_of("C14", "Shape: repository DDL"))
        seeded = set(con.execute("SELECT from_state, to_state FROM lifecycle_allowed").fetchall())
        for frm in (None,) + lifecycle.STATES:
            for to in lifecycle.STATES:
                self.assertEqual(lifecycle.allowed(frm, to), (frm, to) in seeded, (frm, to))

    def test_awaiting_run_rows(self):
        for to in ("verified", "failed", "active", "blocked", "halted"):
            self.assertTrue(lifecycle.allowed("awaiting-run", to), to)
        self.assertFalse(lifecycle.allowed("awaiting-run", "complete"))
        self.assertTrue(lifecycle.allowed("verifying", "awaiting-run"))
        self.assertIn("awaiting-run", lifecycle.STOPPABLE)

    def test_stoppable_set(self):
        self.assertEqual(set(lifecycle.STOPPABLE),
                         {"blocked", "halted", "pending-acceptance", "awaiting-run", "verified", "complete"})

    def test_route_reaches_every_verify_target(self):
        for target in ("verified", "awaiting-run", "failed", "active"):
            hops = lifecycle.route("active", target)
            self.assertIsNotNone(hops, target)
            frm = "active"
            for hop in hops:
                self.assertTrue(lifecycle.allowed(frm, hop))
                frm = hop
            self.assertEqual(frm, target)

    def test_read_verdict_accepts_the_gate_short_commit_name(self):
        commit, tree = "39f623c6e03e84bed4487a827be51587fc10bc37", "179f36a9c16120b2896ef677cba18679b70d8d27"
        body = {"schema": ladder.VERDICT_SCHEMA, "commit": commit, "tree": tree, "status": "pass", "scans": []}
        with tempfile.TemporaryDirectory() as d:
            cfg = {"ladder": {"R0": {"source": "verdict", "verdict_file": os.path.join(d, "class-a-{commit}-full-root.json")}}}
            self.assertEqual(ladder.read_verdict(d, cfg, commit, tree)[1], "no-verdict")
            with open(os.path.join(d, "class-a-%s-full-root.json" % commit[:12]), "w", encoding="utf-8") as f:
                json.dump(body, f)
            data, why, full = ladder.read_verdict(d, cfg, commit, tree)
            self.assertIsNone(why)
            self.assertEqual(data["commit"], commit)
            self.assertTrue(full.endswith(commit[:12] + "-full-root.json"))

    def test_status_text(self):
        self.assertEqual(ladder.status_text(0, ["R2", "R3"]), "verified@R0, R2 R3 not run")
        self.assertEqual(ladder.status_text(-1, []), "unverified")
        self.assertEqual(ladder.status_text(-1, ["R0"]), "unverified, R0 not run")
        self.assertEqual(ladder.status_text(3, []), "verified@R3")

    def test_outcome_mapping(self):
        def rungs(**kw):
            base = dict((n, ladder.rung_obj("not-run", "not-required")) for n in ladder.RUNGS)
            base.update(kw)
            return base
        passed = ladder.rung_obj("pass", None, "verdict", "gate", True)
        self.assertEqual(ladder.outcome(["R0"], rungs(R0=passed))[0], "verified")
        self.assertEqual(ladder.outcome(["R0"], rungs(R0=ladder.rung_obj("fail", "x")))[0], "failed")
        self.assertEqual(ladder.outcome(["R0"], rungs(R0=ladder.rung_obj("not-run", "dirty-tree")))[0], "active")
        self.assertEqual(ladder.outcome(["R0", "R2"], rungs(R0=passed, R2=ladder.rung_obj("not-run", "no-receipt")))[0],
                         "awaiting-run")
        self.assertEqual(ladder.outcome(["R0", "R2"], rungs(R0=passed, R2=ladder.rung_obj("pending", "no-receipt")))[0],
                         "awaiting-run")
        self.assertEqual(ladder.outcome(["R0", "R2"],
                                        rungs(R0=passed, R2=ladder.rung_obj("not-run", "receipt-unverified")))[0],
                         "active")

    def test_completion_rungs_by_depth(self):
        self.assertEqual(ladder.completion_rungs(0), ["R0"])
        self.assertEqual(ladder.completion_rungs(1), ["R0", "R1", "R2"])
        self.assertEqual(ladder.completion_rungs(2), ["R0", "R1", "R2", "R3"])
        self.assertEqual(ladder.completion_rungs(3), ["R0", "R1", "R2", "R3"])

    def test_criteria_digest(self):
        self.assertEqual(lifecycle.criteria_digest([]), json.load(open(os.path.join(
            FIXTURES, "evidence", "valid.json")))["criteria_digest"])
        a = [{"id": "ac2", "text": "b", "cmd": None, "confirmed": True}, {"id": "ac1", "text": "a", "cmd": "x"}]
        b = [{"id": "ac1", "text": "a", "cmd": "x"}, {"id": "ac2", "text": "b", "cmd": None}]
        self.assertEqual(lifecycle.criteria_digest(a), lifecycle.criteria_digest(b))
        self.assertNotEqual(lifecycle.criteria_digest(a), lifecycle.criteria_digest(a[:1]))

    def test_policy_digest_matches_reference(self):
        cfg = CT.default_cfg()
        self.assertEqual(evidence.policy_digest(cfg), CT.ref_policy_digest(cfg))
        cfg2 = copy.deepcopy(MANAGED_FIXTURE)
        self.assertEqual(evidence.policy_digest(cfg2), CT.ref_policy_digest(cfg2))
        other = copy.deepcopy(cfg2)
        other["receipt"]["pins"]["host"] = "elsewhere"
        self.assertEqual(evidence.policy_digest(other), evidence.policy_digest(cfg2))
        other["receipt"]["glob"] = "elsewhere/*.json"
        self.assertNotEqual(evidence.policy_digest(other), evidence.policy_digest(cfg2))

    def test_fixture_records_validate(self):
        for name in ("valid.json", "self-issued.json", "receipt-async.json"):
            rec = json.load(open(os.path.join(FIXTURES, "evidence", name), encoding="utf-8"))
            self.assertEqual(evidence.validate(rec) == [], name != "self-issued.json", name)

    def test_example_configs_follow_c08(self):
        base = os.path.join(ROOT, "core", "examples")
        local = json.load(open(os.path.join(base, "legion.config.example.json"), encoding="utf-8"))
        self.assertEqual(CT.check_config(local), {})
        self.assertEqual(local["ladder"]["mode"], "local")
        managed = json.load(open(os.path.join(base, "managed-repo.config.json"), encoding="utf-8"))
        self.assertEqual(managed["ladder"]["R3"]["cmd"], "rightkit-host-gate --to compile")
        self.assertEqual(managed["ladder"]["R0"]["cmd"], "rightkit-host-gate --to check")
        self.assertFalse(managed["verify"]["autodetect"])
        self.assertEqual(managed["receipt"]["verify_cmd"][:2], ["rustright", "verify-receipt"])
        self.assertNotIn("classA", json.dumps(managed))
        self.assertTrue(all(rule["owner"] == "build" and rule["decision"] == "deny"
                            for rule in managed["gate"]["rules"]))
        pinned = copy.deepcopy(managed)
        pinned["receipt"]["pins"] = MANAGED_FIXTURE["receipt"]["pins"]
        self.assertEqual(CT.check_config(pinned), {})


class RepoKeyTests(Base):
    def test_repo_key_matches_store(self):
        self.assertEqual(lifecycle.repo_key(self.proj), store.repo_key(self.proj))
        self.assertEqual(len(lifecycle.repo_key(self.proj)), 16)

    def test_transition_enforces_the_table_and_the_database(self):
        call(TASK, "new", "plain")
        with self.store("lg-verify") as st:
            task = lifecycle.active_task(st)
            with self.assertRaises(lifecycle.Refused):
                lifecycle.transition(task["id"], "complete", "x", store=st)
            lifecycle.transition(task["id"], "verifying", "x", store=st)
            lifecycle.transition(task["id"], "awaiting-run", "x", store=st)
            with self.assertRaises(lifecycle.Refused):
                lifecycle.transition(task["id"], "complete", "x", store=st)
            with self.assertRaises(lifecycle.Refused):
                lifecycle.transition(task["id"], "blocked", "", store=st)
            with self.assertRaises(sqlite3.Error):
                st.con.execute("INSERT INTO lifecycle (task_id, from_state, to_state, writer, ts) "
                               "VALUES (?, 'awaiting-run', 'complete', 'lg-verify', 1)", (task["id"],))
            lifecycle.transition(task["id"], "verified", "x", store=st, evidence_id=None)
            self.assertEqual(lifecycle.state_of(st, task["id"]), "verified")

    def test_writers_are_owned_per_table(self):
        with self.store("edit_guard") as st:
            with self.assertRaises(lifecycle.StoreError):
                st.insert("evidence", {"task_id": "x"})
        with self.store("lg-verify") as st:
            with self.assertRaises(lifecycle.StoreError):
                st.insert("tasks", {"id": "x"})
            with self.assertRaises(lifecycle.StoreError):
                st.update("findings", {"status": "fixed"}, "id = 1")

    def test_normalize_key_path(self):
        self.assertEqual(lifecycle._normalize_key_path("C:\\Work\\Repo\\.git\\", "win32"), "c:/work/repo/.git")
        self.assertEqual(lifecycle._normalize_key_path("/Work/Repo/.git/", "linux"), "/Work/Repo/.git")


class SeamTests(Base):
    def tree_files(self, files):
        for rel, text in files.items():
            self.write(rel, text)
        self.commit("manifests")

    def test_cargo_path_dependency_reaches_dependents(self):
        self.tree_files({
            "Cargo.toml": '[workspace]\nmembers = ["a", "b", "c"]\n',
            "a/Cargo.toml": '[package]\nname = "a"\nversion = "0.1.0"\n',
            "b/Cargo.toml": '[package]\nname = "b"\nversion = "0.1.0"\n[dependencies]\na = { path = "../a" }\n',
            "c/Cargo.toml": '[package]\nname = "c"\nversion = "0.1.0"\n',
            "a/src/lib.rs": "", "b/src/lib.rs": "", "c/src/lib.rs": "",
        })
        res = seam.affected(["a/src/lib.rs"], "", proj=self.proj)
        self.assertEqual(res["status"], "ok")
        self.assertEqual(res["packages"], ["a", "b"])
        self.assertEqual(res["provider"], "manifest")
        self.assertIn("b/src/lib.rs", res["inputs"])
        self.assertNotIn("c/src/lib.rs", res["inputs"])
        alone = seam.affected(["c/src/lib.rs"], "", proj=self.proj)
        self.assertEqual(alone["packages"], ["c"])

    def test_cargo_workspace_dependency(self):
        self.tree_files({
            "Cargo.toml": '[workspace]\nmembers = ["core", "app"]\n[workspace.dependencies]\n'
                          'core = { path = "core" }\n',
            "core/Cargo.toml": '[package]\nname = "core"\nversion = "0.1.0"\n',
            "app/Cargo.toml": '[package]\nname = "app"\nversion = "0.1.0"\n[dependencies]\ncore.workspace = true\n',
            "core/src/lib.rs": "", "app/src/main.rs": "",
        })
        res = seam.affected(["core/src/lib.rs"], "", proj=self.proj)
        self.assertEqual(res["packages"], ["app", "core"])
        dotted = seam.toml_lite('[dependencies]\ncore.workspace = true\nx.path = "../x"\n')
        self.assertEqual(seam._cargo_dep_paths(dotted), ([(False, "x", "../x")], ["core"]))

    def test_npm_workspaces(self):
        self.tree_files({
            "package.json": json.dumps({"name": "root", "workspaces": ["packages/*"]}),
            "packages/util/package.json": json.dumps({"name": "util", "version": "1.0.0"}),
            "packages/web/package.json": json.dumps({"name": "web", "version": "1.0.0",
                                                     "dependencies": {"util": "1.0.0"}}),
            "packages/other/package.json": json.dumps({"name": "other", "version": "1.0.0"}),
            "packages/util/index.js": "", "packages/web/index.js": "", "packages/other/index.js": "",
        })
        res = seam.affected(["packages/util/index.js"], "", proj=self.proj)
        self.assertEqual(res["status"], "ok")
        self.assertEqual(res["packages"], ["packages/util", "packages/web"])

    def test_swiftpm_targets(self):
        self.tree_files({
            "Core/Package.swift": 'import PackageDescription\nlet package = Package(name: "Core")\n',
            "UI/Package.swift": 'import PackageDescription\nlet package = Package(\n  name: "UI",\n'
                                '  dependencies: [.package(path: "../Core")]\n)\n',
            "Lone/Package.swift": 'import PackageDescription\nlet package = Package(name: "Lone")\n',
            "Core/Sources/Core/a.swift": "", "UI/Sources/UI/b.swift": "", "Lone/Sources/Lone/c.swift": "",
        })
        res = seam.affected(["Core/Sources/Core/a.swift"], "", proj=self.proj)
        self.assertEqual(res["status"], "ok")
        self.assertEqual(res["packages"], ["Core", "UI"])

    def test_pyproject_packages(self):
        self.tree_files({
            "pkg_a/pyproject.toml": '[project]\nname = "pkg-a"\nversion = "1"\n',
            "pkg_b/pyproject.toml": '[project]\nname = "pkg-b"\nversion = "1"\ndependencies = ["pkg-a"]\n',
            "pkg_a/x.py": "", "pkg_b/y.py": "",
        })
        res = seam.affected(["pkg_a/x.py"], "", proj=self.proj)
        self.assertEqual(res["status"], "ok")
        self.assertEqual(res["packages"], ["pkg_a", "pkg_b"])

    def test_unavailable_without_manifest(self):
        res = seam.affected(["a.py"], "", proj=self.proj)
        self.assertEqual(res["status"], "unavailable")
        self.assertTrue(res["reason"])
        self.assertEqual(res["packages"], [])

    def test_unowned_path_is_unavailable(self):
        self.tree_files({"pkg_a/pyproject.toml": '[project]\nname = "pkg-a"\nversion = "1"\n', "pkg_a/x.py": ""})
        res = seam.affected(["README.txt"], "", proj=self.proj)
        self.assertEqual(res["status"], "unavailable")

    def test_diagnostics_unavailable_for_manifest(self):
        res = seam.diagnostics(["a.py"], "", proj=self.proj)
        self.assertEqual(res["status"], "unavailable")
        self.assertEqual(res["items"], [])

    def test_blueprint_without_command_falls_back_to_manifest(self):
        self.config({"seam": {"provider": "blueprint"}})
        self.tree_files({"pkg_a/pyproject.toml": '[project]\nname = "pkg-a"\nversion = "1"\n', "pkg_a/x.py": ""})
        res = seam.affected(["pkg_a/x.py"], "", proj=self.proj)
        self.assertEqual(res["status"], "ok")
        self.assertEqual(res["provider"], "manifest")

    def test_cli_affected_prints_json(self):
        self.write("x.py", "print(3)\n")
        code, out, _ = call(VERIFY, "--affected")
        self.assertEqual(code, 0)
        data = json.loads(out)
        self.assertEqual(data["status"], "unavailable")


class ManagedVerifyTests(ManagedBase):
    def test_no_evidence_status_is_unverified(self):
        code, out, _ = self.verify("--status", "--json")
        data = json.loads(out)
        self.assertEqual(code, 4)
        self.assertTrue(data["status"].startswith("unverified"))
        self.assertIsNone(data["evidence"])
        code, text, _ = self.verify("--status")
        self.assertIn("unverified", text)
        self.assertIn("no evidence recorded", text)

    def test_r0_verdict_pass_completes_depth_zero(self):
        self.verdict()
        code, out, err = self.verify("--json")
        self.assertEqual(code, 0, out + err)
        data = json.loads(out)
        self.assertEqual(data["evidence"]["status"], "verified@R0")
        self.assertEqual(data["evidence"]["rungs"]["R0"]["issuer"], "gate")
        self.assertTrue(data["evidence"]["rungs"]["R0"]["issuer_verified"])
        self.assertEqual(data["lifecycle"], "complete")
        self.assertEqual(self.state(), "complete")
        self.assertEqual(evidence.validate(data["evidence"]), [])

    def test_no_verdict_is_not_run(self):
        code, out, _ = self.verify("--json")
        self.assertEqual(code, 4)
        r0 = self.rung(out, "R0")
        self.assertEqual((r0["result"], r0["reason"]), ("not-run", "no-verdict"))
        self.assertEqual(self.state(), "active")

    def preflight(self, status="pass", commit=None, tree=None):
        self.set_managed(**{"ladder.R0.verdict_file": ".gate/gh/verdicts/k/{commit}.json"})
        head = self.git("rev-parse", "HEAD")
        body = {"schema": "rustright.preflight/1", "commit": commit or head,
                "tree": tree or self.git("rev-parse", head + "^{tree}"), "status": status,
                "checks": [{"id": "standard", "status": status}]}
        self.write(".gate/gh/results/k/%s/preflight.json" % head, json.dumps(body))

    def r0(self):
        return self.rung(self.verify("--json")[1], "R0")

    def test_preflight_json_passes_r0(self):
        self.preflight()
        r0 = self.r0()
        self.assertEqual((r0["result"], r0["reason"]), ("pass", None))

    def test_preflight_json_refuses_failure_and_mismatch(self):
        for kw, want in (({"status": "fail"}, ("fail", "class-a-failed")),
                         ({"commit": "1" * 40}, ("not-run", "unbound")),
                         ({"tree": "2" * 40}, ("not-run", "unbound"))):
            self.preflight(**kw)
            r0 = self.r0()
            self.assertEqual((r0["result"], r0["reason"]), want, kw)

    def test_legacy_verdict_used_when_preflight_absent(self):
        self.set_managed(**{"ladder.R0.verdict_file": ".gate/gh/verdicts/k/{commit}.json"})
        head = self.git("rev-parse", "HEAD")
        self.write(".gate/gh/verdicts/k/%s.json" % head, json.dumps({"schema": "rightkit.class-a-verdict/1", "commit": head,
                   "status": "pass", "scans": []}))
        r0 = self.r0()
        self.assertEqual((r0["result"], r0["reason"]), ("pass", None))

    def test_verdict_for_another_commit_is_unbound(self):
        self.verdict()
        path = os.path.join(self.proj, ".gate", "verdicts", self.git("rev-parse", "HEAD") + ".json")
        body = json.load(open(path))
        body["commit"] = "1" * 40
        self.write(".gate/verdicts/%s.json" % self.git("rev-parse", "HEAD"), json.dumps(body))
        code, out, _ = self.verify("--json")
        r0 = self.rung(out, "R0")
        self.assertEqual((r0["result"], r0["reason"]), ("not-run", "unbound"))
        self.assertEqual(code, 4)

    def test_failed_scan_fails_r0(self):
        self.verdict(status="fail", scans=[{"id": "AA18", "status": "fail"}, {"id": "AA01", "status": "pass"}])
        code, out, _ = self.verify("--json")
        self.assertEqual(code, 1)
        r0 = self.rung(out, "R0")
        self.assertEqual(r0["result"], "fail")
        self.assertEqual(self.state(), "failed")
        code, text, _ = self.verify()
        self.assertIn("AA18", text)

    def test_pass_status_with_failing_scan_still_fails(self):
        self.verdict(status="pass", scans=[{"id": "AA18", "status": "fail"}])
        code, out, _ = self.verify("--json")
        self.assertEqual(code, 1)

    def test_dirty_tree_is_not_run(self):
        self.verdict()
        self.write("a.py", "print(99)\n")
        code, out, _ = self.verify("--json")
        r0 = self.rung(out, "R0")
        self.assertEqual((r0["result"], r0["reason"]), ("not-run", "dirty-tree"))
        self.assertEqual(code, 4)
        self.assertEqual(self.state(), "active")

    def test_ignored_files_do_not_dirty_the_tree(self):
        self.verdict()
        self.write("README.md", "x\n")
        code, out, err = self.verify("--json")
        self.assertEqual(code, 0, out + err)

    def test_docs_only_change_needs_only_r0(self):
        self.git("checkout", "-q", "-b", "docs")
        self.write("docs/guide.txt", "words\n")
        self.commit("docs")
        self.verdict()
        code, out, err = self.verify("--json")
        data = json.loads(out)
        self.assertEqual(code, 0, out + err)
        self.assertEqual(data["depth"], 0)
        self.assertEqual(data["required"], ["R0"])

    def test_code_change_needs_r2_and_awaits_the_run(self):
        self.feature_branch()
        self.verdict()
        code, out, _ = self.verify("--json")
        data = json.loads(out)
        self.assertEqual(data["depth"], 1)
        self.assertEqual(code, 4)
        self.assertIn("R2", data["required"])
        self.assertNotIn("R1", data["required"])
        self.assertEqual(data["evidence"]["status"], "verified@R0, R2 not run")
        self.assertEqual(data["lifecycle"], "awaiting-run")
        self.assertEqual(self.state(), "awaiting-run")
        self.assertEqual(self.rung(out, "R2")["reason"], "no-receipt")

    def test_awaiting_run_leaves_on_a_verified_receipt(self):
        self.feature_branch()
        self.verdict()
        self.verify()
        self.assertEqual(self.state(), "awaiting-run")
        self.receipt("one")
        code, out, err = self.verify("--json")
        data = json.loads(out)
        self.assertEqual(code, 0, out + err)
        self.assertEqual(data["lifecycle"], "complete")
        self.assertEqual(self.rung(out, "R2")["issuer"], "broker")
        self.assertTrue(self.rung(out, "R2")["issuer_verified"])
        with self.store() as st:
            task = lifecycle.active_task(st)
            states = [h["to_state"] for h in lifecycle.history(st, task["id"])]
        self.assertEqual(states[:3], ["active", "verifying", "awaiting-run"])
        self.assertEqual(states[-2:], ["verified", "complete"])

    def test_old_receipt_is_not_rejected_for_its_age(self):
        self.feature_branch()
        self.verdict()
        self.receipt("old", age=60 * 60 * 24 * 400)
        code, out, err = self.verify("--json")
        self.assertEqual(code, 0, out + err)

    def test_receipt_written_by_the_agent_is_self_and_unverified(self):
        self.feature_branch()
        self.verdict()
        self.receipt("forged", sig="forged")
        code, out, _ = self.verify("--json")
        r2 = self.rung(out, "R2")
        self.assertEqual((r2["result"], r2["reason"]), ("not-run", "receipt-unverified"))
        self.assertEqual((r2["issuer"], r2["issuer_verified"]), ("self", False))
        self.assertEqual(code, 4)
        self.assertEqual(self.state(), "active")

    def test_fresh_mtime_does_not_make_a_receipt_verify(self):
        self.feature_branch()
        self.verdict()
        self.receipt("fresh", sig="forged", age=0)
        code, out, _ = self.verify("--json")
        self.assertEqual(self.rung(out, "R2")["reason"], "receipt-unverified")

    def test_absent_verify_cmd_degrades_to_unverified(self):
        self.feature_branch()
        tree = self.managed_tree()
        tree["receipt"].pop("verify_cmd")
        self.config(tree)
        self.commit("no verify cmd")
        self.verdict()
        self.receipt("one")
        code, out, _ = self.verify("--json")
        r2 = self.rung(out, "R2")
        self.assertEqual((r2["result"], r2["reason"], r2["issuer"]), ("not-run", "receipt-unverified", "self"))

    def test_failed_run_fails_the_rung(self):
        self.feature_branch()
        self.verdict()
        self.receipt("bad", status="FAILED", exit_code=1)
        code, out, _ = self.verify("--json")
        r2 = self.rung(out, "R2")
        self.assertEqual((r2["result"], r2["reason"]), ("fail", "run-failed"))
        self.assertEqual((r2["issuer"], r2["issuer_verified"]), ("broker", True))
        self.assertEqual(code, 1)
        self.assertEqual(self.state(), "failed")

    def test_receipt_for_another_tree_is_unbound(self):
        self.feature_branch()
        self.verdict()
        path = self.receipt("other", tree="f" * 40)
        self.run_row(status="succeeded", receipt_path=path, job_id="job-9", nonce="n", request_digest="d")
        code, out, _ = self.verify("--json")
        r2 = self.rung(out, "R2")
        self.assertEqual((r2["result"], r2["reason"]), ("not-run", "unbound"))
        self.assertEqual((r2["issuer"], r2["issuer_verified"]), ("broker", True))

    def test_submitted_run_is_pending(self):
        self.feature_branch()
        self.verdict()
        self.run_row(status="submitted", job_id="job-5")
        code, out, _ = self.verify("--json")
        r2 = self.rung(out, "R2")
        self.assertEqual((r2["result"], r2["reason"]), ("pending", "no-receipt"))
        self.assertEqual(code, 4)
        self.assertEqual(self.state(), "awaiting-run")

    def test_receipt_found_through_a_runs_row(self):
        self.feature_branch()
        self.verdict()
        path = self.receipt("rowed", job="job-7")
        self.run_row(status="succeeded", receipt_path=path, job_id="job-7", nonce="n-job-7",
                     request_digest="d-job-7")
        code, out, err = self.verify("--json")
        self.assertEqual(code, 0, out + err)

    def test_lg_verify_starts_no_compiling_command(self):
        self.feature_branch()
        marker = os.path.join(self.tmp, "ran.txt")
        tree = self.managed_tree()
        tree["verify"]["commands"] = [{"name": "build", "cmd": '"%s" -c "open(%r, \'w\').write(\'x\')"' %
                                      (sys.executable, marker), "rung": 2, "compiles": True}]
        self.config(tree)
        self.commit("commands")
        self.verdict()
        code, out, _ = self.verify("--json")
        self.assertFalse(os.path.exists(marker))
        self.assertEqual(code, 4)

    def test_l2_needs_r3_and_l3_needs_oracle(self):
        self.feature_branch()
        self.verdict()
        self.receipt("one")
        with mock.patch.object(ladder, "depth_of", return_value=2):
            code, out, err = self.verify("--json")
        self.assertEqual(json.loads(out)["required"], ["R0", "R2", "R3"])
        self.assertEqual(code, 0, out + err)
        with mock.patch.object(ladder, "depth_of", return_value=3):
            code, out, _ = self.verify("--json")
            data = json.loads(out)
            self.assertEqual(data["outcome"], "active")
            self.assertEqual(code, 4)
            with self.store("lg") as st:
                st.insert("events", {"ts": int(time.time()), "kind": "oracle_validation",
                                     "data_json": json.dumps({"tree": self.tree(), "verdict": "pass"})})
            code, out, err = self.verify("--json")
            self.assertEqual(code, 0, out + err)

    def test_partial_rung_is_recorded_as_event_only(self):
        self.feature_branch()
        self.verdict()
        code, out, _ = self.verify("--rung", "0", "--json")
        data = json.loads(out)
        self.assertTrue(data["partial"])
        self.assertEqual(code, 0)
        self.assertEqual(len(self.events("verify_partial")), 1)
        with self.store() as st:
            self.assertEqual(st.rows("SELECT id FROM evidence"), [])
            task = lifecycle.active_task(st)
            self.assertNotIn(lifecycle.state_of(st, task["id"]), ("verified", "complete"))

    def test_partial_rung_that_fails_exits_one(self):
        self.verdict(status="fail", scans=[{"id": "AA01", "status": "fail"}])
        code, out, _ = self.verify("--rung", "0", "--json")
        self.assertEqual(code, 1)

    def test_r1_unavailable_rung_exits_three(self):
        code, out, _ = self.verify("--rung", "1", "--json")
        self.assertEqual(code, 3)

    def test_for_commit_in_managed_repo_requires_nothing(self):
        code, out, _ = self.verify("--status", "--for", "commit", "--json")
        self.assertEqual(code, 0)
        self.assertEqual(json.loads(out)["required"], [])

    def test_for_push_depth_one_matches_completion(self):
        self.feature_branch()
        self.verdict()
        code, out, _ = self.verify("--status", "--for", "push", "--json")
        self.assertEqual(code, 4)
        self.assertEqual(json.loads(out)["required"], ["R0", "R2"])

    def test_for_push_depth_two_needs_r3(self):
        self.feature_branch()
        self.verdict()
        self.receipt("one")
        with mock.patch.object(ladder, "depth_of", return_value=2):
            code, out, _ = self.verify("--status", "--for", "push", "--json")
            self.assertEqual(json.loads(out)["required"], ["R3"])
            self.assertEqual(code, 4)
            self.verify()
            code, out, err = self.verify("--status", "--for", "push", "--json")
            self.assertEqual(code, 0, out + err)

    def test_for_push_depth_three_needs_a_verified_issuer(self):
        self.feature_branch()
        self.verdict()
        self.receipt("one")
        with mock.patch.object(ladder, "depth_of", return_value=3):
            self.verify()
            self.assertTrue(ladder.need_verified(3, "push", self.cfg()))
            code, out, err = self.verify("--status", "--for", "push", "--json")
            self.assertEqual(json.loads(out)["required"], ["R3"])
            self.assertTrue(json.loads(out)["evidence"]["rungs"]["R3"]["issuer_verified"])

    def test_ci_qualification_push_needs_r0_and_tree_identity(self):
        self.feature_branch()
        tree = self.managed_tree(**{"push.qualification": "ci"})
        tree["ladder"]["R3"]["ci_cmd"] = '"%s" "%s"' % (sys.executable, self.ci_script)
        self.config(tree)
        self.commit("ci mode")
        self.verdict()
        with mock.patch.object(ladder, "depth_of", return_value=2):
            self.verify()
            code, out, err = self.verify("--status", "--for", "push", "--json")
            self.assertEqual(json.loads(out)["required"], ["R0"])
            self.assertEqual(code, 0, out + err)
            os.remove(os.path.join(self.proj, ".gate", "verdicts", self.git("rev-parse", "HEAD") + ".json"))
            self.verdict(tree="e" * 40)
            code, out, _ = self.verify("--status", "--for", "push", "--json")
            self.assertEqual(code, 4)

    def test_ci_r3_source_is_ci_and_verified(self):
        self.feature_branch()
        tree = self.managed_tree(**{"push.qualification": "ci"})
        tree["ladder"]["R3"]["ci_cmd"] = '"%s" "%s"' % (sys.executable, self.ci_script)
        self.config(tree)
        self.commit("ci mode")
        self.verdict()
        self.receipt("one")
        with mock.patch.object(ladder, "depth_of", return_value=2):
            code, out, err = self.verify("--json")
        r3 = self.rung(out, "R3")
        self.assertEqual((r3["result"], r3["source"], r3["issuer"], r3["issuer_verified"]),
                         ("pass", "ci", "ci", True))
        self.assertEqual(evidence.validate(json.loads(out)["evidence"]), [])

    def test_status_reads_stored_evidence_and_starts_nothing(self):
        self.verdict()
        self.verify()
        code, out, _ = self.verify("--status", "--json")
        data = json.loads(out)
        self.assertEqual(code, 0)
        self.assertTrue(data["satisfied"])
        self.assertEqual(data["invalid"], [])
        with self.store() as st:
            n = st.row("SELECT COUNT(*) AS n FROM evidence")["n"]
        self.verify("--status")
        with self.store() as st:
            self.assertEqual(st.row("SELECT COUNT(*) AS n FROM evidence")["n"], n)

    def test_evidence_goes_stale_when_the_tree_changes(self):
        self.verdict()
        self.verify()
        self.write("a.py", "print(5)\n")
        code, out, _ = self.verify("--status", "--json")
        data = json.loads(out)
        self.assertIn("tree", data["invalid"])
        self.assertTrue(data["status"].startswith("unverified"))
        self.assertEqual(code, 4)

    def test_evidence_expires_after_freshness(self):
        self.verdict()
        self.verify()
        with self.store() as st:
            row = st.row("SELECT * FROM evidence ORDER BY id DESC LIMIT 1")
        rec = evidence.latest(self.store().__enter__(), row["task_id"])
        reasons = evidence.invalid_reasons(rec, evidence.current_values(self.proj, self.cfg(), None, rec["tree"]),
                                           at=rec["ts"] + rec["freshness_s"] + 5)
        self.assertIn("expired", reasons)

    def test_list_prints_sources_and_starts_nothing(self):
        code, out, _ = self.verify("--list")
        self.assertEqual(code, 0)
        self.assertIn("mode: managed", out)
        self.assertIn("R0  source: verdict", out)
        self.assertIn("rightkit-host-gate --to check", out)
        self.assertIn("R3  source: receipt", out)

    def test_managed_repo_prints_no_gate_instruction(self):
        self.feature_branch()
        self.verdict()
        code, out, _ = self.verify()
        self.assertNotIn("run the gate", out.lower())
        self.assertNotIn("rightkit-host-gate", out)

    def test_scripts_run_as_programs(self):
        env = dict(os.environ)
        r = subprocess.run([sys.executable, "-I", os.path.join(ROOT, "bin", "lg-verify"), "--bogus"], env=env,
                           capture_output=True, text=True)
        self.assertEqual(r.returncode, 2)
        r = subprocess.run([sys.executable, "-I", os.path.join(ROOT, "bin", "lg-verify"), "--status", "--json"],
                           env=env, capture_output=True, text=True, cwd=self.proj)
        self.assertEqual(r.returncode, 4, r.stderr)
        self.assertIsNone(json.loads(r.stdout)["evidence"])
        r = subprocess.run([sys.executable, "-I", os.path.join(ROOT, "bin", "lg-task"), "show"], env=env,
                           capture_output=True, text=True, cwd=self.proj)
        self.assertEqual(r.returncode, 3, r.stderr)

    def test_flags(self):
        for argv in (["--force"], ["--bogus"], ["--rung", "9"], ["--rung", "x"], ["--for", "merge"],
                     ["--stat"], ["--status", "--rung", "1"]):
            code, _, err = call(VERIFY, *argv)
            self.assertEqual(code, 2, argv)
            self.assertTrue(err, argv)

    def test_record_validates_after_a_run(self):
        self.feature_branch()
        self.verdict()
        self.receipt("one")
        code, out, _ = self.verify("--json")
        self.assertEqual(evidence.validate(json.loads(out)["evidence"]), [])
        with self.store() as st:
            rec = evidence.latest(st, json.loads(out)["task"])
        self.assertEqual(evidence.validate(rec), [])
        self.assertEqual(rec["status"], "verified@R2")

    def test_evidence_edit_invalidation_returns_to_active(self):
        self.feature_branch()
        call(TASK, "new", "t", "--accept", "a manual check")
        self.commit("task")
        self.verdict()
        self.receipt("one")
        self.verify()
        self.assertEqual(self.state(), "pending-acceptance")
        self.write("a.py", "print(77)\n")
        with self.store("post_tool") as st:
            self.assertIsNone(evidence.invalidate_on_edit(self.proj, self.cfg(), ["docs/readme.txt"], st=st))
            self.assertIsNone(evidence.invalidate_on_edit(self.proj, self.cfg(), [".legion/tasks/x.json"], st=st))
            self.assertEqual(evidence.invalidate_on_edit(self.proj, self.cfg(), ["a.py"], st=st),
                             "pending-acceptance")
        self.assertEqual(self.state(), "active")
        code, out, _ = self.verify("--status", "--json")
        self.assertIn(code, (1, 4))

    def test_edit_never_moves_a_halted_task(self):
        call(TASK, "new", "t")
        with self.store("run_halt") as st:
            task = lifecycle.active_task(st)
            lifecycle.transition(task["id"], "halted", "run_halt", store=st)
        with self.store("post_tool") as st:
            self.assertIsNone(evidence.invalidate_on_edit(self.proj, self.cfg(), ["a.py"], st=st))
        self.assertEqual(self.state(), "halted")

    def test_new_evidence_marks_the_old_invalidated(self):
        self.verdict()
        self.verify()
        self.write("a.py", "print(5)\n")
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "x")
        lg._reset_caches()
        self.verdict()
        self.verify()
        with self.store() as st:
            rows = st.rows("SELECT invalidated_at FROM evidence ORDER BY id")
        self.assertEqual(len(rows), 2)
        self.assertIsNotNone(rows[0]["invalidated_at"])
        self.assertIsNone(rows[1]["invalidated_at"])

    def test_oracle_requirement_needs_the_same_tree(self):
        with self.store("lg") as st:
            st.insert("events", {"ts": 1, "kind": "oracle_validation",
                                 "data_json": json.dumps({"tree": "x", "verdict": "pass"})})
        with self.store() as st:
            self.assertFalse(evidence.oracle_validated(st, "y"))
            self.assertTrue(evidence.oracle_validated(st, "x"))


class LocalVerifyTests(Base):
    def py(self, code):
        return '"%s" -c "%s"' % (sys.executable, code)

    def test_local_command_runs_and_passes(self):
        self.config({"ladder": {"mode": "local"}, "verify": {"commands": [
            {"name": "lint", "cmd": self.py("raise SystemExit(0)"), "rung": 0, "compiles": False}]}})
        self.commit("config")
        code, out, err = call(VERIFY, "--json")
        data = json.loads(out)
        self.assertEqual(code, 0, out + err)
        self.assertEqual(data["evidence"]["rungs"]["R0"]["source"], "command")
        self.assertEqual(data["lifecycle"], "complete")
        self.assertEqual(evidence.validate(data["evidence"]), [])

    def test_local_command_failure_fails(self):
        self.config({"ladder": {"mode": "local"}, "verify": {"commands": [
            {"name": "lint", "cmd": self.py("print('boom'); raise SystemExit(3)"), "rung": 0, "compiles": False}]}})
        self.commit("config")
        code, out, _ = call(VERIFY)
        self.assertEqual(code, 1)
        self.assertIn("lint", out)
        self.assertIn("log:", out)
        self.assertEqual(self.state(), "failed")

    def test_compiling_command_needs_the_repo_to_enable_local(self):
        marker = os.path.join(self.tmp, "ran.txt")
        cmd = self.py("open(%r, 'w').write('x')" % marker)
        self.config({"ladder": {"freshness_s": 600}, "verify": {"commands": [
            {"name": "build", "cmd": cmd, "rung": 0, "compiles": True}]}})
        self.commit("config")
        code, out, _ = call(VERIFY, "--json")
        self.assertFalse(os.path.exists(marker))
        self.assertEqual(code, 4)
        self.assertIn("local-not-enabled", json.dumps(json.loads(out)["evidence"]["rungs"]["R0"]) + out)

    def test_compiling_command_runs_when_repo_sets_local(self):
        marker = os.path.join(self.tmp, "ran.txt")
        cmd = self.py("open(%r, 'w').write('x')" % marker)
        self.config({"ladder": {"mode": "local"}, "verify": {"commands": [
            {"name": "build", "cmd": cmd, "rung": 0, "compiles": True}]}})
        self.commit("config")
        code, out, err = call(VERIFY, "--json")
        self.assertTrue(os.path.exists(marker), out + err)
        self.assertEqual(code, 0)

    def test_legacy_config_gives_r0_only(self):
        self.config({"verify": {"commands": [
            {"name": "lint", "cmd": self.py("raise SystemExit(0)"), "rung": 0, "compiles": False},
            {"name": "unit", "cmd": self.py("raise SystemExit(0)"), "rung": 2, "compiles": False}]}})
        self.commit("config")
        code, out, err = call(VERIFY, "--json")
        data = json.loads(out)
        self.assertEqual(code, 0, out + err)
        rungs = data["evidence"]["rungs"]
        self.assertEqual(rungs["R0"]["result"], "pass")
        for name in ("R1", "R2", "R3"):
            self.assertEqual((rungs[name]["result"], rungs[name]["reason"]), ("not-run", "unavailable"))
        self.assertEqual(data["evidence"]["status"], "verified@R0")

    def test_nothing_configured_exits_three(self):
        code, out, _ = call(VERIFY, "--json")
        self.assertEqual(code, 3)

    def test_for_commit_local_requires_r0(self):
        self.config({"ladder": {"mode": "local"}, "verify": {"commands": [
            {"name": "lint", "cmd": self.py("raise SystemExit(0)"), "rung": 0, "compiles": False}]}})
        self.commit("config")
        code, out, _ = call(VERIFY, "--status", "--for", "commit", "--json")
        self.assertEqual(json.loads(out)["required"], ["R0"])
        self.assertEqual(code, 4)
        call(VERIFY)
        code, out, _ = call(VERIFY, "--status", "--for", "commit", "--json")
        self.assertEqual(code, 0)

    def test_stop_at_first_failing_rung(self):
        self.git("checkout", "-q", "-b", "feature")
        self.write("a.py", "print(1)\nprint(2)\n")
        self.config({"ladder": {"mode": "local"}, "verify": {"commands": [
            {"name": "lint", "cmd": self.py("raise SystemExit(1)"), "rung": 0, "compiles": False},
            {"name": "unit", "cmd": self.py("raise SystemExit(0)"), "rung": 2, "compiles": False}]}})
        self.commit("change")
        code, out, _ = call(VERIFY, "--json")
        rungs = json.loads(out)["evidence"]["rungs"]
        self.assertEqual(rungs["R0"]["result"], "fail")
        self.assertEqual(rungs["R2"]["reason"], "earlier-rung-failed")


class TaskTests(Base):
    def new(self, *extra):
        return call(TASK, "new", "ship it", "--accept", "builds :: true", "--accept", "owner agrees", *extra)

    def terminal(self, value=True):
        return mock.patch.object(lifecycle, "_terminal", return_value=value)

    def active(self):
        with self.store("lg-task") as st:
            return lifecycle.active_task(st)

    def test_new_creates_and_projects_the_task(self):
        code, out, err = self.new("--scope", "src/**")
        self.assertEqual(code, 0, err)
        task = self.active()
        self.assertEqual([c["id"] for c in task["criteria"]], ["ac1", "ac2"])
        self.assertEqual(task["criteria"][0]["cmd"], "true")
        self.assertIsNone(task["criteria"][1]["cmd"])
        self.assertEqual(task["scope"], ["src/**"])
        self.assertEqual(self.state(), "active")
        path = os.path.join(self.proj, ".legion", "tasks", task["id"] + ".json")
        proj = json.load(open(path))
        self.assertEqual(proj["criteria_digest"], task["criteria_digest"])
        self.assertEqual(lifecycle.criteria_digest(proj["criteria"]), task["criteria_digest"])

    def test_new_replaces_an_implicit_task_silently(self):
        call(VERIFY, "--status")
        with self.store() as st:
            self.assertIsNone(lifecycle.active_task(st))
        self.write(".gate/verdicts/x", "")
        self.config({"verify": {"commands": [{"name": "t", "cmd": "true", "rung": 0, "compiles": False}]}})
        call(VERIFY)
        implicit = self.active()
        self.assertTrue(implicit["implicit"])
        self.assertTrue(implicit["id"].startswith("branch:main#"))
        code, _, err = self.new()
        self.assertEqual(code, 0, err)
        self.assertFalse(self.active()["implicit"])
        with self.store() as st:
            old = lifecycle.get_task(st, implicit["id"])
        self.assertEqual(old["status"], "closed")
        self.assertEqual(old["active"], 0)

    def test_new_over_an_explicit_task_needs_replace(self):
        self.new()
        code, _, err = call(TASK, "new", "other")
        self.assertEqual(code, 1)
        code, _, err = call(TASK, "new", "other", "--replace")
        self.assertEqual(code, 6)
        self.assertEqual(len(self.events("owner_action_refused")), 1)
        self.assertEqual(self.events("owner_action_refused")[0]["action"], "task.replace")
        with self.terminal():
            code, _, err = call(TASK, "new", "other", "--replace")
        self.assertEqual(code, 0, err)
        self.assertEqual(self.active()["title"], "other")

    def test_show_list_and_no_task(self):
        code, _, err = call(TASK, "show")
        self.assertEqual(code, 3)
        self.new()
        code, out, _ = call(TASK, "show", "--json")
        data = json.loads(out)
        self.assertEqual(code, 0)
        self.assertEqual(data["state"], "active")
        self.assertEqual(len(data["criteria"]), 2)
        code, out, _ = call(TASK, "show")
        self.assertIn("ac2  owner agrees  [manual]", out)
        code, out, _ = call(TASK, "list")
        self.assertIn("ship it", out)

    def test_confirm_is_owner_only(self):
        self.new()
        before = self.active()["criteria_digest"]
        code, _, err = call(TASK, "confirm", "ac2")
        self.assertEqual(code, 6)
        self.assertEqual(len(self.events("owner_action_refused")), 1)
        self.assertFalse(self.active()["criteria"][1].get("confirmed"))
        with self.terminal():
            code, out, err = call(TASK, "confirm", "ac2")
        self.assertEqual(code, 0, err)
        self.assertTrue(self.active()["criteria"][1]["confirmed"])
        self.assertEqual(self.active()["criteria_digest"], before)
        with self.store() as st:
            rows = st.rows("SELECT mode, status FROM signatures ORDER BY id")
        self.assertEqual([(r["mode"], r["status"]) for r in rows], [("terminal", "refused"), ("terminal", "consumed")])

    def test_confirm_refuses_a_check_criterion_and_unknown_ids(self):
        self.new()
        with self.terminal():
            self.assertEqual(call(TASK, "confirm", "ac1")[0], 1)
            self.assertEqual(call(TASK, "confirm", "ac9")[0], 1)

    def test_signed_mode_uses_the_signer(self):
        self.config({"signer": {"mode": "signed", "command": ["signer-tool"]}})
        self.new()
        grant = {"ok": True, "device": "d", "key": "k", "nonce": "n1", "signature": "sig", "issued": 1000,
                 "expires": 1060}
        with mock.patch.object(lg, "verify_signature", return_value=grant) as signer:
            code, out, err = call(TASK, "confirm", "ac2")
        self.assertEqual(code, 0, err)
        self.assertEqual(signer.call_count, 1)
        with self.store() as st:
            row = st.row("SELECT * FROM signatures")
        self.assertEqual((row["mode"], row["status"], row["action"]), ("signer", "consumed", "task.confirm"))
        self.assertEqual(len(row["action_digest"]), 64)
        with mock.patch.object(lg, "verify_signature", return_value={"ok": False, "reason": "declined"}):
            code, out, err = call(TASK, "amend", "--accept", "more")
        self.assertEqual(code, 6)
        self.assertIn("declined", err)
        with self.store() as st:
            statuses = [r["status"] for r in st.rows("SELECT status FROM signatures ORDER BY id")]
        self.assertEqual(statuses, ["consumed", "refused"])

    def test_signed_mode_does_not_accept_a_terminal(self):
        self.config({"signer": {"mode": "signed", "command": ["signer-tool"]}})
        self.new()
        with self.terminal(), mock.patch.object(lg, "verify_signature", side_effect=RuntimeError("no signer")):
            code, _, err = call(TASK, "confirm", "ac2")
        self.assertEqual(code, 6)

    def test_amend(self):
        self.new()
        before = self.active()["criteria_digest"]
        self.assertEqual(call(TASK, "amend", "--accept", "third")[0], 6)
        with self.terminal():
            self.assertEqual(call(TASK, "amend")[0], 2)
            code, _, err = call(TASK, "amend", "--accept", "third", "--drop", "ac2", "--scope", "lib/**")
        self.assertEqual(code, 0, err)
        task = self.active()
        self.assertEqual([c["id"] for c in task["criteria"]], ["ac1", "ac3"])
        self.assertNotEqual(task["criteria_digest"], before)
        self.assertEqual(task["scope"], ["lib/**"])
        proj = json.load(open(os.path.join(self.proj, ".legion", "tasks", task["id"] + ".json")))
        self.assertEqual(proj["criteria_digest"], task["criteria_digest"])
        with self.terminal():
            self.assertEqual(call(TASK, "amend", "--drop", "ac7")[0], 1)

    def test_close_needs_complete(self):
        self.new()
        code, _, err = call(TASK, "close")
        self.assertEqual(code, 1)
        code, _, err = call(TASK, "close", "--force")
        self.assertEqual(code, 6)
        with self.terminal():
            code, _, err = call(TASK, "close", "--force")
        self.assertEqual(code, 0, err)
        self.assertIsNone(self.active())
        self.assertEqual(call(TASK, "close")[0], 3)

    def test_close_a_complete_task(self):
        call(TASK, "new", "plain")
        with self.store("lg-verify") as st:
            task = lifecycle.active_task(st)
            for hop in ("verifying", "verified", "complete"):
                lifecycle.transition(task["id"], hop, "test", store=st)
        code, _, err = call(TASK, "close")
        self.assertEqual(code, 0, err)
        self.assertIsNone(self.active())
        with self.store() as st:
            self.assertEqual(lifecycle.get_task(st, task["id"])["closed_state"], "complete")

    def test_off_is_owner_only(self):
        self.new()
        self.assertEqual(call(TASK, "off")[0], 6)
        with self.terminal():
            self.assertEqual(call(TASK, "off")[0], 0)
        self.assertIsNone(self.active())

    def test_block(self):
        call(TASK, "new", "plain")
        self.assertEqual(call(TASK, "block", "waiting on the signer")[0], 0)
        self.assertEqual(self.state(), "blocked")
        with self.store() as st:
            task = lifecycle.active_task(st)
            self.assertEqual(lifecycle.history(st, task["id"])[-1]["blocker"], "waiting on the signer")
        self.assertEqual(call(TASK, "block", "again")[0], 1)
        self.assertEqual(call(TASK, "block", "  ")[0], 1)

    def test_block_refuses_a_verified_task(self):
        call(TASK, "new", "plain")
        with self.store("lg-verify") as st:
            task = lifecycle.active_task(st)
            lifecycle.transition(task["id"], "verifying", "t", store=st)
            lifecycle.transition(task["id"], "verified", "t", store=st)
        self.assertEqual(call(TASK, "block", "x")[0], 1)

    def test_findings(self):
        call(TASK, "new", "plain")
        code, out, err = call(TASK, "finding", "add", "--source", "oracle", "--path", "a.py", "--line", "1",
                              "--severity", "major", "it is wrong")
        self.assertEqual(code, 0, err)
        with self.store() as st:
            row = st.row("SELECT * FROM findings")
        self.assertEqual((row["source"], row["path"], row["line"], row["severity"], row["status"]),
                         ("oracle", "a.py", 1, "major", "open"))
        self.assertEqual(len(row["anchor_hash"]), 64)
        self.assertEqual(row["tree"], self.tree())
        self.assertEqual(call(TASK, "finding", "withdraw", str(row["id"]), "--cite", "nope")[0], 2)
        self.assertEqual(call(TASK, "finding", "withdraw", str(row["id"]), "--cite", "a.py:99")[0], 2)
        self.assertEqual(call(TASK, "finding", "withdraw", str(row["id"]), "--cite", "a.py:1")[0], 0)
        with self.store() as st:
            row = st.row("SELECT * FROM findings")
        self.assertEqual((row["status"], row["withdrawn_cite"]), ("withdrawn", "a.py:1"))
        self.assertEqual(call(TASK, "finding", "withdraw", str(row["id"]), "--cite", "a.py:1")[0], 1)
        self.assertEqual(call(TASK, "finding", "add", "--source", "oracle", "--path", "a.py", "--line", "50",
                              "--severity", "major", "x")[0], 1)
        self.assertEqual(call(TASK, "finding", "add", "--source", "me", "--path", "a.py", "--line", "1",
                              "--severity", "major", "x")[0], 2)

    def test_intent(self):
        call(TASK, "new", "plain", "--accept", "one", "--accept", "two")
        code, out, err = call(TASK, "intent", "--for", "compile", "--kind", "gate:compile", "--predict", "ac1=pass",
                              "--predict", "ac2=fail")
        self.assertEqual(code, 0, err)
        with self.store() as st:
            row = st.row("SELECT * FROM run_records")
        self.assertEqual((row["type"], row["purpose"], row["kind"], row["status"]),
                         ("intent", "compile", "gate:compile", "open"))
        self.assertEqual(json.loads(row["predictions_json"]), {"ac1": "pass", "ac2": "fail"})
        self.assertEqual(row["commit_sha"], self.git("rev-parse", "HEAD"))
        self.assertEqual(row["repo_key"], lifecycle.repo_key(self.proj))
        self.assertEqual(call(TASK, "intent", "--for", "compile", "--kind", "k", "--predict", "ac1=maybe")[0], 2)
        self.assertEqual(call(TASK, "intent", "--for", "compile", "--kind", "k", "--predict", "ac9=pass")[0], 1)
        self.assertEqual(call(TASK, "intent", "--for", "deploy", "--kind", "k")[0], 2)

    def test_flags(self):
        for argv in (["bogus"], [], ["new"], ["new", "t", "--force"], ["finding"], ["after-failure"]):
            self.assertEqual(call(TASK, *argv)[0], 2, argv)


class AfterFailureTests(ManagedBase):
    own_verifier = False

    def setUp(self):
        super().setUp()
        if self.own_verifier:
            patcher = mock.patch.object(TASK, "_verifier", return_value=None)
            patcher.start()
            self.addCleanup(patcher.stop)

    def failed_run(self, commit, kind="gate:compile"):
        return self.run_row(status="failed", exit_code=1, commit_sha=commit,
                            tree=self.git("rev-parse", commit + "^{tree}"), kind=kind, job_id="job-f",
                            nonce="n-f", request_digest="d-f")

    def halted(self):
        call(TASK, "new", "plain")
        with self.store("run_halt") as st:
            task = lifecycle.active_task(st)
            lifecycle.transition(task["id"], "halted", "run_halt: failed run", store=st)

    def records(self):
        with self.store() as st:
            return st.rows("SELECT * FROM run_records ORDER BY id")

    def test_static_record_is_accepted_and_reopens_the_task(self):
        failed = self.git("rev-parse", "HEAD")
        self.verdict(status="fail", scans=[{"id": "AA18", "status": "fail"}])
        run = self.failed_run(failed)
        self.halted()
        self.assertEqual(self.state(), "halted")
        code, out, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#12", "--cause",
                              "the scan reads a path the gate does not copy", "--static", "AA18")
        self.assertEqual(code, 0, out + err)
        rows = self.records()
        self.assertEqual([(r["type"], r["status"]) for r in rows], [("after_failure", "accepted"),
                                                                    ("plan_failure", "accepted")])
        self.assertEqual(rows[1]["static_check_id"], "AA18")
        self.assertEqual(rows[0]["class"], "static")
        self.assertEqual(self.state(), "active")

    def test_static_record_for_a_scan_that_did_not_fail_is_rejected(self):
        failed = self.git("rev-parse", "HEAD")
        self.verdict(status="fail", scans=[{"id": "AA18", "status": "fail"}])
        run = self.failed_run(failed)
        self.halted()
        code, out, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#12", "--cause", "c",
                              "--static", "AA99")
        self.assertEqual(code, 7)
        self.assertIn("AA99", err)
        rows = self.records()
        self.assertEqual([(r["type"], r["status"]) for r in rows], [("after_failure", "rejected")])
        self.assertTrue(rows[0]["reject_reason"])
        self.assertEqual(self.state(), "halted")

    def test_static_record_without_a_verdict_is_rejected(self):
        failed = self.git("rev-parse", "HEAD")
        run = self.failed_run(failed)
        self.halted()
        code, _, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#12", "--cause", "c",
                            "--static", "AA18")
        self.assertEqual(code, 7)
        self.assertEqual(self.state(), "halted")

    def test_run_that_did_not_fail_is_rejected(self):
        if not self.own_verifier:
            self.skipTest("the run_halt verifier does not read the run status")
        failed = self.git("rev-parse", "HEAD")
        self.verdict(status="fail", scans=[{"id": "AA18", "status": "fail"}])
        run = self.run_row(status="succeeded", commit_sha=failed)
        code, _, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#12", "--cause", "c",
                            "--static", "AA18")
        self.assertEqual(code, 7)

    def test_missing_run_exits_one(self):
        self.assertEqual(call(TASK, "after-failure", "--run", "77", "--issue", "#1", "--cause", "c",
                              "--static", "AA18")[0], 1)

    def submitted_run(self, status="submitted", **extra):
        commit = self.git("rev-parse", "HEAD")
        return self.run_row(status=status, commit_sha=commit, tree=self.git("rev-parse", commit + "^{tree}"),
                            kind="ci", job_id="job-" + status, nonce="n-" + status, request_digest="d-" + status, **extra)

    def run_status(self, run):
        with self.store() as st:
            return st.row("SELECT status, outcome, reason, result_at FROM runs WHERE id = ?", (run,))

    def test_a_cancelled_submitted_run_is_closed_without_an_after_failure_record(self):
        run = self.submitted_run()
        code, out, err = call(TASK, "after-failure", "--run", str(run), "--cancelled", "--issue", "#12",
                              "--cause", "the run was cancelled by hand")
        self.assertEqual(code, 0, out + err)
        self.assertIn("closed as cancelled", out)
        row = self.run_status(run)
        self.assertEqual((row["status"], row["outcome"]), ("cancelled", "cancelled"))
        self.assertIn("#12", row["reason"])
        self.assertIsNotNone(row["result_at"])
        self.assertEqual(self.records(), [])
        self.assertEqual(call(TASK, "after-failure", "--run", str(run), "--cancelled", "--issue", "#12",
                              "--cause", "again")[0], 0)

    def test_cancelling_a_run_that_has_a_result_is_refused(self):
        failed = self.git("rev-parse", "HEAD")
        for run in (self.failed_run(failed), self.submitted_run("succeeded", exit_code=0)):
            code, _, err = call(TASK, "after-failure", "--run", str(run), "--cancelled", "--issue", "#12",
                                "--cause", "x")
            self.assertEqual(code, 7, err)
            self.assertIn("not a submitted run", err)

    def test_cancelled_takes_only_run_issue_and_cause(self):
        run = self.submitted_run()
        for extra in (["--static", "AA18"], ["--receipt", "r"], ["--fix", "abcdef1"]):
            self.assertEqual(call(TASK, "after-failure", "--run", str(run), "--cancelled", "--issue", "#12",
                                  "--cause", "x", *extra)[0], 2, extra)
        self.assertEqual(call(TASK, "after-failure", "--run", str(run), "--cancelled", "--issue", "bad",
                              "--cause", "x")[0], 2)
        self.assertEqual(self.run_status(run)["status"], "submitted")

    def test_intent_names_the_repo_and_sha_of_a_dispatch(self):
        sha = "0123456789ABCDEF0123456789abcdef01234567"
        code, out, err = call(TASK, "intent", "--for", "package", "--kind", "ci", "--repo", "Acme/Web", "--sha", sha)
        self.assertEqual(code, 0, out + err)
        row = self.records()[0]
        self.assertEqual((row["repo_key"], row["commit_sha"]), (checks.slug_key("acme/web"), sha.lower()))
        for extra in (["--repo", "acme/web"], ["--sha", sha], ["--repo", "nonsense", "--sha", sha],
                      ["--repo", "acme/web", "--sha", "zz"]):
            code, _, err = call(TASK, "intent", "--for", "package", "--kind", "ci", *extra)
            self.assertEqual(code, 2, extra)
            self.assertIn("--repo is owner/name", err)

    def test_bad_arguments_exit_two(self):
        failed = self.git("rev-parse", "HEAD")
        run = str(self.failed_run(failed))
        base = ["after-failure", "--run", run]
        cases = [
            base + ["--issue", "12", "--cause", "c", "--static", "AA18"],
            base + ["--issue", "#12", "--cause", "", "--static", "AA18"],
            base + ["--issue", "#12", "--cause", "c"],
            base + ["--issue", "#12", "--cause", "c", "--static", "AA18", "--no-static", "STOP"],
            base + ["--issue", "#12", "--cause", "c", "--no-static", "STOP", "--fix", "abcdef1"],
            base + ["--issue", "#12", "--cause", "c", "--no-static", "STOP", "--receipt", "r.json"],
            base + ["--issue", "#12", "--cause", "c", "--no-static", "NOPE", "--receipt", "r.json",
                    "--fix", "abcdef1"],
            base + ["--issue", "#12", "--cause", "c", "--no-static", "STOP", "--receipt", "r.json", "--fix", "zz"],
        ]
        for argv in cases:
            self.assertEqual(call(TASK, *argv)[0], 2, argv)
        self.assertEqual(self.records(), [])

    def test_no_static_record_with_a_local_fix(self):
        failed = self.git("rev-parse", "HEAD")
        run = self.failed_run(failed)
        receipt = self.receipt("evidence-1", tree=self.tree(), job="job-r")
        self.write("a.py", "print(2)\n")
        fix = self.commit("fix")
        self.halted()
        code, out, err = call(TASK, "after-failure", "--run", str(run), "--issue", "org/repo#7", "--cause",
                              "the job did not cover the case", "--no-static", "JOB_GAP", "--receipt", receipt,
                              "--fix", fix)
        self.assertEqual(code, 0, out + err)
        rows = self.records()
        self.assertEqual([(r["type"], r["status"], r["class"]) for r in rows],
                         [("after_failure", "accepted", "no-static-check")])
        self.assertEqual(json.loads(rows[0]["receipts_json"]), [receipt])
        self.assertEqual(rows[0]["fix_commit"], fix)
        self.assertEqual(self.state(), "active")

    def test_no_static_record_needs_a_descendant_fix(self):
        if not self.own_verifier:
            self.skipTest("the run_halt verifier accepts the failed commit itself as the fix")
        failed = self.git("rev-parse", "HEAD")
        run = self.failed_run(failed)
        receipt = self.receipt("evidence-1", job="job-r")
        code, _, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#7", "--cause", "c",
                            "--no-static", "STOP", "--receipt", receipt, "--fix", failed)
        self.assertEqual(code, 7)
        self.assertRegex(err, "fix commit")

    def test_no_static_record_needs_a_verified_receipt(self):
        failed = self.git("rev-parse", "HEAD")
        run = self.failed_run(failed)
        receipt = self.receipt("evidence-1", sig="forged", job="job-r")
        self.write("a.py", "print(2)\n")
        fix = self.commit("fix")
        code, _, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#7", "--cause", "c",
                            "--no-static", "CACHE_MISS", "--receipt", receipt, "--fix", fix)
        self.assertEqual(code, 7)
        self.assertRegex(err, "did not verify|does not verify")
        code, _, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#7", "--cause", "c",
                            "--no-static", "CACHE_MISS", "--receipt", ".gate/receipts/missing.json", "--fix", fix)
        self.assertEqual(code, 7)
        self.assertIn("does not exist", err)

    def gate_repo(self):
        other = os.path.join(self.tmp, "gate-repo")
        os.makedirs(other)
        self.git("init", "-q", "-b", "main", cwd=other)
        self.write("lib.py", "x = 1\n", cwd=other)
        self.write(".legion/.gitignore", "logs/\nhandoff/\n", cwd=other)
        self.write(".legion/config.json", json.dumps(self.managed_tree()), cwd=other)
        sha = self.commit("gate fix", cwd=other)
        with mock.patch.dict(os.environ, {"LEGION_PROJECT_DIR": other}):
            lg._reset_caches()
            self.write(".gate/verdicts/%s.json" % sha, json.dumps({
                "schema": "rightkit.class-a-verdict/1", "commit": sha,
                "tree": self.git("rev-parse", "HEAD^{tree}", cwd=other), "repoKey": "k", "workspace": "w",
                "status": "pass", "scans": [{"id": "AA01", "status": "pass"}]}), cwd=other)
            code, out, err = call(VERIFY, "--json")
            self.assertEqual(code, 0, out + err)
        lg._reset_caches()
        return other, sha

    def test_fix_in_another_repository(self):
        if not self.own_verifier:
            self.skipTest("covered for the run_halt verifier by the next test")
        failed = self.git("rev-parse", "HEAD")
        run = self.failed_run(failed)
        receipt = self.receipt("evidence-1", job="job-r")
        other, sha = self.gate_repo()
        short = sha[:9]
        code, out, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#7", "--cause", "c",
                              "--no-static", "JOB_GAP", "--receipt", receipt, "--fix", "gate-repo@" + short)
        self.assertEqual(code, 0, out + err)
        self.assertEqual(self.records()[0]["fix_commit"], "gate-repo@" + short)

    def test_fix_in_another_repository_through_run_halt(self):
        if self.own_verifier:
            self.skipTest("covered for the own verifier by the previous test")
        failed = self.git("rev-parse", "HEAD")
        run = self.failed_run(failed)
        receipt = self.receipt("evidence-1", job="job-r")
        other, sha = self.gate_repo()
        env = dict(os.environ)
        env.pop("LEGION_PROJECT_DIR")
        here = os.getcwd()
        self.addCleanup(os.chdir, here)
        os.chdir(self.proj)
        with mock.patch.dict(os.environ, env, clear=True):
            lg._reset_caches()
            code, out, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#7", "--cause", "c",
                                  "--no-static", "JOB_GAP", "--receipt", receipt, "--fix", "gate-repo@" + sha[:9])
        self.assertEqual(code, 0, out + err)

    def test_fix_in_another_repository_is_checked_where_it_lives(self):
        if not self.own_verifier:
            self.skipTest("the run_halt verifier is exercised only with LEGION_PROJECT_DIR unset")
        failed = self.git("rev-parse", "HEAD")
        run = self.failed_run(failed)
        receipt = self.receipt("evidence-1", job="job-r")
        other = os.path.join(self.tmp, "gate-repo")
        os.makedirs(other)
        self.git("init", "-q", "-b", "main", cwd=other)
        self.write("lib.py", "x = 1\n", cwd=other)
        sha = self.commit("gate fix", cwd=other)
        code, _, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#7", "--cause", "c",
                            "--no-static", "JOB_GAP", "--receipt", receipt, "--fix", "gate-repo@" + sha[:9])
        self.assertEqual(code, 7)
        self.assertIn("no valid evidence", err)
        code, _, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#7", "--cause", "c",
                            "--no-static", "JOB_GAP", "--receipt", receipt, "--fix", "missing-repo@abcdef1")
        self.assertEqual(code, 7)
        self.assertIn("was not found", err)
        code, _, err = call(TASK, "after-failure", "--run", str(run), "--issue", "#7", "--cause", "c",
                            "--no-static", "JOB_GAP", "--receipt", receipt, "--fix", "gate-repo@abcdef1")
        self.assertEqual(code, 7)
        self.assertIn("does not exist", err)

    def test_check_helpers(self):
        self.assertEqual(evidence.check_after_failure_args(issue="a/b#1", cause="c", static="AA1", no_static=None,
                                                           receipts=[], fix=None), [])
        self.assertTrue(evidence.check_after_failure_args(issue="a/b#1", cause="c", static=None, no_static=None,
                                                          receipts=[], fix=None))
        self.assertEqual(evidence.check_after_failure_args(issue="#1", cause="c", static=None, no_static="STOP",
                                                           receipts=["r"], fix="org/repo@abcdef1"), [])


class AfterFailureOwnVerifierTests(AfterFailureTests):
    own_verifier = True


if __name__ == "__main__":
    unittest.main()
