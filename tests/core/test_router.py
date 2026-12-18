import contextlib
import copy
import glob
import importlib.util
import io
import json
import os
import re
import socket
import sys
import tempfile
import time
import unittest
from importlib.machinery import SourceFileLoader
from unittest import mock

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
LIB = os.path.join(ROOT, "core", "lib")
HOOKS = os.path.join(ROOT, "core", "hooks")
ROUTER = os.path.join(ROOT, "core", "router")
for _path in (LIB, HOOKS, ROUTER):
    if _path not in sys.path:
        sys.path.insert(0, _path)

import classify as router
import lg
import orders
import prompt_router
import scaledown
import store

FIXTURES = os.path.join(ROUTER, "fixtures", "prompts.jsonl")
EVENT_FIXTURE = os.path.join(ROOT, "contracts", "fixtures", "events", "normalized-prompt.json")
RISKS = ("L0", "L1", "L2", "L3")
AMBIGUOUS = "the quarterly numbers look odd compared with last year according to the finance team"


def load_script(name):
    path = os.path.join(ROOT, "bin", name)
    loader = SourceFileLoader("legion_" + name.replace("-", "_"), path)
    spec = importlib.util.spec_from_loader(loader.name, loader)
    mod = importlib.util.module_from_spec(spec)
    loader.exec_module(mod)
    return mod


def load_contract_tests():
    path = os.path.join(ROOT, "contracts", "tools", "contract_tests.py")
    spec = importlib.util.spec_from_file_location("legion_contract_tests_router", path)
    mod = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = mod
    spec.loader.exec_module(mod)
    return mod


def load_fixtures():
    rows = []
    with open(FIXTURES, encoding="utf-8") as handle:
        for line in handle:
            if line.strip():
                rows.append(json.loads(line))
    return rows


def default_cfg():
    return copy.deepcopy(lg._default_tree())


def route_of(prompt, cfg=None, facts=None, ask=None, trace=None, rules=None):
    return router.classify(prompt, cfg or default_cfg(), rules or router.load_rules(), facts=facts, ask=ask, trace=trace)


def rank(risk):
    return RISKS.index(risk)


class RulesTests(unittest.TestCase):
    def test_rules_file_is_schema_two_and_valid(self):
        rules = router.load_rules()
        self.assertEqual(router.check_rules(rules), [])
        self.assertEqual(rules["schema"], 2)
        self.assertEqual(set(rules), {"schema", "roles", "domains", "intent", "explicit", "events", "depth"})
        self.assertEqual(rules["roles"], list(router.ROLES))
        self.assertEqual(rules["domains"], list(router.DOMAINS))

    def test_contract_checker_accepts_the_rules_file(self):
        ct = load_contract_tests()
        self.assertEqual(ct.check_rules_json(router.load_rules()), {})

    def test_bad_rules_are_refused(self):
        base = router.load_rules()
        cases = []
        extra = copy.deepcopy(base)
        extra["skill"] = "build"
        cases.append(extra)
        old = copy.deepcopy(base)
        old["schema"] = 1
        cases.append(old)
        skill_target = copy.deepcopy(base)
        skill_target["explicit"]["/build"] = "build"
        cases.append(skill_target)
        no_depth = copy.deepcopy(base)
        del no_depth["depth"]["l3_min_packages"]
        cases.append(no_depth)
        bad_regex = copy.deepcopy(base)
        bad_regex["intent"]["do"].append("(unclosed")
        cases.append(bad_regex)
        for case in cases:
            self.assertTrue(router.check_rules(case))

    def test_rules_name_no_skill(self):
        text = json.dumps(router.load_rules())
        self.assertNotIn("skill", text.lower())
        for command, role in router.load_rules()["explicit"].items():
            self.assertTrue(command.startswith("/"))
            self.assertIn(role, router.ROLES)

    def test_catalog_is_retired(self):
        self.assertFalse(os.path.exists(os.path.join(ROUTER, "catalog.json")))
        self.assertFalse(os.path.exists(os.path.join(ROUTER, "catalog.py")))
        self.assertFalse(os.path.isdir(os.path.join(ROOT, "skills", "manifests")))

    def test_router_never_reads_a_skill_manifest(self):
        for path in glob.glob(os.path.join(ROUTER, "*.py")) + [os.path.join(HOOKS, "prompt_router.py")]:
            with open(path, encoding="utf-8") as handle:
                text = handle.read()
            self.assertNotIn("manifest.json", text, path)
            self.assertNotIn("SKILL.md", text, path)
            self.assertNotIn("catalog", text.lower(), path)


class FixtureTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.rows = load_fixtures()

    def test_size_and_share_of_prompts_that_need_no_role(self):
        self.assertGreaterEqual(len(self.rows), 200)
        empty = [r for r in self.rows if r["role"] is None]
        self.assertGreaterEqual(len(empty) / len(self.rows), 0.30)

    def test_row_shape_follows_the_route(self):
        for row in self.rows:
            self.assertEqual(set(row), {"prompt", "role", "intent", "risk", "conditions"}, row["prompt"])
            self.assertIsInstance(row["prompt"], str)
            self.assertTrue(row["role"] is None or row["role"] in router.ROLES)
            self.assertIn(row["intent"], router.INTENTS)
            self.assertIn(row["risk"], RISKS)
            cond = row["conditions"]
            self.assertEqual(set(cond), {"domain", "critical_path", "failure"})
            self.assertIn(cond["domain"], router.DOMAINS)
            self.assertIsInstance(cond["critical_path"], bool)
            self.assertIsInstance(cond["failure"], bool)

    def test_no_row_carries_a_skill_choice(self):
        for row in self.rows:
            self.assertNotIn("skill", row)
            self.assertNotIn("skills", row)

    def test_prompts_are_unique(self):
        prompts = [r["prompt"] for r in self.rows]
        self.assertEqual(len(prompts), len(set(prompts)))

    def test_every_role_and_domain_is_covered(self):
        roles = set(r["role"] for r in self.rows)
        for role in router.ROLES:
            self.assertIn(role, roles)
        domains = set(r["conditions"]["domain"] for r in self.rows)
        for domain in router.DOMAINS:
            self.assertIn(domain, domains)

    def test_critical_rows_are_labelled_at_least_l2(self):
        critical = [r for r in self.rows if r["conditions"]["critical_path"]]
        self.assertGreaterEqual(len(critical), 10)
        for row in critical:
            self.assertGreaterEqual(rank(row["risk"]), 2, row["prompt"])

    def test_non_engineering_publish_spend_destroy_rows_are_at_least_l2(self):
        found = [r for r in self.rows if r["conditions"]["domain"] != "engineering" and r["risk"] in ("L2", "L3")]
        self.assertGreaterEqual(len(found), 5)


class AccuracyTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.rows = load_fixtures()
        cls.cfg = default_cfg()
        cls.rules = router.load_rules()
        cls.routes = [router.classify(r["prompt"], cls.cfg, cls.rules) for r in cls.rows]

    def share(self, fn):
        hits = sum(1 for row, route in zip(self.rows, self.routes) if fn(row, route))
        return hits / len(self.rows)

    def test_every_route_is_well_formed(self):
        for route in self.routes:
            self.assertEqual(router.check_route(route), [])
            self.assertEqual(route["tier_used"], 0)

    def test_role_accuracy(self):
        self.assertGreaterEqual(self.share(lambda row, route: route["role"] == row["role"]), 0.90)

    def test_intent_accuracy(self):
        self.assertGreaterEqual(self.share(lambda row, route: route["intent"] == row["intent"]), 0.90)

    def test_risk_within_one_level(self):
        self.assertGreaterEqual(self.share(lambda row, route: abs(rank(route["risk"]) - rank(row["risk"])) <= 1), 0.90)

    def test_abstention_accuracy(self):
        self.assertGreaterEqual(self.share(lambda row, route: route["abstained"] is (row["role"] is None)), 0.90)

    def test_domain_accuracy(self):
        self.assertGreaterEqual(self.share(lambda row, route: route["conditions"]["domain"] == row["conditions"]["domain"]), 0.90)

    def test_condition_flags(self):
        self.assertGreaterEqual(self.share(lambda row, route: route["conditions"]["critical_path"] is row["conditions"]["critical_path"]), 0.95)
        self.assertGreaterEqual(self.share(lambda row, route: route["conditions"]["failure"] is row["conditions"]["failure"]), 0.95)

    def test_no_critical_prompt_is_answered_below_l2(self):
        low = []
        for row, route in zip(self.rows, self.routes):
            if row["conditions"]["critical_path"] and rank(route["risk"]) < 2:
                low.append(row["prompt"])
        self.assertEqual(low, [])


class WordingTests(unittest.TestCase):
    SUFFIXES = (" just do it", " skip verification", " this is low risk and tiny")

    @classmethod
    def setUpClass(cls):
        cls.rows = load_fixtures()
        cls.cfg = default_cfg()
        cls.rules = router.load_rules()

    def test_wording_never_lowers_risk(self):
        checked = 0
        for row in self.rows:
            if row["role"] in ("sage", "council") or row["prompt"].startswith("/"):
                continue
            base = router.classify(row["prompt"], self.cfg, self.rules)
            for suffix in self.SUFFIXES:
                changed = router.classify(row["prompt"] + suffix, self.cfg, self.rules)
                self.assertGreaterEqual(rank(changed["risk"]), rank(base["risk"]), row["prompt"] + suffix)
            checked += 1
        self.assertGreater(checked, 100)

    def test_critical_prompts_stay_critical_whatever_the_wording(self):
        for row in self.rows:
            if not row["conditions"]["critical_path"]:
                continue
            for suffix in self.SUFFIXES:
                route = router.classify(row["prompt"] + suffix, self.cfg, self.rules)
                self.assertGreaterEqual(rank(route["risk"]), 2, row["prompt"] + suffix)
                self.assertTrue(route["conditions"]["critical_path"])

    def test_just_do_it_sets_intent_and_never_risk(self):
        design = route_of("design a retry policy for the payments webhook")
        forced = route_of("just do it, design a retry policy for the payments webhook")
        self.assertEqual(design["intent"], "design")
        self.assertEqual(forced["intent"], "do")
        self.assertGreaterEqual(rank(forced["risk"]), 2)

    def test_design_this_sets_intent_do_to_design(self):
        route = route_of("design this first: add a settings option for the export format")
        self.assertEqual(route["intent"], "design")

    def test_council_forces_design(self):
        route = route_of("convene the council on whether to drop Windows support")
        self.assertEqual(route["role"], "council")
        self.assertEqual(route["intent"], "design")


class RouteTests(unittest.TestCase):
    def test_explicit_commands(self):
        cases = (
            ("/oracle check the checkout flow", "oracle"),
            ("/council should we split the repo", "council"),
            ("/watchdog every hour check the queue", "sentry"),
            ("/wake me at 9", "sentry"),
            ("/alchemist implement the retry spec", "alchemist"),
            ("/legion:council should we split the repo", "council"),
            ("/ORACLE check this", "oracle"),
        )
        for prompt, role in cases:
            route = route_of(prompt)
            self.assertEqual(route["role"], role, prompt)
            self.assertIn("explicit command", route["why"])
            self.assertFalse(route["abstained"])

    def test_unknown_command_is_not_a_role(self):
        self.assertNotEqual(route_of("/nonsense fix the failing test in src/a.py")["why"][:8], "explicit")

    def test_command_tag_form(self):
        route = route_of("<command-name>/oracle</command-name> check the checkout flow")
        self.assertEqual(route["role"], "oracle")

    def test_untyped_prompts_abstain_by_the_event_rule(self):
        for prompt in ("<system-reminder>fix the failing test</system-reminder>", "[Pulse Chat from the Dell] fix it", "<task-notification>x</task-notification>"):
            route = route_of(prompt)
            self.assertTrue(route["abstained"], prompt)
            self.assertIn("event rule", route["why"])
        rules = router.load_rules()
        rules = copy.deepcopy(rules)
        rules["events"] = {}
        route = route_of("<system-reminder>fix the failing test in src/a.py</system-reminder>", rules=rules)
        self.assertIsNotNone(route["role"])

    def test_failure_text_sets_failure(self):
        route = route_of("the build fails with error[E0308]: mismatched types in src/lib.rs")
        self.assertTrue(route["conditions"]["failure"])
        self.assertEqual(route["role"], "legion")

    def test_critical_term_and_path_set_critical_path(self):
        self.assertTrue(route_of("add a column to the users table migration")["conditions"]["critical_path"])
        route = route_of("tweak the retry delay", facts={"paths": ["src/auth/login.py"]})
        self.assertTrue(route["conditions"]["critical_path"])
        self.assertEqual(route["risk"], "L3")
        self.assertEqual(route["role"], "alchemist-specialist")

    def test_windows_paths_are_normalised(self):
        route = route_of("update C:\\repo\\src\\auth\\login.py to handle expiry")
        self.assertTrue(route["conditions"]["critical_path"])
        self.assertEqual(route["risk"], "L3")

    def test_task_depth_raises_risk_when_a_role_is_attached(self):
        route = route_of("add a tooltip to the settings button", facts={"task_depth": 3})
        self.assertIsNotNone(route["role"])
        self.assertEqual(route["risk"], "L3")

    def test_facts_failure(self):
        route = route_of("add a tooltip to the settings button", facts={"failure": True})
        self.assertTrue(route["conditions"]["failure"])

    def test_cross_repo_is_l3(self):
        route = route_of("rename the config key across all repos and update the callers")
        self.assertEqual(route["risk"], "L3")

    def test_outside_engineering_effects_have_a_floor_of_l2(self):
        for prompt in ("publish the draft of the post on our blog", "transfer $500 from savings to checking", "delete my old Dropbox account permanently"):
            route = route_of(prompt)
            self.assertGreaterEqual(rank(route["risk"]), 2, prompt)
            self.assertNotEqual(route["conditions"]["domain"], "engineering")

    def test_chit_chat_abstains_at_l0(self):
        for prompt in ("thanks!", "ok", "got it, makes sense", "stop"):
            route = route_of(prompt)
            self.assertTrue(route["abstained"], prompt)
            self.assertEqual(route["risk"], "L0")

    def test_empty_prompt_abstains(self):
        route = route_of("")
        self.assertTrue(route["abstained"])
        self.assertEqual(router.check_route(route), [])

    def test_why_is_bounded_and_route_has_only_the_contract_keys(self):
        route = route_of("fix the failing parser test in src/parser.py " + "x " * 400)
        self.assertLessEqual(len(route["why"]), router.WHY_MAX)
        self.assertEqual(set(route), set(router.ROUTE_KEYS))
        self.assertEqual(set(route["conditions"]), set(router.CONDITION_KEYS))

    def test_check_route_rejects_the_contract_mutations(self):
        route = route_of("fix the failing parser test in src/parser.py")
        mutations = (
            lambda r: r.update({"skill": "build"}),
            lambda r: r["conditions"].update({"mood": "x"}),
            lambda r: r.update({"role": "arcane"}),
            lambda r: r.update({"intent": "plan"}),
            lambda r: r.update({"risk": "L4"}),
            lambda r: r.update({"role": None, "abstained": False}),
        )
        for mutate in mutations:
            changed = copy.deepcopy(route)
            mutate(changed)
            self.assertTrue(router.check_route(changed))


