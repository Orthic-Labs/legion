package gatetools

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// must panics on an unexpected error; the runner recovers it as a crash, like
// an uncaught Python exception.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func first(list []string, n int) []string {
	if len(list) > n {
		return list[:n]
	}
	return list
}

func (c *ct) laneRowsOK(rows []LedgerRow) []string {
	var problems []string
	lanes := map[string]bool{"INT": true}
	for i := 0; i < 15; i++ {
		lanes[fmt.Sprintf("L%02d", i)] = true
	}
	paths, dests := map[string]bool{}, map[string]bool{}
	survivors := map[string]bool{}
	for _, r := range rows {
		if r.Action == "keep" || r.Action == "edit" {
			survivors[r.Path] = true
		}
	}
	for _, r := range rows {
		if !lanes[r.Lane] {
			problems = append(problems, "unknown lane "+r.Lane)
		}
		ok := (r.Status == "existing" && libContains([]string{"keep", "edit", "move", "delete"}, r.Action)) ||
			(r.Status == "new" && r.Action == "create") || (r.Status == "generated" && r.Action == "generate")
		if !ok {
			problems = append(problems, fmt.Sprintf("invalid pair %s/%s for %s", r.Status, r.Action, r.Path))
		}
		if r.Action == "move" && r.Dest == "" {
			problems = append(problems, "move without dest: "+r.Path)
		}
		if r.Action != "move" && r.Dest != "" {
			problems = append(problems, "dest on a non-move row: "+r.Path)
		}
		for _, field := range []string{r.Path, r.Dest} {
			if strings.Contains(field, "<") || strings.Contains(field, "*") {
				problems = append(problems, "placeholder in "+field)
			}
		}
		if paths[r.Path] {
			problems = append(problems, "duplicate path "+r.Path)
		}
		paths[r.Path] = true
		if r.Dest != "" {
			key := strings.ToLower(r.Dest)
			if dests[key] {
				problems = append(problems, "destination used twice: "+r.Dest)
			}
			dests[key] = true
			if survivors[r.Dest] {
				problems = append(problems, "move target is a surviving file: "+r.Dest)
			}
		}
		if r.Action == "create" && survivors[r.Path] {
			problems = append(problems, "create target is a surviving file: "+r.Path)
		}
		if r.Action == "generate" && r.Lane != "INT" {
			problems = append(problems, "generate row outside INT: "+r.Path)
		}
	}
	return problems
}

