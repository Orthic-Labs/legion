package gatetools

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Generator constants (adapters/generate.py).
var (
	genSchemaRoleKeys = []string{
		"schema", "id", "kind", "revision", "name", "summary", "lifecycle", "modes", "extendable", "extends", "locked",
		"verification", "model_requirements", "tools", "isolation", "triggers", "can", "cannot", "escalation",
		"output_words", "required_skills", "conditional_skills", "projection",
	}
	genModelReqKeys     = []string{"reasoning", "tier", "vision", "context_tokens", "tool_schema"}
	genTiers            = []string{"frontier-judgment", "balanced-executor", "mechanical-cheap", "deliberation"}
	genToolClasses      = []string{"read", "search", "edit", "shell", "git_read", "git_write", "web", "delegate"}
	genToolSchemas      = []string{"basic", "standard", "advanced"}
	genIsolations       = []string{"none", "fresh-context", "seat"}
	genLifecycles       = []string{"task", "persistent", "both"}
	genVerifyTokens     = []string{"independent-review", "evidence-before-completion", "scope-bound", "risk-gate"}
	genLocked           = []string{"doctrine", "verification", "required_skills", "ceiling"}
	genHarnessStems     = []string{"alchemist", "alchemist-specialist", "council-seat", "oracle", "oracle-light", "scout", "sage", "sentry"}
	genKindOfRole       = map[string]string{"council": "workflow", "sentry": "workflow", "arcane": "module", "guard": "module"}
	genLightModeTier    = map[string]string{"frontier-judgment": "balanced-executor", "deliberation": "balanced-executor"}
	genCodexEffort      = map[int64]string{0: "low", 1: "low", 2: "medium", 3: "high"}
	genCodexEffortNames = []string{"low", "medium", "high", "xhigh"}
	genClaudeToolName   = map[string][]string{
		"read": {"Read"}, "search": {"Grep", "Glob"}, "edit": {"Edit", "Write"}, "shell": {"Bash"},
		"git_read": {"Bash"}, "git_write": {"Bash"}, "web": {"WebFetch", "WebSearch"}, "delegate": {"Agent"},
	}
	genGeneratedDirs = []string{"adapters/cards", "adapters/claude/agents", "adapters/codex/agents"}
	genClauseRE      = regexp.MustCompile(`^(intent=(design|do)|risk(=|>=)L[0-3]|domain=(engineering|design|writing|research|marketing|operations|other)|critical_path=(true|false)|failure=(true|false))$`)
	genWordsRE       = regexp.MustCompile(`\b([0-9]+)\s+words\b`)
	genHeadRE        = regexp.MustCompile(`(?m)^## (.+?)\s*$`)
	genFullTokenRE   = regexp.MustCompile(`^@([A-Z_]+)@$`)
)

const (
	genHostRulesWrite = "Edit only the files the task names. Run no builds, tests, installs, generators or re-pins; " +
		"the integration owner checks after each group. A failing test is reported, never changed. " +
		"Make no commits, pushes or merges. Do not coordinate with other workers. " +
		"Report changed paths and blockers."
	genHostRulesRead  = "Read only. Run no builds, tests, installs or generators. Make no commits, pushes or merges."
	genAgentBudget    = 2048
	genCardBodyBudget = 1536
	genSoulBudget     = 1024
	genLibrarySource  = "Orthic-Labs/legion skill-library"
	genLockRel        = "adapters/plugin/library.lock.json"
	genCodexReadme    = "# Codex plugin boundary\n\n" +
		"The Legion plugin for Codex carries the ten agent commands in `skills/` and the hooks in `core/hooks/codex.json`.\n" +
		"It starts no server and no background process.\n\n" +
		"Install the plugin with `legion setup install --client codex`; `legion update` keeps it current. Codex skips plugin\n" +
		"hooks until the user trusts the current hook definition in `/hooks`, and a changed definition needs trust again.\n\n" +
		"Codex's own `config.toml` decides which shell commands run; Legion adds no rule for them.\n" +
		"The hook events and their matchers are in `contracts/C04-hook-protocol.md`.\n"
)

// GenerateError carries the generator's error lines.
type GenerateError struct{ Errors []string }

func (e *GenerateError) Error() string { return strings.Join(e.Errors, "\n") }

func genFail(errs []string) error { return &GenerateError{Errors: uniqueSorted(errs)} }

type genRole struct {
	name     string
	files    []LibFile
	fm       map[string]any
	soul     string
	doctrine string
	digest   string
}

func genFlowList(items []string) string { return "[" + strings.Join(items, ", ") + "]" }

func genSectionText(text, title string) (string, bool) {
	re := regexp.MustCompile(`(?m)^## ` + regexp.QuoteMeta(title) + `\s*$`)
	loc := re.FindStringIndex(text)
	if loc == nil {
		return "", false
	}
	rest := text[loc[1]:]
	next := regexp.MustCompile(`(?m)^## `).FindStringIndex(rest)
	if next != nil {
		rest = rest[:next[0]]
	}
	return strings.TrimSpace(rest), true
}

