package gatetools

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var ctForbiddenStopText = regexp.MustCompile(`(?i)\brightkit-host-gate\b|\brun-batch\.sh\b|\bcargo\b|\bxcodebuild\b|\brustright\b|\brun\s+(?:the\s+|a\s+|your\s+)?(?:full\s+)?(?:gate|build|tests?|compile)\b`)

func ctMergeViol(into, more ctViol) {
	for rule, msgs := range more {
		into[rule] = append(into[rule], msgs...)
	}
}

func ctIntOf(v any) int { return int(ctNumOr(v, 0)) }

func (c *ct) partARoles() {
	R := c.R
	cardV, cardOK := c.load("C03-R02", "roles/valid-card.md", "text")
	var rules []string
	for i := 1; i < 9; i++ {
		rules = append(rules, fmt.Sprintf("C03-R%02d", i))
	}
	if cardOK {
		card := cardV.(string)
		c.reportValidation("roles/valid-card.md", ctCheckCard(card, "alchemist"), rules, nil, false)
		for _, mut := range []struct{ label, old, new, rule string }{
			{"vendor model", "model: mechanical-cheap", "model: sonnet", "C03-R03"},
			{"missing key", "isolation: fresh-context\n", "", "C03-R02"},
			{"wrong name", "name: alchemist", "name: mage", "C03-R01"},
			{"escalation two rounds", "max_rounds: 1", "max_rounds: 2", "C03-R06"},
			{"modes on a non-oracle", "modes: []", "modes: [light]", "C03-R08"},
			{"section order", "## Authority", "## Method", "C03-R04"},
			{"long body", "## Triggers", "## Triggers\n" + strings.Repeat("padding line for the size limit\n", 50), "C03-R04"},
			{"four sentences", "Reports what changed and nothing more.", "Reports. One. Two. Three.", "C03-R05"},
		} {
			_, found := ctCheckCard(strings.Replace(card, mut.old, mut.new, 1), "alchemist")[mut.rule]
			R.check(mut.rule, fmt.Sprintf("mutation %s is refused", mut.label), found)
		}
		var extra []string
		for i := 0; i < 6; i++ {
			extra = append(extra, fmt.Sprintf("- extra bullet %d", i))
		}
		bullets := strings.Replace(card, "- Re-read each change after making it.", strings.Join(extra, "\n"), 1)
		_, found := ctCheckCard(bullets, "alchemist")["C03-R05"]
		R.check("C03-R05", "mutation nine method bullets is refused", found)
	}
	R.check("C03-R04", "role card body limit is 1536 bytes in check_budgets", BudgetLimits["role_card_body"] == 1536)
	R.check("C03-R13", "SOUL.md limit is 1024 bytes in check_budgets", BudgetLimits["soul"] == 1024)
	agentV, agentOK := c.load("C03-R02", "roles/valid-agent.yaml", "text")
	soulV, soulOK := c.load("C03-R13", "roles/valid-soul.md", "text")
	doctrineV, doctrineOK := c.load("C03-R14", "roles/valid-doctrine.md", "text")
	extV, extOK := c.load("C03-R12", "roles/extension-valid.yaml", "text")
	catV, catOK := c.load("C03-R16", "roles/catalog-manifest.json", "json")
	libV, _ := c.load("C02-R10", "skills/library-manifest.json", "json")
	known := map[string]string{}
	if lib, ok := libV.(jm); ok {
		for _, s := range ctList(lib["skills"]) {
			sm := ctMap(s)
			known[ctStr(sm["id"])] = ctStr(sm["version"])
		}
	}
	known["build"] = "1.0.1"
	known["meeting-notes"] = "1.0.1"
	if !agentOK || !soulOK || !doctrineOK {
		return
	}
	agentT, soul, doctrine := agentV.(string), soulV.(string), doctrineV.(string)
	fm := must(LibParseYAML(agentT))
	arules := []string{"C03-R01", "C03-R02", "C03-R03", "C03-R06", "C03-R08", "C03-R09", "C03-R11", "C03-R12"}
	found := ctCheckAgent(fm, "alchemist")
	ctMergeViol(found, ctCheckSkillRefs(fm, known))
	c.reportValidation("roles/valid-agent.yaml", found, arules, nil, false)
	for _, mut := range []struct{ label, old, new, rule string }{
		{"schema 2", "schema: 3", "schema: 2", "C03-R02"},
		{"wrong id", "id: legion:alchemist", "id: legion:mage", "C03-R01"},
		{"vendor tier", "tier: mechanical-cheap", "tier: sonnet", "C03-R03"},
		{"reasoning out of range", "reasoning: 1", "reasoning: 9", "C03-R02"},
		{"a tool class outside the list", "tools: [read, search, edit]", "tools: [read, Bash]", "C03-R02"},
		{"escalation two rounds", "max_rounds: 1", "max_rounds: 2", "C03-R06"},
		{"modes on a non-oracle", "modes: []", "modes: [light]", "C03-R08"},
		{"kind workflow on an agent", "kind: agent", "kind: workflow", "C03-R09"},
		{"not extendable", "extendable: true", "extendable: false", "C03-R12"},
		{"fewer locked items", "locked: [doctrine, verification, required_skills, ceiling]", "locked: [doctrine]", "C03-R12"},
		{"unknown top-level key", "schema: 3", "schema: 3\nrole_color: red", "C03-R02"},
	} {
		changed := must(LibParseYAML(strings.Replace(agentT, mut.old, mut.new, 1)))
		_, hit := ctCheckAgent(changed, "alchemist")[mut.rule]
		R.check(mut.rule, fmt.Sprintf("mutation %s is refused", mut.label), hit)
	}
	for _, mut := range []struct{ label, old, new string }{
		{"a when clause outside the grammar", `when: "domain=engineering"`, `when: "mood=happy"`},
		{"a skill outside the library", "  build:", "  unknown-skill:"},
		{"a version above the library", "version: 1.0.1", "version: 9.0.0"},
	} {
		changed := must(LibParseYAML(strings.Replace(agentT, mut.old, mut.new, 1)))
		_, hit := ctCheckSkillRefs(changed, known)["C03-R11"]
		R.check("C03-R11", fmt.Sprintf("mutation %s is refused", mut.label), hit)
	}
	both := DeepCopy(fm).(jm)
	both["required_skills"] = jm{"build": "1.0.1"}
	_, hit := ctCheckSkillRefs(both, known)["C03-R11"]
	R.check("C03-R11", "mutation a skill both required and conditional is refused", hit)
	R.check("C03-R11", "a when clause with an and is accepted", ctWhenOK("domain=engineering and risk>=L2"))
	R.check("C03-R11", "a when clause with a bad level is refused", !ctWhenOK("risk>=L9"))
	soulErrs := ctCheckSoul(soul)
	R.check("C03-R13", "valid-soul.md is valid", len(soulErrs) == 0, fmt.Sprint(soulErrs))
	_, hit = ctCheckSoul(soul + "\n## Extra\nx\n")["C03-R13"]
	R.check("C03-R13", "a SOUL.md with a further section is refused", hit)
	_, hit = ctCheckSoul(soul + strings.Repeat("padding line for the limit\n", 40))["C03-R13"]
	R.check("C03-R13", "a SOUL.md over 1024 bytes is refused", hit)
	_, hit = ctCheckSoul(strings.Replace(soul, "Reports what changed and nothing more.", "Reports. One. Two.", 1))["C03-R05"]
	R.check("C03-R05", "a SOUL.md identity of four sentences is refused", hit)
	docErrs := ctCheckDoctrine(doctrine, fm["output_words"])
	R.check("C03-R14", "valid-doctrine.md is valid", len(docErrs) == 0, fmt.Sprint(docErrs))
	_, hit = ctCheckDoctrine(doctrine, int64(150))["C03-R14"]
	R.check("C03-R14", "a word cap that differs from output_words is refused", hit)
	_, hit = ctCheckDoctrine(strings.Replace(doctrine, "## Method", "## Intro", 1), int64(120))["C03-R14"]
	R.check("C03-R14", "a doctrine that does not start with Method is refused", hit)
	var elev []string
	for i := 0; i < 6; i++ {
		elev = append(elev, fmt.Sprintf("- extra %d", i))
	}
	_, hit = ctCheckDoctrine(strings.Replace(doctrine, "- Re-read each change after making it.", strings.Join(elev, "\n"), 1), int64(120))["C03-R05"]
	R.check("C03-R05", "a doctrine method of eleven bullets is refused", hit)
	texts := ctNeutralTexts(fm, soul, doctrine)
	hits := ctNeutralHits(texts)
	R.check("C03-R10", "the valid role files hold no engineering term", len(hits) == 0, fmt.Sprint(hits))
	R.check("C03-R10", "a doctrine that says to run the build is refused",
		libContains(ctNeutralHits(ctNeutralTexts(fm, soul, strings.Replace(doctrine, "Change only what the assignment owns.", "Run the build.", 1))), "build"))
	R.check("C03-R10", "a skill id or a when clause is not read as role text", !libContains(ctNeutralHits(ctNeutralTexts(fm, soul, doctrine)), "build"))
	R.check("C03-R03", "no role file names a vendor or a model",
		!ctVendorRE.MatchString(agentT) && !ctVendorRE.MatchString(soul) && !ctVendorRE.MatchString(doctrine))
	if cardOK {
		card := cardV.(string)
		rendered := ctRenderCard(fm, soul, doctrine)
		R.check("C03-R15", "the card fixture is the card rendered from the three files", rendered == card, "differs")
		R.check("C03-R15", "rendering twice gives the same bytes", ctRenderCard(fm, soul, doctrine) == rendered)
		cardErrs := ctCheckCard(rendered, "alchemist")
		R.check("C03-R04", "the rendered card is valid", len(cardErrs) == 0, fmt.Sprint(cardErrs))
	}
	c03 := must(c.contractText("C03"))
	var agentBlocks, cardBlocks []string
	for _, b := range ctMdFences(c03, "yaml") {
		if strings.HasPrefix(b, "schema: 3") {
			agentBlocks = append(agentBlocks, b)
		}
		if strings.HasPrefix(b, "name: alchemist") {
			cardBlocks = append(cardBlocks, b)
		}
	}
	if len(agentBlocks) > 0 {
		example := must(LibParseYAML(agentBlocks[0]))
		errs := ctCheckAgent(example, "alchemist")
		R.check("C03-R02", "the C03 agent.yaml example is valid", len(errs) == 0, fmt.Sprint(errs))
		R.check("C03-R02", "the C03 agent.yaml example is the agent.yaml fixture", DeepEqual(example, fm))
	}
	if len(cardBlocks) > 0 {
		cfm := must(LibParseYAML(cardBlocks[0]))
		errs := ctCardFrontmatter(cfm, "alchemist")
		R.check("C03-R02", "the C03 card example is valid", len(errs) == 0, fmt.Sprint(errs))
	}
	if !catOK {
		return
	}
	cat := catV.(jm)
	sources := map[string][]byte{}
	byRole := map[string]string{"agent": agentT, "soul": soul, "doctrine": doctrine}
	for _, e := range ctList(cat["entries"]) {
		for _, f := range ctList(ctMap(e)["files"]) {
			fmap := ctMap(f)
			sources[ctStr(fmap["path"])] = []byte(byRole[ctStr(fmap["role"])])
		}
	}
	errs := ctCheckCatalogManifest(cat, sources)
	R.check("C03-R16", "the catalog manifest fixture is valid", len(errs) == 0, fmt.Sprint(errs))
	cmut := func(fn func(m jm)) ctViol {
		cp := DeepCopy(cat).(jm)
		fn(cp)
		return ctCheckCatalogManifest(cp, sources)
	}
	entryOf := func(m jm, i int) jm { return ctMap(ctList(m["entries"])[i]) }
	for _, mut := range []struct {
		label string
		fn    func(m jm)
		rule  string
	}{
		{"a digest off the formula", func(m jm) { entryOf(m, 0)["digest"] = ctSha("other") }, "C03-R16"},
		{"a file hash that differs from the file", func(m jm) { ctMap(ctList(entryOf(m, 0)["files"])[1])["sha256"] = ctSha("other") }, "C03-R16"},
		{"files out of order", func(m jm) {
			files := ctList(entryOf(m, 0)["files"])
			for i, j := 0, len(files)-1; i < j; i, j = i+1, j-1 {
				files[i], files[j] = files[j], files[i]
			}
		}, "C03-R16"},
		{"a kind off the table", func(m jm) { entryOf(m, 0)["kind"] = "module" }, "C03-R09"},
		{"entries out of order", func(m jm) {
			entries := append(ctList(m["entries"]), DeepCopy(entryOf(m, 0)))
			entries[1].(jm)["id"] = "legion:alchemist-specialist"
			entries[0], entries[1] = entries[1], entries[0]
			m["entries"] = entries
		}, "C03-R16"},
		{"an id outside the ten", func(m jm) { entryOf(m, 0)["id"] = "legion:mage" }, "C03-R01"},
	} {
		_, hit := cmut(mut.fn)[mut.rule]
		R.check(mut.rule, fmt.Sprintf("mutation %s is refused", mut.label), hit)
	}
	same := DeepCopy(cat).(jm)
	entryOf(same, 0)["digest"] = ctSha("changed")
	_, hit = ctCheckRevisions(cat, same)["C03-R16"]
	R.check("C03-R16", "a changed digest with an unchanged revision is refused", hit)
	bumped := DeepCopy(same).(jm)
	entryOf(bumped, 0)["revision"] = int64(2)
	R.check("C03-R16", "a changed digest with a higher revision is allowed", len(ctCheckRevisions(cat, bumped)) == 0)
	lowered := DeepCopy(bumped).(jm)
	entryOf(lowered, 0)["revision"] = int64(0)
	_, hit = ctCheckRevisions(cat, lowered)["C03-R16"]
	R.check("C03-R16", "a lowered revision is refused", hit)
	if !extOK {
		return
	}
	extT := extV.(string)
	base := fm
	ext := must(LibParseYAML(extT))
	revs := map[string]int{}
	for _, e := range ctList(cat["entries"]) {
		em := ctMap(e)
		revs[ctStr(em["id"])] = ctIntOf(em["revision"])
	}
	digest := ctStr(entryOf(cat, 0)["digest"])
	extErrs := ctCheckExtension(base, ext, digest, revs)
	ctMergeViol(extErrs, ctCheckSkillRefs(ext, known))
	R.check("C03-R12", "the extension fixture is valid", len(extErrs) == 0, fmt.Sprint(extErrs))
	withDigest := jm{}
	for k, v := range ext {
		withDigest[k] = v
	}
	withDigest["doctrine"] = digest
	R.check("C03-R12", "an extension that names the base digest as its doctrine is valid", len(ctCheckExtension(base, withDigest, digest, revs)) == 0)
	for _, mut := range []struct{ label, old, new string }{
		{"a revision the catalog does not list", "legion:alchemist@1", "legion:alchemist@2"},
		{"a base the catalog does not list", "legion:alchemist@1", "legion:mage@1"},
		{"a replaced doctrine", "doctrine: inherit", "doctrine: abc"},
		{"a widened tool ceiling", "tools: [read, search]", "tools: [read, search, edit, shell]"},
		{"a dropped verification token", "verification: [scope-bound, evidence-before-completion, independent-review]", "verification: [scope-bound]"},
		{"an added mode", "modes: []", "modes: [light]"},
		{"a lowered reasoning requirement", "reasoning: 2", "reasoning: 0"},
		{"a lowered context requirement", "context_tokens: 64000", "context_tokens: 1000"},
		{"a changed kind", "kind: agent", "kind: workflow"},
		{"an unlocked item", "locked: [doctrine, verification, required_skills, ceiling]", "locked: [doctrine]"},
	} {
		changed := must(LibParseYAML(strings.Replace(extT, mut.old, mut.new, 1)))
		_, hit := ctCheckExtension(base, changed, digest, revs)["C03-R12"]
		R.check("C03-R12", fmt.Sprintf("mutation %s is refused", mut.label), hit)
	}
	loweredReq := DeepCopy(base).(jm)
	loweredReq["required_skills"] = jm{"build": "1.0.1"}
	_, hit = ctCheckExtension(loweredReq, ext, digest, revs)["C03-R12"]
	R.check("C03-R12", "a removed base required skill is refused", hit)
	R.check("C03-R12", "an extends chain that returns to an agent is refused",
		ctExtendsCycle(jm{"a": jm{"extends": "b@1"}, "b": jm{"extends": "a@1"}}, "a"))
	R.check("C03-R12", "an extends chain that ends is accepted",
		!ctExtendsCycle(jm{"a": jm{"extends": "b@1"}, "b": jm{"extends": nil}}, "a"))
}