func (c *ct) partALedger(lane string) []LedgerRow {
	R := c.R
	rows, err := LoadLedger(c.repo)
	if err != nil {
		R.fail("C01-R02", "ledger loads", err.Error())
		return nil
	}
	f, ferr := os.Open(LedgerPath(c.repo))
	header := ""
	if ferr == nil {
		line, _ := bufio.NewReader(f).ReadString('\n')
		f.Close()
		header = strings.TrimRight(line, "\r\n")
	}
	R.check("C01-R02", "ledger header is exact", header == ctLedgerHeader, header)
	problems := c.laneRowsOK(rows)
	R.check("C01-R02", fmt.Sprintf("%d ledger rows are consistent", len(rows)), len(problems) == 0, strings.Join(first(problems, 3), "; "))
	genOK := true
	for _, r := range rows {
		if r.Action == "generate" && r.Lane != "INT" {
			genOK = false
		}
	}
	R.check("C01-R13", "generate rows belong to INT", genOK)
	var hookRows []LedgerRow
	for _, r := range rows {
		if strings.HasPrefix(r.Path, LedgerLast) && r.Action == "delete" {
			hookRows = append(hookRows, r)
		}
	}
	hookL09 := len(hookRows) > 0
	for _, r := range hookRows {
		if r.Lane != "L09" {
			hookL09 = false
		}
	}
	R.check("C01-R09", "legion-hook delete rows are L09's", hookL09)
	var l00 []LedgerRow
	for _, r := range rows {
		if r.Lane == "L00" && r.Action == "create" {
			l00 = append(l00, r)
		}
	}
	var missing []string
	for _, r := range l00 {
		if !exists(filepath.Join(c.repo, filepath.FromSlash(r.Path))) {
			missing = append(missing, r.Path)
		}
	}
	R.check("C01-R03", "every L00 row exists in the tree", len(missing) == 0, strings.Join(first(missing, 3), ", "))
	onDisk := map[string]bool{}
	for _, p := range walkFiles(c.fix) {
		onDisk[RelSlash(c.repo, p)] = true
	}
	wanted := map[string]bool{}
	for _, r := range l00 {
		if strings.HasPrefix(r.Path, "contracts/fixtures/") {
			wanted[r.Path] = true
		}
	}
	var extra, lack []string
	for k := range onDisk {
		if !wanted[k] {
			extra = append(extra, k)
		}
	}
	for k := range wanted {
		if !onDisk[k] {
			lack = append(lack, k)
		}
	}
	sort.Strings(extra)
	sort.Strings(lack)
	R.check("C01-R03", "fixture files are exactly the L00 fixture rows", SetEqual(onDisk, wanted),
		fmt.Sprintf("extra %s missing %s", PyRepr(first(extra, 2)), PyRepr(first(lack, 2))))
	var own, foreign []LedgerRow
	for _, r := range rows {
		if r.Action == "create" {
			if r.Lane == "L01" {
				own = append(own, r)
			} else {
				foreign = append(foreign, r)
			}
		}
	}
	if len(own) > 0 && len(foreign) > 0 {
		fine := LedgerCheckLane(rows, "L01", []LedgerChange{{"A", own[0].Path}})
		refused := LedgerCheckLane(rows, "L01", []LedgerChange{{"A", foreign[0].Path}, {"D", own[0].Path}})
		R.check("C01-R03", "a lane may add its own path", len(fine) == 0, strings.Join(fine, "; "))
		R.check("C01-R03", "a lane may not add another lane's path or delete a created one", len(refused) == 2, strings.Join(refused, "; "))
	}
	hook := LedgerHook
	o0, o1 := strings.Index(hook, `"py -3"`), strings.Index(hook, "python python3")
	R.check("C01-R06", "pre-commit hook requires LEGION_LANE and runs the lane check",
		strings.Contains(hook, "LEGION_LANE") && strings.Contains(hook, `--staged --lane "$LEGION_LANE"`))
	R.check("C10-R08", "pre-commit hook tries py -3, python, python3 in order", o0 >= 0 && o1 > o0)
	treePaths := map[string]bool{}
	for _, r := range rows {
		switch r.Action {
		case "keep", "edit", "create", "generate":
			treePaths[r.Path] = true
		case "move":
			treePaths[r.Dest] = true
		}
	}
	withHook := map[string]bool{}
	for k := range treePaths {
		withHook[k] = true
	}
	for _, r := range hookRows {
		withHook[r.Path] = true
	}
	strict := LedgerCheckFinal(rows, withHook, false)
	deferred := LedgerCheckFinal(rows, withHook, true)
	sortedTree := sortedKeys(treePaths)
	lackingTree := map[string]bool{}
	for k := range treePaths {
		if len(sortedTree) > 0 && k != sortedTree[0] {
			lackingTree[k] = true
		}
	}
	lacking := LedgerCheckFinal(rows, lackingTree, true)
	hookErrors, stillPresent := 0, 0
	for _, e := range strict {
		for _, r := range hookRows {
			if strings.HasSuffix(e, r.Path) {
				hookErrors++
				break
			}
		}
		if strings.HasPrefix(e, "still present (delete)") {
			stillPresent++
		}
	}
	R.check("C01-R09", "final check refuses the hook files unless deferred",
		len(strict) == hookErrors && stillPresent == len(hookRows) && len(deferred) == 0,
		fmt.Sprintf("%d strict, %d deferred errors", len(strict), len(deferred)))
	anyMissing := false
	for _, e := range lacking {
		if strings.HasPrefix(e, "missing") {
			anyMissing = true
		}
	}
	R.check("C01-R08", "final check reports a missing path", anyMissing)
	if lane != "" {
		lanes := map[string]bool{}
		for _, r := range rows {
			lanes[r.Lane] = true
		}
		R.check("C01-R03", fmt.Sprintf("lane %s has ledger rows", lane), lanes[lane])
	}
	return rows
}

var ctDescRE = regexp.MustCompile(`(?m)^description: (.*)$`)
var ctKeyTokRE = regexp.MustCompile("`([^`]+)`")
var ctKeyNameRE = regexp.MustCompile(`^[a-z_]+(\.[A-Za-z0-9_]+)+$`)