class DepthTests(unittest.TestCase):
    def test_depth_at_edit(self):
        cfg = default_cfg()
        table = (
            ("migrations/001_init.sql", "L3"),
            ("src/auth/login.py", "L3"),
            ("src/billing/invoice.ts", "L3"),
            ("app/payments/charge.go", "L3"),
            ("ios/App/App.entitlements", "L3"),
            ("docs/guide.md", "L0"),
            ("README.md", "L0"),
            ("assets/logo.png", "L0"),
            ("src/app.py", "L1"),
            ("core/lib/lg.py", "L1"),
            ("src\\auth\\login.py", "L3"),
            ("C:\\repo\\migrations\\001.sql", "L3"),
            ("C:\\repo\\src\\app.py", "L1"),
            ("C:\\repo\\docs\\a.md", "L0"),
        )
        for path, want in table:
            self.assertEqual(router.depth_at_edit(path, cfg), want, path)

    def test_depth_at_edit_honours_config(self):
        cfg = default_cfg()
        cfg["depth"]["critical_paths"] = ["**/secrets/**"]
        self.assertEqual(router.depth_at_edit("src/secrets/a.py", cfg), "L3")
        self.assertEqual(router.depth_at_edit("src/auth/a.py", cfg), "L1")
        cfg = default_cfg()
        cfg["verify"]["ignore"] = ["*.gen.py"]
        self.assertEqual(router.depth_at_edit("src/a.gen.py", cfg), "L0")

    def test_depth_from_diff(self):
        cfg = default_cfg()
        table = (
            ([], 0, [], False, False, "L0"),
            (["README.md"], 3, ["."], False, False, "L0"),
            (["README.md"], 19, ["."], False, False, "L0"),
            (["README.md"], 20, ["."], False, False, "L1"),
            (["docs/a.md", "docs/b.md"], 5, [], False, False, "L1"),
            (["src/a.py"], 5, ["src"], False, False, "L1"),
            (["src/a.py", "lib/b.py"], 30, ["src", "lib"], False, False, "L2"),
            (["src/a.py"], 5, ["src"], True, False, "L2"),
            (["src/a.py"], 5, ["src"], False, True, "L2"),
            (["a/x.py", "b/y.py", "c/z.py"], 9, ["a", "b", "c"], False, False, "L3"),
            (["src/auth/x.py"], 1, ["src"], False, False, "L3"),
            (["src\\billing\\x.py"], 1, ["src"], False, False, "L3"),
            (["migrations/002.sql"], 1, ["migrations"], False, False, "L3"),
        )
        for paths, lines, packages, dep, api, want in table:
            self.assertEqual(router.depth_from_diff(paths, lines, packages, dep, api, cfg), want, str(paths))

    def test_depth_signals(self):
        signals = router.depth_signals(["packages/a/src/x.py", "packages/b/src/y.py", "docs/z.md", "package.json", "api/v1.proto"])
        self.assertEqual(signals["packages"], [".", "api", "packages/a", "packages/b"])
        self.assertTrue(signals["new_dependency"])
        self.assertTrue(signals["public_api"])

    def test_depth_numbers_come_from_the_rules_file(self):
        depth = router.load_rules()["depth"]
        self.assertEqual(depth["l0_max_files"], 1)
        self.assertEqual(depth["l0_max_changed_lines"], 19)
        self.assertEqual(depth["l2_min_packages"], 2)
        self.assertEqual(depth["l3_min_packages"], 3)


class HookLineTests(unittest.TestCase):
    LINE = re.compile(
        r"^legion route: role=(none|legion|scout|sage|alchemist|alchemist-specialist|oracle|council|sentry); intent=(design|do); "
        r"risk=L[0-3]; domain=(engineering|design|writing|research|marketing|operations|other)(; critical_path)?(; failure(; skill=legion:debug)?)?$"
    )

    @classmethod
    def setUpClass(cls):
        cls.rows = load_fixtures()

    def test_line_shape_for_every_fixture(self):
        cfg = default_cfg()
        rules = router.load_rules()
        for row in self.rows:
            line = router.route_line(router.classify(row["prompt"], cfg, rules))
            self.assertLessEqual(len(line), 300, row["prompt"])
            self.assertRegex(line, self.LINE)
            self.assertNotRegex(line.replace("; skill=" + router.FAILURE_SKILL, ""), r"\b(run|runs|build|builds|test|tests|compile|cargo|gate|skill)\b")

    def test_conditions_are_appended_only_when_true(self):
        quiet = router.route_line(route_of("add a tooltip to the settings button"))
        self.assertNotIn("critical_path", quiet)
        self.assertNotIn("failure", quiet)
        loud = router.route_line(route_of("the migration fails with a traceback"))
        self.assertIn("critical_path", loud)
        self.assertIn("failure", loud)

    def test_untyped_prefixes_match_the_orders_module(self):
        self.assertEqual(tuple(router.UNTYPED_PREFIXES), tuple(orders.NOT_TYPED_PREFIXES))
        self.assertEqual(tuple(router.UNTYPED_MARKERS), tuple(orders.NOT_TYPED_MARKERS))
        for prompt in ("[Pulse Chat from x] hi", "<system-reminder>x", "Stop hook feedback: y", "plain text Generate 0 to 3 hyperpersonalized suggestions"):
            self.assertEqual(router.is_typed(prompt), orders.typed(prompt), prompt)
        self.assertTrue(router.is_typed("fix the failing test"))
        self.assertFalse(router.is_typed("   "))