func (c *ct) partARouter() {
	R := c.R
	rowsV, ok := c.load("C07-R11", "router/prompts-sample.jsonl", "jsonl")
	if ok {
		rows := rowsV.(jl)
		var bad []string
		for i, row := range rows {
			res := ctCheckRouteRow(row)
			for _, rule := range sortedKeys(res) {
				bad = append(bad, fmt.Sprintf("row %d %s %s", i+1, rule, strings.Join(res[rule], "; ")))
			}
		}
		R.check("C07-R11", "the labelled prompt sample is valid", len(bad) == 0, strings.Join(first(bad, 3), "; "))
		noSkill := true
		roles, intents, risks := map[string]bool{}, map[string]bool{}, map[string]bool{}
		anyNull := false
		for _, r := range rows {
			if strings.Contains(EncodeJSON(r, 0, false), "skill") {
				noSkill = false
			}
			rm := ctMap(r)
			if role, isStr := rm["role"].(string); isStr && role != "" {
				roles[role] = true
			}
			if rm["role"] == nil {
				anyNull = true
			}
			intents[ctStr(rm["intent"])] = true
			risks[ctStr(rm["risk"])] = true
		}
		R.check("C07-R11", "the sample has no skill key", noSkill)
		R.check("C07-R11", "the sample has every routed role", SetEqual(roles, ctStringSet(ctRouteRoles)))
		R.check("C07-R11", "the sample has both intents and every risk", SetEqual(intents, ctStringSet(ctIntents)) && SetEqual(risks, ctStringSet(ctRisks)))
		R.check("C07-R11", "the sample has a row that needs no role", anyNull)
		sample := DeepCopy(rows[1]).(jm)
		ctMap(sample["conditions"])["critical_path"] = true
		_, hit := ctCheckRouteRow(sample)["C07-R11"]
		R.check("C07-R11", "a critical-path prompt labelled below L2 is refused", hit)
		sample = DeepCopy(rows[1]).(jm)
		sample["skill"] = "build"
		_, hit = ctCheckRouteRow(sample)["C07-R11"]
		R.check("C07-R11", "a labelled row that names a skill is refused", hit)
		sample = DeepCopy(rows[1]).(jm)
		ctMap(sample["conditions"])["mood"] = "happy"
		_, hit = ctCheckRouteRow(sample)["C07-R17"]
		R.check("C07-R17", "a condition outside the three is refused", hit)
	}
	blocks := ctMdFences(must(c.contractText("C07")), "json")
	if len(blocks) >= 3 {
		route := must(ParseJSON(blocks[0])).(jm)
		errs := ctCheckRoute(route)
		R.check("C07-R17", "the C07 route example is valid", len(errs) == 0, fmt.Sprint(errs))
		fnRoute := ctCheckRoute(must(ParseJSON(blocks[2])))
		R.check("C07-R17", "the C07 function example route is valid", len(fnRoute) == 0, fmt.Sprint(fnRoute))
		rj := must(ParseJSON(blocks[1])).(jm)
		rjErrs := ctCheckRulesJSON(rj)
		R.check("C07-R02", "the C07 rules.json example is valid", len(rjErrs) == 0, fmt.Sprint(rjErrs))
		badRules := DeepCopy(rj).(jm)
		ctMap(badRules["explicit"])["/build"] = "build"
		_, hit := ctCheckRulesJSON(badRules)["C07-R02"]
		R.check("C07-R02", "an explicit command that targets a skill is refused", hit)
		oldSchema := DeepCopy(rj).(jm)
		oldSchema["schema"] = int64(1)
		_, hit = ctCheckRulesJSON(oldSchema)["C07-R02"]
		R.check("C07-R02", "rules.json schema 1 is refused", hit)
		for _, mut := range []struct {
			label string
			fn    func(r jm)
		}{
			{"a skill key", func(r jm) { r["skill"] = "build" }},
			{"a condition key outside the three", func(r jm) { ctMap(r["conditions"])["mood"] = "x" }},
			{"a role outside the list", func(r jm) { r["role"] = "arcane" }},
			{"an intent outside the two", func(r jm) { r["intent"] = "plan" }},
			{"a risk outside L0 to L3", func(r jm) { r["risk"] = "L4" }},
			{"a null role that did not abstain", func(r jm) { r["role"] = nil; r["abstained"] = false }},
		} {
			changed := DeepCopy(route).(jm)
			mut.fn(changed)
			_, hit := ctCheckRoute(changed)["C07-R17"]
			R.check("C07-R17", fmt.Sprintf("mutation %s is refused", mut.label), hit)
		}
	} else {
		R.fail("C07-R17", "the C07 contract holds three json examples", "")
	}
}