func (c *ct) partAExamples() {
	R := c.R
	c08 := must(c.contractText("C08"))
	names := map[string]bool{}
	keysSection := must(ctMdSection(c08, "Shape: keys"))
	for _, line := range strings.Split(keysSection, "\n") {
		if strings.HasPrefix(line, "| `") {
			cells := strings.Split(line, "|")
			for _, m := range ctKeyTokRE.FindAllStringSubmatch(cells[1], -1) {
				if ctKeyNameRE.MatchString(m[1]) {
					names[m[1]] = true
				}
			}
		}
	}
	schema := ctSchemaKeys()
	schemaSet := map[string]bool{}
	for k := range schema {
		schemaSet[k] = true
	}
	var onlyC08, onlyHere []string
	for k := range names {
		if !schemaSet[k] {
			onlyC08 = append(onlyC08, k)
		}
	}
	for k := range schemaSet {
		if !names[k] {
			onlyHere = append(onlyHere, k)
		}
	}
	sort.Strings(onlyC08)
	sort.Strings(onlyHere)
	R.check("C08-R02", "the key table of this runner is exactly the key tables of C08", SetEqual(names, schemaSet),
		fmt.Sprintf("only in C08 %s; only here %s", PyRepr(first(onlyC08, 4)), PyRepr(first(onlyHere, 4))))
	exampleText := ctMdFences(must(ctMdSection(c08, "Shape: managed-repository example")), "json")[0]
	example := must(ParseJSON(exampleText)).(jm)
	fixture := must(c.fxJSON("config/managed-repo.json")).(jm)
	fe, ff := ctFlatten(example, ""), ctFlatten(fixture, "")
	R.check("C08-R04", "the managed fixture has the keys of the C08 managed example", SetEqual(KeySet(fe), KeySet(ff)),
		fmt.Sprintf("differ: %s", PyRepr(first(SymDiff(KeySet(fe), KeySet(ff)), 4))))
	var same []string
	for _, k := range sortedKeys(fe) {
		fv, has := ff[k]
		if has && !strings.Contains(CanonJSON(fe[k]), "<") && !DeepEqual(fe[k], fv) {
			same = append(same, k)
		}
	}
	R.check("C08-R04", "the managed fixture keeps every non-placeholder value of the example", len(same) == 0, strings.Join(first(same, 4), ", "))
	c05 := must(c.contractText("C05"))
	ev := must(ParseJSON(ctMdFences(must(ctMdSection(c05, "Shape: evidence record")), "json")[0])).(jm)
	valid := must(c.fxJSON("evidence/valid.json")).(jm)
	R.check("C05-R08", "evidence fixtures have the keys of the C05 example",
		SetEqual(KeySet(ev), KeySet(valid)) && SetEqual(KeySet(ctMap(ctMap(ev["rungs"])["R0"])), KeySet(ctMap(ctMap(valid["rungs"])["R0"]))),
		"differ "+PyRepr(SymDiff(KeySet(ev), KeySet(valid))))
	for _, key := range []string{"criteria_digest", "policy_digest", "env_digest"} {
		ev[key] = ctSha(key)
	}
	errs := ctCheckEvidence(ev)
	R.check("C05-R08", "the C05 example record is valid under the record rules", len(errs) == 0, fmt.Sprint(errs))
	af := must(ParseJSON(ctMdFences(must(ctMdSection(c05, "Shape: after-failure, plan-failure and intent records")), "json")[0])).(jm)
	fxa := must(c.fxJSON("runs/after-failure-record.json")).(jm)
	R.check("C05-R20", "the after-failure fixture has the keys of the C05 example", SetEqual(KeySet(af), KeySet(fxa)),
		"differ "+PyRepr(SymDiff(KeySet(af), KeySet(fxa))))
	afErrs := ctCheckAfterFailure(af)
	R.check("C05-R20", "the C05 after-failure example is valid under the record rules", len(afErrs) == 0, fmt.Sprint(afErrs))
	c04 := must(c.contractText("C04"))
	event := must(ParseJSON(ctMdFences(must(ctMdSection(c04, "Shape: normalized event")), "json")[0])).(jm)
	fxe := must(c.fxJSON("events/normalized-pre-tool.json")).(jm)
	R.check("C04-R01", "the pre_tool fixture has the keys of the C04 event example",
		SetEqual(KeySet(event), KeySet(fxe)) && SetEqual(KeySet(ctMap(event["tool"])), KeySet(ctMap(fxe["tool"]))),
		"differ "+PyRepr(SymDiff(KeySet(event), KeySet(fxe))))
	evErrs := ctCheckEvent(event)
	R.check("C04-R01", "the C04 event example is valid under the event rules", len(evErrs) == 0, fmt.Sprint(evErrs))
	decision := must(ParseJSON(ctMdFences(must(ctMdSection(c04, "Shape: decision")), "json")[0]))
	decErrs := ctCheckDecision(decision, true)
	R.check("C04-R03", "the C04 decision example is valid", len(decErrs) == 0, fmt.Sprint(decErrs))
	stop := ctMdFences(must(ctMdSection(c04, "Shape: stop arbiter")), "json")
	R.check("C04-R16", "the C04 stop module example is valid", len(ctCheckStopResult(must(ParseJSON(stop[0])))) == 0, "")
	reopen := ctCheckDecision(must(ParseJSON(stop[1])), true)
	R.check("C04-R03", "the C04 arbiter reopen example is valid", len(reopen) == 0, fmt.Sprint(reopen))
}