func genScalarSafe(v any) bool {
	text, ok := v.(string)
	if !ok || text == "" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(text)
	return !strings.Contains(text, ": ") && !strings.Contains(text, " #") && !strings.HasSuffix(text, ":") &&
		!strings.ContainsRune("\"'[", first) && !strings.Contains(text, "\n")
}

func genItemSafe(v any) bool {
	text, _ := v.(string)
	return genScalarSafe(v) && !strings.Contains(text, ",") && !strings.Contains(text, "]")
}

func genReadRole(root, name string, errs *[]string) *genRole {
	base := filepath.Join(root, "roster", name)
	out := &genRole{name: name}
	texts := map[string]string{}
	for _, pair := range [][2]string{{"agent", "agent.yaml"}, {"soul", "SOUL.md"}, {"doctrine", "DOCTRINE.md"}} {
		path := filepath.Join(base, pair[1])
		rel := "roster/" + name + "/" + pair[1]
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() {
			*errs = append(*errs, "C03-R01 "+rel+" is missing")
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			*errs = append(*errs, "C03-R01 "+rel+" is missing")
			continue
		}
		data := LibNormalize(raw)
		texts[pair[0]] = string(data)
		out.files = append(out.files, LibFile{Role: pair[0], Path: rel, Sha256: SHA256Hex(data), Size: len(data)})
	}
	if len(out.files) != 3 {
		return nil
	}
	fm, err := LibParseYAML(texts["agent"])
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("C03-R02 roster/%s/agent.yaml does not parse: %s", name, err.Error()))
		return nil
	}
	out.fm = fm
	out.soul = texts["soul"]
	out.doctrine = texts["doctrine"]
	out.digest = LibFilesDigest(out.files)
	return out
}

func genWhenOK(v any) bool {
	s, ok := v.(string)
	if !ok || s == "" {
		return false
	}
	for _, c := range strings.Split(s, " and ") {
		if !genClauseRE.MatchString(c) {
			return false
		}
	}
	return true
}

func genStrListIs(v any, want []string) bool {
	l, ok := v.([]any)
	if !ok || len(l) != len(want) {
		return false
	}
	for i, x := range l {
		if s, ok := x.(string); !ok || s != want[i] {
			return false
		}
	}
	return true
}

func genAllIn(v any, vocab []string) bool {
	l, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range l {
		s, isStr := x.(string)
		if !isStr || !libContains(vocab, s) {
			return false
		}
	}
	return true
}