func ctNormPathRaises(path, proj, plat string) bool {
	_, err := ctRefNormPath(path, proj, plat, false)
	return err != nil
}

func (c *ct) partAEvents() {
	R := c.R
	rawPreV, preOK := c.load("C04-R01", "events/claude-pre-tool.json", "json")
	rawStopV, stopOK := c.load("C04-R01", "events/claude-stop.json", "json")
	rawCodexV, codexOK := c.load("C04-R01", "events/codex-pre-tool.json", "json")
	for _, name := range []string{
		"normalized-pre-tool.json", "normalized-stop.json", "normalized-stop-awaiting-run.json",
		"normalized-prompt.json", "normalized-subagent-start.json", "normalized-post-compact.json", "windows-edit.json",
	} {
		ev, ok := c.load("C04-R01", "events/"+name, "json")
		if !ok {
			continue
		}
		errs := ctCheckEvent(ev)
		_, bad1 := errs["C04-R01"]
		_, bad2 := errs["C04-R02"]
		R.check("C04-R01", fmt.Sprintf("events/%s has the normalized shape", name), !bad1, strings.Join(first(errs["C04-R01"], 3), "; "))
		R.check("C04-R02", fmt.Sprintf("events/%s has cwd and proj as slash paths", name), !bad2, strings.Join(errs["C04-R02"], "; "))
	}
	type pair struct {
		name, event, harness string
		raw                  any
		ok                   bool
	}
	for _, p := range []pair{
		{"normalized-pre-tool.json", "pre_tool", "claude", rawPreV, preOK},
		{"normalized-stop.json", "stop", "claude", rawStopV, stopOK},
	} {
		if !p.ok {
			continue
		}
		got := ctRefNormalize(p.harness, p.event, ctMap(p.raw))
		want := must(c.fxJSON("events/" + p.name)).(jm)
		delete(want, "stop_results")
		R.check("C04-R01", fmt.Sprintf("events/%s is the normalization of its raw payload, before the dispatcher adds stop_results", p.name),
			DeepEqual(got, want), "expected "+first1(CanonJSON(got), 160))
	}
	if codexOK {
		got := ctRefNormalize("codex", "pre_tool", ctMap(rawCodexV))
		errs := ctCheckEvent(got)
		var ops []string
		for _, e := range ctList(got["edits"]) {
			ops = append(ops, ctStr(ctMap(e)["op"]))
		}
		R.check("C04-R01", "events/codex-pre-tool.json normalizes to a patch with two edits",
			ctMap(got["tool"])["kind"] == any("patch") && genSliceEq(ops, []string{"update", "add"}) && len(errs) == 0, fmt.Sprint(errs))
	}
	for _, item := range []struct {
		label string
		raw   any
		ok    bool
	}{{"claude-pre-tool", rawPreV, preOK}, {"claude-stop", rawStopV, stopOK}, {"codex-pre-tool", rawCodexV, codexOK}} {
		if !item.ok {
			continue
		}
		need := []string{"session_id", "cwd", "hook_event_name"}
		if strings.Contains(item.label, "tool") {
			need = append(need, "tool_name", "tool_input")
		}
		all := true
		for _, k := range need {
			if _, has := ctMap(item.raw)[k]; !has {
				all = false
			}
		}
		R.check("C04-R01", fmt.Sprintf("events/%s carries the harness field names", item.label), all)
	}
	if evV, ok := c.load("C04-R01", "events/normalized-pre-tool.json", "json"); ok {
		ev := evV.(jm)
		for _, mut := range []struct {
			label string
			fn    func(e jm)
			rule  string
		}{
			{"missing v", func(e jm) { delete(e, "v") }, "C04-R01"},
			{"unknown harness", func(e jm) { e["harness"] = "gemini" }, "C04-R01"},
			{"unknown event", func(e jm) { e["event"] = "pre_tools" }, "C04-R01"},
			{"missing stop_reentry", func(e jm) { delete(e, "stop_reentry") }, "C04-R01"},
			{"backslash cwd", func(e jm) { e["cwd"] = `C:\Users\a\repo` }, "C04-R02"},
			{"proj not an ancestor of cwd", func(e jm) { e["proj"] = "/other" }, "C04-R02"},
			{"shell without command", func(e jm) { ctMap(e["tool"])["command"] = nil }, "C04-R01"},
		} {
			cp := DeepCopy(ev).(jm)
			mut.fn(cp)
			_, hit := ctCheckEvent(cp)[mut.rule]
			R.check(mut.rule, fmt.Sprintf("mutation %s is refused", mut.label), hit)
		}
	}
	decisions := []jm{
		{"decision": "deny", "reason": "[legion rule] push needs R3 on this tree; lifecycle: awaiting-run (verified@R0, R3 not run).", "context": "", "user_message": "", "replace_output": nil, "code": "push_policy"},
		{"decision": "allow", "reason": "", "context": "", "user_message": "", "replace_output": nil},
		{"decision": "ask", "reason": "Deletes uncommitted work.", "context": "", "user_message": "", "replace_output": nil, "code": "destroys_uncommitted"},
	}
	for _, d := range decisions {
		errs := ctCheckDecision(d, true)
		R.check("C04-R03", fmt.Sprintf("decision %s example is valid", d["decision"]), len(errs) == 0, strings.Join(errs, "; "))
	}
	with := func(base jm, key string, val any) jm {
		out := jm{}
		for k, v := range base {
			out[k] = v
		}
		out[key] = val
		return out
	}
	R.check("C04-R04", "an ask with another code is refused", len(ctCheckDecision(with(decisions[2], "code", "anything_else"), true)) > 0)
	R.check("C04-R03", "a deny without a reason is refused", len(ctCheckDecision(with(decisions[0], "reason", ""), true)) > 0)
	R.check("C04-R16", "stop module result example is valid",
		len(ctCheckStopResult(jm{"reopen": true, "reason": "Tests weakened: tests/a_test.py lost 2 assertions.", "kind": "integrity"})) == 0)
	text := must(c.contractText("C04"))
	honest := regexp.MustCompile("The test is this pattern, ported from `stop_verify.HONEST`: `([^`]+)`").FindStringSubmatch(text)
	if honest != nil {
		pat, err := regexp.Compile("(?i)" + honest[1])
		if err != nil {
			R.fail("C04-R18", "the honest-failure pattern compiles", err.Error())
		} else {
			ok := pat.MatchString("tests are still failing") && pat.MatchString("not verified") && !pat.MatchString("Done.")
			R.check("C04-R18", "the honest-failure pattern compiles and separates honest from plain messages", ok)
		}
	} else {
		R.fail("C04-R18", "the honest-failure pattern is in the contract", "not found")
	}
	stateRE := regexp.MustCompile("`([a-z-]+)`")
	collect := func(s string) map[string]bool {
		out := map[string]bool{}
		for _, m := range stateRE.FindAllStringSubmatch(s, -1) {
			out[m[1]] = true
		}
		return out
	}
	stopStates := collect(regexp.MustCompile(`3\. The lifecycle state is (.+)`).FindStringSubmatch(text)[1])
	c05 := must(c.contractText("C05"))
	stopStatesC05 := collect(regexp.MustCompile(`A session may stop in (.+?) without a reopen`).FindStringSubmatch(c05)[1])
	R.check("C04-R18", "C04 and C05 list the same stoppable lifecycle states",
		SetEqual(stopStates, stopStatesC05) && SetEqual(stopStates, ctStringSet(ctLifeEnds)),
		fmt.Sprintf("%s vs %s", PyRepr(sortedKeys(stopStates)), PyRepr(sortedKeys(stopStatesC05))))
	for _, item := range []struct {
		label, message string
		ok             bool
	}{
		{"the contract's verification reopen text", "Verification: tree 9f2c1a is not verified (lifecycle: implemented). Report each check as pass, fail, blocked or not-run.", true},
		{"a state report", "Lifecycle: awaiting-run; verified@R0, R3 not run.", true},
		{"lg-verify --status", "Check lg-verify --status for the lifecycle.", true},
		{"run the gate", "Run the full gate before you stop.", false},
		{"cargo test", "Please run cargo test again.", false},
		{"a ladder command", "Run rightkit-host-gate --to check now.", false},
	} {
		R.check("C04-R19", "stop text scan on "+item.label, !ctForbiddenStopText.MatchString(item.message) == item.ok)
	}
	k1 := ctRefDedupeKey("gate:compile", ctSha("inputs"), ctSha("env"))
	R.check("C04-R30", "dedupe key is 32 hex of sha256(kind NUL inputs NUL env)",
		ctIsHex(k1, 32) && k1 == ctSha("gate:compile\x00" + ctSha("inputs") + "\x00" + ctSha("env"))[:32])
	R.check("C04-R30", "dedupe key moves with the inputs and with the toolchain",
		k1 != ctRefDedupeKey("gate:compile", ctSha("other"), ctSha("env")) && k1 != ctRefDedupeKey("gate:compile", ctSha("inputs"), ctSha("env2")))
}

