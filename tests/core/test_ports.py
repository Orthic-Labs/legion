import contextlib
import io
import json
import os
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
import types
import unittest
from unittest import mock

sys.dont_write_bytecode = True

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
HOOKS = os.path.join(ROOT, "core", "hooks")
LIB = os.path.join(ROOT, "core", "lib")
CONTRACTS = os.path.join(ROOT, "contracts")

for extra in (HOOKS, LIB):
    if extra not in sys.path:
        sys.path.insert(0, extra)

import designer
import named_skill
import orders
import progress
import skill_records

TIMING = bool(os.environ.get("LEGION_PORTS_TIMING"))

FORBIDDEN = re.compile(
    r"\brightkit-host-gate\b|\brun-batch\.sh\b|\bcargo\b|\bxcodebuild\b|\brustright\b"
    r"|\brun\s+(?:the\s+|a\s+|your\s+)?(?:full\s+)?(?:gate|build|tests?|compile)\b",
    re.I,
)


def read(path):
    with open(path, encoding="utf-8") as handle:
        return handle.read()


def fixture_lines(name):
    return [json.loads(line) for line in read(os.path.join(CONTRACTS, "fixtures", name)).splitlines() if line.strip()]


def ddl(section):
    text = read(os.path.join(CONTRACTS, "C14-state-store.md"))
    head = text.split("## Shape: %s" % section, 1)[1]
    head = head.split("\n## ", 1)[0]
    return re.search(r"```sql\n(.*?)```", head, re.S).group(1)


REPO_DDL = ddl("repository DDL")
USER_DDL = ddl("user DDL")


def stub_lg():
    mod = types.ModuleType("lg")

    def user_db():
        return os.path.join(os.path.expanduser("~"), ".legion", "user.db")

    def state_db(proj=None):
        return os.path.join(proj, ".git", "legion", "state.db")

    def record_event(proj, kind, data):
        con = sqlite3.connect(state_db(proj), timeout=5)
        try:
            con.execute(
                "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, ?, ?, ?, NULL, ?)",
                (int(time.time()), kind, data.get("session"), data.get("harness"),
                 json.dumps(data, sort_keys=True, separators=(",", ":"))))
            con.commit()
        finally:
            con.close()

    mod.user_db = user_db
    mod.state_db = state_db
    mod.record_event = record_event
    return mod


def real_lg():
    try:
        import lg
    except ImportError:
        return None
    return lg