func genKeysAre(m map[string]any, want []string) bool {
	if len(m) != len(want) {
		return false
	}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

func genIntVal(v any) (int64, bool) {
	n, ok := v.(int64)
	return n, ok
}

func genInVocab(v any, vocab []string) bool {
	s, ok := v.(string)
	return ok && libContains(vocab, s)
}

func genValidateRole(r *genRole, errs *[]string) {
	name, fm := r.name, r.fm
	fail := func(rule, msg string) {
		*errs = append(*errs, fmt.Sprintf("%s roster/%s: %s", rule, name, msg))
	}
	for _, key := range genSchemaRoleKeys {
		if _, ok := fm[key]; !ok {
			fail("C03-R02", "missing key "+key)
		}
	}
	for _, key := range sortedKeys(fm) {
		if !libContains(genSchemaRoleKeys, key) {
			fail("C03-R02", "unknown key "+key)
		}
	}
	if n, ok := genIntVal(fm["schema"]); !ok || n != 3 {
		fail("C03-R02", "schema is not 3")
	}
	if id, _ := fm["id"].(string); id != "legion:"+name || fm["id"] == nil {
		fail("C03-R01", fmt.Sprintf("id %s is not legion:%s", PyRepr(fm["id"]), name))
	}
	expectKind := "agent"
	if k, ok := genKindOfRole[name]; ok {
		expectKind = k
	}
	if k, _ := fm["kind"].(string); k != expectKind {
		fail("C03-R09", fmt.Sprintf("kind %s, expected %s", PyRepr(fm["kind"]), PyRepr(expectKind)))
	}
	if n, ok := genIntVal(fm["revision"]); !ok || n < 1 {
		fail("C03-R02", "revision is not an integer of at least 1")
	}
	for _, kl := range []struct {
		key   string
		limit int
	}{{"name", 60}, {"summary", 200}} {
		val, ok := fm[kl.key].(string)
		if !ok || val == "" || utf8.RuneCountInString(val) > kl.limit {
			fail("C03-R02", fmt.Sprintf("%s is not a string of at most %d characters", kl.key, kl.limit))
		}
	}
	if !genScalarSafe(fm["summary"]) {
		fail("C03-R15", "summary cannot be written as a card frontmatter scalar")
	}
	if !genInVocab(fm["lifecycle"], genLifecycles) {
		fail("C03-R02", "lifecycle "+PyRepr(fm["lifecycle"]))
	}
	expectModes := []string{}
	if name == "oracle" {
		expectModes = []string{"light", "deep"}
	}
	if !genStrListIs(fm["modes"], expectModes) {
		fail("C03-R08", fmt.Sprintf("modes %s, expected %s", PyRepr(fm["modes"]), PyRepr(expectModes)))
	}
	if ext, ok := fm["extendable"].(bool); !ok || ext != (expectKind == "agent") {
		fail("C03-R12", "extendable is not "+PyRepr(expectKind == "agent"))
	}
	if fm["extends"] != nil {
		fail("C03-R12", "a catalog role extends nothing")
	}
	wantLocked := genLocked
	if expectKind != "agent" {
		wantLocked = []string{}
	}
	if !genStrListIs(fm["locked"], wantLocked) {
		fail("C03-R12", "locked is not the fixed value")
	}
	if !genAllIn(fm["verification"], genVerifyTokens) {
		fail("C03-R02", "verification has a token outside the vocabulary")
	}
	mr, isMap := fm["model_requirements"].(map[string]any)
	if !isMap || !genKeysAre(mr, genModelReqKeys) {
		fail("C03-R02", "model_requirements has the wrong keys")
	} else {
		if n, ok := genIntVal(mr["reasoning"]); !ok || n < 0 || n > 3 {
			fail("C03-R02", "reasoning is not 0 to 3")
		}
		if !genInVocab(mr["tier"], genTiers) {
			fail("C03-R03", fmt.Sprintf("tier %s is not a capability tier", PyRepr(mr["tier"])))
		}
		if _, ok := mr["vision"].(bool); !ok {
			fail("C03-R02", "vision is not a boolean")
		}
		if n, ok := genIntVal(mr["context_tokens"]); !ok || n < 1 {
			fail("C03-R02", "context_tokens is not a positive integer")
		}
		if !genInVocab(mr["tool_schema"], genToolSchemas) {
			fail("C03-R02", "tool_schema "+PyRepr(mr["tool_schema"]))
		}
	}
	if !genAllIn(fm["tools"], genToolClasses) {
		fail("C03-R02", "tools has a class outside the list")
	}
	if !genInVocab(fm["isolation"], genIsolations) {
		fail("C03-R02", "isolation "+PyRepr(fm["isolation"]))
	}
	for _, key := range []string{"triggers", "can", "cannot"} {
		l, ok := fm[key].([]any)
		good := ok && len(l) > 0
		if good {
			for _, x := range l {
				if !genItemSafe(x) {
					good = false
				}
			}
		}
		if !good {
			fail("C03-R15", key+" is not a list of strings the card can write")
		}
	}
	esc, isEsc := fm["escalation"].(map[string]any)
	escOK := isEsc && genKeysAre(esc, []string{"max_rounds", "requires_new_evidence"})
	if escOK {
		n, isInt := genIntVal(esc["max_rounds"])
		req, isBool := esc["requires_new_evidence"].(bool)
		escOK = isInt && n == 1 && isBool && req
	}
	if !escOK {
		fail("C03-R06", "escalation is not the fixed value")
	}
	if n, ok := genIntVal(fm["output_words"]); !ok || n < 1 {
		fail("C03-R02", "output_words is not a positive integer")
	}
	proj, isProj := fm["projection"].(map[string]any)
	projOK := isProj && genKeysAre(proj, []string{"harness_agents"})
	var stems []any
	if projOK {
		var isList bool
		stems, isList = proj["harness_agents"].([]any)
		projOK = isList
		for _, x := range stems {
			if _, ok := x.(string); !ok {
				projOK = false
			}
		}
	}
	if !projOK {
		fail("C03-R09", "projection is not {harness_agents: [...]}")
	} else if expectKind == "module" && len(stems) > 0 {
		fail("C03-R09", "a module projects as a harness agent")
	}
	for _, key := range []string{"required_skills", "conditional_skills"} {
		if _, ok := fm[key].(map[string]any); !ok {
			fail("C03-R11", key+" is not a map")
		}
	}
	required, _ := fm["required_skills"].(map[string]any)
	conditional, condIsMap := fm["conditional_skills"].(map[string]any)
	for _, sid := range sortedKeys(required) {
		ver := required[sid]
		if vs, ok := ver.(string); !ok || !libVersionRE.MatchString(vs) {
			fail("C03-R11", fmt.Sprintf("required skill %s has version %s", sid, PyRepr(ver)))
		}
		if condIsMap {
			if _, both := conditional[sid]; both {
				fail("C03-R11", sid+" is both required and conditional")
			}
		}
	}
	if expectKind == "module" && (Truthy(fm["required_skills"]) || Truthy(fm["conditional_skills"])) {
		fail("C03-R11", "a module has no skills")
	}
	for _, sid := range sortedKeys(conditional) {
		spec, isSpec := conditional[sid].(map[string]any)
		good := isSpec && genKeysAre(spec, []string{"version", "when"}) && genWhenOK(spec["when"])
		if good {
			vs, ok := spec["version"].(string)
			good = ok && libVersionRE.MatchString(vs)
		}
		if !good {
			fail("C03-R11", "conditional skill "+sid+" is not {version, when}")
		}
	}
	heads := genHeads(r.soul)
	if !genSliceEq(heads, []string{"Identity", "Voice", "Boundaries"}) {
		fail("C03-R13", "SOUL.md sections "+PyRepr(heads))
	}
	if len(r.soul) > genSoulBudget {
		fail("C03-R13", fmt.Sprintf("SOUL.md is over %d bytes", genSoulBudget))
	}
	heads = genHeads(r.doctrine)
	first2 := heads
	if len(first2) > 2 {
		first2 = first2[:2]
	}
	if !genSliceEq(first2, []string{"Method", "Output contract"}) {
		fail("C03-R14", "DOCTRINE.md sections start "+PyRepr(first2))
	}
	section, _ := genSectionText(r.doctrine, "Output contract")
	m := genWordsRE.FindStringSubmatch(section)
	words, haveWords := genIntVal(fm["output_words"])
	wordCap, _ := strconv.Atoi(firstOr(m, 1))
	if m == nil || !haveWords || int64(wordCap) != words {
		fail("C03-R14", "the word cap of the output contract differs from output_words")
	}
	for _, pt := range [][2]string{{"soul", "Identity"}, {"doctrine", "Method"}, {"doctrine", "Output contract"}} {
		text := r.soul
		if pt[0] == "doctrine" {
			text = r.doctrine
		}
		if body, _ := genSectionText(text, pt[1]); body == "" {
			rule := "C03-R14"
			if pt[0] == "soul" {
				rule = "C03-R13"
			}
			fail(rule, "section "+pt[1]+" is empty")
		}
	}
}

func genHeads(text string) []string {
	var out []string
	for _, m := range genHeadRE.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}

func genSliceEq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func genStrs(v any) []string { return libStrs(v) }

func genResolveTools(classes []string) []string {
	var out []string
	for _, cls := range classes {
		for _, tool := range genClaudeToolName[cls] {
			if !libContains(out, tool) {
				out = append(out, tool)
			}
		}
	}
	return out
}

func genRoleStr(r *genRole, key string) string {
	s, _ := r.fm[key].(string)
	return s
}

func genModelReq(r *genRole) map[string]any {
	m, _ := r.fm["model_requirements"].(map[string]any)
	return m
}

func genCardFront(r *genRole) []string {
	fm := r.fm
	mr := genModelReq(r)
	tier, _ := mr["tier"].(string)
	return []string{
		"name: " + r.name,
		"kind: " + genRoleStr(r, "kind"),
		"summary: " + genRoleStr(r, "summary"),
		"model: " + tier,
		"tools: " + genFlowList(genResolveTools(genStrs(fm["tools"]))),
		"isolation: " + genRoleStr(r, "isolation"),
		"modes: " + genFlowList(genStrs(fm["modes"])),
		"triggers: " + genFlowList(genStrs(fm["triggers"])),
		"can: " + genFlowList(genStrs(fm["can"])),
		"cannot: " + genFlowList(genStrs(fm["cannot"])),
		"escalation:",
		"  max_rounds: 1",
		"  requires_new_evidence: true",
	}
}

func genCardBody(r *genRole) string {
	fm := r.fm
	identity, _ := genSectionText(r.soul, "Identity")
	method, _ := genSectionText(r.doctrine, "Method")
	output, _ := genSectionText(r.doctrine, "Output contract")
	sections := []string{
		"## Identity\n" + identity,
		"## Authority\nCan: " + strings.Join(genStrs(fm["can"]), "; ") + ". Cannot: " + strings.Join(genStrs(fm["cannot"]), "; ") + ".",
		"## Triggers\nAttach when: " + strings.Join(genStrs(fm["triggers"]), "; ") + ".",
		"## Method\n" + method,
		"## Output contract\n" + output,
	}
	return strings.Join(sections, "\n\n") + "\n"
}

func genRenderCard(r *genRole) string {
	return "---\n" + strings.Join(genCardFront(r), "\n") + "\n---\n" + genCardBody(r)
}

func genModeFor(stem string, r *genRole) (string, bool) {
	modes := genStrs(r.fm["modes"])
	if len(modes) == 0 {
		return "", false
	}
	for _, m := range modes[:len(modes)-1] {
		if stem == r.name+"-"+m {
			return m, true
		}
	}
	if stem == r.name {
		return modes[len(modes)-1], true
	}
	return "", false
}

func genTierFor(r *genRole, mode string) string {
	tier, _ := genModelReq(r)["tier"].(string)
	if mode == "light" {
		if t, ok := genLightModeTier[tier]; ok {
			return t
		}
	}
	return tier
}

func genHasTool(r *genRole, tool string) bool { return libContains(genStrs(r.fm["tools"]), tool) }

func genHostRules(r *genRole, mode string) string {
	var lines []string
	if mode != "" {
		lines = append(lines, "Mode: "+mode+".")
	}
	if genHasTool(r, "edit") {
		lines = append(lines, genHostRulesWrite)
	} else {
		lines = append(lines, genHostRulesRead)
	}
	return strings.Join(lines, "\n")
}

func genInstructions(r *genRole, mode string) string {
	return genCardBody(r) + "\n## Host rules\n" + genHostRules(r, mode) + "\n"
}

func genDescription(r *genRole, mode string) string {
	text := genRoleStr(r, "summary")
	if mode != "" {
		text += " Mode: " + mode + "."
	}
	return text
}

func genRenderClaudeAgent(r *genRole, stem, mode string, aliases map[string]string) string {
	front := []string{
		"---",
		"name: " + stem,
		"description: " + JSONString(genDescription(r, mode)),
		"tools: " + strings.Join(genResolveTools(genStrs(r.fm["tools"])), ", "),
		"model: " + aliases[genTierFor(r, mode)],
		"---",
	}
	return strings.Join(front, "\n") + "\n" + genInstructions(r, mode)
}

func genTomlMultiline(text string) string {
	if !strings.Contains(text, "'''") {
		return "'''\n" + text + "'''"
	}
	return JSONString(text)
}

func genRenderCodexAgent(r *genRole, stem, mode string, efforts map[string]string) string {
	sandbox := "read-only"
	if genHasTool(r, "edit") {
		sandbox = "workspace-write"
	}
	reasoning, _ := genIntVal(genModelReq(r)["reasoning"])
	effort := efforts[genTierFor(r, mode)]
	if effort == "" {
		effort = genCodexEffort[reasoning]
	}
	lines := []string{
		"name = " + JSONString(stem),
		"description = " + JSONString(genDescription(r, mode)),
		"sandbox_mode = " + JSONString(sandbox),
		"model_reasoning_effort = " + JSONString(effort),
		"developer_instructions = " + genTomlMultiline(genInstructions(r, mode)),
	}
	return strings.Join(lines, "\n") + "\n"
}

func genCatalogManifest(roles []*genRole, version string) *OMap {
	entries := make([]*OMap, 0, len(roles))
	for _, r := range roles {
		modes := r.fm["modes"]
		entries = append(entries, NewOMap(
			"id", r.fm["id"],
			"kind", r.fm["kind"],
			"revision", r.fm["revision"],
			"digest", r.digest,
			"modes", modes,
			"files", libFileMaps(r.files, true),
		))
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Str("id") < entries[j].Str("id") })
	list := make([]any, len(entries))
	for i, e := range entries {
		list[i] = e
	}
	return NewOMap(
		"schema", 1,
		"package", NewOMap("kind", "agent-catalog", "name", "legion-agents", "version", version, "source_commit", nil, "stand_in", "rightkit-schema-3"),
		"compat", NewOMap("manifest_schema", 1, "min_host_schema", nil),
		"entries", list,
	)
}

