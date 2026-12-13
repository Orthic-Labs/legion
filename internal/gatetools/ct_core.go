package gatetools

import (
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Contract-runner constants (contracts/tools/contract_tests.py).
var (
	ctHarnesses  = []string{"claude", "codex", "agy", "muse", "coderight"}
	ctEvents     = []string{"session_start", "prompt", "pre_tool", "post_tool", "post_tool_batch", "stop", "pre_compact", "post_compact", "subagent_start", "model_switch"}
	ctToolKinds  = []string{"shell", "edit", "write", "patch", "web", "mcp", "other", "none"}
	ctEditOps    = []string{"edit", "write", "add", "update", "delete"}
	ctDecisions  = []string{"allow", "ask", "deny", "halt"}
	ctAskCodes   = []string{"destroys_uncommitted", "rewrites_pushed", "deletes_unpushed_branch", "gate_rule"}
	ctStopKinds  = []string{"integrity", "verification", "named_skill", "progress", "designer", "cleanup", "drift", "complexity"}
	ctStopMods   = []string{"stop_verify", "named_skill", "progress", "designer"}
	ctDomains    = LibDomains
	ctTiers      = LibTiers
	ctTopKeys    = libTopKeys
	ctLegionKeys = libLegionKeys
	ctLibraryKey = libLibraryKey
	ctAliases    = LibAliases
	ctRoleIDs    = LibRoleNames
	ctLGTools    = []string{
		"lg-verify", "lg-task", "lg-install", "lg-guard", "lg-orders", "lg-decide", "lg-doctor",
		"lg-designer", "lg-qa", "lg-council", "lg-foundation", "lg-brand-identity", "lg-seo", "lg-mobile-build", "lg-route",
	}
	ctKindOfRole  = map[string]string{"council": "workflow", "sentry": "workflow", "arcane": "module", "guard": "module"}
	ctAgentKinds  = []string{"agent", "workflow", "module"}
	ctRouteRoles  = []string{"legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle", "council", "sentry"}
	ctWorkDomains = []string{"engineering", "design", "writing", "research", "marketing", "operations", "other"}
	ctCondKeys    = []string{"domain", "critical_path", "failure"}
	ctIntents     = []string{"design", "do"}
	ctRisks       = []string{"L0", "L1", "L2", "L3"}
	ctToolClasses = []string{"read", "search", "edit", "shell", "git_read", "git_write", "web", "delegate"}
	ctToolNames   = map[string][]string{
		"read": {"Read"}, "search": {"Grep", "Glob"}, "edit": {"Edit", "Write"}, "shell": {"Bash"},
		"git_read": {"Bash"}, "git_write": {"Bash"}, "web": {"WebFetch", "WebSearch"}, "delegate": {"Agent"},
	}
	ctVerifyTokens = []string{"independent-review", "evidence-before-completion", "scope-bound", "risk-gate"}
	ctLocked       = []string{"doctrine", "verification", "required_skills", "ceiling"}
	ctModelReqKeys = []string{"reasoning", "tier", "vision", "context_tokens", "tool_schema"}
	ctToolSchemas  = []string{"basic", "standard", "advanced"}
	ctNeutralTerms = []string{
		"build", "builds", "compile", "test", "tests", "cargo", "git", "commit", "push", "merge", "branch",
		"install", "lint", "repository", "diff", "patch", "worktree", "rustright", "npm", "pytest",
	}
	ctVendorRE   = regexp.MustCompile(`(?i)\b(claude|gpt|gemini|opus|sonnet|haiku|kimi|glm|qwen|deepseek|llama|mistral|mimo|minimax|grok)\b`)
	ctVersionRE  = libVersionRE
	ctKebabRE    = libKebabRE
	ctClauseRE   = genClauseRE
	ctCodeExt    = libCodeExt
	ctModels     = []string{"frontier-judgment", "balanced-executor", "mechanical-cheap", "deliberation"}
	ctIsolations = []string{"none", "fresh-context", "seat"}
	ctCardSecs   = []string{"Identity", "Authority", "Triggers", "Method", "Output contract"}
	ctRungs      = []string{"R0", "R1", "R2", "R3"}
	ctResults    = []string{"pass", "fail", "blocked", "not-run", "pending"}
	ctRungSrcs   = []string{"command", "verdict", "receipt", "ci", "seam"}
	ctIssuers    = []string{"legion", "gate", "broker", "ci", "self"}
	ctStates     = []string{"active", "implemented", "verifying", "awaiting-run", "verified", "pending-acceptance", "complete", "failed", "blocked", "halted"}
	ctLifeEnds   = []string{"verified", "complete", "pending-acceptance", "blocked", "halted", "awaiting-run"}
	ctFixRE      = regexp.MustCompile(`^(?:[^@\s]+@)?[0-9a-f]{7,40}$`)
	ctIssueRE    = regexp.MustCompile(`^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[0-9]+$`)
	ctHexRE      = regexp.MustCompile(`^[0-9a-f]+$`)
	ctPlaceholds = []string{"{receipt}", "{public_key}", "{key_id}", "{host}", "{broker_digest}", "{nonce}", "{request_digest}", "{job_id}"}
	ctSentenceRE = regexp.MustCompile(`[^.!?]+[.!?]`)
	ctBulletRE   = regexp.MustCompile(`^\s*[-*] `)
	ctWordsRE    = regexp.MustCompile(`\b[0-9]+\s+words\b`)
	ctToolNameRE = libToolRE
	ctEntryIDRE  = regexp.MustCompile(`^([a-z]+:[A-Za-z0-9._-]+)@([0-9]+)$`)
)

const (
	ctLedgerHeader = LedgerHeader
	ctSelfRel      = "contracts/tools/contract_tests.py"
)

// ctReport mirrors the Python Report: it prints one line per check.
type ctReport struct {
	out    io.Writer
	passed int
	failed int
}

func (r *ctReport) ok(rule, label string) {
	r.passed++
	fmt.Fprintf(r.out, "%s ok %s\n", rule, label)
}

func (r *ctReport) fail(rule, label, detail string) {
	r.failed++
	if detail != "" {
		fmt.Fprintf(r.out, "%s FAIL %s: %s\n", rule, label, detail)
		return
	}
	fmt.Fprintf(r.out, "%s FAIL %s\n", rule, label)
}

func (r *ctReport) check(rule, label string, cond bool, detail ...string) {
	if cond {
		r.ok(rule, label)
		return
	}
	d := ""
	if len(detail) > 0 {
		d = detail[0]
	}
	r.fail(rule, label, d)
}

func (r *ctReport) info(text string) { fmt.Fprintln(r.out, "info "+text) }

// ct holds one contract run.
type ct struct {
	repo      string
	contracts string
	fix       string
	R         *ctReport
}

func newCT(repo string, out io.Writer) *ct {
	return &ct{
		repo:      repo,
		contracts: filepath.Join(repo, "contracts"),
		fix:       filepath.Join(repo, "contracts", "fixtures"),
		R:         &ctReport{out: out},
	}
}

type jm = map[string]any
type jl = []any

// ctViol maps a rule id to its violation messages.
type ctViol map[string][]string

func (v ctViol) add(rule, msg string) { v[rule] = append(v[rule], msg) }

func ctSha(text string) string { return SHA256Text(text) }

func ctIsHex(x any, n int) bool {
	s, ok := x.(string)
	return ok && ctHexRE.MatchString(s) && (n == 0 || len(s) == n)
}

func ctIn(v any, list []string) bool {
	s, ok := v.(string)
	return ok && libContains(list, s)
}

func ctMap(v any) jm {
	m, _ := v.(jm)
	return m
}

func ctList(v any) jl {
	l, _ := v.(jl)
	return l
}

func ctStr(v any) string {
	s, _ := v.(string)
	return s
}

// ctNumOr returns the numeric value of v or def.
func ctNumOr(v any, def float64) float64 {
	if f, ok := Num(v); ok {
		return f
	}
	return def
}

func ctKeysAre(m jm, want ...string) bool {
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

func ctRead(path string) (string, error) { return ReadText(path) }

func (c *ct) fxPath(rel string) string {
	return filepath.Join(c.fix, filepath.FromSlash(rel))
}

func (c *ct) fxText(rel string) (string, error) { return ReadTextRaw(c.fxPath(rel)) }

func (c *ct) fxJSON(rel string) (any, error) {
	t, err := c.fxText(rel)
	if err != nil {
		return nil, err
	}
	return ParseJSON(t)
}

func (c *ct) fxJSONL(rel string) ([]any, error) {
	t, err := c.fxText(rel)
	if err != nil {
		return nil, err
	}
	var out []any
	for _, line := range strings.Split(t, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		v, err := ParseJSON(line)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// load reads a fixture of kind json, jsonl or text; it reports and returns ok=false on error.
func (c *ct) load(rule, rel, kind string) (any, bool) {
	var v any
	var err error
	switch kind {
	case "json":
		v, err = c.fxJSON(rel)
	case "jsonl":
		var l []any
		l, err = c.fxJSONL(rel)
		v = jl(l)
	default:
		v, err = c.fxText(rel)
	}
	if err != nil {
		c.R.fail(rule, rel+" loads", err.Error())
		return nil, false
	}
	c.R.ok(rule, rel+" loads")
	return v, true
}

func (c *ct) contractText(prefix string) (string, error) {
	for _, e := range sortedDir(c.contracts) {
		n := e.Name()
		if strings.HasPrefix(n, prefix+"-") && strings.HasSuffix(n, ".md") {
			return ReadText(filepath.Join(c.contracts, n))
		}
	}
	return "", fmt.Errorf("no contract %s", prefix)
}

func ctMdSection(text, title string) (string, error) {
	re := regexp.MustCompile(`(?m)^(#{2,3}) ` + regexp.QuoteMeta(title) + `\s*$`)
	m := re.FindStringSubmatchIndex(text)
	if m == nil {
		return "", fmt.Errorf("no section %s", title)
	}
	level := m[3] - m[2]
	rest := text[m[1]:]
	nxt := regexp.MustCompile(fmt.Sprintf(`(?m)^#{2,%d} `, level)).FindStringIndex(rest)
	if nxt != nil {
		return rest[:nxt[0]], nil
	}
	return rest, nil
}

func ctMdFences(text, lang string) []string {
	re := regexp.MustCompile("(?s)```" + regexp.QuoteMeta(lang) + "\n(.*?)```")
	var out []string
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}

func ctMdTable(text, headerFirst string) ([][]string, error) {
	lines := strings.Split(text, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "| "+headerFirst) {
			start = i + 2
			break
		}
	}
	if start < 0 {
		return nil, fmt.Errorf("no table %s", headerFirst)
	}
	var rows [][]string
	for i := start; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "|") {
			break
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(lines[i]), "|"), "|")
		for j := range cells {
			cells[j] = strings.TrimSpace(cells[j])
		}
		rows = append(rows, cells)
	}
	return rows, nil
}