func first1(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func (c *ct) partAPaths() {
	R := c.R
	editV, editOK := c.load("C04-R14", "events/windows-edit.json", "json")
	for _, plat := range []string{"posix", "win32"} {
		for _, row := range ctPathTable {
			if !libContains(row.plats, plat) {
				continue
			}
			p := "linux"
			if plat == "win32" {
				p = "win32"
			}
			got, err := ctRefNormPath(row.path, row.proj, p, false)
			var gotP *string
			if err == nil {
				gotP = &got
			}
			match := (gotP == nil && row.want == nil) || (gotP != nil && row.want != nil && *gotP == *row.want)
			shown := "None"
			if gotP != nil {
				shown = PyRepr(*gotP)
			}
			R.check("C04-R14", fmt.Sprintf("path table %s on %s", row.path, plat), match, "got "+shown)
		}
	}
	if !editOK {
		return
	}
	edit := editV.(jm)
	rawPath := ctStr(ctMap(ctMap(edit["tool"])["input"])["file_path"])
	proj := ctStr(edit["proj"])
	naive := ctSlash(rawPath)
	R.check("C04-R14", "windows-edit: a prefix test on the raw path misses the policy file", !strings.HasPrefix(naive, proj+"/.legion/"))
	for _, plat := range []string{"linux", "win32"} {
		var rels []string
		rels = append(rels, must(ctRefNormPath(rawPath, proj, plat, false)))
		for _, e := range ctList(edit["edits"]) {
			rels = append(rels, must(ctRefNormPath(ctStr(ctMap(e)["abs"]), proj, plat, false)))
		}
		for _, e := range ctList(edit["edits"]) {
			rels = append(rels, must(ctRefNormPath(ctStr(ctMap(e)["path"]), proj, plat, false)))
		}
		all := true
		for _, r := range rels {
			if r != ".legion/config.json" || !ctRefIsProtected(r) {
				all = false
			}
		}
		R.check("C04-R14", "windows-edit: every path form normalizes to a protected path on "+plat, all, PyRepr(rels))
	}
	R.check("C04-R14", "windows-edit: a path outside the repository raises ValueError", ctNormPathRaises("/etc/passwd", "C:/Users/a/repo", "linux"))
	d1 := must(ctRefNormPath("/R/Src/X", "/r", "darwin", false))
	d2 := must(ctRefNormPath("C:/USERS/a/Repo/Y", "c:/users/a/repo", "win32", false))
	R.check("C04-R14", "step 6 compares case-insensitively on darwin and win32 and keeps the original case",
		d1 == "Src/X" && ctNormPathRaises("/R/x", "/r", "linux") && d2 == "Y")
	u1 := must(ctRefNormPath("//SRV/SHARE/repo/x", "//srv/share/repo", "win32", false))
	R.check("C04-R14", "step 2: a UNC path stays a UNC path and its server and share are compared case-folded",
		u1 == "x" && ctNormPathRaises("//srv/share2/repo/x", "//srv/share/repo", "win32"))
	tmp, err := os.MkdirTemp("", "legion-paths-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	root, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		root = tmp
	}
	projDir := root + "/repo"
	outside := root + "/outside"
	must(0, os.MkdirAll(projDir+"/src", 0o755))
	must(0, os.MkdirAll(outside, 0o755))
	must(0, os.WriteFile(outside+"/x", []byte("x"), 0o644))
	must(0, os.MkdirAll(projDir+"/real", 0o755))
	linked := os.Symlink(outside, projDir+"/src/link") == nil && os.Symlink(projDir+"/real", projDir+"/src/inner") == nil
	if linked {
		plain := must(ctRefNormPath("src/link/x", projDir, "linux", false))
		R.check("C04-R54", "norm_path without real is lexical: a symlink out of the repository is not followed", plain == "src/link/x", plain)
		_, rerr := ctRefNormPath("src/link/x", projDir, "linux", true)
		R.check("C04-R54", "norm_path with real=True raises ValueError when the real path leaves the repository", rerr != nil)
		inner, ierr := ctRefNormPath("src/inner", projDir, "linux", true)
		R.check("C04-R54", "norm_path with real=True accepts a symlink that stays inside and returns the real remainder", ierr == nil && inner == "real")
		fresh, ferr := ctRefNormPath("src/new.txt", projDir, "linux", true)
		R.check("C04-R54", "norm_path with real=True returns the lexical text for a target that does not exist", ferr == nil && fresh == "src/new.txt")
	} else {
		R.info("symlinks are not available here; the real=True rows were skipped")
	}
	unc, uerr := ctRefNormPath("//srv/share/repo/y", "//srv/share/repo", "win32", true)
	R.check("C04-R54", "a UNC path is never resolved: real=True returns the step 8 text with no filesystem call", uerr == nil && unc == "y")
}