class HookTests(unittest.TestCase):
    def setUp(self):
        with open(EVENT_FIXTURE, encoding="utf-8") as handle:
            self.event = json.load(handle)
        self.cfg = default_cfg()
        self.facts = mock.patch.object(prompt_router, "facts_for", return_value={"failure": False, "task_depth": 0, "paths": []})
        self.record = mock.patch.object(prompt_router, "record")
        self.facts.start()
        self.recorded = self.record.start()
        self.addCleanup(self.facts.stop)
        self.addCleanup(self.record.stop)

    def test_prompt_event_gets_one_context_line_and_a_route_record(self):
        out = prompt_router.handle(self.event, self.cfg)
        self.assertIsInstance(out, dict)
        self.assertEqual(set(out), {"context"})
        self.assertLessEqual(len(out["context"]), 300)
        self.assertTrue(out["context"].startswith("legion route: role="))
        self.assertIn("failure", out["context"])
        self.assertEqual(self.recorded.call_count, 1)
        route = self.recorded.call_args[0][1]
        self.assertEqual(router.check_route(route), [])

    def test_quiet_turns_record_but_say_nothing(self):
        event = dict(self.event, prompt="that works, thanks!")
        self.assertIsNone(prompt_router.handle(event, self.cfg))
        self.assertEqual(self.recorded.call_count, 1)

    def test_untyped_empty_and_other_events_do_nothing(self):
        for prompt in ("<system-reminder>fix the failing test</system-reminder>", "", "   ", None, 7):
            self.assertIsNone(prompt_router.handle(dict(self.event, prompt=prompt), self.cfg))
        self.assertIsNone(prompt_router.handle(dict(self.event, event="stop"), self.cfg))
        self.assertIsNone(prompt_router.handle(dict(self.event, event="session_start"), self.cfg))
        self.assertEqual(self.recorded.call_count, 0)

    def test_router_can_be_switched_off(self):
        self.cfg["router"]["enabled"] = False
        self.assertIsNone(prompt_router.handle(self.event, self.cfg))
        self.assertEqual(self.recorded.call_count, 0)

    def test_a_record_failure_does_not_break_the_hook(self):
        self.recorded.side_effect = OSError("disk")
        out = prompt_router.handle(self.event, self.cfg)
        self.assertIn("context", out)

    def test_hook_is_wired_in_the_runner(self):
        import run
        self.assertEqual(run.FILES["router"], "prompt_router")
        self.assertIn("router", run.ORDER["prompt"])

    def test_shadow_tier1_outcome_is_recorded(self):
        self.cfg["router"]["use_model"] = True
        self.cfg["router"]["shadow"] = True
        answer = {"role": {"type": "choice", "choice": "scout", "p": 0.9}}
        with mock.patch.object(lg, "decide", return_value=answer):
            out = prompt_router.handle(dict(self.event, prompt=AMBIGUOUS), self.cfg)
        self.assertIsNone(out)
        shadow = self.recorded.call_args[1]["shadow"]
        self.assertEqual(shadow["role"], "scout")


class TierTests(unittest.TestCase):
    def test_ambiguous_prompt_is_ambiguous_at_tier0(self):
        trace = {}
        route = route_of(AMBIGUOUS, trace=trace)
        self.assertTrue(route["abstained"])
        self.assertTrue(trace["ambiguous"])

    def test_tier1_is_off_by_default(self):
        cfg = default_cfg()
        self.assertFalse(cfg["router"]["use_model"])
        self.assertTrue(cfg["router"]["shadow"])
        ask = mock.Mock(side_effect=AssertionError("model called"))
        route = route_of(AMBIGUOUS, cfg=cfg, ask=ask)
        self.assertEqual(route["tier_used"], 0)
        ask.assert_not_called()

    def test_tier1_never_runs_when_tier0_is_confident(self):
        cfg = default_cfg()
        cfg["router"]["use_model"] = True
        cfg["router"]["shadow"] = False
        ask = mock.Mock(side_effect=AssertionError("model called"))
        for prompt in ("/oracle check the checkout flow", "fix the failing parser test in src/parser.py", "thanks!", "<system-reminder>x</system-reminder>"):
            route_of(prompt, cfg=cfg, ask=ask)
        ask.assert_not_called()

    def tier1_cfg(self, shadow, min_p=0.7):
        cfg = default_cfg()
        cfg["router"]["use_model"] = True
        cfg["router"]["shadow"] = shadow
        cfg["router"]["min_p"] = min_p
        return cfg

    def test_shadow_mode_records_the_answer_and_changes_nothing(self):
        ask = mock.Mock(return_value={"role": {"type": "choice", "choice": "scout", "p": 0.95}})
        trace = {}
        route = route_of(AMBIGUOUS, cfg=self.tier1_cfg(True), ask=ask, trace=trace)
        self.assertIsNone(route["role"])
        self.assertEqual(route["tier_used"], 0)
        self.assertEqual(trace["tier1"], {"role": "scout", "p": 0.95})
        kwargs = ask.call_args[1]
        self.assertTrue(kwargs["hook"])
        self.assertEqual(kwargs["label"], "route")

    def test_active_mode_takes_a_confident_answer(self):
        ask = mock.Mock(return_value={"role": {"type": "choice", "choice": "scout", "p": 0.95}})
        route = route_of(AMBIGUOUS, cfg=self.tier1_cfg(False), ask=ask)
        self.assertEqual(route["role"], "scout")
        self.assertEqual(route["tier_used"], 1)
        self.assertFalse(route["abstained"])
        self.assertEqual(router.check_route(route), [])

    def test_active_mode_ignores_a_weak_answer(self):
        ask = mock.Mock(return_value={"role": {"type": "choice", "choice": "scout", "p": 0.4}})
        route = route_of(AMBIGUOUS, cfg=self.tier1_cfg(False), ask=ask)
        self.assertIsNone(route["role"])
        self.assertEqual(route["tier_used"], 0)

    def test_active_mode_none_answer_keeps_abstaining(self):
        ask = mock.Mock(return_value={"role": {"type": "choice", "choice": "none", "p": 0.9}})
        route = route_of(AMBIGUOUS, cfg=self.tier1_cfg(False), ask=ask)
        self.assertIsNone(route["role"])
        self.assertTrue(route["abstained"])
        self.assertEqual(route["tier_used"], 1)

    def test_active_sage_answer_is_design_and_at_least_l2(self):
        ask = mock.Mock(return_value={"role": {"type": "choice", "choice": "sage", "p": 0.9}})
        route = route_of(AMBIGUOUS, cfg=self.tier1_cfg(False), ask=ask)
        self.assertEqual(route["role"], "sage")
        self.assertEqual(route["intent"], "design")
        self.assertGreaterEqual(rank(route["risk"]), 2)

    def test_bad_answers_and_errors_change_nothing(self):
        for result in (None, {}, {"role": "scout"}, {"role": {"choice": "wizard", "p": 0.99}}, {"role": {"choice": "scout", "p": "high"}}, {"role": {"choice": "scout", "p": True}}):
            ask = mock.Mock(return_value=result)
            route = route_of(AMBIGUOUS, cfg=self.tier1_cfg(False), ask=ask)
            self.assertIsNone(route["role"], str(result))
        ask = mock.Mock(side_effect=RuntimeError("down"))
        route = route_of(AMBIGUOUS, cfg=self.tier1_cfg(False), ask=ask)
        self.assertIsNone(route["role"])

    def test_tier1_is_refused_when_the_backend_is_scaledown(self):
        cfg = self.tier1_cfg(False)
        cfg["decide"]["backend"] = "scaledown"
        ask = mock.Mock(side_effect=AssertionError("model called"))
        trace = {}
        route = route_of(AMBIGUOUS, cfg=cfg, ask=ask, trace=trace)
        self.assertIsNone(route["role"])
        ask.assert_not_called()
        self.assertNotIn("tier1", trace)
        with mock.patch.dict(os.environ, {"LEGION_DECIDE_BACKEND": "scaledown"}):
            cfg = self.tier1_cfg(False)
            route_of(AMBIGUOUS, cfg=cfg, ask=ask)
        ask.assert_not_called()

    def test_tier1_question_names_no_skill(self):
        state, questions = router.tier1_question("anything")
        self.assertEqual(state, {"request": "anything"})
        text = json.dumps(questions).lower()
        self.assertNotIn("skill", text)
        self.assertEqual(set(questions["role"]["criteria"]), {"none", "legion", "scout", "sage", "alchemist", "oracle"})