func (c *ct) partASkills() {
	R := c.R
	validV, validOK := c.load("C02-R02", "skills/valid-skill.md", "text")
	invalidV, invalidOK := c.load("C02-R02", "skills/invalid-skill.md", "text")
	var rules []string
	for i := 1; i < 10; i++ {
		rules = append(rules, fmt.Sprintf("C02-R%02d", i))
	}
	rules = append(rules, "C02-R12", "C02-R14")
	if validOK {
		valid := validV.(string)
		c.reportValidation("skills/valid-skill.md", ctCheckSkill(valid, "example-skill", "library"), rules, nil, false)
		m := ctDescRE.FindStringSubmatch(valid)
		n := 0
		if m != nil {
			n = len([]rune(m[1]))
		}
		R.check("C02-R05", "valid skill is an always skill over 140 and within 200", m != nil && n > 140 && n <= 200)
		for _, mut := range []struct{ label, old, new, rule string }{
			{"renamed folder", "name: example-skill", "name: other-skill", "C02-R01"},
			{"unknown top-level key", "name: example-skill", "kind: x\nname: example-skill", "C02-R03"},
			{"alias without alias_of", "tier: always", "tier: alias", "C02-R07"},
			{"paths tier without paths", "tier: always", "tier: paths", "C02-R08"},
			{"user-only without disable", "tier: always", "tier: user-only", "C02-R09"},
			{"missing tier", "    tier: always\n", "", "C02-R02"},
			{"missing version", "    version: 1.0.1\n", "", "C02-R12"},
			{"version of two parts", "version: 1.0.1", "version: 1.0", "C02-R12"},
			{"effects not lowercase hyphenated", "effects: [source-read]", "effects: [Source_Read]", "C02-R12"},
			{"phone capable with a host requirement", "phone_capable: false", "phone_capable: true", "C02-R14"},
		} {
			_, found := ctCheckSkill(strings.Replace(valid, mut.old, mut.new, 1), "example-skill", "library")[mut.rule]
			R.check(mut.rule, fmt.Sprintf("mutation %s is refused", mut.label), found)
		}
		_, found := ctCheckSkill(valid, "example-skill", "command")["C02-R13"]
		R.check("C02-R13", "an agent command that carries a library key is refused", found)
	}
	if invalidOK {
		expected := []string{"C02-R01", "C02-R03", "C02-R04", "C02-R05", "C02-R06", "C02-R08", "C02-R12"}
		c.reportValidation("skills/invalid-skill.md", ctCheckSkill(invalidV.(string), "bad-skill", "library"), rules, expected, true)
	}
	var stubs []string
	for _, b := range ctMdFences(must(c.contractText("C02")), "yaml") {
		if strings.Contains(b, "name: debugger") {
			stubs = append(stubs, b)
		}
	}
	if len(stubs) > 0 {
		res := ctCheckSkill(stubs[0], "debugger", "command")
		R.check("C02-R07", "the C02 alias stub example is valid", len(res) == 0, fmt.Sprint(res))
		withKey := strings.Replace(stubs[0], "    alias_of: debug\n", "    alias_of: debug\n    version: 1.0.1\n", 1)
		_, found := ctCheckSkill(withKey, "debugger", "command")["C02-R13"]
		R.check("C02-R13", "an alias stub that carries a library key is refused", found)
	}
	R.check("C02-R06", "skill body limit is 6144 bytes in check_budgets", BudgetLimits["skill_body"] == 6144)
}

