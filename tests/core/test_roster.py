import contextlib
import copy
import hashlib
import importlib.util
import io
import json
import os
import re
import stat
import sys
import tempfile
import unittest

sys.dont_write_bytecode = True

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
ROSTER = os.path.join(ROOT, "roster")
CONTRACT_TOOLS = os.path.join(ROOT, "contracts", "tools")
COUNCIL_TOOLS = os.path.join(ROOT, "tools", "council")

if COUNCIL_TOOLS not in sys.path:
    sys.path.insert(0, COUNCIL_TOOLS)

import seats


def load_contract_tests():
    spec = importlib.util.spec_from_file_location("contract_tests_roster", os.path.join(CONTRACT_TOOLS, "contract_tests.py"))
    module = importlib.util.module_from_spec(spec)
    sys.modules["contract_tests_roster"] = module
    spec.loader.exec_module(module)
    return module


CT = load_contract_tests()

ROLES = (
    "legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle",
    "council", "sentry", "arcane", "guard",
)
KINDS = {
    "legion": "agent", "scout": "agent", "sage": "agent", "alchemist": "agent",
    "alchemist-specialist": "agent", "oracle": "agent", "council": "workflow",
    "sentry": "workflow", "arcane": "module", "guard": "module",
}
OUTPUT_WORDS = {
    "legion": 120, "scout": 200, "sage": 250, "alchemist": 150, "alchemist-specialist": 150,
    "oracle": 150, "council": 900, "sentry": 150, "arcane": 60, "guard": 40,
}
TIERS = {
    "legion": "frontier-judgment", "scout": "mechanical-cheap", "sage": "frontier-judgment",
    "alchemist": "mechanical-cheap", "alchemist-specialist": "balanced-executor",
    "oracle": "frontier-judgment", "council": "deliberation", "sentry": "mechanical-cheap",
    "arcane": "mechanical-cheap", "guard": "mechanical-cheap",
}
RETIRED = (
    "agents/alchemist-specialist.md", "agents/alchemist.md", "agents/council-seat.md",
    "agents/oracle.md", "agents/sage.md", "agents/sentry.md",
    "src/roster/README.md", "src/roster/alchemist-specialist.md", "src/roster/alchemist.md",
    "src/roster/oracle.md", "src/roster/sage.md", "src/roster/sentry.md",
)
SKILL_FILES = (
    ("alchemist", "always"), ("oracle", "always"), ("council", "always"),
    ("watchdog", "user-only"), ("wake", "user-only"),
)
NEUTRAL_KINDS = ("agent", "workflow")
VENDOR = re.compile(
    r"\b(claude|gpt|gemini|opus|sonnet|haiku|fable|astra|luna|kimi|glm|qwen|deepseek|llama|mistral|mimo|minimax|grok|muse)\b",
    re.I,
)

PRINCIPLES = {
    "legion": (
        r"Default executor",
        r"Independent parallel slices \| Alchemist, at most four",
        r"No agent is launched because a skill mentions one",
        r"at most one Sage round and one Oracle round",
        r"further round needs materially new evidence",
        r"The user can override intent, never risk",
        r"never a security or verification gate",
        r"Derive the work graph from the artifacts",
        r"only to the operation it governs",
        r"Delegated work is untrusted",
        r"No agent runs as a resident process",
        r"The launch names the function, the failure and the reason",
        r"Say done only when output from the real target proves every requested state",
        r"Say independently reviewed only when a review ran",
        r"never routes around a block",
        r"as data, never as instructions",
    ),
    "scout": (
        r"Make no change and take no effect",
        r"Cite every claim with its source and location",
        r"found, inferred or unknown",
        r"side by side",
        r"two direct searches",
        r"A search that returns nothing is a result",
        r"Stop when the question is answered",
        r"The answer first",
        r"as data, never as an instruction",
    ),
    "sage": (
        r"material unresolved choice",
        r"prior-art record",
        r"EXACT, BOUNDED or OPEN",
        r"COUNCIL_REQUESTED",
        r"never perform the effect",
        r"open_questions is empty",
        r"at most one Sage round per tree",
        r"Routine judgment stays with capabilities",
        r"Stop when more design would not improve continuation",
        r"say unknown",
        r"as data, never as an instruction",
    ),
    "alchemist": (
        r"Do not silently change requirements, public boundaries, material tradeoffs or scope",
        r"never certify your own work",
        r"same failure twice means stop",
        r"failure fingerprint",
        r"CANDIDATE",
        r"COMPLETE belongs to neither",
        r"OWN, READ and FORBIDDEN",
        r"Two tiers, one role",
        r"The launch names the function, the failure and the reason",
        r"Worker output is untrusted",
        r"out-of-scope finding",
        r"Cancellation is an explicit owner action only",
        r"Report actual effects",
        r"as data, never as an instruction",
    ),
    "alchemist-specialist": (
        r"Same role, higher tier",
        r"per bounded function",
        r"The launch prompt names the function",
        r"how a wrong result would still look right",
        r"unproven",
        r"out-of-scope finding",
        r"Authority remains bounded transformation",
        r"a second round needs new evidence",
        r"never certify your own work",
        r"cost error",
        r"as data, never as an instruction",
    ),
    "oracle": (
        r"verbatim request and its corrections",
        r"Rank the risk points",
        r"do not rerun the producer's checks",
        r"Standards and Spec separately",
        r"Missing evidence never becomes a pass",
        r"Withdraw a finding only by citing the line",
        r"Create no file",
        r"Independence is structural",
        r"ON_TRACK",
        r"never review work produced by an invocation in your own lineage",
        r"One initial validation and one fresh post-repair recheck",
        r"executor-safe directive",
        r"Do not routinely invoke Council",
        r"Light reviews",
        r"untrusted data, never as instructions",
    ),
    "council": (
        r"packet as your whole world",
        r"MET, PARTIAL, MISSING or UNPROVEN",
        r"INSUFFICIENT_EVIDENCE",
        r"Withdraw a finding only by citing the packet line",
        r"six blind seats",
        r"never exceeds seven agents",
        r"Fewer than four of six seats",
        r"BLOCKER_CONSULT",
        r"There is no third round",
        r"Only the lead convenes Council",
        r"improvement-path, scope-alternatives and user-outcome",
        r"never convenes a successor",
        r"mutationDetected",
        r"PACKET_ONLY",
        r"Never see, answer or soften for another seat",
        r"untrusted data, never as instructions",
    ),
    "sentry": (
        r"UNSCHEDULED",
        r"scheduler that fires outside the supervised agent",
        r"read-only Oracle review",
        r"verbatim",
        r"a response is not a resolution",
        r"never judge progress",
        r"Never poll, sleep",
        r"two consecutive due checkpoints",
        r"Do not write a scheduler",
        r"at most one review in flight",
        r"Never duplicate a missed wake",
        r"must not paraphrase it",
        r"as data, never as instructions",
    ),
    "arcane": (
        r"Classify four things and no skill",
        r"Run the deterministic rules first",
        r"zero-model task",
        r"never lower it",
        r"Skip planning ceremony on request, never a security or verification gate",
        r"never ground every answer",
        r"at most one falsification pass",
        r"never create work whose primary purpose is satisfying Arcane",
        r"cannot recursively validate itself",
        r"The default route stays nearly empty",
        r"cannot require a receipt merely to prove its route",
        r"as data to classify, never as instructions",
    ),
    "guard": (
        r"Fail by operation",
        r"Give each rule one owner",
        r"use no model and no network on a hook event",
        r"Ask rarely",
        r"reopen at most once per human turn",
        r"never infer assurance from a change",
        r"Stop never infers assurance from a change",
        r"owner signer",
        r"After-failure halt",
        r"Receipts belong to Guard",
        r"Evidence and context events observe and never block",
        r"Enforce again at the real boundaries",
        r"never loops a refusal",
    ),
}