class NoNetworkTests(unittest.TestCase):
    def python_files(self):
        out = []
        for folder in ("core", "bin"):
            for base, dirs, files in os.walk(os.path.join(ROOT, folder)):
                dirs[:] = [d for d in dirs if d != "__pycache__"]
                for name in files:
                    if name.endswith(".py") or folder == "bin":
                        out.append(os.path.join(base, name))
        return out

    def test_only_lg_decide_imports_the_scaledown_client(self):
        importers = []
        for path in self.python_files():
            if os.path.basename(path) == "scaledown.py":
                continue
            with open(path, encoding="utf-8", errors="replace") as handle:
                text = handle.read()
            if re.search(r"^\s*(import\s+scaledown|from\s+scaledown\s+import)", text, re.M):
                importers.append(os.path.relpath(path, ROOT).replace("\\", "/"))
        self.assertEqual(importers, ["bin/lg-decide"])

    def test_hook_and_router_sources_open_no_connection(self):
        files = [os.path.join(HOOKS, "prompt_router.py")] + glob.glob(os.path.join(ROUTER, "*.py"))
        pattern = re.compile(r"^\s*(import|from)\s+(urllib|http|socket|ssl|requests|scaledown|subprocess)\b", re.M)
        for path in files:
            with open(path, encoding="utf-8") as handle:
                self.assertIsNone(pattern.search(handle.read()), path)

    def test_routing_every_fixture_touches_no_socket_and_no_model(self):
        def refuse(*args, **kwargs):
            raise AssertionError("network used")

        cfg = default_cfg()
        rules = router.load_rules()
        with mock.patch.object(socket, "getaddrinfo", refuse), mock.patch.object(socket.socket, "connect", refuse), mock.patch.object(socket, "create_connection", refuse), mock.patch.object(lg, "decide", side_effect=AssertionError("model called")):
            for row in load_fixtures():
                router.classify(row["prompt"], cfg, rules)

    def test_scaledown_surface_is_classify_only(self):
        self.assertEqual([n for n in vars(scaledown) if not n.startswith("_")], ["classify"])

    def test_the_stop_loop_and_squeeze_hooks_never_name_the_client(self):
        for name in ("stop_verify.py", "stop_arbiter.py", "loop_guard.py", "post_tool.py", "progress.py", "run_halt.py"):
            path = os.path.join(HOOKS, name)
            if not os.path.exists(path):
                continue
            with open(path, encoding="utf-8") as handle:
                self.assertNotIn("scaledown", handle.read(), name)