func ctHeads(text string) []string { return genHeads(text) }

func ctSectionText(text, title string) (string, bool) { return genSectionText(text, title) }

func ctFilesDigest(files any) string {
	l := ctList(files)
	type pair struct{ path, sha string }
	var ps []pair
	for _, f := range l {
		m := ctMap(f)
		ps = append(ps, pair{ctStr(m["path"]), ctStr(m["sha256"])})
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].path < ps[j].path })
	var sb strings.Builder
	for _, p := range ps {
		sb.WriteString(p.path + "\x00" + p.sha + "\n")
	}
	return ctSha(sb.String())
}

func ctVersionTuple(s string) []int {
	var out []int
	for _, p := range strings.Split(s, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

func ctVersionCmp(a, b string) int {
	x, y := ctVersionTuple(a), ctVersionTuple(b)
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			if x[i] < y[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(x) < len(y):
		return -1
	case len(x) > len(y):
		return 1
	}
	return 0
}

func ctWhenOK(v any) bool { return genWhenOK(v) }

func ctEscalationOK(esc any) bool {
	m, ok := esc.(jm)
	if !ok || !ctKeysAre(m, "max_rounds", "requires_new_evidence") {
		return false
	}
	n, isInt := m["max_rounds"].(int64)
	req, isBool := m["requires_new_evidence"].(bool)
	return isInt && n == 1 && isBool && req
}

func ctNeutralHits(texts []string) []string {
	set := map[string]bool{}
	for _, text := range texts {
		for _, term := range ctNeutralTerms {
			if regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(term) + `\b`).MatchString(text) {
				set[term] = true
			}
		}
	}
	return sortedKeys(set)
}

func ctNeutralTexts(fm jm, soul, doctrine string) []string {
	summary := ""
	if Truthy(fm["summary"]) {
		summary = PyStr(fm["summary"])
	}
	texts := []string{soul, doctrine, summary}
	for _, key := range []string{"triggers", "can", "cannot"} {
		for _, x := range ctList(fm[key]) {
			if s, ok := x.(string); ok {
				texts = append(texts, s)
			}
		}
	}
	return texts
}

func ctCheckSkill(text, folder, kind string) ctViol {
	v := ctViol{}
	front, body := SplitFrontmatter(text)
	if strings.TrimSpace(front) == "" {
		v.add("C02-R02", "no frontmatter")
		return v
	}
	fm, err := LibParseYAML(front)
	if err != nil {
		v.add("C02-R02", "frontmatter does not parse: "+err.Error())
		return v
	}
	nameV := fm["name"]
	name, nameIsStr := nameV.(string)
	if !nameIsStr || name != folder || !libNameRE.MatchString(name) {
		v.add("C02-R01", fmt.Sprintf("name %s is not folder %s in [a-z0-9-]", PyRepr(nameV), PyRepr(folder)))
	}
	desc, descIsStr := fm["description"].(string)
	legion := jm{}
	legionOK := false
	if meta, ok := fm["metadata"].(jm); ok {
		if l, ok := meta["legion"].(jm); ok {
			legion, legionOK = l, true
		}
	}
	if !descIsStr || desc == "" {
		v.add("C02-R02", "description missing")
	}
	if !legionOK {
		v.add("C02-R02", "metadata.legion missing")
	}
	for _, key := range []string{"domain", "tier"} {
		if _, ok := legion[key]; !ok {
			v.add("C02-R02", "metadata.legion."+key+" missing")
		}
	}
	for _, key := range sortedKeys(fm) {
		if !libContains(ctTopKeys, key) {
			v.add("C02-R03", "top-level key "+key)
		}
	}
	isBool := func(x any) bool { _, ok := x.(bool); return ok }
	isString := func(x any) bool { _, ok := x.(string); return ok }
	for _, t := range []struct {
		key string
		fn  func(any) bool
	}{
		{"disable-model-invocation", isBool}, {"paths", IsStrList}, {"allowed-tools", IsStrList},
		{"argument-hint", isString}, {"context", isString}, {"agent", isString},
	} {
		if val, ok := fm[t.key]; ok && !t.fn(val) {
			v.add("C02-R03", t.key+" has the wrong type")
		}
	}
	if IsStrList(fm["allowed-tools"]) {
		for _, tool := range libStrs(fm["allowed-tools"]) {
			if strings.HasPrefix(tool, "lg-") {
				if !libContains(ctLGTools, tool) {
					v.add("C02-R03", "allowed-tools "+tool+" is not an lg tool")
				}
			} else if !ctToolNameRE.MatchString(tool) {
				v.add("C02-R03", "allowed-tools "+tool+" is not a tool name")
			}
		}
	}
	for _, key := range sortedKeys(legion) {
		if !libContains(ctLegionKeys, key) {
			v.add("C02-R04", "metadata.legion."+key)
		}
	}
	if d, ok := legion["domain"]; ok && !ctIn(d, ctDomains) {
		v.add("C02-R04", "domain "+PyRepr(d))
	}
	tierV, hasTier := legion["tier"]
	tier, _ := tierV.(string)
	if hasTier && !ctIn(tierV, ctTiers) {
		v.add("C02-R04", "tier "+PyRepr(tierV))
	}
	if t, ok := legion["triggers"]; ok && !IsStrList(t) {
		v.add("C02-R04", "triggers")
	}
	if r, ok := legion["roles"]; ok {
		bad := !IsStrList(r)
		if !bad {
			for _, x := range libStrs(r) {
				if !libContains(ctRoleIDs, x) {
					bad = true
				}
			}
		}
		if bad {
			v.add("C02-R04", "roles")
		}
	}
	aliasV, hasAlias := legion["alias_of"]
	if hasAlias && !isString(aliasV) {
		v.add("C02-R04", "alias_of")
	}
	if descIsStr {
		limit := 140
		if tier == "always" {
			limit = 200
		}
		if n := utf8.RuneCountInString(desc); n > limit {
			v.add("C02-R05", fmt.Sprintf("description %d characters, limit %d", n, limit))
		}
	}
	if size := len(body); size > BudgetLimits["skill_body"] {
		v.add("C02-R06", fmt.Sprintf("body %d bytes", size))
	}
	dmi, _ := fm["disable-model-invocation"].(bool)
	aliasOf, aliasIsStr := aliasV.(string)
	if tier == "alias" {
		if !dmi {
			v.add("C02-R07", "alias without disable-model-invocation")
		}
		want, known := ctAliases[name]
		if !nameIsStr || !known || !aliasIsStr || want != aliasOf || aliasV == nil {
			v.add("C02-R07", fmt.Sprintf("alias %s of %s is not in the alias set", PyRepr(nameV), PyRepr(aliasV)))
		} else if strings.TrimSpace(body) != "Alias of `legion:"+aliasOf+"`. Load that skill." {
			v.add("C02-R07", "alias body is not the one line")
		}
	} else if hasAlias && aliasV != nil {
		v.add("C02-R07", "alias_of on a tier that is not alias")
	}
	paths := fm["paths"]
	if tier == "paths" {
		if l, ok := paths.(jl); !ok || len(l) == 0 {
			v.add("C02-R08", "tier paths without a paths list")
		}
	}
	if IsStrList(paths) {
		for _, p := range libStrs(paths) {
			if strings.HasPrefix(p, "/") {
				v.add("C02-R08", "path "+p+" has a leading slash")
			}
		}
	}
	if tier == "user-only" && !dmi {
		v.add("C02-R09", "user-only without disable-model-invocation")
	}
	if kind == "library" {
		for _, key := range ctLibraryKey {
			if _, ok := legion[key]; !ok {
				v.add("C02-R12", "metadata.legion."+key+" missing")
			}
		}
		if ver, ok := legion["version"]; ok {
			if s, isStr := ver.(string); !isStr || !ctVersionRE.MatchString(s) {
				v.add("C02-R12", "version is not MAJOR.MINOR.PATCH")
			}
		}
		for _, key := range []string{"effects", "host_requirements"} {
			vals, ok := legion[key]
			if !ok {
				continue
			}
			good := IsStrList(vals)
			if good {
				for _, x := range libStrs(vals) {
					if !ctKebabRE.MatchString(x) {
						good = false
					}
				}
			}
			if !good {
				v.add("C02-R12", key+" is not a list of lowercase hyphenated strings")
			}
		}
		if pc, ok := legion["phone_capable"]; ok && !isBool(pc) {
			v.add("C02-R12", "phone_capable is not a boolean")
		}
		if pc, _ := legion["phone_capable"].(bool); pc {
			if libContains(libStrs(legion["effects"]), "process-exec") || Truthy(legion["host_requirements"]) {
				v.add("C02-R14", "phone_capable with process-exec or a host requirement")
			}
		}
	} else {
		for _, key := range ctLibraryKey {
			if _, ok := legion[key]; ok {
				v.add("C02-R13", "agent command carries metadata.legion."+key)
			}
		}
	}
	return v
}

func ctCardFrontmatter(fm jm, stem string) ctViol {
	v := ctViol{}
	nameV := fm["name"]
	if !ctIn(nameV, ctRoleIDs) || ctStr(nameV) != stem {
		v.add("C03-R01", fmt.Sprintf("name %s is not role id %s", PyRepr(nameV), PyRepr(stem)))
	}
	for _, key := range []string{"name", "kind", "summary", "model", "tools", "isolation", "modes", "triggers", "can", "cannot", "escalation"} {
		if _, ok := fm[key]; !ok {
			v.add("C03-R02", "missing key "+key)
		}
	}
	expectKind := "agent"
	if k, ok := ctKindOfRole[ctStr(nameV)]; ok {
		expectKind = k
	}
	if k, ok := fm["kind"]; ok && k != any(expectKind) {
		v.add("C03-R02", fmt.Sprintf("kind %s, expected %s", PyRepr(k), PyRepr(expectKind)))
	}
	if s, ok := fm["summary"]; ok {
		str, isStr := s.(string)
		if !isStr || utf8.RuneCountInString(str) > 200 {
			v.add("C03-R02", "summary is not a string of at most 200 characters")
		}
	}
	if iso, ok := fm["isolation"]; ok && !ctIn(iso, ctIsolations) {
		v.add("C03-R02", "isolation "+PyRepr(iso))
	}
	for _, key := range []string{"tools", "modes", "triggers", "can", "cannot"} {
		if val, ok := fm[key]; ok && !IsStrList(val) {
			v.add("C03-R02", key+" is not a list of strings")
		}
	}
	expectModes := []string{}
	if ctStr(nameV) == "oracle" {
		expectModes = []string{"light", "deep"}
	}
	if m, ok := fm["modes"]; ok && !genStrListIs(m, expectModes) {
		v.add("C03-R08", fmt.Sprintf("modes %s, expected %s", PyRepr(m), PyRepr(expectModes)))
	}
	if mod, ok := fm["model"]; ok && !ctIn(mod, ctModels) {
		v.add("C03-R03", fmt.Sprintf("model %s is not a capability tier", PyRepr(mod)))
	}
	if esc, ok := fm["escalation"]; ok && !ctEscalationOK(esc) {
		v.add("C03-R06", "escalation is not the fixed value")
	}
	return v
}

func ctReSplit(re *regexp.Regexp, text string) []string {
	locs := re.FindAllStringIndex(text, -1)
	var parts []string
	prev := 0
	for _, l := range locs {
		parts = append(parts, text[prev:l[0]])
		prev = l[1]
	}
	return append(parts, text[prev:])
}

var ctCardHeadRE = regexp.MustCompile(`(?m)^## .+$`)

func ctCheckCard(text, stem string) ctViol {
	front, body := SplitFrontmatter(text)
	fm, err := LibParseYAML(front)
	if err != nil {
		return ctViol{"C03-R02": {"frontmatter does not parse: " + err.Error()}}
	}
	v := ctCardFrontmatter(fm, stem)
	if size := len(body); size > BudgetLimits["role_card_body"] {
		v.add("C03-R04", fmt.Sprintf("body %d bytes", size))
	}
	heads := ctHeads(body)
	if !genSliceEq(heads, ctCardSecs) {
		v.add("C03-R04", "sections "+PyRepr(heads))
		return v
	}
	parts := ctReSplit(ctCardHeadRE, body)[1:]
	sections := map[string]string{}
	for i, name := range ctCardSecs {
		if i < len(parts) {
			sections[name] = parts[i]
		}
	}
	if n := len(ctSentenceRE.FindAllString(strings.TrimSpace(sections["Identity"]), -1)); n > 3 {
		v.add("C03-R05", fmt.Sprintf("identity has %d sentences", n))
	}
	bullets := 0
	for _, l := range strings.Split(sections["Method"], "\n") {
		if ctBulletRE.MatchString(l) {
			bullets++
		}
	}
	if bullets > 8 {
		v.add("C03-R05", fmt.Sprintf("method has %d bullets", bullets))
	}
	if !ctWordsRE.MatchString(sections["Output contract"]) {
		v.add("C03-R04", "output contract has no word cap")
	}
	return v
}

func ctCheckSkillRefs(fm jm, known map[string]string) ctViol {
	v := ctViol{}
	reqV, condV := fm["required_skills"], fm["conditional_skills"]
	if !Truthy(reqV) {
		reqV = jm{}
	}
	if !Truthy(condV) {
		condV = jm{}
	}
	req, reqOK := reqV.(jm)
	cond, condOK := condV.(jm)
	if !reqOK || !condOK {
		v.add("C03-R11", "the skill references are not maps")
		return v
	}
	for _, sid := range sortedKeys(req) {
		ver := req[sid]
		vs, isStr := ver.(string)
		if !isStr || !ctVersionRE.MatchString(vs) {
			v.add("C03-R11", fmt.Sprintf("required %s has version %s", sid, PyRepr(ver)))
		} else if known != nil {
			kv, in := known[sid]
			if !in || ctVersionCmp(vs, kv) > 0 {
				v.add("C03-R11", fmt.Sprintf("required %s %s is not in the library", sid, vs))
			}
		}
	}
	for _, sid := range sortedKeys(cond) {
		spec, isSpec := cond[sid].(jm)
		if !isSpec || !ctKeysAre(spec, "version", "when") {
			v.add("C03-R11", fmt.Sprintf("conditional %s needs version and when", sid))
			continue
		}
		vs, isStr := spec["version"].(string)
		if !isStr || !ctVersionRE.MatchString(vs) {
			v.add("C03-R11", fmt.Sprintf("conditional %s has version %s", sid, PyRepr(spec["version"])))
		} else if known != nil {
			kv, in := known[sid]
			if !in || ctVersionCmp(vs, kv) > 0 {
				v.add("C03-R11", fmt.Sprintf("conditional %s %s is not in the library", sid, vs))
			}
		}
		if !ctWhenOK(spec["when"]) {
			v.add("C03-R11", fmt.Sprintf("conditional %s has the when clause %s", sid, PyRepr(spec["when"])))
		}
		if _, both := req[sid]; both {
			v.add("C03-R11", sid+" is both required and conditional")
		}
	}
	if fm["kind"] == any("module") && (len(req) > 0 || len(cond) > 0) {
		v.add("C03-R11", "a module has no skills")
	}
	return v
}

func ctCheckAgent(fm jm, name string) ctViol {
	v := ctViol{}
	for _, key := range genSchemaRoleKeys {
		if _, ok := fm[key]; !ok {
			v.add("C03-R02", "missing key "+key)
		}
	}
	for _, key := range sortedKeys(fm) {
		if !libContains(genSchemaRoleKeys, key) {
			v.add("C03-R02", "unknown key "+key)
		}
	}
	if n, ok := fm["schema"].(int64); !ok || n != 3 {
		v.add("C03-R02", "schema is not 3")
	}
	if !libContains(ctRoleIDs, name) || fm["id"] != any("legion:"+name) {
		v.add("C03-R01", fmt.Sprintf("id %s is not legion:%s", PyRepr(fm["id"]), name))
	}
	expectKind := "agent"
	if k, ok := ctKindOfRole[name]; ok {
		expectKind = k
	}
	if fm["kind"] != any(expectKind) {
		v.add("C03-R09", fmt.Sprintf("kind %s, expected %s", PyRepr(fm["kind"]), PyRepr(expectKind)))
	}
	if rev, ok := fm["revision"].(int64); !ok || rev < 1 {
		v.add("C03-R02", "revision is not an integer of at least 1")
	}
	for _, kl := range []struct {
		key   string
		limit int
	}{{"name", 60}, {"summary", 200}} {
		val, ok := fm[kl.key].(string)
		if !ok || val == "" || utf8.RuneCountInString(val) > kl.limit {
			v.add("C03-R02", fmt.Sprintf("%s is not a string of at most %d characters", kl.key, kl.limit))
		}
	}
	if !ctIn(fm["lifecycle"], []string{"task", "persistent", "both"}) {
		v.add("C03-R02", "lifecycle "+PyRepr(fm["lifecycle"]))
	}
	expectModes := []string{}
	if name == "oracle" {
		expectModes = []string{"light", "deep"}
	}
	if !genStrListIs(fm["modes"], expectModes) {
		v.add("C03-R08", fmt.Sprintf("modes %s, expected %s", PyRepr(fm["modes"]), PyRepr(expectModes)))
	}
	if ext, ok := fm["extendable"].(bool); !ok || ext != (expectKind == "agent") {
		v.add("C03-R12", "extendable is not "+PyRepr(expectKind == "agent"))
	}
	if fm["extends"] != nil {
		v.add("C03-R12", "a catalog role extends nothing")
	}
	expectLocked := []string{}
	if expectKind == "agent" {
		expectLocked = ctLocked
	}
	if !genStrListIs(fm["locked"], expectLocked) {
		v.add("C03-R12", fmt.Sprintf("locked is %s, expected %s", PyRepr(fm["locked"]), PyRepr(expectLocked)))
	}
	if ver := fm["verification"]; !IsStrList(ver) || !genAllIn(ver, ctVerifyTokens) {
		v.add("C03-R02", "verification has a token outside the vocabulary")
	}
	mr, isMR := fm["model_requirements"].(jm)
	if !isMR || !ctKeysAre(mr, ctModelReqKeys...) {
		v.add("C03-R02", "model_requirements has the wrong keys")
	} else {
		if n, ok := mr["reasoning"].(int64); !ok || n < 0 || n > 3 {
			v.add("C03-R02", "reasoning is not 0 to 3")
		}
		if !ctIn(mr["tier"], ctModels) {
			v.add("C03-R03", fmt.Sprintf("tier %s is not a capability tier", PyRepr(mr["tier"])))
		}
		if _, ok := mr["vision"].(bool); !ok {
			v.add("C03-R02", "vision is not a boolean")
		}
		if n, ok := mr["context_tokens"].(int64); !ok || n < 1 {
			v.add("C03-R02", "context_tokens is not a positive integer")
		}
		if !ctIn(mr["tool_schema"], ctToolSchemas) {
			v.add("C03-R02", "tool_schema "+PyRepr(mr["tool_schema"]))
		}
	}
	if tools := fm["tools"]; !IsStrList(tools) || !genAllIn(tools, ctToolClasses) {
		v.add("C03-R02", "tools has a class outside the list")
	}
	if !ctIn(fm["isolation"], ctIsolations) {
		v.add("C03-R02", "isolation "+PyRepr(fm["isolation"]))
	}
	for _, key := range []string{"triggers", "can", "cannot"} {
		if val, ok := fm[key]; ok && !IsStrList(val) {
			v.add("C03-R02", key+" is not a list of strings")
		}
	}
	if esc, ok := fm["escalation"]; ok && !ctEscalationOK(esc) {
		v.add("C03-R06", "escalation is not the fixed value")
	}
	if n, ok := fm["output_words"].(int64); !ok || n < 1 {
		v.add("C03-R02", "output_words is not a positive integer")
	}
	proj, isProj := fm["projection"].(jm)
	if !isProj || !ctKeysAre(proj, "harness_agents") || !IsStrList(proj["harness_agents"]) {
		v.add("C03-R09", "projection is not {harness_agents: [...]}")
	} else if expectKind == "module" && len(ctList(proj["harness_agents"])) > 0 {
		v.add("C03-R09", "a module projects as a harness agent")
	}
	return v
}

func ctCheckSoul(text string) ctViol {
	v := ctViol{}
	heads := ctHeads(text)
	if !genSliceEq(heads, []string{"Identity", "Voice", "Boundaries"}) {
		v.add("C03-R13", "sections "+PyRepr(heads))
	}
	if size := len(text); size > BudgetLimits["soul"] {
		v.add("C03-R13", fmt.Sprintf("SOUL.md is %d bytes", size))
	}
	sec, _ := ctSectionText(text, "Identity")
	if n := len(ctSentenceRE.FindAllString(sec, -1)); n > 3 {
		v.add("C03-R05", fmt.Sprintf("identity has %d sentences", n))
	}
	return v
}

func ctCheckDoctrine(text string, words any) ctViol {
	v := ctViol{}
	heads := ctHeads(text)
	first2 := heads
	if len(first2) > 2 {
		first2 = first2[:2]
	}
	if !genSliceEq(first2, []string{"Method", "Output contract"}) {
		v.add("C03-R14", "sections start "+PyRepr(first2))
	}
	method, _ := ctSectionText(text, "Method")
	bullets := 0
	for _, l := range strings.Split(method, "\n") {
		if ctBulletRE.MatchString(l) {
			bullets++
		}
	}
	if bullets > 8 {
		v.add("C03-R05", fmt.Sprintf("method has %d bullets", bullets))
	}
	output, _ := ctSectionText(text, "Output contract")
	m := genWordsRE.FindStringSubmatch(output)
	if m == nil {
		v.add("C03-R14", "output contract has no word cap")
	} else if n, _ := strconv.Atoi(m[1]); !DeepEqual(int64(n), words) {
		v.add("C03-R14", fmt.Sprintf("word cap %s differs from output_words %s", m[1], PyStr(words)))
	}
	return v
}

func ctFlowList(items []string) string { return genFlowList(items) }

func ctRenderCard(fm jm, soul, doctrine string) string {
	name := ctStr(fm["id"])
	if i := strings.Index(name, ":"); i >= 0 {
		name = name[i+1:]
	}
	var tools []string
	for _, cls := range libStrs(fm["tools"]) {
		for _, tool := range ctToolNames[cls] {
			if !libContains(tools, tool) {
				tools = append(tools, tool)
			}
		}
	}
	tier := ctStr(ctMap(fm["model_requirements"])["tier"])
	front := []string{
		"name: " + name, "kind: " + ctStr(fm["kind"]), "summary: " + ctStr(fm["summary"]),
		"model: " + tier, "tools: " + ctFlowList(tools),
		"isolation: " + ctStr(fm["isolation"]), "modes: " + ctFlowList(libStrs(fm["modes"])),
		"triggers: " + ctFlowList(libStrs(fm["triggers"])), "can: " + ctFlowList(libStrs(fm["can"])),
		"cannot: " + ctFlowList(libStrs(fm["cannot"])),
		"escalation:", "  max_rounds: 1", "  requires_new_evidence: true",
	}
	identity, _ := ctSectionText(soul, "Identity")
	method, _ := ctSectionText(doctrine, "Method")
	output, _ := ctSectionText(doctrine, "Output contract")
	body := []string{
		"## Identity\n" + identity,
		"## Authority\nCan: " + strings.Join(libStrs(fm["can"]), "; ") + ". Cannot: " + strings.Join(libStrs(fm["cannot"]), "; ") + ".",
		"## Triggers\nAttach when: " + strings.Join(libStrs(fm["triggers"]), "; ") + ".",
		"## Method\n" + method,
		"## Output contract\n" + output,
	}
	return "---\n" + strings.Join(front, "\n") + "\n---\n" + strings.Join(body, "\n\n") + "\n"
}

func ctExtendsCycle(defs jm, start string) bool {
	var seen []string
	cur := start
	for {
		if libContains(seen, cur) {
			return true
		}
		seen = append(seen, cur)
		ref, isStr := ctMap(defs[cur])["extends"].(string)
		if !isStr {
			return false
		}
		cur = strings.SplitN(ref, "@", 2)[0]
	}
}

func ctSetOf(v any) map[string]bool {
	out := map[string]bool{}
	for _, x := range ctList(v) {
		out[PyStr(x)] = true
	}
	return out
}

func ctSubset(a, b map[string]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func ctCheckExtension(base, ext jm, baseDigest string, revisions map[string]int) ctViol {
	v := ctViol{}
	ref, isRef := ext["extends"].(string)
	var m []string
	if isRef {
		m = ctEntryIDRE.FindStringSubmatch(ref)
	}
	if m == nil {
		v.add("C03-R12", "extends is not <base id>@<revision>")
		return v
	}
	rev, _ := strconv.Atoi(m[2])
	have, listed := revisions[m[1]]
	if any(m[1]) != base["id"] || !listed || have != rev {
		v.add("C03-R12", "extends names a base or a revision the catalog does not list")
	}
	if !DeepEqual(ext["kind"], base["kind"]) {
		v.add("C03-R12", "kind differs from the base")
	}
	if d, ok := ext["doctrine"].(string); !ok || (d != "inherit" && d != baseDigest) {
		v.add("C03-R12", "the doctrine is replaced")
	}
	baseReq, extReq := ctMap(base["required_skills"]), ctMap(ext["required_skills"])
	for _, sid := range sortedKeys(baseReq) {
		ev, in := extReq[sid]
		if !in || ctVersionCmp(PyStr(ev), PyStr(baseReq[sid])) < 0 {
			v.add("C03-R12", "required skill "+sid+" removed or lowered")
		}
	}
	if !ctSubset(ctSetOf(base["verification"]), ctSetOf(ext["verification"])) {
		v.add("C03-R12", "a verification requirement is dropped")
	}
	if !ctSubset(ctSetOf(ext["tools"]), ctSetOf(base["tools"])) {
		v.add("C03-R12", "the tool ceiling is widened")
	}
	if !ctSubset(ctSetOf(base["locked"]), ctSetOf(ext["locked"])) {
		v.add("C03-R12", "a locked item is unlocked")
	}
	if !ctSubset(ctSetOf(ext["modes"]), ctSetOf(base["modes"])) {
		v.add("C03-R12", "a mode is added")
	}
	bm, em := ctMap(base["model_requirements"]), ctMap(ext["model_requirements"])
	if ctNumOr(em["reasoning"], -1) < ctNumOr(bm["reasoning"], 0) || ctNumOr(em["context_tokens"], 0) < ctNumOr(bm["context_tokens"], 0) {
		v.add("C03-R12", "model requirements are lowered")
	}
	if Truthy(bm["vision"]) && !Truthy(em["vision"]) {
		v.add("C03-R12", "vision is dropped")
	}
	rank := map[string]int{"basic": 0, "standard": 1, "advanced": 2}
	er, eok := rank[ctStr(em["tool_schema"])]
	if !eok {
		er = -1
	}
	br := rank[ctStr(bm["tool_schema"])]
	if er < br {
		v.add("C03-R12", "the tool-schema class is lowered")
	}
	return v
}

func ctCheckCatalogManifest(m any, sources map[string][]byte) ctViol {
	v := ctViol{}
	mm, ok := m.(jm)
	if !ok || !ctKeysAre(mm, "schema", "package", "compat", "entries") || !DeepEqual(mm["schema"], json1) {
		v.add("C03-R16", "manifest keys")
		return v
	}
	pkg := ctMap(mm["package"])
	if !ctKeysAre(pkg, "kind", "name", "version", "source_commit", "stand_in") || pkg["kind"] != any("agent-catalog") {
		v.add("C03-R16", "package keys")
	}
	if !ctKeysAre(ctMap(mm["compat"]), "manifest_schema", "min_host_schema") {
		v.add("C03-R16", "compat keys")
	}
	var ids []string
	for _, ev := range ctList(mm["entries"]) {
		e := ctMap(ev)
		if !ctKeysAre(e, "id", "kind", "revision", "digest", "modes", "files") {
			v.add("C03-R16", "entry keys")
			continue
		}
		id := ctStr(e["id"])
		ids = append(ids, id)
		name := ""
		if i := strings.Index(id, ":"); i >= 0 {
			name = id[i+1:]
		}
		if !strings.HasPrefix(id, "legion:") || !libContains(ctRoleIDs, name) {
			v.add("C03-R01", "entry id "+PyRepr(id))
		}
		wantKind := "agent"
		if k, ok := ctKindOfRole[name]; ok {
			wantKind = k
		}
		if e["kind"] != any(wantKind) {
			v.add("C03-R09", fmt.Sprintf("entry %s has kind %s", id, PyRepr(e["kind"])))
		}
		if !IsInt(e["revision"]) || ctNumOr(e["revision"], 0) < 1 {
			v.add("C03-R16", "entry "+id+" revision")
		}
		var roles []string
		for _, f := range ctList(e["files"]) {
			roles = append(roles, ctStr(ctMap(f)["role"]))
		}
		if !genSliceEq(roles, []string{"agent", "soul", "doctrine"}) {
			v.add("C03-R16", "entry "+id+" files are not agent, soul, doctrine")
		}
		for _, fv := range ctList(e["files"]) {
			f := ctMap(fv)
			if !ctKeysAre(f, "role", "path", "sha256", "size") || !ctIsHex(f["sha256"], 64) || !IsInt(f["size"]) {
				v.add("C03-R16", "file keys of "+id)
				continue
			}
			if data, have := sources[ctStr(f["path"])]; have {
				if SHA256Hex(data) != ctStr(f["sha256"]) || float64(len(data)) != ctNumOr(f["size"], -1) {
					v.add("C03-R16", "file "+ctStr(f["path"])+" does not match its hash")
				}
			}
		}
		if ctStr(e["digest"]) != ctFilesDigest(e["files"]) {
			v.add("C03-R16", "entry "+id+" digest does not follow the formula")
		}
	}
	if !sort.StringsAreSorted(ids) {
		v.add("C03-R16", "entries are not sorted by id")
	}
	return v
}

var json1 = any(int64(1))

func ctCheckRevisions(prev, next jm) ctViol {
	v := ctViol{}
	old := map[string]jm{}
	for _, e := range ctList(prev["entries"]) {
		em := ctMap(e)
		old[ctStr(em["id"])] = em
	}
	for _, e := range ctList(next["entries"]) {
		em := ctMap(e)
		o, found := old[ctStr(em["id"])]
		if !found {
			continue
		}
		er, or := ctNumOr(em["revision"], 0), ctNumOr(o["revision"], 0)
		if er < or {
			v.add("C03-R16", ctStr(em["id"])+" revision is lowered")
		}
		if er == or && !DeepEqual(em["digest"], o["digest"]) {
			v.add("C03-R16", ctStr(em["id"])+" changed with the same revision")
		}
	}
	return v
}

var ctLibEntryKeys = []string{
	"id", "version", "path", "digest", "domain", "tier", "description", "paths", "triggers", "roles",
	"disable_model_invocation", "effects", "host_requirements", "phone_capable", "files",
}

// ctLibraryEntry derives the manifest entry of a skill text (contract_tests.library_entry).
func ctLibraryEntry(text, folder string, files any) (jm, error) {
	front, _ := SplitFrontmatter(text)
	fm, err := LibParseYAML(front)
	if err != nil {
		return nil, err
	}
	lg := ctMap(ctMap(fm["metadata"])["legion"])
	orList := func(m map[string]any, k string) any {
		if v, ok := m[k]; ok {
			return v
		}
		return jl{}
	}
	dmi := any(false)
	if v, ok := fm["disable-model-invocation"]; ok {
		dmi = v
	}
	return jm{
		"id": fm["name"], "version": lg["version"], "path": "library/" + ctStr(lg["domain"]) + "/" + folder,
		"digest": ctFilesDigest(files), "domain": lg["domain"], "tier": lg["tier"],
		"description": fm["description"], "paths": orList(fm, "paths"), "triggers": orList(lg, "triggers"),
		"roles": orList(lg, "roles"), "disable_model_invocation": dmi,
		"effects": lg["effects"], "host_requirements": lg["host_requirements"],
		"phone_capable": lg["phone_capable"], "files": files,
	}, nil
}

func ctCheckLibraryManifest(m any) ctViol {
	v := ctViol{}
	mm, ok := m.(jm)
	if !ok || !ctKeysAre(mm, "schema", "package", "compat", "skills") || !DeepEqual(mm["schema"], json1) {
		v.add("C02-R10", "manifest keys")
		return v
	}
	pkg := ctMap(mm["package"])
	if !ctKeysAre(pkg, "kind", "name", "version", "source_commit", "visibility", "stand_in") || pkg["kind"] != any("skill-library") {
		v.add("C02-R10", "package keys")
	}
	if !ctKeysAre(ctMap(mm["compat"]), "manifest_schema", "min_host_schema") {
		v.add("C02-R10", "compat keys")
	}
	var ids []string
	for _, sv := range ctList(mm["skills"]) {
		s := ctMap(sv)
		if !ctKeysAre(s, ctLibEntryKeys...) {
			v.add("C02-R10", "skill entry keys")
			continue
		}
		id := ctStr(s["id"])
		ids = append(ids, id)
		if !ctIn(s["domain"], ctDomains) || !ctIn(s["tier"], ctTiers) {
			v.add("C02-R04", id+" domain or tier")
		}
		if ctStr(s["path"]) != "library/"+ctStr(s["domain"])+"/"+id {
			v.add("C02-R10", id+" path")
		}
		if ctStr(s["digest"]) != ctFilesDigest(s["files"]) {
			v.add("C02-R10", id+" digest does not follow the formula")
		}
		if Truthy(s["phone_capable"]) && (libContains(libStrs(s["effects"]), "process-exec") || Truthy(s["host_requirements"])) {
			v.add("C02-R14", id+" is phone capable with process-exec or a host requirement")
		}
		for _, f := range ctList(s["files"]) {
			rel := ctStr(ctMap(f)["path"])
			if libContains(ctCodeExt, pyExt(rel)) && !(strings.HasPrefix(rel, "assets/") || strings.Contains(rel, "/assets/")) {
				v.add("C02-R15", id+" holds the executable file "+rel)
			}
		}
	}
	unique := map[string]bool{}
	for _, id := range ids {
		unique[id] = true
	}
	if !sort.StringsAreSorted(ids) || len(unique) != len(ids) {
		v.add("C02-R01", "skills are not sorted and unique")
	}
	return v
}

func ctCheckRoute(r any) ctViol {
	v := ctViol{}
	m, ok := r.(jm)
	if !ok || !ctKeysAre(m, "role", "intent", "risk", "conditions", "why", "tier_used", "abstained") {
		v.add("C07-R17", "route keys")
		return v
	}
	role := m["role"]
	if role != nil && !ctIn(role, ctRouteRoles) {
		v.add("C07-R17", "role "+PyRepr(role))
	}
	abstained, _ := m["abstained"].(bool)
	if (role == nil) != abstained {
		v.add("C07-R17", "role null and abstained disagree")
	}
	if !ctIn(m["intent"], ctIntents) || !ctIn(m["risk"], ctRisks) {
		v.add("C07-R17", "intent or risk")
	}
	c, isC := m["conditions"].(jm)
	if !isC || !ctKeysAre(c, ctCondKeys...) {
		v.add("C07-R17", fmt.Sprintf("conditions are not exactly (%s)", pyTupleRepr(ctCondKeys)))
	} else {
		_, cp := c["critical_path"].(bool)
		_, fl := c["failure"].(bool)
		if !ctIn(c["domain"], ctWorkDomains) || !cp || !fl {
			v.add("C07-R17", "condition values")
		}
	}
	if why, isStr := m["why"].(string); !isStr || utf8.RuneCountInString(why) > 200 {
		v.add("C07-R17", "why")
	}
	_, abBool := m["abstained"].(bool)
	tu := ctNumOr(m["tier_used"], -1)
	if !IsInt(m["tier_used"]) || (tu != 0 && tu != 1) || !abBool {
		v.add("C07-R17", "tier_used or abstained")
	}
	return v
}

func pyTupleRepr(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		parts[i] = PyRepr(s)
	}
	out := strings.Join(parts, ", ")
	if len(items) == 1 {
		out += ","
	}
	return out
}

func ctCheckRouteRow(row any) ctViol {
	v := ctViol{}
	m, ok := row.(jm)
	if !ok || !ctKeysAre(m, "prompt", "role", "intent", "risk", "conditions") {
		v.add("C07-R11", "row keys")
		return v
	}
	probe := jm{}
	for k, val := range m {
		probe[k] = val
	}
	probe["why"] = "label"
	probe["tier_used"] = int64(0)
	probe["abstained"] = m["role"] == nil
	delete(probe, "prompt")
	res := ctCheckRoute(probe)
	for _, rule := range sortedKeys(res) {
		v.add(rule, strings.Join(res[rule], "; "))
	}
	if c, isC := m["conditions"].(jm); isC && c["critical_path"] == any(true) && !ctIn(m["risk"], []string{"L2", "L3"}) {
		v.add("C07-R11", "a critical-path prompt labelled below L2")
	}
	return v
}

func ctCheckRulesJSON(r any) ctViol {
	v := ctViol{}
	m, ok := r.(jm)
	if !ok || !DeepEqual(m["schema"], int64(2)) || !ctKeysAre(m, "schema", "roles", "domains", "intent", "explicit", "events", "depth") {
		v.add("C07-R02", "rules keys")
		return v
	}
	roles := m["roles"]
	if !IsStrList(roles) || !genAllIn(roles, ctRouteRoles) {
		v.add("C07-R02", "roles")
	}
	if !genStrListIs(m["domains"], ctWorkDomains) {
		v.add("C07-R02", "domains")
	}
	explicit := ctMap(m["explicit"])
	for _, cmd := range sortedKeys(explicit) {
		role := explicit[cmd]
		if !libContains(libStrs(roles), PyStr(role)) {
			v.add("C07-R02", fmt.Sprintf("explicit %s targets %s", cmd, PyRepr(role)))
		}
	}
	if !SetEqual(KeySet(ctMap(m["intent"])), ctStringSet(ctIntents)) {
		v.add("C07-R02", "intent tables")
	}
	if !ctKeysAre(ctMap(m["depth"]), "l0_max_files", "l0_max_changed_lines", "l2_min_packages", "l3_min_packages") {
		v.add("C07-R02", "depth keys")
	}
	return v
}

func ctStringSet(items []string) map[string]bool {
	out := map[string]bool{}
	for _, s := range items {
		out[s] = true
	}
	return out
}

// reportValidation is report_validation: expected==nil means every rule must be valid.
func (c *ct) reportValidation(label string, violations ctViol, rules []string, expected []string, hasExpected bool) {
	ns := rules[0][:3]
	if !hasExpected {
		for _, rule := range rules {
			msgs := violations[rule]
			if len(msgs) > 3 {
				msgs = msgs[:3]
			}
			_, bad := violations[rule]
			c.R.check(rule, label+" valid", !bad, strings.Join(msgs, "; "))
		}
		return
	}
	sorted := append([]string{}, expected...)
	sort.Strings(sorted)
	for _, rule := range sorted {
		_, found := violations[rule]
		c.R.check(rule, fmt.Sprintf("%s invalid for %s", label, rule), found, "violation not detected")
	}
	var extra []string
	for _, rule := range sortedKeys(violations) {
		if !libContains(expected, rule) {
			extra = append(extra, rule)
		}
	}
	c.R.check(ns+"-R10", label+" has no unexpected violations", len(extra) == 0, strings.Join(extra, ", "))
}