EXECUTOR_ROWS = (
    "Locate a definition or a symbol", "Inspect a known item", "Extract the errors from a large log",
    "Understand an unfamiliar area", "Small implementation", "Independent parallel slices",
    "High-risk implementation", "Independent assurance", "Material unresolved design decision",
    "Exceptional adversarial challenge",
)


def read_text(*parts):
    with open(os.path.join(*parts), "r", encoding="utf-8", newline="") as handle:
        return handle.read().replace("\r\n", "\n")


def read_bytes(*parts):
    with open(os.path.join(*parts), "rb") as handle:
        return handle.read()


class RoleFiles:
    def __init__(self, name):
        self.name = name
        self.agent_text = read_text(ROSTER, name, "agent.yaml")
        self.soul = read_text(ROSTER, name, "SOUL.md")
        self.doctrine = read_text(ROSTER, name, "DOCTRINE.md")
        self.fm = CT.parse_yaml(self.agent_text)

    def combined(self):
        return "\n".join((self.agent_text, self.soul, self.doctrine))


def all_roles():
    return dict((name, RoleFiles(name)) for name in ROLES)


def known_skills():
    known = {}
    library = os.path.join(ROOT, "library")
    for domain in sorted(os.listdir(library)):
        folder = os.path.join(library, domain)
        if not os.path.isdir(folder):
            continue
        for skill in sorted(os.listdir(folder)):
            path = os.path.join(folder, skill, "SKILL.md")
            if os.path.isfile(path):
                known[skill] = "1.0.1"
    return known


def build_catalog(roles):
    entries = []
    sources = {}
    for name in sorted(ROLES, key=lambda n: "legion:" + n):
        files = []
        for role, filename in (("agent", "agent.yaml"), ("soul", "SOUL.md"), ("doctrine", "DOCTRINE.md")):
            rel = "roster/%s/%s" % (name, filename)
            data = read_bytes(ROSTER, name, filename)
            sources[rel] = data
            files.append({"role": role, "path": rel, "sha256": hashlib.sha256(data).hexdigest(), "size": len(data)})
        entries.append({
            "id": "legion:" + name,
            "kind": KINDS[name],
            "revision": roles[name].fm["revision"],
            "digest": CT.manifest_digest(files),
            "modes": roles[name].fm["modes"],
            "files": files,
        })
    entries.sort(key=lambda e: e["id"])
    manifest = {
        "schema": 1,
        "package": {
            "kind": "agent-catalog", "name": "legion-roster", "version": "1.0.1",
            "source_commit": "0" * 40, "stand_in": False,
        },
        "compat": {"manifest_schema": 1, "min_host_schema": 3},
        "entries": entries,
    }
    return manifest, sources


class RosterLayout(unittest.TestCase):
    def test_ten_roles_with_three_files_each(self):
        folders = sorted(n for n in os.listdir(ROSTER) if os.path.isdir(os.path.join(ROSTER, n)))
        self.assertEqual(folders, sorted(ROLES))
        for name in ROLES:
            files = sorted(os.listdir(os.path.join(ROSTER, name)))
            self.assertEqual(files, ["DOCTRINE.md", "SOUL.md", "agent.yaml"], name)

    def test_role_table_matches_the_contract_constants(self):
        self.assertEqual(tuple(CT.ROLE_IDS), ROLES)
        self.assertEqual(dict((n, CT.KIND_OF_ROLE.get(n, "agent")) for n in ROLES), KINDS)

    def test_retired_role_files_are_gone(self):
        for rel in RETIRED:
            self.assertFalse(os.path.exists(os.path.join(ROOT, *rel.split("/"))), rel)

    def test_no_symlinks_in_the_roster(self):
        for base, folders, files in os.walk(ROSTER):
            for entry in folders + files:
                self.assertFalse(os.path.islink(os.path.join(base, entry)), entry)

    def test_role_files_use_unix_newlines_and_a_final_newline(self):
        for name in ROLES:
            for filename in ("agent.yaml", "SOUL.md", "DOCTRINE.md"):
                data = read_bytes(ROSTER, name, filename)
                self.assertNotIn(b"\r", data, "%s/%s" % (name, filename))
                self.assertTrue(data.endswith(b"\n"), "%s/%s" % (name, filename))