func (c *ct) partALibrary() {
	R := c.R
	manifestV, ok := c.load("C02-R10", "skills/library-manifest.json", "json")
	validV, validOK := c.load("C02-R10", "skills/valid-skill.md", "text")
	if !ok {
		return
	}
	manifest := manifestV.(jm)
	errs := ctCheckLibraryManifest(manifest)
	R.check("C02-R10", "the library manifest fixture is valid", len(errs) == 0, fmt.Sprint(errs))
	entry := ctMap(ctList(manifest["skills"])[0])
	if validOK {
		valid := validV.(string)
		data := []byte(valid)
		R.check("C02-R10", "the fixture entry lists the skill file with its hash and size",
			DeepEqual(entry["files"], jl{jm{"path": "SKILL.md", "sha256": SHA256Hex(data), "size": int64(len(data))}}))
		derived, err := ctLibraryEntry(valid, "example-skill", entry["files"])
		R.check("C02-R10", "the fixture entry is the entry derived from the skill file", err == nil && DeepEqual(entry, derived))
	}
	blocks := ctMdFences(must(ctMdSection(must(c.contractText("C02")), "Shape: library manifest")), "json")
	if len(blocks) > 0 {
		example := must(ParseJSON(blocks[0])).(jm)
		R.check("C02-R10", "the C02 manifest example has the keys of the fixture",
			SetEqual(KeySet(example), KeySet(manifest)) &&
				SetEqual(KeySet(ctMap(example["package"])), KeySet(ctMap(manifest["package"]))) &&
				SetEqual(KeySet(ctMap(example["compat"])), KeySet(ctMap(manifest["compat"]))) &&
				SetEqual(KeySet(ctMap(ctList(example["skills"])[0])), KeySet(entry)), "differ")
	} else {
		R.fail("C02-R10", "the C02 manifest example is found", "")
	}
	mutate := func(fn func(m jm)) ctViol {
		cp := DeepCopy(manifest).(jm)
		fn(cp)
		return ctCheckLibraryManifest(cp)
	}
	firstSkill := func(m jm) jm { return ctMap(ctList(m["skills"])[0]) }
	addFile := func(m jm, path string) {
		s := firstSkill(m)
		files := append(append(jl{}, ctList(s["files"])...), jm{"path": path, "sha256": ctSha("x"), "size": int64(1)})
		s["files"] = files
		s["digest"] = ctFilesDigest(files)
	}
	for _, mut := range []struct {
		label string
		fn    func(m jm)
		rule  string
	}{
		{"a digest off the formula", func(m jm) { firstSkill(m)["digest"] = ctSha("other") }, "C02-R10"},
		{"an executable outside assets", func(m jm) { addFile(m, "scripts/run.py") }, "C02-R15"},
		{"a phone-capable skill with a host requirement", func(m jm) { firstSkill(m)["phone_capable"] = true }, "C02-R14"},
		{"a duplicate skill id", func(m jm) { m["skills"] = append(ctList(m["skills"]), DeepCopy(firstSkill(m))) }, "C02-R01"},
		{"a path off the domain folder", func(m jm) { firstSkill(m)["path"] = "library/design/example-skill" }, "C02-R10"},
		{"an unknown entry key", func(m jm) { firstSkill(m)["provenance"] = "imported" }, "C02-R10"},
	} {
		_, found := mutate(mut.fn)[mut.rule]
		R.check(mut.rule, fmt.Sprintf("mutation %s is refused", mut.label), found)
	}
	_, scriptFlagged := mutate(func(m jm) { addFile(m, "assets/run.py") })["C02-R15"]
	R.check("C02-R15", "a script under assets is allowed", !scriptFlagged)
	R.check("C02-R10", "the manifest digest follows the formula: sorted by path, NUL, hash, line feed",
		ctFilesDigest(jl{jm{"path": "b", "sha256": "2"}, jm{"path": "a", "sha256": "1"}}) == ctSha("a\x001\nb\x002\n"))
}

func ctAtoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