func genCheckRevisions(prev any, catalog *OMap, errs *[]string) {
	pm, ok := prev.(*OMap)
	if !ok {
		return
	}
	old := map[string]*OMap{}
	if l, ok := pm.vals["entries"].([]any); ok {
		for _, e := range l {
			if em, ok := e.(*OMap); ok {
				old[em.Str("id")] = em
			}
		}
	}
	list, _ := catalog.vals["entries"].([]any)
	for _, item := range list {
		e := item.(*OMap)
		o, found := old[e.Str("id")]
		if !found {
			continue
		}
		er, _ := Num(e.vals["revision"])
		or, _ := Num(o.vals["revision"])
		if er < or {
			*errs = append(*errs, fmt.Sprintf("C03-R16 %s: revision is lowered from %s to %s", e.Str("id"), PyStr(o.vals["revision"]), PyStr(e.vals["revision"])))
		}
		if er == or && e.Str("digest") != o.Str("digest") {
			*errs = append(*errs, fmt.Sprintf("C03-R16 %s: the files changed and the revision is still %s; raise revision in agent.yaml", e.Str("id"), PyStr(e.vals["revision"])))
		}
	}
}

func genCurrentBytes(root, rel string) ([]byte, bool) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, false
	}
	return b, true
}

func genJSONBytes(v any) []byte { return []byte(DumpIndent(v, 2) + "\n") }