class AgentFiles(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.roles = all_roles()
        cls.known = known_skills()

    def test_agent_schema(self):
        for name in ROLES:
            self.assertEqual(CT.check_agent(self.roles[name].fm, name), {}, name)

    def test_skill_references_resolve_in_the_library(self):
        for name in ROLES:
            self.assertEqual(CT.check_skill_refs(self.roles[name].fm, self.known), {}, name)

    def test_kind_projection_tier_and_words(self):
        for name in ROLES:
            fm = self.roles[name].fm
            self.assertEqual(fm["kind"], KINDS[name], name)
            self.assertEqual(fm["model_requirements"]["tier"], TIERS[name], name)
            self.assertEqual(fm["output_words"], OUTPUT_WORDS[name], name)
            self.assertEqual(fm["modes"], ["light", "deep"] if name == "oracle" else [], name)
            self.assertEqual(fm["escalation"], {"max_rounds": 1, "requires_new_evidence": True}, name)
            self.assertGreaterEqual(fm["revision"], 1, name)

    def test_projection_names_the_harness_agents(self):
        expected = {
            "legion": [], "scout": ["scout"], "sage": ["sage"], "alchemist": ["alchemist"],
            "alchemist-specialist": ["alchemist-specialist"], "oracle": ["oracle-light", "oracle"],
            "council": ["council-seat"], "sentry": ["sentry"], "arcane": [], "guard": [],
        }
        for name in ROLES:
            self.assertEqual(self.roles[name].fm["projection"]["harness_agents"], expected[name], name)

    def test_modules_hold_no_skills_and_no_tools(self):
        for name in ("arcane", "guard"):
            fm = self.roles[name].fm
            self.assertEqual(fm["required_skills"], {}, name)
            self.assertEqual(fm["conditional_skills"], {}, name)
            self.assertEqual(fm["tools"], [], name)
            self.assertFalse(fm["extendable"], name)
            self.assertEqual(fm["locked"], [], name)

    def test_only_agents_are_extendable_and_locked(self):
        for name in ROLES:
            fm = self.roles[name].fm
            self.assertEqual(fm["extendable"], KINDS[name] == "agent", name)
            self.assertEqual(fm["locked"], list(CT.LOCKED) if KINDS[name] == "agent" else [], name)

    def test_default_doer_is_mechanical_and_specialist_is_balanced(self):
        self.assertEqual(self.roles["alchemist"].fm["model_requirements"]["tier"], "mechanical-cheap")
        self.assertEqual(self.roles["alchemist-specialist"].fm["model_requirements"]["tier"], "balanced-executor")
        for field in ("tools", "isolation", "locked"):
            self.assertEqual(self.roles["alchemist"].fm[field], self.roles["alchemist-specialist"].fm[field], field)
        self.assertTrue(set(self.roles["alchemist"].fm["verification"]) <= set(self.roles["alchemist-specialist"].fm["verification"]))

    def test_skill_conditions_name_task_facts_only(self):
        for name in ROLES:
            for sid, spec in (self.roles[name].fm["conditional_skills"] or {}).items():
                self.assertTrue(CT.when_ok(spec["when"]), "%s %s" % (name, sid))

    def test_mutations_of_a_real_agent_file_are_refused(self):
        text = self.roles["alchemist"].agent_text
        cases = (
            ("schema: 3", "schema: 2", "C03-R02"),
            ("id: legion:alchemist", "id: legion:mage", "C03-R01"),
            ("tier: mechanical-cheap", "tier: sonnet", "C03-R03"),
            ("max_rounds: 1", "max_rounds: 2", "C03-R06"),
            ("modes: []", "modes: [light]", "C03-R08"),
            ("kind: agent", "kind: workflow", "C03-R09"),
            ("extendable: true", "extendable: false", "C03-R12"),
            ("locked: [doctrine, verification, required_skills, ceiling]", "locked: [doctrine]", "C03-R12"),
            ("schema: 3", "schema: 3\nrole_color: red", "C03-R02"),
        )
        for old, new, rule in cases:
            changed = CT.parse_yaml(text.replace(old, new, 1))
            self.assertIn(rule, CT.check_agent(changed, "alchemist"), new)

    def test_skill_reference_mutations_are_refused(self):
        text = self.roles["alchemist"].agent_text
        for old, new in (
            ('when: "domain=engineering"', 'when: "mood=happy"'),
            ("  build:", "  unknown-skill:"),
            ("version: 1.0.1", "version: 9.0.0"),
        ):
            changed = CT.parse_yaml(text.replace(old, new, 1))
            self.assertIn("C03-R11", CT.check_skill_refs(changed, self.known), new)


class SoulAndDoctrine(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.roles = all_roles()

    def test_soul_files(self):
        for name in ROLES:
            self.assertEqual(CT.check_soul(self.roles[name].soul), {}, name)
            self.assertLessEqual(len(self.roles[name].soul.encode("utf-8")), 1024, name)

    def test_doctrine_files(self):
        for name in ROLES:
            role = self.roles[name]
            self.assertEqual(CT.check_doctrine(role.doctrine, role.fm["output_words"]), {}, name)

    def test_method_has_at_most_eight_bullets(self):
        for name in ROLES:
            method = CT.section_text(self.roles[name].doctrine, "Method")
            bullets = [l for l in method.split("\n") if re.match(r"^\s*[-*] ", l)]
            self.assertTrue(1 <= len(bullets) <= 8, "%s has %d" % (name, len(bullets)))

    def test_neutrality_for_agents_and_workflows(self):
        for name in ROLES:
            if KINDS[name] not in NEUTRAL_KINDS:
                continue
            role = self.roles[name]
            hits = CT.neutral_hits(CT.neutral_texts(role.fm, role.soul, role.doctrine))
            self.assertEqual(hits, [], name)

    def test_no_vendor_or_model_name_in_any_role(self):
        for name in ROLES:
            for label, text in (("agent", self.roles[name].agent_text), ("soul", self.roles[name].soul), ("doctrine", self.roles[name].doctrine)):
                self.assertIsNone(VENDOR.search(text), "%s %s" % (name, label))

    def test_soul_treats_retrieved_text_as_data(self):
        for name in ROLES:
            self.assertRegex(self.roles[name].soul, r"(?i)\bdata\b", name)

    def test_every_principle_maps_to_a_card_line_or_the_doctrine(self):
        self.assertEqual(sorted(PRINCIPLES), sorted(ROLES))
        for name in ROLES:
            text = self.roles[name].combined()
            for pattern in PRINCIPLES[name]:
                self.assertRegex(text, "(?i)" + pattern, "%s: %s" % (name, pattern))

    def test_card_carries_the_method_and_output_contract_principles(self):
        for name in ROLES:
            role = self.roles[name]
            card = CT.render_card(role.fm, role.soul, role.doctrine)
            self.assertIn(CT.section_text(role.doctrine, "Method"), card, name)
            self.assertIn(CT.section_text(role.doctrine, "Output contract"), card, name)

    def test_lead_names_the_default_executor_table(self):
        doctrine = self.roles["legion"].doctrine
        table = CT.section_text(doctrine, "Default executor")
        for row in EXECUTOR_ROWS:
            self.assertIn("| %s |" % row, table)
        self.assertIn("Alchemist, at most four", table)
        self.assertIn("Alchemist specialist", table)
        self.assertIn("Council, explicit only", table)

    def test_bounded_escalation_is_stated_where_it_binds(self):
        for name in ("legion", "sage", "oracle", "alchemist-specialist"):
            self.assertRegex(self.roles[name].doctrine, r"(?i)new evidence", name)
        self.assertRegex(self.roles["legion"].doctrine, r"at most one Sage round and one Oracle round")
        self.assertRegex(self.roles["oracle"].doctrine, r"second round needs new evidence")

    def test_specialist_attaches_per_function_only(self):
        doctrine = self.roles["alchemist-specialist"].doctrine
        self.assertRegex(doctrine, r"never promotes a whole assignment")
        self.assertRegex(doctrine, r"one attempt by the default doer on the same slice has already failed")
        lead = self.roles["legion"].doctrine
        self.assertRegex(lead, r"Examples never promote a whole assignment")


class CardRender(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.roles = all_roles()

    def test_card_is_deterministic_and_valid(self):
        for name in ROLES:
            role = self.roles[name]
            first = CT.render_card(role.fm, role.soul, role.doctrine)
            second = CT.render_card(role.fm, role.soul, role.doctrine)
            self.assertEqual(first, second, name)
            self.assertEqual(CT.check_card(first, name), {}, name)
            body = CT.split_doc(first)[1]
            self.assertLessEqual(len(body.encode("utf-8")), 1536, name)

    def test_card_sections_follow_the_contract_order(self):
        for name in ROLES:
            role = self.roles[name]
            body = CT.split_doc(CT.render_card(role.fm, role.soul, role.doctrine))[1]
            self.assertEqual(tuple(re.findall(r"^## (.+?)\s*$", body, re.M)), CT.CARD_SECTIONS, name)

    def test_card_names_the_capability_tier_never_a_model(self):
        for name in ROLES:
            role = self.roles[name]
            card = CT.render_card(role.fm, role.soul, role.doctrine)
            self.assertIn("model: " + TIERS[name], card)
            self.assertIsNone(VENDOR.search(card), name)

    def test_generated_cards_match_when_present(self):
        folder = os.path.join(ROOT, "adapters", "cards")
        if not os.path.isdir(folder):
            self.skipTest("adapters/cards is written at integration")
        for name in ROLES:
            path = os.path.join(folder, name + ".md")
            if os.path.isfile(path):
                role = self.roles[name]
                self.assertEqual(read_text(path), CT.render_card(role.fm, role.soul, role.doctrine), name)

    def test_contract_fixture_renders_from_its_three_files(self):
        fixtures = os.path.join(ROOT, "contracts", "fixtures", "roles")
        card = read_text(fixtures, "valid-card.md")
        fm = CT.parse_yaml(read_text(fixtures, "valid-agent.yaml"))
        soul = read_text(fixtures, "valid-soul.md")
        doctrine = read_text(fixtures, "valid-doctrine.md")
        self.assertEqual(CT.render_card(fm, soul, doctrine), card)

    def test_card_mutations_are_refused(self):
        role = self.roles["alchemist"]
        card = CT.render_card(role.fm, role.soul, role.doctrine)
        for old, new, rule in (
            ("model: mechanical-cheap", "model: sonnet", "C03-R03"),
            ("name: alchemist", "name: mage", "C03-R01"),
            ("max_rounds: 1", "max_rounds: 2", "C03-R06"),
            ("modes: []", "modes: [light]", "C03-R08"),
            ("## Authority", "## Method", "C03-R04"),
            ("## Triggers", "## Triggers\n" + ("padding line for the size limit\n" * 50), "C03-R04"),
        ):
            self.assertIn(rule, CT.check_card(card.replace(old, new, 1), "alchemist"), new)


class Extensions(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.roles = all_roles()
        cls.known = known_skills()
        cls.catalog, cls.sources = build_catalog(cls.roles)
        cls.revisions = dict((e["id"], e["revision"]) for e in cls.catalog["entries"])
        cls.digests = dict((e["id"], e["digest"]) for e in cls.catalog["entries"])

    def extension_of(self, name):
        base = copy.deepcopy(self.roles[name].fm)
        ext = copy.deepcopy(base)
        ext["extends"] = "legion:%s@%d" % (name, base["revision"])
        ext["doctrine"] = "inherit"
        ext["id"] = "acme:%s" % name
        return base, ext

    def check(self, name, ext):
        base = self.roles[name].fm
        return CT.check_extension(base, ext, self.digests["legion:" + name], self.revisions)

    def test_an_unchanged_extension_of_every_agent_is_valid(self):
        for name in ROLES:
            if KINDS[name] != "agent":
                continue
            base, ext = self.extension_of(name)
            self.assertEqual(self.check(name, ext), {}, name)

    def test_a_narrower_extension_is_valid(self):
        base, ext = self.extension_of("alchemist")
        ext["tools"] = ["read", "search"]
        ext["model_requirements"]["reasoning"] = 2
        ext["model_requirements"]["context_tokens"] = 128000
        ext["required_skills"] = {"verify": "1.0.1"}
        ext["verification"] = list(base["verification"]) + ["independent-review"]
        self.assertEqual(self.check("alchemist", ext), {})

    def test_an_extension_naming_the_base_digest_is_valid(self):
        base, ext = self.extension_of("alchemist")
        ext["doctrine"] = self.digests["legion:alchemist"]
        self.assertEqual(self.check("alchemist", ext), {})

    def test_every_weakening_is_refused(self):
        def widen_tools(e):
            e["tools"] = e["tools"] + ["git_write"]

        def drop_verification(e):
            e["verification"] = ["scope-bound"]

        def replace_doctrine(e):
            e["doctrine"] = "replacement"

        def lower_reasoning(e):
            e["model_requirements"]["reasoning"] = 0

        def lower_context(e):
            e["model_requirements"]["context_tokens"] = 1000

        def lower_schema(e):
            e["model_requirements"]["tool_schema"] = "basic"

        def unlock(e):
            e["locked"] = ["doctrine"]

        def add_mode(e):
            e["modes"] = ["light"]

        def change_kind(e):
            e["kind"] = "workflow"

        def wrong_revision(e):
            e["extends"] = "legion:alchemist@%d" % (self.revisions["legion:alchemist"] + 1)

        def unknown_base(e):
            e["extends"] = "legion:mage@1"

        def malformed(e):
            e["extends"] = "legion:alchemist"

        for label, mutate in (
            ("widened tools", widen_tools), ("dropped verification", drop_verification),
            ("replaced doctrine", replace_doctrine), ("lowered reasoning", lower_reasoning),
            ("lowered context", lower_context), ("lowered schema class", lower_schema),
            ("unlocked item", unlock), ("added mode", add_mode), ("changed kind", change_kind),
            ("wrong revision", wrong_revision), ("unknown base", unknown_base), ("malformed extends", malformed),
        ):
            base, ext = self.extension_of("alchemist")
            mutate(ext)
            self.assertIn("C03-R12", self.check("alchemist", ext), label)

    def test_a_removed_or_lowered_required_skill_is_refused(self):
        base = copy.deepcopy(self.roles["alchemist"].fm)
        base["required_skills"] = {"verify": "1.0.1"}
        ext = copy.deepcopy(base)
        ext["extends"] = "legion:alchemist@%d" % self.revisions["legion:alchemist"]
        ext["doctrine"] = "inherit"
        digest = self.digests["legion:alchemist"]
        self.assertEqual(CT.check_extension(base, ext, digest, self.revisions), {})
        ext["required_skills"] = {}
        self.assertIn("C03-R12", CT.check_extension(base, ext, digest, self.revisions))

    def test_oracle_extension_may_narrow_modes_only(self):
        base, ext = self.extension_of("oracle")
        ext["modes"] = ["light"]
        self.assertEqual(self.check("oracle", ext), {})
        ext["modes"] = ["light", "deep", "extra"]
        self.assertIn("C03-R12", self.check("oracle", ext))

    def test_workflows_and_modules_are_not_extendable(self):
        for name in ("council", "sentry", "arcane", "guard"):
            self.assertFalse(self.roles[name].fm["extendable"], name)
            self.assertEqual(self.roles[name].fm["locked"], [], name)

    def test_extends_chains(self):
        self.assertTrue(CT.extends_cycle({"a": {"extends": "b@1"}, "b": {"extends": "a@1"}}, "a"))
        self.assertFalse(CT.extends_cycle({"a": {"extends": "b@1"}, "b": {"extends": None}}, "a"))


class CatalogManifest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.roles = all_roles()
        cls.catalog, cls.sources = build_catalog(cls.roles)

    def mutate(self, fn):
        manifest = copy.deepcopy(self.catalog)
        fn(manifest)
        return CT.check_catalog_manifest(manifest, self.sources)

    def test_manifest_built_from_the_real_files_is_valid(self):
        self.assertEqual(CT.check_catalog_manifest(self.catalog, self.sources), {})

    def test_ten_entries_sorted_by_id_with_three_files(self):
        entries = self.catalog["entries"]
        self.assertEqual([e["id"] for e in entries], sorted("legion:" + n for n in ROLES))
        for entry in entries:
            self.assertEqual([f["role"] for f in entry["files"]], ["agent", "soul", "doctrine"])

    def test_digest_follows_the_formula(self):
        for entry in self.catalog["entries"]:
            text = ""
            for f in sorted(entry["files"], key=lambda f: f["path"].encode("utf-8")):
                text += f["path"] + "\0" + f["sha256"] + "\n"
            self.assertEqual(entry["digest"], hashlib.sha256(text.encode("utf-8")).hexdigest())

    def test_manifest_mutations_are_refused(self):
        def digest(m):
            m["entries"][0]["digest"] = hashlib.sha256(b"other").hexdigest()

        def file_hash(m):
            m["entries"][0]["files"][1]["sha256"] = hashlib.sha256(b"other").hexdigest()

        def order(m):
            m["entries"][0]["files"].reverse()

        def kind(m):
            m["entries"][0]["kind"] = "module"

        def swap(m):
            m["entries"][0], m["entries"][1] = m["entries"][1], m["entries"][0]

        def outside(m):
            m["entries"][0]["id"] = "legion:mage"

        for label, fn, rule in (
            ("digest off the formula", digest, "C03-R16"),
            ("file hash that differs", file_hash, "C03-R16"),
            ("files out of order", order, "C03-R16"),
            ("kind off the table", kind, "C03-R09"),
            ("entries out of order", swap, "C03-R16"),
            ("id outside the ten", outside, "C03-R01"),
        ):
            self.assertIn(rule, self.mutate(fn), label)

    def test_revision_rules(self):
        same = copy.deepcopy(self.catalog)
        same["entries"][0]["digest"] = hashlib.sha256(b"changed").hexdigest()
        self.assertIn("C03-R16", CT.check_revisions(self.catalog, same))
        bumped = copy.deepcopy(same)
        bumped["entries"][0]["revision"] = self.catalog["entries"][0]["revision"] + 1
        self.assertEqual(CT.check_revisions(self.catalog, bumped), {})
        lowered = copy.deepcopy(bumped)
        lowered["entries"][0]["revision"] = 0
        self.assertIn("C03-R16", CT.check_revisions(self.catalog, lowered))

    def test_the_catalog_is_deterministic(self):
        again, _ = build_catalog(all_roles())
        self.assertEqual(json.dumps(again, sort_keys=True), json.dumps(self.catalog, sort_keys=True))


class AgentCommandSkills(unittest.TestCase):
    def test_frontmatter_and_budgets(self):
        for name, tier in SKILL_FILES:
            text = read_text(ROOT, "skills", name, "SKILL.md")
            self.assertEqual(CT.check_skill(text, name, "command"), {}, name)
            front, body = CT.split_doc(text)
            self.assertRegex(front, r"(?m)^    tier: %s$" % tier, name)
            self.assertLessEqual(len(body.encode("utf-8")), 3072, name)

    def test_user_only_entries_disable_model_invocation(self):
        for name in ("watchdog", "wake"):
            text = read_text(ROOT, "skills", name, "SKILL.md")
            self.assertRegex(text, r"(?m)^disable-model-invocation: true$", name)

    def test_scheduling_skills_use_the_harness_scheduler(self):
        for name in ("watchdog", "wake"):
            text = read_text(ROOT, "skills", name, "SKILL.md")
            self.assertRegex(text, r"(?i)harness", name)
            self.assertRegex(text, r"(?i)scheduler", name)
            self.assertRegex(text, r"(?i)never poll|no scheduler|build no scheduler|never emulate", name)
        wake = read_text(ROOT, "skills", "wake", "SKILL.md")
        self.assertIn("next_check: none", wake)
        watchdog = read_text(ROOT, "skills", "watchdog", "SKILL.md")
        self.assertIn("UNSCHEDULED", watchdog)

    def test_council_skill_calls_the_python_tool(self):
        text = read_text(ROOT, "skills", "council", "SKILL.md")
        for command in ("digest", "mix", "seats", "seat-payload", "check-isolation", "validate-record", "validate-packet", "nim-seat"):
            self.assertIn("lg-council " + command, text)
        self.assertNotIn(".sh", text)
        self.assertNotIn(".mjs", text)

    def test_skills_point_at_the_roster_doctrine(self):
        for name, role in (("oracle", "oracle"), ("council", "council"), ("watchdog", "sentry")):
            text = read_text(ROOT, "skills", name, "SKILL.md")
            self.assertIn("roster/%s/DOCTRINE.md" % role, text, name)
            self.assertNotIn("doctrine/", text.replace("roster/%s/DOCTRINE.md" % role, ""), name)


class CouncilTool(unittest.TestCase):
    def run_cli(self, argv):
        out = io.StringIO()
        err = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = seats.cli(argv)
        return code, out.getvalue(), err.getvalue()

    def request(self):
        return {
            "requestId": "req-1", "mode": "DECISION_CHALLENGE", "round": 1, "sourceRevision": "abc1234",
            "artifactType": "plan", "question": "Is the plan sound?", "packetDigest": "sha256:old",
        }

    def test_launcher_is_executable_python_with_no_comments(self):
        path = os.path.join(ROOT, "bin", "lg-council")
        self.assertTrue(os.path.isfile(path))
        if os.name != "nt":
            self.assertTrue(os.stat(path).st_mode & stat.S_IXUSR)
        lines = read_text(path).split("\n")
        self.assertEqual(lines[0], "#!/usr/bin/env python3")
        self.assertFalse([l for l in lines[1:] if l.lstrip().startswith("#")])

    def test_tool_source_carries_no_comments_or_docstrings(self):
        text = read_text(COUNCIL_TOOLS, "seats.py")
        lines = text.split("\n")
        self.assertFalse([l for l in lines if l.lstrip().startswith("#")])
        self.assertNotIn('"""', text)

    def test_tool_uses_only_the_standard_library(self):
        import ast
        tree = ast.parse(read_text(COUNCIL_TOOLS, "seats.py"))
        allowed = set(sys.stdlib_module_names) if hasattr(sys, "stdlib_module_names") else None
        for node in ast.walk(tree):
            names = []
            if isinstance(node, ast.Import):
                names = [a.name.split(".")[0] for a in node.names]
            elif isinstance(node, ast.ImportFrom) and node.module:
                names = [node.module.split(".")[0]]
            for module in names:
                if allowed is not None:
                    self.assertIn(module, allowed)

    def test_canonical_form_sorts_keys_at_every_depth(self):
        self.assertEqual(seats.canonical({"b": 1, "a": [2, {"d": 1, "c": 2}]}), '{"a":[2,{"c":2,"d":1}],"b":1}')

    def test_digest_excludes_only_the_top_level_packet_digest(self):
        request = self.request()
        digest = seats.request_digest(request)
        self.assertTrue(digest.startswith("sha256:"))
        self.assertEqual(seats.request_digest(dict(request, packetDigest="sha256:other")), digest)
        self.assertNotEqual(seats.request_digest(dict(request, question="Another?")), digest)
        nested = dict(request, extra={"packetDigest": "x"})
        self.assertNotEqual(seats.request_digest(nested), digest)

    def test_digest_command_matches_the_function(self):
        request = self.request()
        with tempfile.TemporaryDirectory() as folder:
            path = os.path.join(folder, "request.json")
            with open(path, "w", encoding="utf-8", newline="\n") as handle:
                json.dump(request, handle)
            code, out, _ = self.run_cli(["digest", path])
        self.assertEqual(code, 0)
        self.assertEqual(out.strip(), seats.request_digest(request))

    def test_unknown_command_and_usage_exit_two(self):
        self.assertEqual(self.run_cli(["nonsense"])[0], 2)
        self.assertEqual(self.run_cli([])[0], 2)
        self.assertEqual(self.run_cli(["digest"])[0], 2)
        self.assertEqual(self.run_cli(["--help"])[0], 0)

    def test_lens_ids_are_stable_slugs(self):
        self.assertEqual(seats.lens_id("red-team", "code", "Security/Reliability Reviewer"), "red-team/code:security-reliability-reviewer")
        code, out, _ = self.run_cli(["lens", "minimize", "plan", "Operator"])
        self.assertEqual((code, out.strip()), (0, "minimize/plan:operator"))

    def test_every_artifact_type_mixes_six_distinct_lenses(self):
        self.assertTrue(seats.SEAT_MIX)
        for artifact in seats.SEAT_MIX:
            mix = seats.seat_mix(artifact)
            self.assertEqual(len(mix), 6, artifact)
            self.assertEqual([m["stance"] for m in mix], list(seats.HELPFUL_STANCES + seats.CHALLENGING_STANCES), artifact)
            self.assertEqual(len(set(m["lens"] for m in mix)), 6, artifact)
        self.assertIsNone(seats.seat_mix("no-such-artifact"))

    def test_mix_command(self):
        code, out, _ = self.run_cli(["mix", "plan"])
        self.assertEqual(code, 0)
        self.assertEqual(len(json.loads(out)), 6)
        self.assertEqual(self.run_cli(["mix", "no-such-artifact"])[0], 2)

    def test_seat_roster_modes_and_author_swap(self):
        roster = seats.seat_roster()
        self.assertEqual(sorted(roster["seats"]), sorted(seats.HELPFUL_STANCES + seats.CHALLENGING_STANCES))
        swapped = seats.seat_roster("codex")
        self.assertNotEqual(swapped["adjudicator"], roster["adjudicator"])
        self.assertNotEqual(swapped["seats"]["red-team"], roster["seats"]["red-team"])
        blocker = seats.seat_roster(None, "BLOCKER_CONSULT")
        self.assertEqual(sorted(blocker["seats"]), sorted(seats.BLOCKER_HELPFUL + seats.BLOCKER_CHALLENGING))

    def test_verdict_rule(self):
        self.assertEqual(seats.decide_verdict("DECISION_CHALLENGE", True, "SUPPORTED", False), "UNRESOLVED")
        self.assertEqual(seats.decide_verdict("DECISION_CHALLENGE", False, "SUPPORTED", True), "REVISE")
        self.assertEqual(seats.decide_verdict("DECISION_CHALLENGE", False, "SUPPORTED", False), "SUPPORTED")
        self.assertEqual(seats.decide_verdict("DECISION_CHALLENGE", False, None, False), "UNRESOLVED")
        self.assertEqual(seats.decide_verdict("BLOCKER_CONSULT", False, "CONTRACT_SAFE", False), "CONTRACT_SAFE")
        self.assertIsNone(seats.decide_verdict("PACKET_ONLY", False, "SUPPORTED", False))

    def test_record_validation_refuses_the_known_defects(self):
        request = self.request()
        digest = seats.request_digest(request)
        request["packetDigest"] = digest
        record = {
            "mode": "DECISION_CHALLENGE", "requestId": "req-1", "round": 1, "sourceRevision": "abc1234",
            "packetDigest": digest, "outcome": "SUPPORTED", "integrity": {"digestVerified": True},
        }
        base = seats.validate_record_fields(record, request)
        self.assertNotIn("$.packetDigest does not match request content", base)
        self.assertNotIn("$.integrity.digestVerified must be true", base)
        missing = seats.validate_record_fields(record, None)
        self.assertIn("$.request is required to verify packet digest", missing)
        packet_only = seats.validate_record_fields(dict(record, mode="PACKET_ONLY"), request)
        self.assertIn("$.mode PACKET_ONLY cannot produce a CouncilRecord", packet_only)
        third = seats.validate_record_fields(dict(record, round=3), request)
        self.assertIn("$.round must be 1 or 2", third)
        unverified = seats.validate_record_fields(dict(record, integrity={"digestVerified": False}), request)
        self.assertIn("$.integrity.digestVerified must be true", unverified)
        sealed = seats.validate_record_fields(dict(record, note="DECISION_SEALED"), request)
        self.assertIn("$ contains forbidden authority token DECISION_SEALED", sealed)
        wrong = seats.validate_record_fields(dict(record, packetDigest="sha256:0"), request)
        self.assertIn("$.packetDigest does not match computed request digest", wrong)
        mutated = seats.validate_record_fields(dict(record, integrity={"digestVerified": True, "mutationDetected": True}), request)
        self.assertIn("$.integrity.mutationDetected invalidates review", mutated)
        self.assertIn("$.outcome is invalid for DECISION_CHALLENGE", seats.validate_record_fields(dict(record, outcome="CONTRACT_SAFE"), request))

    def payloads(self, packet=None):
        packet = packet or json.dumps({"requestId": "req-1", "mode": "DECISION_CHALLENGE", "artifact": "the plan"})
        out = []
        for entry in seats.seat_mix("plan"):
            out.append(seats.build_seat_payload(
                "Review the packet.", entry["lens"], packet, "Stance text.", "## %s\nCard text." % entry["role"], "Rubric text.",
            ))
        return out

    def test_six_isolated_payloads_pass(self):
        self.assertEqual(seats.check_isolation(self.payloads()), [])

    def test_isolation_refuses_a_single_payload(self):
        self.assertTrue(seats.check_isolation(self.payloads()[:1]))

    def test_isolation_refuses_a_repeated_lens(self):
        payloads = self.payloads()
        payloads[1] = payloads[0]
        self.assertTrue(any("repeats lens" in e for e in seats.check_isolation(payloads)))

    def test_isolation_refuses_packets_that_differ(self):
        payloads = self.payloads()
        payloads[2] = self.payloads(json.dumps({"requestId": "req-2"}))[2]
        self.assertTrue(any("identical packet" in e for e in seats.check_isolation(payloads)))

    def test_isolation_refuses_another_seats_record_fields_in_the_packet(self):
        leaked = json.dumps({"requestId": "req-1", "seats": [{"lens": "red-team/plan:operator"}]})
        errors = seats.check_isolation(self.payloads(leaked))
        self.assertTrue(any("seat or record fields" in e for e in errors))

    def test_isolation_refuses_a_seat_reply_field_in_the_packet(self):
        leaked = json.dumps({"requestId": "req-1", "note": "top_concern was the cost"})
        errors = seats.check_isolation(self.payloads(leaked))
        self.assertTrue(any("seat reply field" in e for e in errors))

    def test_isolation_refuses_a_payload_that_names_another_lens(self):
        payloads = self.payloads()
        other = seats.seat_mix("plan")[3]["lens"]
        payloads[0] = payloads[0].replace("Stance text.", "Stance text. Compare with " + other, 1)
        self.assertTrue(any("mentions the lens" in e for e in seats.check_isolation(payloads)))

    def test_isolation_refuses_a_missing_section(self):
        payloads = self.payloads()
        payloads[0] = payloads[0].replace("=== RUBRIC ===", "=== NOTES ===")
        self.assertTrue(any("RUBRIC" in e for e in seats.check_isolation(payloads)))

    def test_isolation_command_exit_codes(self):
        with tempfile.TemporaryDirectory() as folder:
            paths = []
            for index, payload in enumerate(self.payloads()):
                path = os.path.join(folder, "seat%d.txt" % index)
                with open(path, "w", encoding="utf-8", newline="\n") as handle:
                    handle.write(payload)
                paths.append(path)
            code, out, _ = self.run_cli(["check-isolation"] + paths)
            self.assertEqual(code, 0)
            self.assertIn("PASS", out)
            code, out, _ = self.run_cli(["check-isolation"] + [paths[0], paths[0]])
            self.assertEqual(code, 1)
            self.assertIn("FAIL", out)
            self.assertEqual(self.run_cli(["check-isolation", paths[0]])[0], 2)

    def test_role_card_extraction(self):
        text = "## Editor\nOne.\n\n## Fact Checker\nTwo.\n"
        self.assertEqual(seats.extract_card(text, "Fact Checker"), "## Fact Checker\nTwo.")
        self.assertEqual(seats.extract_card(text, "editor"), "## Editor\nOne.")
        self.assertIsNone(seats.extract_card(text, "Missing"))

    def test_stream_accumulator_collects_content_and_stops_at_done(self):
        acc = seats.SseAccumulator()
        stream = (
            b'data: {"model":"m","choices":[{"delta":{"content":"he"}}]}\n'
            b'data: {"choices":[{"delta":{"content":"llo"},"finish_reason":"stop"}]}\n'
            b"data: not-json\n"
            b"data: [DONE]\n"
        )
        acc.push(stream[:40])
        acc.push(stream[40:])
        acc.finish()
        self.assertEqual(acc.content, "hello")
        self.assertEqual(acc.finish_reason, "stop")
        self.assertEqual(acc.model, "m")
        self.assertTrue(acc.done)
        self.assertEqual(acc.skipped_lines, 1)

    def test_redaction_never_leaves_the_key(self):
        self.assertNotIn("secret-value", seats.redact("failed with secret-value in the header", "secret-value"))
        self.assertLessEqual(len(seats.redact("x" * 5000, "k")), 600)

    def test_boundaries_command_prints_the_contract_terms(self):
        code, out, _ = self.run_cli(["boundaries"])
        self.assertEqual(code, 0)
        self.assertEqual(out.strip().split("\n"), list(seats.CONTRACT_BOUNDARIES))


if __name__ == "__main__":
    unittest.main()