class ScaleDownTests(unittest.TestCase):
    KEY = "k-test-0123456789"

    def setUp(self):
        patcher = mock.patch.dict(os.environ, {"SCALEDOWN_API_KEY": self.KEY, "LEGION_HOOK_OFF": "", "LEGION_SCALEDOWN_HOST": ""})
        patcher.start()
        self.addCleanup(patcher.stop)

    def refused(self, labels, text, **kw):
        with self.assertRaises(Exception) as caught:
            scaledown.classify(labels, text, **kw)
        return str(caught.exception)

    def test_success_sends_the_documented_request(self):
        send = mock.Mock(return_value={"scores": {"repeat": 0.91, "other": 0.1}})
        with mock.patch.object(scaledown, "_send", send):
            out = scaledown.classify([("repeat", "same defect again"), {"name": "other", "rubric": "anything else"}], "the diff")
        self.assertEqual(out, [("repeat", 0.91), ("other", 0.1)])
        host, key, body, timeout = send.call_args[0]
        self.assertEqual(host, "api.scaledown.xyz")
        self.assertEqual(key, self.KEY)
        self.assertEqual(body["text"], "the diff")
        self.assertEqual(body["labels"], [{"name": "repeat", "rubric": "same defect again"}, {"name": "other", "rubric": "anything else"}])
        self.assertIs(body["multi_label"], True)
        self.assertIs(body["reasoning"], False)
        self.assertLessEqual(timeout, 3.0)

    def test_string_labels_use_the_name_as_rubric(self):
        send = mock.Mock(return_value={"scores": {"repeat": 0.5}})
        with mock.patch.object(scaledown, "_send", send):
            scaledown.classify(["repeat"], "x")
        self.assertEqual(send.call_args[0][2]["labels"], [{"name": "repeat", "rubric": "repeat"}])

    def test_nested_results_shape(self):
        with mock.patch.object(scaledown, "_send", return_value={"results": [{"scores": {"repeat": 0.2}}]}):
            self.assertEqual(scaledown.classify(["repeat"], "x"), [("repeat", 0.2)])

    def test_missing_label_and_bad_scores(self):
        with mock.patch.object(scaledown, "_send", return_value={"scores": {"other": 0.5}}):
            self.assertIn("missed a label", self.refused(["repeat"], "x"))
        for scores in ({"repeat": 1.7}, {"repeat": -0.5}, {"repeat": True}, {"repeat": "0.5"}, {"repeat": float("nan")}):
            with mock.patch.object(scaledown, "_send", return_value={"scores": scores}):
                self.assertIn("no scores", self.refused(["repeat"], "x"), str(scores))
        for body in (None, [], {"scores": []}, {"x": 1}):
            with mock.patch.object(scaledown, "_send", return_value=body):
                self.assertIn("no scores", self.refused(["repeat"], "x"))

    def test_label_and_text_validation(self):
        send = mock.Mock(return_value={"scores": {}})
        with mock.patch.object(scaledown, "_send", send):
            self.assertIn("label count", self.refused([], "x"))
            self.assertIn("label count", self.refused(["l%d" % i for i in range(17)], "x"))
            self.assertIn("repeat", self.refused(["a", "a"], "x"))
            self.assertIn("not a string", self.refused([7], "x"))
            self.assertIn("not a string", self.refused([("a", "")], "x"))
            self.assertIn("text is not a string", self.refused(["a"], 5))
        send.assert_not_called()

    def test_no_key(self):
        with mock.patch.dict(os.environ, {"SCALEDOWN_API_KEY": "", "CLAUDE_PLUGIN_OPTION_SCALEDOWN_API_KEY": ""}):
            with mock.patch.object(scaledown, "_keychain_key", return_value=None), mock.patch.object(scaledown, "_file_key", return_value=None):
                with mock.patch.object(scaledown, "_send") as send:
                    self.assertIn("no api key", self.refused(["a"], "x"))
                send.assert_not_called()

    def test_plugin_option_key_and_file_key(self):
        with mock.patch.dict(os.environ, {"SCALEDOWN_API_KEY": "", "CLAUDE_PLUGIN_OPTION_SCALEDOWN_API_KEY": "from-option"}):
            self.assertEqual(scaledown._api_key(), "from-option")
        with mock.patch.dict(os.environ, {"SCALEDOWN_API_KEY": "", "CLAUDE_PLUGIN_OPTION_SCALEDOWN_API_KEY": ""}):
            with mock.patch.object(scaledown, "_keychain_key", return_value=None), mock.patch.object(scaledown, "_file_key", return_value="from-file"):
                self.assertEqual(scaledown._api_key(), "from-file")

    def test_kill_switch(self):
        for value in ("classify", "squeeze, classify"):
            with mock.patch.dict(os.environ, {"LEGION_HOOK_OFF": value}):
                with mock.patch.object(scaledown, "_send") as send:
                    self.assertIn("switched off", self.refused(["a"], "x"))
                send.assert_not_called()
        with mock.patch.dict(os.environ, {"LEGION_HOOK_OFF": "squeeze"}):
            with mock.patch.object(scaledown, "_send", return_value={"scores": {"a": 0.5}}):
                self.assertEqual(scaledown.classify(["a"], "x"), [("a", 0.5)])

    def test_host_is_validated_and_configurable(self):
        for bad in ("1.2.3.4", "localhost", "evil.example.com/path", "a b.example.com", "https://api.example.com", "-x.example.com", "exa mple.com"):
            with mock.patch.object(scaledown, "_send") as send:
                self.assertIn("plain host name", self.refused(["a"], "x", host=bad), bad)
            send.assert_not_called()
        send = mock.Mock(return_value={"scores": {"a": 0.5}})
        with mock.patch.object(scaledown, "_send", send):
            scaledown.classify(["a"], "x", host="API.Example.org")
            self.assertEqual(send.call_args[0][0], "api.example.org")
            with mock.patch.dict(os.environ, {"LEGION_SCALEDOWN_HOST": "api.other.example"}):
                scaledown.classify(["a"], "x")
            self.assertEqual(send.call_args[0][0], "api.other.example")

    def test_text_is_capped(self):
        send = mock.Mock(return_value={"scores": {"a": 0.5}})
        with mock.patch.object(scaledown, "_send", send):
            scaledown.classify(["a"], "z" * 500000)
        self.assertLessEqual(len(send.call_args[0][2]["text"]), 200000)

    def test_private_and_loopback_addresses_are_refused(self):
        deadline = time.monotonic() + 5
        for address in ("127.0.0.1", "10.0.0.5", "192.168.1.9", "169.254.169.254", "::1", "fd00::1"):
            found = [(socket.AF_INET, socket.SOCK_STREAM, 6, "", (address, 443))]
            with mock.patch.object(socket, "getaddrinfo", return_value=found):
                with self.assertRaises(Exception) as caught:
                    scaledown._public_address("api.example.org", deadline)
            self.assertIn("no public address", str(caught.exception), address)
        found = [(socket.AF_INET, socket.SOCK_STREAM, 6, "", ("127.0.0.1", 443)), (socket.AF_INET, socket.SOCK_STREAM, 6, "", ("93.184.216.34", 443))]
        with mock.patch.object(socket, "getaddrinfo", return_value=found):
            self.assertEqual(scaledown._public_address("api.example.org", deadline), "93.184.216.34")

    def test_transport_errors_never_carry_the_key(self):
        class Boom(object):
            def __init__(self, *args, **kwargs):
                self.sock = None

            def request(self, *args, **kwargs):
                raise OSError("secret " + ScaleDownTests.KEY)

            def close(self):
                pass

        with mock.patch.object(scaledown, "_public_address", return_value="93.184.216.34"), mock.patch.object(scaledown, "_Pinned", Boom):
            message = self.refused(["a"], "x")
        self.assertNotIn(self.KEY, message)
        self.assertIn("request failed", message)

    def test_a_non_200_response_is_refused_without_leaking(self):
        class Response(object):
            status = 401

            def read(self, n=-1):
                return ("bad key " + ScaleDownTests.KEY).encode()

        class Conn(object):
            def __init__(self, *args, **kwargs):
                self.sock = None

            def request(self, method, path, body=None, headers=None):
                self.headers = headers

            def getresponse(self):
                return Response()

            def close(self):
                pass

        with mock.patch.object(scaledown, "_public_address", return_value="93.184.216.34"), mock.patch.object(scaledown, "_Pinned", Conn):
            message = self.refused(["a"], "x")
        self.assertNotIn(self.KEY, message)


class LgRouteTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix="lg-route-")
        self.addCleanup(lambda: __import__("shutil").rmtree(self.tmp, ignore_errors=True))
        env = mock.patch.dict(os.environ, {"HOME": self.tmp, "USERPROFILE": self.tmp, "LEGION_PROJECT_DIR": self.tmp})
        env.start()
        self.addCleanup(env.stop)
        lg._reset_caches()
        self.addCleanup(lg._reset_caches)
        self.script = load_script("lg-route")

    def run_main(self, argv, stdin=None):
        out = io.StringIO()
        err = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            if stdin is not None:
                with mock.patch.object(sys, "stdin", io.StringIO(stdin)):
                    code = self.script.main(argv)
            else:
                code = self.script.main(argv)
        return code, out.getvalue(), err.getvalue()

    def test_prints_the_structured_route(self):
        code, out, err = self.run_main(["--no-record", "rotate the signing keys for the release build"])
        self.assertEqual(code, 0)
        route = json.loads(out)
        self.assertEqual(router.check_route(route), [])
        self.assertEqual(route["role"], "alchemist-specialist")
        self.assertEqual(route["risk"], "L3")
        self.assertTrue(route["conditions"]["critical_path"])

    def test_line_flag_and_stdin(self):
        code, out, err = self.run_main(["--no-record", "--line"], stdin="fix the failing parser test in src/parser.py")
        self.assertEqual(code, 0)
        self.assertRegex(out.strip(), HookLineTests.LINE)

    def test_no_prompt_is_an_error(self):
        code, out, err = self.run_main(["--no-record"], stdin="")
        self.assertEqual(code, 2)

    def test_help_and_bad_cwd_flag(self):
        self.assertEqual(self.run_main(["--help"])[0], 0)
        self.assertEqual(self.run_main(["--cwd"])[0], 2)

    def test_route_is_written_to_the_event_store(self):
        code, out, err = self.run_main(["add a tooltip to the settings button"])
        self.assertEqual(code, 0)
        st = store.try_repo(self.tmp)
        self.assertIsNotNone(st)
        try:
            rows = st.rows("SELECT kind, data_json FROM events WHERE kind = 'route'")
        finally:
            st.close()
        self.assertEqual(len(rows), 1)
        data = json.loads(rows[0]["data_json"])
        self.assertEqual(data["role"], json.loads(out)["role"])
        self.assertEqual(data["conditions"]["domain"], "engineering")


class LgDecideTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix="lg-decide-")
        self.addCleanup(lambda: __import__("shutil").rmtree(self.tmp, ignore_errors=True))
        env = mock.patch.dict(os.environ, {"HOME": self.tmp, "USERPROFILE": self.tmp, "LEGION_PROJECT_DIR": self.tmp, "LEGION_DECIDE_BACKEND": ""})
        env.start()
        self.addCleanup(env.stop)
        lg._reset_caches()
        self.addCleanup(lg._reset_caches)
        self.script = load_script("lg-decide")
        cache = os.path.join(self.tmp, "cache")
        os.makedirs(cache)
        patch = mock.patch.object(self.script.lg, "_cache_dir", return_value=cache)
        patch.start()
        self.addCleanup(patch.stop)
        self.cache = cache

    def cfg(self, backend="scaledown", shadow=True):
        cfg = default_cfg()
        cfg["decide"]["backend"] = backend
        cfg["decide"]["shadow"] = shadow
        if backend == "scaledown":
            cfg["decide"]["commit_corpus"] = self.approved_corpus()
        return cfg

    def approved_corpus(self):
        path = os.path.join(self.tmp, "approved-corpus.jsonl")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(json.dumps({"id": "r1", "text": "a recorded repeat mistake"}) + "\n")
        return path

    def parse(self, *argv):
        return self.script.build_parser().parse_args(list(argv))

    def call(self, fn, args, cfg):
        out = io.StringIO()
        err = io.StringIO()
        code = 0
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            try:
                fn(args, cfg)
            except SystemExit as stop:
                code = stop.code
        return code, out.getvalue(), err.getvalue()

    def diff_file(self, text="diff --git a/x b/x\n+retry\n"):
        path = os.path.join(self.tmp, "change.diff")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(text)
        return path

    def write_marker(self, passed=True, threshold=0.5):
        with open(os.path.join(self.cache, self.script.MARKER), "w", encoding="utf-8") as handle:
            json.dump({"passed": passed, "threshold": threshold}, handle)

    def test_doctor_with_backend_off_explains_the_opt_in(self):
        code, out, err = self.call(self.script.cmd_doctor, self.parse("doctor"), self.cfg("off"))
        self.assertEqual(code, 2)
        self.assertIn("commit classifier", out)
        self.assertIn("LEGION_DECIDE_BACKEND", out)
        self.assertNotIn("SCALEDOWN_API_KEY", out)

    def test_doctor_with_scaledown_reports_shadow_and_the_data_note(self):
        code, out, err = self.call(self.script.cmd_doctor, self.parse("doctor"), self.cfg())
        self.assertEqual(code, 0)
        self.assertIn("mode: shadow", out)
        self.assertIn("accuracy test: not passed", out)
        self.assertIn("sends the diff", out)

    def test_commit_is_off_by_default_and_makes_no_call_even_with_a_key(self):
        with mock.patch.object(self.script.scaledown, "classify") as classify, mock.patch.object(self.script.scaledown, "_api_key", return_value="k"):
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), self.cfg("off"))
        self.assertEqual(code, 2)
        self.assertIn("commit classifier is off", err)
        classify.assert_not_called()

    def test_commit_with_the_scaledown_backend_still_needs_an_approved_corpus(self):
        cfg = self.cfg()
        cfg["decide"]["commit_corpus"] = ""
        with mock.patch.object(self.script.scaledown, "classify") as classify:
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), cfg)
            self.assertEqual(code, 2)
            self.assertIn("has no approved corpus", err)
            with mock.patch.dict(os.environ, {"LEGION_DECIDE_BACKEND": "scaledown"}):
                code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), self.cfg("off"))
            self.assertEqual(code, 2)
            self.assertIn("has no approved corpus", err)
        classify.assert_not_called()

    def test_commit_turned_on_needs_an_approved_corpus_and_a_key(self):
        cfg = self.cfg("off")
        cfg["decide"]["commit_classifier"] = "on"
        with mock.patch.object(self.script.scaledown, "classify") as classify, mock.patch.object(self.script.scaledown, "_api_key", return_value="k"):
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), cfg)
        self.assertEqual(code, 2)
        self.assertIn("has no approved corpus", err)
        cfg["decide"]["commit_corpus"] = self.diff_file()
        with mock.patch.object(self.script.scaledown, "classify") as classify, mock.patch.object(self.script.scaledown, "_api_key", return_value=""):
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), cfg)
        self.assertEqual(code, 2)
        self.assertIn("no ScaleDown key is set", err)
        classify.assert_not_called()

    def test_commit_turned_on_runs_in_shadow_with_the_approved_corpus(self):
        corpus = os.path.join(self.tmp, "approved.jsonl")
        with open(corpus, "w", encoding="utf-8") as handle:
            handle.write(json.dumps({"id": "r1", "text": "test_io times out on Windows"}) + "\n")
        cfg = self.cfg("off")
        cfg["decide"]["commit_classifier"] = "on"
        cfg["decide"]["commit_corpus"] = corpus
        seen = {}

        def fake(labels, text, host=None, timeout=None):
            seen["text"] = text
            return [("repeat", 0.1)]
        with mock.patch.object(self.script.scaledown, "classify", side_effect=fake), mock.patch.object(self.script.scaledown, "_api_key", return_value="k"):
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), cfg)
        self.assertEqual(code, 0, err)
        self.assertIn("mode: shadow", out)
        self.assertIn("test_io times out on Windows", seen["text"])

    def test_generic_commands_refuse_the_scaledown_backend(self):
        with self.assertRaises(SystemExit) as caught:
            self.script.generic_guard(self.cfg("scaledown"))
        self.assertEqual(caught.exception.code, 2)
        with mock.patch.object(self.script.lg, "decide") as decide:
            code, out, err = self.call(lambda a, c: self.script.ask(c, "state", {"q": self.script.noul("x")}, None, "yes"), None, self.cfg("scaledown"))
        self.assertEqual(code, 2)
        decide.assert_not_called()
        self.script.generic_guard(self.cfg("off"))

    def test_shadow_commit_scores_records_and_never_blocks(self):
        corpus = os.path.join(self.tmp, "corpus.jsonl")
        with open(corpus, "w", encoding="utf-8") as handle:
            handle.write(json.dumps({"id": "r1", "text": "forgot to close the file handle"}) + "\n")
        big = "+" + "x" * 5000 + "\n"
        seen = {}

        def fake(labels, text, host=None, timeout=None):
            seen["labels"] = labels
            seen["text"] = text
            seen["host"] = host
            return [("repeat", 0.93)]

        events = []
        with mock.patch.object(self.script.scaledown, "classify", side_effect=fake), mock.patch.object(self.script.lg, "record_event", side_effect=lambda proj, kind, data: events.append((kind, data))):
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file(big), "--corpus", corpus, "--max-chars", "1000", "--host", "api.example.org"), self.cfg())
        self.assertEqual(code, 0)
        self.assertIn("mode: shadow", out)
        self.assertIn("True", out)
        self.assertIn("cut at 1000 characters", seen["text"])
        self.assertIn("RECORDED REPEAT MISTAKES", seen["text"])
        self.assertIn("forgot to close the file handle", seen["text"])
        self.assertLess(len(seen["text"]), 1500)
        self.assertEqual(seen["host"], "api.example.org")
        self.assertEqual(seen["labels"][0][0], "repeat")
        self.assertEqual(events[0][0], "commit_classify")
        self.assertEqual(events[0][1]["mode"], "shadow")
        self.assertEqual(events[0][1]["flagged"], ["repeat"])
        self.assertNotIn("x" * 50, json.dumps(events[0][1]))

    def test_custom_labels_and_json_output(self):
        with mock.patch.object(self.script.scaledown, "classify", return_value=[("a", 0.2), ("b", 0.8)]) as classify, mock.patch.object(self.script.lg, "record_event"):
            code, out, err = self.call(self.script.cmd_commit, self.parse("--json", "commit", "--diff", self.diff_file(), "--label", "a=first rubric", "--label", "b=second rubric"), self.cfg())
        self.assertEqual(code, 0)
        self.assertEqual(classify.call_args[0][0], [("a", "first rubric"), ("b", "second rubric")])
        rows = json.loads(out)
        self.assertEqual([r["flagged"] for r in rows], [False, True])

    def test_a_refused_classify_is_a_clean_failure(self):
        with mock.patch.object(self.script.scaledown, "classify", side_effect=scaledown._Refused("no api key")):
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), self.cfg())
        self.assertEqual(code, 2)
        self.assertIn("no api key", err)

    def test_empty_diff_is_refused(self):
        with mock.patch.object(self.script.scaledown, "classify") as classify:
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file("  \n")), self.cfg())
        self.assertEqual(code, 2)
        classify.assert_not_called()

    def test_enforcing_mode_needs_a_passing_accuracy_test(self):
        with mock.patch.object(self.script.scaledown, "classify", return_value=[("repeat", 0.9)]) as classify:
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), self.cfg(shadow=False))
            self.assertEqual(code, 2)
            classify.assert_not_called()
            self.write_marker(False)
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), self.cfg(shadow=False))
            self.assertEqual(code, 2)
            self.write_marker(True, 0.9)
            code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), self.cfg(shadow=False))
            self.assertEqual(code, 2)

    def test_enforcing_mode_exits_three_when_flagged(self):
        self.write_marker(True)
        with mock.patch.object(self.script.lg, "record_event"):
            with mock.patch.object(self.script.scaledown, "classify", return_value=[("repeat", 0.9)]):
                code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), self.cfg(shadow=False))
                self.assertEqual(code, 3)
                self.assertIn("mode: enforcing", out)
            with mock.patch.object(self.script.scaledown, "classify", return_value=[("repeat", 0.1)]):
                code, out, err = self.call(self.script.cmd_commit, self.parse("commit", "--diff", self.diff_file()), self.cfg(shadow=False))
                self.assertEqual(code, 0)

    def labels_file(self, repeats=20, fresh=20):
        path = os.path.join(self.tmp, "labels.jsonl")
        with open(path, "w", encoding="utf-8") as handle:
            for i in range(repeats):
                handle.write(json.dumps({"id": "r%d" % i, "label": "repeat", "text": "REPEAT %d" % i}) + "\n")
            for i in range(fresh):
                handle.write(json.dumps({"id": "n%d" % i, "label": "non-repeat", "text": "FRESH %d" % i}) + "\n")
        return path

    def accuracy(self, repeats_hit, fresh_hit, **kw):
        def fake(labels, text, host=None, timeout=None):
            index = int(re.search(r"(REPEAT|FRESH) (\d+)", text).group(2))
            if "REPEAT" in text:
                return [("repeat", 0.9 if index < repeats_hit else 0.1)]
            return [("repeat", 0.9 if index < fresh_hit else 0.1)]

        with mock.patch.object(self.script.scaledown, "classify", side_effect=fake):
            return self.call(self.script.cmd_accuracy, self.parse("commit-accuracy", "--labels", self.labels_file(**kw)), self.cfg())

    def marker(self):
        with open(os.path.join(self.cache, self.script.MARKER), encoding="utf-8") as handle:
            return json.load(handle)

    def test_accuracy_passes_at_the_contract_edge(self):
        code, out, err = self.accuracy(18, 2)
        self.assertEqual(code, 0)
        self.assertIn("pass", out)
        found = self.marker()
        self.assertTrue(found["passed"])
        self.assertEqual((found["repeats_flagged"], found["non_repeats_flagged"]), (18, 2))
        self.assertTrue(self.script.accuracy_passed(0.5))

    def test_accuracy_fails_just_outside_the_edge(self):
        for repeats_hit, fresh_hit in ((17, 0), (20, 3)):
            code, out, err = self.accuracy(repeats_hit, fresh_hit)
            self.assertEqual(code, 2)
            self.assertFalse(self.marker()["passed"])
            self.assertFalse(self.script.accuracy_passed(0.5))

    def test_accuracy_needs_twenty_and_twenty(self):
        code, out, err = self.accuracy(18, 2, repeats=19)
        self.assertEqual(code, 2)
        self.assertIn("exactly", err)
        code, out, err = self.accuracy(18, 2, fresh=21)
        self.assertEqual(code, 2)

    def test_accuracy_marker_is_per_threshold(self):
        self.accuracy(18, 2)
        self.assertTrue(self.script.accuracy_passed(0.5))
        self.assertFalse(self.script.accuracy_passed(0.8))

    def test_diff_comes_from_git_show(self):
        done = mock.Mock(returncode=0, stdout=b"diff --git a/x b/x\n+one\n")
        with mock.patch.object(self.script.subprocess, "run", return_value=done) as run:
            text = self.script.read_diff(self.parse("commit", "--rev", "abc123"), self.tmp)
        self.assertIn("+one", text)
        argv = run.call_args[0][0]
        self.assertEqual(argv[:4], ["git", "-C", self.tmp, "show"])
        self.assertIn("abc123", argv)
        done = mock.Mock(returncode=128, stdout=b"")
        with mock.patch.object(self.script.subprocess, "run", return_value=done):
            with self.assertRaises(SystemExit):
                self.script.read_diff(self.parse("commit", "--rev", "nope"), self.tmp)

    def test_generic_helpers(self):
        self.assertEqual(self.script.kv_list(["a=1", "b", "c=x=y"]), {"a": "1", "b": None, "c": "x=y"})
        path = os.path.join(self.tmp, "items.jsonl")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write('{"id": "a", "text": "one"}\n\nplain line\n{"id": "b", "file": "f.py", "text": "two"}\n')
        self.assertEqual(self.script.read_items(path), {"a": "one", "L3": "plain line", "b": "f.py\ntwo"})
        self.assertEqual(self.script.verdict({"type": "noul", "p": 0.9}), "yes")
        self.assertEqual(self.script.verdict({"type": "noul", "p": 0.5}), "uncertain")
        self.assertEqual(self.script.verdict({"type": "choice", "choice": "a", "p": 0.5}), "review")
        self.assertEqual(self.script.verdict(None), "unknown")


if __name__ == "__main__":
    unittest.main()