func genLibraryLock(manifest any, manifestBytes []byte) *OMap {
	m := manifest.(*OMap)
	pkg := m.vals["package"].(*OMap)
	skills, _ := m.vals["skills"].([]any)
	entries := make([]any, 0, len(skills))
	for _, item := range skills {
		s := item.(*OMap)
		entries = append(entries, NewOMap("id", s.vals["id"], "version", s.vals["version"], "digest", s.vals["digest"], "domain", s.vals["domain"], "path", s.vals["path"]))
	}
	return NewOMap(
		"schema", 2,
		"kind", pkg.vals["kind"],
		"name", pkg.vals["name"],
		"source", genLibrarySource,
		"library_version", pkg.vals["version"],
		"manifest_sha256", SHA256Hex(manifestBytes),
		"skills", len(skills),
		"entries", entries,
	)
}

type genLibraryView struct {
	entries  []*OMap
	version  string
	lock     []byte
	manifest []byte
	warnings []string
}

func genEntryList(v any) []*OMap {
	var out []*OMap
	if l, ok := v.([]any); ok {
		for _, x := range l {
			if m, ok := x.(*OMap); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

func genNameMap(entries []*OMap) map[string]string {
	names := map[string]string{}
	for _, e := range entries {
		names[e.Str("id")] = e.Str("path")
	}
	return names
}

func genView(root, libraryRoot string) (*genLibraryView, error) {
	source := root
	if libraryRoot != "" {
		source = libraryRoot
	}
	folder := filepath.Join(source, "library")
	carried := isDir(folder) && (libraryRoot != "" || !isFile(filepath.Join(folder, ".projection.json")))
	if carried {
		library, warnings, errs := LibBuildManifest(source, LibFlavorTools, LibOptions{})
		if len(errs) > 0 {
			return nil, &GenerateError{Errors: errs}
		}
		var data []byte
		var libAny any = library
		if libraryRoot != "" {
			var ok bool
			data, ok = genCurrentBytes(source, "library/manifest.json")
			if !ok {
				return nil, &GenerateError{Errors: []string{"C02-R10 " + Slash(source) + " has no library/manifest.json"}}
			}
			parsed, err := ParseOrdered(string(data))
			if err != nil {
				return nil, err
			}
			libAny = parsed
			pm, _ := parsed.(*OMap)
			if pm == nil {
				return nil, errors.New("library/manifest.json is not an object")
			}
			var errs2 []string
			LibScanCommands(root, LibFlavorTools, &errs2, genNameMap(genEntryList(pm.vals["skills"])))
			if len(errs2) > 0 {
				return nil, genFail(errs2)
			}
		} else {
			data = LibRender(library)
		}
		lock := genJSONBytes(genLibraryLock(libAny, data))
		lockParsed, err := ParseOrdered(string(lock))
		if err != nil {
			return nil, err
		}
		view := &genLibraryView{
			entries:  genEntryList(lockParsed.(*OMap).vals["entries"]),
			warnings: warnings,
			lock:     lock,
		}
		pkg, _ := libAny.(*OMap).vals["package"].(*OMap)
		view.version = pkg.Str("version")
		if libraryRoot == "" {
			view.manifest = data
		} else {
			// A library of its own has its own version; the plugin has the release's.
			view.version = LibFlavorTools.ReleaseVersion(root)
		}
		return view, nil
	}
	data, ok := genCurrentBytes(root, genLockRel)
	var lockV any
	if ok {
		if parsed, err := ParseOrdered(string(data)); err == nil {
			lockV = parsed
		}
	}
	lm, isMap := lockV.(*OMap)
	schemaOK := false
	var entriesV []any
	if isMap {
		if n, isInt := lm.vals["schema"].(interface{ Int64() (int64, error) }); isInt {
			v, err := n.Int64()
			schemaOK = err == nil && v == 2
		}
		var isList bool
		entriesV, isList = lm.vals["entries"].([]any)
		schemaOK = schemaOK && isList
	}
	if !isMap || !schemaOK {
		return nil, &GenerateError{Errors: []string{"C02-R10 " + genLockRel + " is missing or not a schema 2 lock; pin it with --library <library source>"}}
	}
	entries := genEntryList(entriesV)
	var errs []string
	LibScanCommands(root, LibFlavorTools, &errs, genNameMap(entries))
	if len(errs) > 0 {
		return nil, genFail(errs)
	}
	return &genLibraryView{entries: entries, version: LibFlavorTools.ReleaseVersion(root)}, nil
}

func genFill(node any, values map[string]any, order []string) any {
	switch n := node.(type) {
	case string:
		if m := genFullTokenRE.FindStringSubmatch(n); m != nil {
			if v, ok := values[m[1]]; ok {
				return v
			}
		}
		for _, key := range order {
			if s, ok := values[key].(string); ok {
				n = strings.ReplaceAll(n, "@"+key+"@", s)
			}
		}
		return n
	case []any:
		out := make([]any, len(n))
		for i, x := range n {
			out[i] = genFill(x, values, order)
		}
		return out
	case *OMap:
		out := NewOMap()
		for _, k := range n.keys {
			out.Set(k, genFill(n.vals[k], values, order))
		}
		return out
	}
	return node
}

func genLoadTemplate(repo, name string) (any, error) {
	raw, err := os.ReadFile(filepath.Join(repo, "adapters", "templates", name))
	if err != nil {
		return nil, err
	}
	return ParseOrdered(string(LibNormalize(raw)))
}

func genClaudeModels(root string) (map[string]string, error) {
	text, err := ReadText(filepath.Join(root, "src", "config", "model-tiers.json"))
	if err != nil {
		return nil, err
	}
	v, err := ParseJSON(text)
	if err != nil {
		return nil, err
	}
	top, _ := v.(map[string]any)
	tiers, ok := top["tiers"].(map[string]any)
	if !ok {
		return nil, errors.New("src/config/model-tiers.json has no tiers")
	}
	out := map[string]string{}
	var missing []string
	for _, t := range genTiers {
		tm, _ := tiers[t].(map[string]any)
		hosts, _ := tm["hosts"].(map[string]any)
		if s, ok := hosts["claude-code"].(string); ok {
			out[t] = s
		} else {
			missing = append(missing, t)
		}
	}
	if len(missing) > 0 {
		return nil, errors.New("src/config/model-tiers.json names no claude-code model for: " + strings.Join(missing, ", "))
	}
	return out, nil
}

// genCodexEfforts is the Codex reasoning effort each tier names in
// src/config/model-tiers.json. A tier that names none falls back to the
// role's reasoning level.
func genCodexEfforts(root string) (map[string]string, error) {
	text, err := ReadText(filepath.Join(root, "src", "config", "model-tiers.json"))
	if err != nil {
		return nil, err
	}
	v, err := ParseJSON(text)
	if err != nil {
		return nil, err
	}
	top, _ := v.(map[string]any)
	tiers, _ := top["tiers"].(map[string]any)
	out := map[string]string{}
	for _, t := range genTiers {
		tm, _ := tiers[t].(map[string]any)
		effort, _ := tm["effort"].(map[string]any)
		s, ok := effort["codex"].(string)
		if !ok {
			continue
		}
		if !libContains(genCodexEffortNames, s) {
			return nil, errors.New("src/config/model-tiers.json: the codex effort of " + t + " is " + s + "; it is one of " + strings.Join(genCodexEffortNames, ", "))
		}
		out[t] = s
	}
	return out, nil
}

func genCommandNames(root string) []string {
	var out []string
	for _, name := range LibCommands {
		if isFile(filepath.Join(root, "skills", name, "SKILL.md")) {
			out = append(out, name)
		}
	}
	return out
}

// Generated is the outcome of one generator run.
type Generated struct {
	Outputs  map[string][]byte
	Warnings []string
}

// Generate renders every generated file of root without writing anything. The
// templates come from repo (the adapters directory of the checkout that holds
// the generator), the sources from root.
func Generate(repo, root string, previous any, libraryRoot string) (*Generated, error) {
	aliases, err := genClaudeModels(repo)
	if err != nil {
		return nil, err
	}
	efforts, err := genCodexEfforts(repo)
	if err != nil {
		return nil, err
	}
	var errs []string
	var roles []*genRole
	for _, name := range LibRoleNames {
		if r := genReadRole(root, name, &errs); r != nil {
			genValidateRole(r, &errs)
			roles = append(roles, r)
		}
	}
	if len(errs) > 0 {
		return nil, genFail(errs)
	}
	stems := map[string]*genRole{}
	for _, r := range roles {
		proj, _ := r.fm["projection"].(map[string]any)
		for _, stem := range genStrs(proj["harness_agents"]) {
			if _, dup := stems[stem]; dup {
				errs = append(errs, "C03-R09 harness agent "+stem+" is projected by two roles")
			}
			stems[stem] = r
		}
	}
	stemNames := sortedKeys(stems)
	wantStems := append([]string{}, genHarnessStems...)
	sort.Strings(wantStems)
	if !genSliceEq(stemNames, wantStems) {
		errs = append(errs, fmt.Sprintf("C03-R09 harness agents are %s, expected %s", PyRepr(stemNames), PyRepr(wantStems)))
	}
	if len(errs) > 0 {
		return nil, genFail(errs)
	}
	view, err := genView(root, libraryRoot)
	if err != nil {
		return nil, err
	}
	outputs := map[string][]byte{}
	for _, r := range roles {
		card := genRenderCard(r)
		if size := len(genCardBody(r)); size > genCardBodyBudget {
			errs = append(errs, fmt.Sprintf("C03-R04 adapters/cards/%s.md: body %d bytes, limit %d", r.name, size, genCardBodyBudget))
		}
		outputs["adapters/cards/"+r.name+".md"] = []byte(card)
	}
	for _, stem := range stemNames {
		r := stems[stem]
		mode, hasMode := genModeFor(stem, r)
		if len(genStrs(r.fm["modes"])) > 0 && !hasMode {
			errs = append(errs, fmt.Sprintf("C03-R08 harness agent %s has no mode of %s", stem, r.name))
			continue
		}
		claude := []byte(genRenderClaudeAgent(r, stem, mode, aliases))
		codex := []byte(genRenderCodexAgent(r, stem, mode, efforts))
		for _, item := range []struct {
			rel  string
			data []byte
		}{{"adapters/claude/agents/" + stem + ".md", claude}, {"adapters/codex/agents/" + stem + ".toml", codex}} {
			if len(item.data) > genAgentBudget {
				errs = append(errs, fmt.Sprintf("C12 %s: %d bytes, limit %d", item.rel, len(item.data), genAgentBudget))
			}
			outputs[item.rel] = item.data
		}
	}
	catalog := genCatalogManifest(roles, view.version)
	if previous != nil {
		if pm, ok := previous.(*OMap); ok && pm.Len() > 0 {
			genCheckRevisions(previous, catalog, &errs)
		}
	}
	if len(errs) > 0 {
		return nil, genFail(errs)
	}
	outputs["adapters/catalog/manifest.json"] = genJSONBytes(catalog)
	if view.manifest != nil {
		outputs["library/manifest.json"] = view.manifest
	}
	if view.lock != nil {
		outputs[genLockRel] = view.lock
	}
	commands := genCommandNames(root)
	muse := make([]*OMap, 0, len(view.entries)+len(commands))
	for _, s := range view.entries {
		muse = append(muse, NewOMap("id", s.vals["id"], "path", s.Str("path")+"/SKILL.md"))
	}
	for _, c := range commands {
		muse = append(muse, NewOMap("id", c, "path", "skills/"+c+"/SKILL.md"))
	}
	sort.SliceStable(muse, func(i, j int) bool { return muse[i].Str("id") < muse[j].Str("id") })
	museList := make([]any, len(muse))
	for i, m := range muse {
		museList[i] = m
	}
	agentPaths := make([]any, 0, len(stemNames))
	for _, s := range stemNames {
		agentPaths = append(agentPaths, "./adapters/claude/agents/"+s+".md")
	}
	values := map[string]any{
		"VERSION":       view.version,
		"CLAUDE_SKILLS": []any{"./skills/"},
		"CLAUDE_AGENTS": agentPaths,
		"MUSE_SKILLS":   museList,
	}
	order := []string{"VERSION", "CLAUDE_SKILLS", "CLAUDE_AGENTS", "MUSE_SKILLS"}
	for _, tt := range [][2]string{
		{"claude-plugin.json", ".claude-plugin/plugin.json"},
		{"claude-marketplace.json", ".claude-plugin/marketplace.json"},
		{"codex-plugin.json", ".codex-plugin/plugin.json"},
		{"antigravity-plugin.json", ".antigravity-plugin/plugin.json"},
		{"agents-marketplace.json", ".agents/plugins/marketplace.json"},
		{"muse-plugin.json", ".muse-plugin/plugin.json"},
		{"package-manifest.json", "MANIFEST.package.json"},
	} {
		tpl, err := genLoadTemplate(repo, tt[0])
		if err != nil {
			return nil, err
		}
		outputs[tt[1]] = genJSONBytes(genFill(tpl, values, order))
	}
	outputs[".codex-plugin/README.md"] = []byte(genCodexReadme)
	return &Generated{Outputs: outputs, Warnings: view.warnings}, nil
}

func genStaleFiles(root string, outputs map[string][]byte) []string {
	var stale []string
	for _, sub := range genGeneratedDirs {
		base := filepath.Join(root, filepath.FromSlash(sub))
		if !isDir(base) {
			continue
		}
		for _, e := range sortedDir(base) {
			rel := sub + "/" + e.Name()
			if isFile(filepath.Join(base, e.Name())) {
				if _, ok := outputs[rel]; !ok {
					stale = append(stale, rel)
				}
			}
		}
	}
	return stale
}

// WriteGenerated writes outputs below dir, replacing files atomically.
func WriteGenerated(dir string, outputs map[string][]byte) error {
	for rel, data := range outputs {
		if err := writeFileAtomic(filepath.Join(dir, filepath.FromSlash(rel)), data); err != nil {
			return err
		}
	}
	return nil
}

// GenerateAdapters is `legion-dev generate-adapters [--root DIR] [--check]
// [--library DIR]`, the port of adapters/generate.py.
func GenerateAdapters(repo string, args []string, out, errOut io.Writer) int {
	root := repo
	check := false
	library := ""
	for i := 0; i < len(args); i++ {
		flag := args[i]
		value := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		ok := true
		switch flag {
		case "--root":
			var v string
			v, ok = value()
			if ok {
				root = v
			}
		case "--check":
			check = true
		case "--library":
			library, ok = value()
		default:
			fmt.Fprintf(errOut, "generate-adapters: unrecognized arguments: %s\n", flag)
			return 2
		}
		if !ok {
			fmt.Fprintf(errOut, "generate-adapters: %s expects an argument\n", flag)
			return 2
		}
	}
	root, _ = filepath.Abs(root)
	if library != "" {
		library, _ = filepath.Abs(library)
	}
	var previous any
	if data, ok := genCurrentBytes(root, "adapters/catalog/manifest.json"); ok {
		if parsed, err := ParseOrdered(string(data)); err == nil {
			previous = parsed
		}
	}
	gen, err := Generate(repo, root, previous, library)
	if err != nil {
		var ge *GenerateError
		if errors.As(err, &ge) {
			for _, line := range ge.Errors {
				fmt.Fprintln(errOut, line)
			}
			fmt.Fprintf(errOut, "%d generator error(s)\n", len(ge.Errors))
		} else {
			fmt.Fprintln(errOut, err.Error())
		}
		return 1
	}
	if len(gen.Warnings) > 0 {
		fmt.Fprintf(errOut, "rights not confirmed (C02-R16): %s\n", strings.Join(gen.Warnings, ", "))
	}
	stale := genStaleFiles(root, gen.Outputs)
	var changed []string
	for _, rel := range sortedKeys(gen.Outputs) {
		cur, ok := genCurrentBytes(root, rel)
		if !ok || string(cur) != string(gen.Outputs[rel]) {
			changed = append(changed, rel)
		}
	}
	if check {
		for _, rel := range changed {
			fmt.Fprintf(errOut, "out of date: %s\n", rel)
		}
		for _, rel := range stale {
			fmt.Fprintf(errOut, "stale: %s\n", rel)
		}
		if len(changed) > 0 || len(stale) > 0 {
			return 1
		}
		fmt.Fprintf(out, "generated files ok (%d)\n", len(gen.Outputs))
		return 0
	}
	for _, rel := range changed {
		if err := writeFileAtomic(filepath.Join(root, filepath.FromSlash(rel)), gen.Outputs[rel]); err != nil {
			fmt.Fprintf(errOut, "generate-adapters: %v\n", err)
			return 1
		}
	}
	for _, rel := range stale {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			fmt.Fprintf(errOut, "generate-adapters: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(out, "generated %d files, %d changed, %d removed\n", len(gen.Outputs), len(changed), len(stale))
	return 0
}

func firstOr(m []string, i int) string {
	if i < len(m) {
		return m[i]
	}
	return ""
}