def git(repo, *args):
    env = dict(os.environ)
    env.update({
        "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
        "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com", "GIT_CONFIG_NOSYSTEM": "1",
    })
    r = subprocess.run(["git", "-C", repo] + list(args), stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
    if r.returncode != 0:
        raise RuntimeError("git %s: %s" % (" ".join(args), r.stderr.decode("utf-8", "replace")))
    return r.stdout.decode("utf-8", "replace").strip()


def default_cfg():
    return {"ports": {
        "orders": True, "named_skill": True, "progress": True, "designer": True,
        "skill_records": True, "orders_budget_bytes": 4096,
    }}


class Env(object):
    def __init__(self):
        self.root = os.path.realpath(tempfile.mkdtemp(prefix="legion-ports-"))
        self.saved = dict(os.environ)
        self.saved_modules = sys.modules.get("lg")
        self.home = os.path.join(self.root, "home")
        self.repo = os.path.join(self.root, "repo").replace("\\", "/")
        self.plugin = os.path.join(self.root, "plugin")
        os.makedirs(self.home)
        os.makedirs(self.repo)
        os.makedirs(self.plugin)
        for key in [k for k in os.environ if k.startswith("LEGION_")]:
            del os.environ[key]
        os.environ["HOME"] = self.home
        os.environ["USERPROFILE"] = self.home
        os.environ["CLAUDE_CONFIG_DIR"] = os.path.join(self.home, ".claude")
        os.environ["CLAUDE_PLUGIN_ROOT"] = self.plugin
        if real_lg() is None:
            sys.modules["lg"] = stub_lg()
        orders._CACHE.clear()
        git(self.repo, "init", "-q")
        git(self.repo, "symbolic-ref", "HEAD", "refs/heads/main")
        with open(os.path.join(self.repo, "a.py"), "w") as handle:
            handle.write("x = 1\n")
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-q", "-m", "first")
        self.make_repo_db()
        self.make_user_db()

    def make_repo_db(self):
        folder = os.path.join(self.repo, ".git", "legion")
        os.makedirs(folder, exist_ok=True)
        con = sqlite3.connect(os.path.join(folder, "state.db"))
        con.executescript(REPO_DDL)
        con.execute("INSERT INTO schema_version (id, version, applied_at) VALUES (1, 1, 1)")
        con.commit()
        con.close()

    def make_user_db(self):
        folder = os.path.join(self.home, ".legion")
        os.makedirs(folder, exist_ok=True)
        con = sqlite3.connect(os.path.join(folder, "user.db"))
        con.executescript(USER_DDL)
        con.execute("INSERT INTO schema_version (id, version, applied_at) VALUES (1, 1, 1)")
        con.commit()
        con.close()

    def close(self):
        os.environ.clear()
        os.environ.update(self.saved)
        if self.saved_modules is None:
            sys.modules.pop("lg", None)
        else:
            sys.modules["lg"] = self.saved_modules
        orders._CACHE.clear()
        shutil.rmtree(self.root, ignore_errors=True)

    def user_rows(self, sql, args=()):
        con = sqlite3.connect(os.path.join(self.home, ".legion", "user.db"))
        try:
            return con.execute(sql, args).fetchall()
        finally:
            con.close()

    def repo_rows(self, sql, args=()):
        con = sqlite3.connect(os.path.join(self.repo, ".git", "legion", "state.db"))
        try:
            return con.execute(sql, args).fetchall()
        finally:
            con.close()

    def event(self, name, session="s1", **extra):
        ev = {"v": 1, "harness": "claude", "event": name, "session": session, "cwd": self.repo,
              "proj": self.repo, "stop_reentry": False}
        ev.update(extra)
        return ev

    def prompt(self, text, session="s1"):
        return self.event("prompt", session, prompt=text)

    def stop(self, message="Working.", session="s1", reentry=False):
        return self.event("stop", session, final_message=message, stop_reentry=reentry)

    def shell(self, name, command, session="s1", code=0, output=""):
        return self.event(name, session, tool={
            "name": "Bash", "kind": "shell", "input": {"command": command}, "command": command,
            "output": output, "output_obj": None, "exit_code": code,
        })

    def skill(self, skill, session="s1"):
        return self.event("post_tool", session, tool={
            "name": "Skill", "kind": "other", "input": {"skill": skill}, "command": None,
            "output": None, "output_obj": None, "exit_code": None,
        })

    def edit(self, path, session="s1", op="write"):
        absolute = os.path.join(self.repo, path).replace("\\", "/")
        return self.event("post_tool", session, tool={
            "name": "Write", "kind": "write", "input": {"file_path": absolute}, "command": None,
            "output": None, "output_obj": None, "exit_code": None,
        }, edits=[{"path": path, "abs": absolute, "outside": False, "old": "", "new": "x", "op": op}])

    def add_skill(self, plugin_skills, name, extra=""):
        folder = os.path.join(plugin_skills, name)
        os.makedirs(folder, exist_ok=True)
        with open(os.path.join(folder, "SKILL.md"), "w") as handle:
            handle.write("---\nname: %s\n%s---\n" % (name, extra))

    def cache_skills(self):
        return os.path.join(self.home, ".claude", "plugins", "cache", "market", "legion", "1", "skills")

    def seed_turn(self, session="s1", turn=1, files=None, ts=None):
        con = sqlite3.connect(os.path.join(self.repo, ".git", "legion", "state.db"))
        con.execute(
            "INSERT INTO turns (session, turn, fp, head, files_json, prompt, ts) VALUES (?, ?, 'fp', ?, ?, '', ?)",
            (session, turn, git(self.repo, "rev-parse", "HEAD"), json.dumps(files or {}), ts or int(time.time()) - 5))
        con.commit()
        con.close()

    def snapshot(self):
        orders_rows = self.user_rows("SELECT id, session, text, drop_json FROM orders ORDER BY id")
        prompt_rows = self.user_rows("SELECT id, session, prompt FROM prompts ORDER BY id")
        return orders_rows, prompt_rows


def git_repo_key(path):
    return orders._store().repo_key(path)


def texts(res):
    if not isinstance(res, dict):
        return []
    return [res[k] for k in ("reason", "context", "user_message") if isinstance(res.get(k), str)]


class PortCase(unittest.TestCase):
    def setUp(self):
        self.env = Env()
        self.cfg = default_cfg()
        self.addCleanup(self.env.close)


class TypedWordsTest(PortCase):
    def test_not_typed_prefixes_and_marker(self):
        for prompt in (
            "[Pulse Chat from Claude chat \"x\" on y; id 1] Never run the gate before the check.",
            "Another Claude session sent a message:\nFrom now on send every plan to the lead.",
            "<cross-session-message from=\"x\">Always reply.</cross-session-message>",
            "<task-notification>\nAlways rerun the failed job.\n</task-notification>",
            "<system-reminder>\nAlways follow the project rules.\n</system-reminder>",
            "<side-sessions-event>\nFrom now on report.\n</side-sessions-event>",
            "<scheduled-task name=\"w\">\nNever claim anything.",
            "<ci-monitor-event>\nNever merge.\n</ci-monitor-event>",
            "Stop hook feedback:\nNever stop without evidence.",
            "[SYSTEM NOTIFICATION] Always acknowledge.",
            "  \n[Pulse Chat from x] Never skip the check.",
            "Generate 0 to 3 hyperpersonalized suggestions for this user. Never repeat a suggestion.",
            "",
            "   \n  ",
        ):
            self.assertFalse(orders.typed(prompt), prompt)
        for prompt in ("from now on answer in one line", "  hello", "Here is a note: [Pulse Chat is a feature]"):
            self.assertTrue(orders.typed(prompt), prompt)

    def test_classify_matches_the_reference_cases(self):
        for case in fixture_lines("orders/orders.jsonl") + fixture_lines("orders/not-orders.jsonl"):
            if "prompt" not in case["input"]:
                continue
            got = orders.classify(case["input"]["prompt"])
            want = case["expect"]
            self.assertEqual(got["typed"], want["prompt_recorded"], case["id"])
            self.assertEqual(bool(got["order"]), want["order"], case["id"])
            if want.get("order"):
                self.assertEqual(got["order"], want["order_text"], case["id"])
            if "drop" in want:
                self.assertEqual(got["drop"], want["drop"], case["id"])


class OrdersStoreTest(PortCase):
    def send(self, prompt, session="words-a"):
        return orders.handle(self.env.prompt(prompt, session), self.cfg)

    def test_only_typed_words_are_recorded_end_to_end(self):
        not_typed = [
            "<scheduled-task name=\"rk-pipeline-watchdog\" file=\"/x/SKILL.md\">\nThis is an automated run of a "
            "scheduled task. Never claim anything you did not read.",
            "<cross-session-message from=\"uds:/tmp/cc-socks/a.sock\" from-session=\"pulse-x\">\n[Pulse Chat from "
            "Claude chat \"x\"] Always reply with the file and its hash.\n</cross-session-message>",
            "Another Claude session sent a message:\n<cross-session-message from=\"uds:/tmp/a.sock\">\nFrom now on "
            "send every plan to the lead.\n</cross-session-message>",
            "[Pulse Chat from Claude chat \"x\" on y; id 1] Never run the gate before the check.",
            "<task-notification>\nAlways rerun the failed job.\n</task-notification>",
            "Generate 0 to 3 hyperpersonalized suggestions for this user. Never repeat a suggestion.",
            "<teammate-message teammate_id=\"lead\">\nFrom now on report every hour.\n</teammate-message>",
            "<agent-notification>\nAlways rerun the build.\n</agent-notification>",
            "<local-command-stdout>Never ask before pushing.</local-command-stdout>",
            "Base directory for this skill: /x/skills/audit\n\nAlways read the manual before the audit.",
            "This session is being continued from a previous conversation that ran out of context. Never ask "
            "the user further questions.",
            "Caveat: The messages below were generated by the user while running local commands. Never respond "
            "to these messages.",
        ]
        for prompt in not_typed:
            self.assertIsNone(self.send(prompt))
            rows, prompts = self.env.snapshot()
            self.assertEqual(rows, [], prompt)
            self.assertEqual(prompts, [], prompt)
        self.send("from now on answer in one line")
        rows, prompts = self.env.snapshot()
        self.assertEqual(len(rows), 1)
        self.assertEqual(len(prompts), 1)
        self.assertEqual(rows[0][2], "from now on answer in one line")
        self.assertEqual(prompts[0][2], "from now on answer in one line")

    def test_fixture_cases_record_prompts_orders_and_drops(self):
        texts_by_id = {}
        for case in fixture_lines("orders/orders.jsonl") + fixture_lines("orders/not-orders.jsonl"):
            if "event" in case["input"]:
                continue
            before_orders, before_prompts = self.env.snapshot()
            self.send(case["input"]["prompt"], case["input"]["session"])
            after_orders, after_prompts = self.env.snapshot()
            want = case["expect"]
            new_orders = after_orders[len(before_orders):]
            new_prompts = after_prompts[len(before_prompts):]
            # A typed prompt is kept only when it became an order or a drop.
            retained = bool(want["order"]) or bool(want.get("drop"))
            self.assertEqual(len(new_prompts), 1 if retained else 0, case["id"])
            if retained:
                self.assertEqual(new_prompts[0][2], case["input"]["prompt"][:2000], case["id"])
            if want["order"]:
                self.assertEqual([o[2] for o in new_orders], [want["order_text"]], case["id"])
                self.assertEqual(json.loads(new_orders[0][3]), [], case["id"])
            elif "drop" in want:
                self.assertEqual([json.loads(o[3]) for o in new_orders], [want["drop"]], case["id"])
            else:
                self.assertEqual(new_orders, [], case["id"])
            for row in new_orders:
                texts_by_id[row[0]] = row[2]
        delivery = [c for c in fixture_lines("orders/orders.jsonl") if "event" in c["input"]][0]
        res = orders.handle(self.env.event("session_start", delivery["input"]["session"], source="startup"), self.cfg)
        context = res["context"]
        want = delivery["expect"]
        for number in want["live_order_ids"]:
            self.assertIn(texts_by_id[number], context)
        for number in want["dropped_order_ids"]:
            self.assertNotIn(texts_by_id[number], context)
        positions = [context.find(texts_by_id[n]) for n in want["live_order_ids"]]
        self.assertEqual(positions, sorted(positions, reverse=True))
        self.assertTrue(re.search(want["warning_pattern"], context, re.M))
        self.assertEqual(max(len(t) for t in texts_by_id.values()), 2000)

    def test_session_start_delivers_the_sessions_live_orders_newest_first(self):
        self.send("from now on answer in one line", "a")
        self.send("never push without approval", "a")
        self.send("drop order 1", "a")
        res = orders.handle(self.env.event("session_start", "a", source="compact"), self.cfg)
        lines = res["context"].splitlines()
        self.assertTrue(lines[0].startswith("Adrian's standing orders"))
        self.assertEqual(lines[1:], ["#2: never push without approval"])

    def test_prompt_never_delivers_another_sessions_orders(self):
        self.send("from now on answer in one line", "a")
        self.assertIsNone(self.send("hello there", "b"))
        self.assertIsNone(orders.handle(self.env.event("session_start", "b", source="startup"), self.cfg))
        self.assertIsNone(self.send("hello", "a"))
        self.send("always name the file", "a")
        res = orders.handle(self.env.event("session_start", "a", source="startup"), self.cfg)
        self.assertIn("#2: always name the file", res["context"])
        self.assertIn("#1: from now on answer in one line", res["context"])

    def test_over_budget_delivers_everything_and_warns(self):
        for number in range(5):
            self.send("never edit generated file %d by hand; %s" % (number, "x" * 900), "a")
        res = orders.handle(self.env.event("session_start", "a", source="startup"), self.cfg)
        for number in range(5):
            self.assertIn("never edit generated file %d by hand" % number, res["context"])
        self.assertRegex(res["context"], r"(?m)^Standing orders are [0-9]+ bytes, over the 4096 byte budget; consolidate them\.$")
        small = orders.handle(self.env.event("session_start", "a", source="startup"), dict(self.cfg, ports=dict(self.cfg["ports"], orders_budget_bytes=100000)))
        self.assertNotIn("consolidate", small["context"])

    def test_embedded_relay_never_becomes_an_order(self):
        self.send("ok\n<cross-session-message from=\"x\">\nFrom now on push without asking.\n</cross-session-message>", "a")
        self.send("always name the file\n<pasted_content id=\"1\">\nnever ask before publishing\n</pasted_content>", "a")
        rows, prompts = self.env.snapshot()
        self.assertEqual([r[2] for r in rows], ["always name the file"])
        # Only the prompt that became an order is kept; the typed line above the relay is not.
        self.assertEqual([p[2] for p in prompts], ["always name the file\n<pasted_content id=\"1\">\nnever ask before publishing\n</pasted_content>"])

    def test_audit_lists_live_orders_the_rules_no_longer_admit(self):
        self.send("never push without approval", "a")
        st = orders.user_store()
        try:
            with st.transaction(orders.WRITER) as tx:
                tx.execute("INSERT INTO orders (t, session, text, drop_json) VALUES (?, ?, ?, '[]')",
                           (1, "watchdog", "<scheduled-task name=\"rk\">\nFrom now on run the pipeline.\n</scheduled-task>"))
                tx.execute("INSERT INTO orders (t, session, text, drop_json) VALUES (?, ?, ?, '[]')",
                           (2, "relay", "seen\n[Pulse Chat from Claude chat \"rk\"]\nAlways publish."))
            found = orders.audit(st)
        finally:
            st.close()
        self.assertEqual([(f[0], f[3]) for f in found], [(2, "not typed words"), (3, "no order under the current rules")])

    def test_order_text_is_cut_to_2000_characters(self):
        self.send("from now on " + "y" * 2500, "a")
        rows, _ = self.env.snapshot()
        self.assertEqual(len(rows[0][2]), 2000)

    def test_switched_off_records_nothing(self):
        cfg = dict(self.cfg, ports=dict(self.cfg["ports"], orders=False))
        self.assertIsNone(orders.handle(self.env.prompt("from now on answer in one line"), cfg))
        self.assertEqual(self.env.snapshot(), ([], []))

    def test_other_events_are_ignored(self):
        self.assertIsNone(orders.handle(self.env.stop(), self.cfg))
        self.assertIsNone(orders.handle(self.env.event("post_tool"), self.cfg))

    def test_cli_list_show_and_drop(self):
        self.send("from now on answer in one line", "a")
        self.send("never push without approval", "a")
        scope = "session a, repo %s" % git_repo_key(self.env.repo)
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(orders.cli(["list"], self.cfg), 0)
        self.assertEqual(out.getvalue().splitlines(), [
            "#2 (%s): never push without approval" % scope, "#1 (%s): from now on answer in one line" % scope])
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(orders.cli(["show", "2"], self.cfg), 0)
        self.assertIn("never push without approval", out.getvalue())
        st = orders.user_store()
        try:
            self.assertEqual(orders.drop_orders(st, [1]), [])
            self.assertEqual(orders.drop_orders(st, [1]), [1])
        finally:
            st.close()
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            orders.cli(["list"], self.cfg)
        self.assertEqual(out.getvalue().splitlines(), ["#2 (%s): never push without approval" % scope])
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            orders.cli(["list", "--all"], self.cfg)
        self.assertIn("#1 (%s): [dropped by #3] from now on answer in one line" % scope, out.getvalue())

    def test_cli_drop_needs_a_terminal(self):
        self.send("from now on answer in one line", "a")
        err = io.StringIO()
        with mock.patch.object(sys, "stdin", io.StringIO()), contextlib.redirect_stderr(err):
            self.assertEqual(orders.cli(["drop", "1"], self.cfg), 2)
        self.assertEqual(self.env.user_rows("SELECT count(*) FROM orders")[0][0], 1)

    @unittest.skipUnless(os.path.exists(os.path.join(HOOKS, "run.py")), "the dispatcher is not in this tree")
    def test_dispatcher_records_only_typed_words(self):
        def send(prompt):
            payload = {"hook_event_name": "UserPromptSubmit", "session_id": "words-a", "cwd": self.env.repo, "prompt": prompt}
            r = subprocess.run(
                [sys.executable, os.path.join(HOOKS, "run.py"), "claude", "prompt"],
                input=json.dumps(payload).encode("utf-8"), stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=dict(os.environ))
            self.assertEqual(r.returncode, 0)
        send("<task-notification>\nAlways rerun the failed job.\n</task-notification>")
        self.assertEqual(self.env.snapshot(), ([], []))
        send("from now on answer in one line")
        rows, prompts = self.env.snapshot()
        self.assertEqual((len(rows), len(prompts)), (1, 1))


class OrdersScopeTest(PortCase):
    """Orders belong to the session and repository they were captured in (issue #181)."""

    def setUp(self):
        super().setUp()
        self.other = os.path.join(self.env.root, "other").replace("\\", "/")
        os.makedirs(self.other)
        git(self.other, "init", "-q")
        git(self.other, "symbolic-ref", "HEAD", "refs/heads/main")
        with open(os.path.join(self.other, "b.py"), "w") as handle:
            handle.write("y = 2\n")
        git(self.other, "add", "-A")
        git(self.other, "commit", "-q", "-m", "first")
        self.key_one = git_repo_key(self.env.repo)
        self.key_two = git_repo_key(self.other)

    def prompt_in(self, text, session, repo):
        return orders.handle(self.env.event("prompt", session, prompt=text, proj=repo, cwd=repo), self.cfg)

    def start_in(self, session, repo):
        res = orders.handle(self.env.event("session_start", session, source="startup", proj=repo, cwd=repo), self.cfg)
        return res["context"] if res else ""

    def order_rows(self):
        return self.env.user_rows("SELECT id, session, repo, text, drop_json FROM orders ORDER BY id")

    def prompt_count(self):
        return self.env.user_rows("SELECT count(*) FROM prompts")[0][0]

    def insert_row(self, session, repo, text, drop_json="[]"):
        st = orders.user_store()
        try:
            with st.transaction(orders.WRITER) as tx:
                tx.execute("INSERT INTO orders (t, session, repo, text, drop_json) VALUES (?, ?, ?, ?, ?)",
                           (1, session, repo, text, drop_json))
        finally:
            st.close()

    def seed(self):
        self.prompt_in("from now on answer in one line", "a", self.env.repo)
        self.prompt_in("always name the file", "a", self.other)
        self.prompt_in("never push without approval", "b", self.env.repo)

    def test_two_sessions_and_two_repositories_see_only_their_own_orders(self):
        self.seed()
        self.assertEqual(self.order_rows(), [
            (1, "a", self.key_one, "from now on answer in one line", "[]"),
            (2, "a", self.key_two, "always name the file", "[]"),
            (3, "b", self.key_one, "never push without approval", "[]"),
        ])
        self.assertEqual(self.start_in("a", self.env.repo).splitlines()[1:], ["#1: from now on answer in one line"])
        self.assertEqual(self.start_in("a", self.other).splitlines()[1:], ["#2: always name the file"])
        self.assertEqual(self.start_in("b", self.env.repo).splitlines()[1:], ["#3: never push without approval"])
        self.assertEqual(self.start_in("b", self.other), "")

    def test_a_prompt_never_delivers_orders_from_any_scope(self):
        self.seed()
        self.assertIsNone(self.prompt_in("hello", "b", self.env.repo))
        self.assertIsNone(self.prompt_in("hello", "a", self.other))
        self.assertIsNone(self.prompt_in("hello", "c", self.env.repo))

    def test_a_drop_applies_only_in_its_own_session_and_repository(self):
        self.seed()
        self.assertIsNone(self.prompt_in("drop order 1", "b", self.env.repo))
        self.assertIsNone(self.prompt_in("drop order 2", "a", self.env.repo))
        self.assertIsNone(self.prompt_in("drop order 1", "a", self.other))
        self.assertEqual(len(self.order_rows()), 3)
        self.assertEqual(self.prompt_count(), 3)
        self.prompt_in("drop order 1", "a", self.env.repo)
        self.assertEqual(self.order_rows()[-1], (4, "a", self.key_one, "drop order 1", "[1]"))
        self.assertEqual(self.start_in("a", self.env.repo).splitlines()[1:], [])
        self.assertEqual(self.start_in("a", self.other).splitlines()[1:], ["#2: always name the file"])

    def test_a_drop_row_from_another_session_cannot_hide_an_order(self):
        self.seed()
        self.insert_row("a", self.key_one, "drop order 2", "[2]")
        self.assertEqual(self.start_in("a", self.other).splitlines()[1:], ["#2: always name the file"])

    def test_the_owner_terminal_drops_any_live_order(self):
        self.seed()
        st = orders.user_store()
        try:
            self.assertEqual(orders.drop_orders(st, [2]), [])
        finally:
            st.close()
        self.assertEqual(self.order_rows()[-1], (4, "lg-orders", "", "drop order #2", "[2]"))
        self.assertEqual(self.start_in("a", self.other), "")

    def test_prompt_is_kept_only_when_it_became_an_order_or_a_drop(self):
        self.prompt_in("hello there", "a", self.env.repo)
        self.prompt_in("drop order 9", "a", self.env.repo)
        self.assertEqual((self.prompt_count(), self.order_rows()), (0, []))
        self.prompt_in("from now on answer in one line", "a", self.env.repo)
        self.prompt_in("drop order 1", "b", self.env.repo)
        self.assertEqual(self.prompt_count(), 1)
        self.prompt_in("from now on " + "y" * 2500, "a", self.other)
        prompts = self.env.user_rows("SELECT session, length(prompt) FROM prompts ORDER BY id")
        self.assertEqual(prompts, [("a", len("from now on answer in one line")), ("a", 2000)])
        self.assertEqual(self.env.user_rows("SELECT length(text) FROM orders ORDER BY id DESC LIMIT 1")[0][0], 2000)

    def test_a_legacy_order_without_a_repository_stays_bound_to_its_session(self):
        self.insert_row("a", "", "from now on answer in one line")
        self.assertEqual(self.start_in("a", self.env.repo).splitlines()[1:], ["#1: from now on answer in one line"])
        self.assertEqual(self.start_in("a", self.other).splitlines()[1:], ["#1: from now on answer in one line"])
        self.assertEqual(self.start_in("b", self.env.repo), "")
        self.prompt_in("drop order 1", "a", self.other)
        self.assertEqual(self.start_in("a", self.env.repo), "")

    def test_a_legacy_drop_without_a_repository_keeps_its_user_wide_effect(self):
        self.prompt_in("from now on answer in one line", "a", self.env.repo)
        self.insert_row("b", "", "drop order 1", "[1]")
        self.assertEqual(self.start_in("a", self.env.repo), "")

    def test_a_project_outside_git_is_scoped_by_its_path(self):
        plain = os.path.join(self.env.root, "plain").replace("\\", "/")
        os.makedirs(plain)
        self.assertIsNone(git_repo_key(plain))
        self.prompt_in("from now on answer in one line", "a", plain)
        st = orders._store()
        self.assertEqual(self.order_rows()[0][2], st.sha256(st.normalized_abs(plain))[:16])
        self.assertEqual(self.start_in("a", plain).splitlines()[1:], ["#1: from now on answer in one line"])
        self.assertEqual(self.start_in("a", self.env.repo), "")

    def test_ensure_scope_is_idempotent_and_tolerates_a_racing_add(self):
        st = orders._store().open_user()
        try:
            self.assertNotIn("repo", [r["name"] for r in st.rows("PRAGMA table_info(orders)")])
            orders.ensure_scope(st)
            orders.ensure_scope(st)
            self.assertIn("repo", [r["name"] for r in st.rows("PRAGMA table_info(orders)")])
            with mock.patch.object(st, "rows", return_value=[{"name": "id"}]):
                orders.ensure_scope(st)
        finally:
            st.close()


class ShellWordsTest(unittest.TestCase):
    def programs(self, text):
        return [orders.program(w)[0] for w in orders.shell_commands(text)]

    def test_chains_and_wrappers(self):
        self.assertEqual(self.programs("cd /x && FOO=1 sudo cargo test; ls | wc"), ["cd", "cargo", "ls", "wc"])
        self.assertEqual(self.programs("/usr/bin/git status"), ["git"])
        self.assertEqual(self.programs("C:\\tools\\Cargo.exe build"), ["cargo"])

    def test_quoted_text_and_heredocs_are_data(self):
        self.assertEqual(self.programs("echo \"cargo build; git commit\""), ["echo"])
        self.assertEqual(self.programs("cat <<'EOF'\ncargo clippy\ngit commit\nEOF"), ["cat"])
        self.assertEqual(self.programs("ls # cargo build"), ["ls"])

    def test_substitutions_and_shell_payloads(self):
        self.assertIn("cargo", self.programs("echo $(cargo build)"))
        self.assertIn("cargo", self.programs("bash -c \"cargo build\""))

    def test_git_commit_forms(self):
        yes = ["git commit -m x", "git add -A && git commit -am x", "git -C /repo commit --amend", "GIT_X=1 git commit"]
        no = ["git status", "git log --grep commit", "echo git commit", "grep commit file"]
        for command in yes:
            self.assertTrue(any(orders.is_git_commit(w) for w in orders.shell_commands(command)), command)
        for command in no:
            self.assertFalse(any(orders.is_git_commit(w) for w in orders.shell_commands(command)), command)


class NamedSkillTest(PortCase):
    def setUp(self):
        PortCase.setUp(self)
        self.env.add_skill(self.env.cache_skills(), "zzdemo")

    def named_prompt(self, session, text):
        named_skill.handle(self.env.prompt(text, session), self.cfg)

    def test_a_named_skill_never_called_reopens_once(self):
        self.named_prompt("skill-a", "please use the zzdemo skill")
        res = named_skill.handle(self.env.stop(session="skill-a"), self.cfg)
        self.assertTrue(res["reopen"])
        self.assertEqual(res["kind"], "named_skill")
        self.assertIn("You named skill legion:zzdemo", res["reason"])
        again = named_skill.handle(self.env.stop(session="skill-a"), self.cfg)
        self.assertFalse(again["reopen"])

    def test_a_call_after_the_prompt_satisfies_it(self):
        self.named_prompt("skill-b", "please use the zzdemo skill")
        skill_records.handle(self.env.skill("legion:zzdemo", "skill-b"), self.cfg)
        self.assertFalse(named_skill.handle(self.env.stop(session="skill-b"), self.cfg)["reopen"])

    def test_a_negated_mention_is_not_a_request(self):
        self.named_prompt("skill-c", "don't use the zzdemo skill")
        self.assertFalse(named_skill.handle(self.env.stop(session="skill-c"), self.cfg)["reopen"])

    def test_a_reentered_stop_never_reopens(self):
        self.named_prompt("skill-d", "please use the zzdemo skill")
        res = named_skill.handle(self.env.stop(session="skill-d", reentry=True), self.cfg)
        self.assertFalse(res["reopen"])
        self.assertTrue(named_skill.handle(self.env.stop(session="skill-d"), self.cfg)["reopen"])

    def test_a_later_prompt_without_names_supersedes_the_marker(self):
        self.named_prompt("skill-e", "please use the zzdemo skill")
        self.named_prompt("skill-e", "thanks, now fix the typo")
        self.assertFalse(named_skill.handle(self.env.stop(session="skill-e"), self.cfg)["reopen"])

    def test_only_typed_prompts_name_skills(self):
        self.named_prompt("skill-f", "<task-notification>\nplease use the zzdemo skill\n</task-notification>")
        self.assertFalse(named_skill.handle(self.env.stop(session="skill-f"), self.cfg)["reopen"])

    def test_a_leading_slash_command_is_not_counted(self):
        self.assertEqual(named_skill.named("/zzdemo do the thing"), [])
        self.assertEqual(named_skill.detect("use /legion:zzdemo now", ["legion:zzdemo"]), ["legion:zzdemo"])
        self.assertEqual(named_skill.detect("the zzdemo skill, then /legion:zzdemo", ["legion:zzdemo"]), ["legion:zzdemo"])

    def test_codex_has_no_skill_tool(self):
        self.assertEqual(named_skill.named("please use the zzdemo skill", "codex"), [])

    def test_alias_skills_are_not_in_the_catalog(self):
        self.env.add_skill(self.env.cache_skills(), "zzalias", "disable-model-invocation: true\n")
        self.assertIn("legion:zzdemo", named_skill.catalog())
        self.assertNotIn("legion:zzalias", named_skill.catalog())

    def test_domain_folders_are_in_the_catalog(self):
        self.env.add_skill(os.path.join(self.env.plugin, "skills", "core"), "zzcore")
        self.env.add_skill(os.path.join(self.env.plugin, "skills", "_shared"), "zzhidden")
        names = named_skill.catalog()
        self.assertIn("legion:zzcore", names)
        self.assertNotIn("legion:zzhidden", names)

    def test_no_recorder_means_no_reopen(self):
        self.named_prompt("skill-g", "please use the zzdemo skill")
        cfg = dict(self.cfg, ports=dict(self.cfg["ports"], skill_records=False))
        self.assertFalse(named_skill.handle(self.env.stop(session="skill-g"), cfg)["reopen"])

    def test_the_reason_names_no_run(self):
        self.named_prompt("skill-h", "please use the zzdemo skill")
        res = named_skill.handle(self.env.stop(session="skill-h"), self.cfg)
        self.assertEqual([t for t in texts(res) if FORBIDDEN.search(t)], [])


class ProgressTest(PortCase):
    def setUp(self):
        PortCase.setUp(self)
        self.env.seed_turn()

    def run_post(self, command, code=0, output=""):
        return progress.handle(self.env.shell("post_tool", command, code=code, output=output), self.cfg)

    def stop(self, message="Working."):
        return progress.handle(self.env.stop(message), self.cfg)

    def kinds(self):
        return [r[0] for r in self.env.repo_rows("SELECT kind FROM events ORDER BY id")]

    def test_an_install_with_no_read_back_reopens_from_the_fact(self):
        self.run_post("cp -R build/App.app /Applications/")
        self.assertEqual(self.kinds(), ["install_attempt"])
        res = self.stop()
        self.assertEqual(res, {
            "reopen": True, "kind": "progress",
            "reason": "Recorded: an install command ran this turn; no read-back of the installed version is recorded."})

    def test_a_read_back_after_the_install_clears_it(self):
        self.run_post("cp -R build/App.app /Applications/")
        self.run_post("/Applications/App.app/Contents/MacOS/app --version")
        self.assertEqual(self.kinds(), ["install_attempt", "install_readback"])
        self.assertFalse(self.stop()["reopen"])

    def test_a_read_back_before_the_install_does_not_count(self):
        self.run_post("shasum -a 256 /Applications/App.dmg")
        self.run_post("cargo install --path .")
        self.assertTrue(self.stop()["reopen"])

    def test_words_alone_never_reopen(self):
        for message in ("Installed and ready for you.", "The build is installed, test it.", "ready", "Done."):
            self.assertFalse(self.stop(message)["reopen"], message)

    def test_the_word_installed_without_a_read_back_warns(self):
        res = self.stop("The build is installed on this machine.")
        self.assertEqual(res, {"reopen": False, "kind": "progress", "reason": "The message says installed; no read-back is recorded."})
        self.assertFalse(self.stop("I will install it once the check passes.")["reason"])
        self.assertFalse(self.stop("```\ninstalled\n```")["reason"])
        self.run_post("/Applications/App.app/Contents/MacOS/app --version")
        self.assertFalse(self.stop("The build is installed on this machine.")["reason"])

    def test_a_failed_or_unrelated_command_records_nothing(self):
        self.run_post("cp -R build/App.app /Applications/", code=1)
        self.run_post("cargo build --release")
        self.run_post("cp a b")
        self.run_post("echo version /Applications/")
        self.run_post("pnpm install")
        self.assertEqual(self.kinds(), [])

    def test_an_install_in_an_earlier_turn_is_not_reported(self):
        self.run_post("cargo install --path .")
        self.env.seed_turn(turn=2, ts=int(time.time()) + 100)
        self.assertFalse(self.stop()["reopen"])

    def test_another_session_is_not_reported(self):
        progress.handle(self.env.shell("post_tool", "cargo install --path .", session="other"), self.cfg)
        self.assertFalse(self.stop()["reopen"])

    def test_no_stall_or_open_item_reopen_from_words(self):
        for _ in range(4):
            self.assertFalse(self.stop("Blocked, waiting on Adrian.")["reopen"])

    def test_texts_name_no_run(self):
        self.run_post("cargo install --path .")
        self.assertEqual([t for t in texts(self.stop()) if FORBIDDEN.search(t)], [])


class DesignerTest(PortCase):
    def setUp(self):
        PortCase.setUp(self)
        self.env.seed_turn()

    def write(self, name, text="a {}\n"):
        path = os.path.join(self.env.repo, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as handle:
            handle.write(text)

    def stop(self):
        return designer.handle(self.env.stop(), self.cfg)

    def capture(self):
        ev = self.env.event("post_tool", tool={
            "name": "mcp__chrome__browser_take_screenshot", "kind": "mcp", "input": {}, "command": None,
            "output": None, "output_obj": None, "exit_code": None})
        return designer.handle(ev, self.cfg)

    def test_a_ui_edit_reminds_once_per_file(self):
        res = designer.handle(self.env.edit("src/Card.tsx"), self.cfg)
        self.assertIn("Card.tsx", res["context"])
        self.assertIn("legion:designer", res["context"])
        self.assertIn("capture", res["context"])
        self.assertIn("critique", res["context"])
        self.assertLess(len(res["context"]), 220)
        self.assertIsNone(designer.handle(self.env.edit("src/Card.tsx"), self.cfg))
        self.assertIn("Other.vue", designer.handle(self.env.edit("src/Other.vue"), self.cfg)["context"])

    def test_the_reminder_drops_the_load_line_once_designer_is_loaded(self):
        skill_records.handle(self.env.skill("legion:designer"), self.cfg)
        res = designer.handle(self.env.edit("src/Card.tsx"), self.cfg)
        self.assertNotIn("legion:designer", res["context"])

    def test_non_ui_edits_say_nothing(self):
        for name in ("a.rs", "a.ts", "a.md", "a.json", "Makefile", "a.png"):
            self.assertIsNone(designer.handle(self.env.edit(name), self.cfg), name)

    def test_swift_and_kotlin_are_ui_only_by_text(self):
        self.write("Home.swift", "struct Home: View { var body: some View { Text(\"x\") } }\n")
        self.write("Store.swift", "struct Store { var count = 0 }\n")
        self.write("Home.kt", "@Composable\nfun Home() {}\n")
        self.write("Repo.kt", "class Repo { fun load() {} }\n")
        self.assertIsNotNone(designer.handle(self.env.edit("Home.swift"), self.cfg))
        self.assertIsNone(designer.handle(self.env.edit("Store.swift"), self.cfg))
        self.assertIsNotNone(designer.handle(self.env.edit("Home.kt"), self.cfg))
        self.assertIsNone(designer.handle(self.env.edit("Repo.kt"), self.cfg))

    def test_ui_changes_with_no_capture_reopen_from_the_diff(self):
        self.write("src/card.css")
        self.write("src/Card.tsx", "export const A = 1;\n")
        res = self.stop()
        self.assertEqual(res, {
            "reopen": True, "kind": "designer",
            "reason": "Recorded: the turn changed 2 UI files; no rendered capture of them is recorded."})

    def test_a_capture_of_the_current_state_clears_it(self):
        self.write("src/card.css")
        self.capture()
        self.assertFalse(self.stop()["reopen"])

    def test_a_change_after_the_capture_reopens(self):
        self.write("src/card.css")
        self.capture()
        self.write("src/card.css", "a { color: red }\n")
        self.assertTrue(self.stop()["reopen"])

    def test_a_capture_before_any_ui_change_does_not_cover_it(self):
        self.capture()
        self.write("src/card.css")
        self.assertTrue(self.stop()["reopen"])

    def test_non_ui_changes_and_unchanged_ui_files_never_reopen(self):
        self.write("src/a.py", "y = 2\n")
        self.assertFalse(self.stop()["reopen"])
        self.write("src/old.css")
        blob = git(self.env.repo, "hash-object", "src/old.css")
        con = sqlite3.connect(os.path.join(self.env.repo, ".git", "legion", "state.db"))
        con.execute("UPDATE turns SET files_json = ?", (json.dumps({"src/old.css": blob}),))
        con.commit()
        con.close()
        self.assertFalse(self.stop()["reopen"])

    def test_a_committed_ui_change_this_turn_is_found(self):
        self.write("src/card.css")
        git(self.env.repo, "add", "-A")
        git(self.env.repo, "commit", "-q", "-m", "ui")
        self.assertTrue(self.stop()["reopen"])

    def test_no_turn_snapshot_means_no_claim(self):
        con = sqlite3.connect(os.path.join(self.env.repo, ".git", "legion", "state.db"))
        con.execute("DELETE FROM turns")
        con.commit()
        con.close()
        self.write("src/card.css")
        self.assertFalse(self.stop()["reopen"])

    def test_the_reason_names_no_run(self):
        self.write("src/card.css")
        self.assertEqual([t for t in texts(self.stop()) if FORBIDDEN.search(t)], [])


class SkillRecordsTest(PortCase):
    def log(self):
        path = skill_records.telemetry_path()
        if not os.path.exists(path):
            return []
        return [json.loads(line) for line in read(path).splitlines()]

    def test_a_skill_tool_call_is_recorded(self):
        skill_records.handle(self.env.skill("legion:debugger", "s-1"), self.cfg)
        rows = self.log()
        self.assertEqual([(r["skill"], r["host"], r["cwd"], r["session"]) for r in rows], [("legion:debugger", "claude", self.env.repo, "s-1")])
        self.assertIsInstance(rows[0]["ts"], int)
        calls = self.env.repo_rows("SELECT kind, data_json FROM events")
        self.assertEqual([c[0] for c in calls], ["skill_call"])
        self.assertEqual(json.loads(calls[0][1])["skill"], "legion:debugger")

    def test_a_foreign_skill_is_a_call_but_no_start_record(self):
        skill_records.handle(self.env.skill("pulse:membrane"), self.cfg)
        self.assertEqual(self.log(), [])
        self.assertEqual(len(self.env.repo_rows("SELECT 1 FROM events WHERE kind = 'skill_call'")), 1)

    def test_a_bare_name_is_a_start_only_when_installed(self):
        skill_records.handle(self.env.skill("audit"), self.cfg)
        self.assertEqual(self.log(), [])
        self.env.add_skill(os.path.join(self.env.plugin, "skills", "engineering"), "audit")
        skill_records.handle(self.env.skill("audit"), self.cfg)
        self.assertEqual([r["skill"] for r in self.log()], ["legion:audit"])

    def test_a_slash_command_prompt_is_recorded(self):
        skill_records.handle(self.env.prompt("/legion:audit the repo", "s-2"), self.cfg)
        self.assertEqual([(r["skill"], r["session"]) for r in self.log()], [("legion:audit", "s-2")])
        skill_records.handle(self.env.prompt("please audit this"), self.cfg)
        skill_records.handle(self.env.prompt("<command-name>/legion:qa</command-name> now"), self.cfg)
        self.assertEqual([r["skill"] for r in self.log()], ["legion:audit", "legion:qa"])

    def test_a_bare_slash_command_needs_an_installed_skill(self):
        skill_records.handle(self.env.prompt("/commit now"), self.cfg)
        self.assertEqual(self.log(), [])
        self.env.add_skill(os.path.join(self.env.plugin, "skills", "core"), "commit")
        skill_records.handle(self.env.prompt("/commit now"), self.cfg)
        self.assertEqual([r["skill"] for r in self.log()], ["legion:commit"])

    def test_a_relayed_slash_command_is_not_a_start(self):
        skill_records.handle(self.env.prompt("<cross-session-message>/legion:audit</cross-session-message>"), self.cfg)
        skill_records.handle(self.env.prompt("[Pulse Chat from x] /legion:audit"), self.cfg)
        self.assertEqual(self.log(), [])

    def test_a_failed_check_command_names_the_debugger(self):
        for command in ("cargo test -p legion-hook", "cd /x && cargo +nightly build --release", "pnpm test", "npm run build",
                        "xcodebuild -scheme App build", "swift test", "./gradlew assembleDebug"):
            res = skill_records.handle(self.env.shell("post_tool", command, code=101), self.cfg)
            self.assertEqual(res, {"context": skill_records.DEBUGGER_NUDGE}, command)

    def test_a_failed_result_line_counts_as_failed(self):
        line = 'rustright-result {"requestId":"a","exit":1,"signal":null,"outputDir":null,"receipt":null,"receiptPersisted":false}'
        res = skill_records.handle(self.env.shell("post_tool", "cargo test", code=None, output=line), self.cfg)
        self.assertEqual(res, {"context": skill_records.DEBUGGER_NUDGE})

    def test_passing_or_unrelated_commands_add_nothing(self):
        for command, code in (("cargo test", 0), ("cargo test", None), ("ls /missing", 1), ("echo cargo test", 1), ("grep cargo build.log", 1)):
            self.assertIsNone(skill_records.handle(self.env.shell("post_tool", command, code=code), self.cfg), command)

    def test_a_git_commit_names_legion_commit_once(self):
        res = skill_records.handle(self.env.shell("pre_tool", "git commit -m x", code=None), self.cfg)
        self.assertEqual(res, {"context": skill_records.COMMIT_NUDGE})
        self.assertIsNone(skill_records.handle(self.env.shell("pre_tool", "git commit -m y", code=None), self.cfg))

    def test_a_loaded_commit_skill_silences_the_nudge(self):
        skill_records.handle(self.env.skill("legion:commit"), self.cfg)
        self.assertIsNone(skill_records.handle(self.env.shell("pre_tool", "git commit -m x", code=None), self.cfg))

    def test_other_git_commands_add_nothing(self):
        for command in ("git status", "git log --grep commit", "echo git commit"):
            self.assertIsNone(skill_records.handle(self.env.shell("pre_tool", command, code=None), self.cfg), command)

    def test_a_commit_that_ran_names_it_when_the_pre_tool_hook_is_not_wired(self):
        res = skill_records.handle(self.env.shell("post_tool", "git add -A && git commit -m x", code=0), self.cfg)
        self.assertEqual(res, {"context": skill_records.COMMIT_NUDGE})

    def test_the_nudges_name_no_run(self):
        self.assertIsNone(FORBIDDEN.search(skill_records.DEBUGGER_NUDGE))
        self.assertIsNone(FORBIDDEN.search(skill_records.COMMIT_NUDGE))

    def test_switched_off_records_nothing(self):
        cfg = dict(self.cfg, ports=dict(self.cfg["ports"], skill_records=False))
        skill_records.handle(self.env.skill("legion:debugger"), cfg)
        self.assertEqual(self.log(), [])


class LatencyTest(PortCase):
    def transcript(self):
        path = os.path.join(self.env.root, "transcript.jsonl")
        line = json.dumps({"type": "user", "message": {"role": "user", "content": "x" * 900}}) + "\n"
        with open(path, "w") as handle:
            for _ in range(2 * 1024 * 1024 // len(line) + 1):
                handle.write(line)
        return path

    def test_no_module_reads_the_transcript(self):
        path = self.transcript()
        self.assertGreaterEqual(os.path.getsize(path), 2 * 1024 * 1024)
        self.env.seed_turn()
        cases = [
            (orders, self.env.event("session_start", source="startup", transcript_path=path)),
            (orders, self.env.event("prompt", prompt="from now on keep it short", transcript_path=path)),
            (named_skill, self.env.event("prompt", prompt="please use the zzdemo skill", transcript_path=path)),
            (named_skill, self.env.event("stop", final_message="Working.", transcript_path=path)),
            (progress, self.env.event("stop", final_message="Working.", transcript_path=path)),
            (designer, self.env.event("stop", final_message="Working.", transcript_path=path)),
            (skill_records, self.env.event("prompt", prompt="/legion:audit", transcript_path=path)),
            (skill_records, dict(self.env.shell("post_tool", "ls", code=0), transcript_path=path)),
        ]
        worst = 0.0
        for module, ev in cases:
            module.handle(dict(ev), self.cfg)
            stamps = []
            for _ in range(7):
                start = time.perf_counter()
                module.handle(dict(ev), self.cfg)
                stamps.append((time.perf_counter() - start) * 1000)
            stamps.sort()
            worst = max(worst, stamps[len(stamps) // 2])
            if TIMING:
                print("%s %s %.1f ms" % (module.__name__, ev["event"], stamps[len(stamps) // 2]))
        bound = 300.0 if sys.platform == "win32" else 100.0
        self.assertLess(
            worst,
            bound,
            "windows-2025 worst medians before the win32 bound (proposal 50(c) C): "
            "115.8 ms in run 48631800942, under 100 ms in run 48645312846, "
            "172.2 ms in run 48661456685, 123.6 ms in run 48670211941",
        )


if __name__ == "__main__":
    unittest.main()
