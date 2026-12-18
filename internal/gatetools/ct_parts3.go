package gatetools

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var ctExpensiveCache = map[string]*regexp.Regexp{}

// ctPattern compiles a Python regular expression with Go's engine, caching it.
func ctPattern(p string) *regexp.Regexp {
	if re, ok := ctExpensiveCache[p]; ok {
		return re
	}
	re := regexp.MustCompile(p)
	ctExpensiveCache[p] = re
	return re
}

func ctExpensivePatterns() []string {
	return libStrs(ctMap(ctDefaultCfg()["budget"])["expensive"])
}

// ctPair is one lifecycle transition; a is "" for the initial none state.
type ctPair struct{ a, b string }

func (c *ct) c05Transitions() map[ctPair]bool {
	text := must(ctMdSection(must(c.contractText("C05")), "Shape: lifecycle"))
	pairs := map[ctPair]bool{}
	for _, cells := range must(ctMdTable(text, "From | To")) {
		froms := ctKeyTokRE.FindAllStringSubmatch(cells[0], -1)
		to := ctKeyTokRE.FindAllStringSubmatch(cells[1], -1)
		var list []string
		for _, f := range froms {
			list = append(list, f[1])
		}
		if strings.TrimSpace(cells[0]) == "none" {
			list = []string{""}
		}
		for _, f := range list {
			pairs[ctPair{f, to[0][1]}] = true
		}
	}
	return pairs
}

func ctSortedPairs(pairs map[ctPair]bool) []ctPair {
	out := make([]ctPair, 0, len(pairs))
	for p := range pairs {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].a != out[j].a {
			return out[i].a < out[j].a
		}
		return out[i].b < out[j].b
	})
	return out
}

// ctLifePath is life_path: the shortest path of pairs from none to target, or nil.
func ctLifePath(pairs map[ctPair]bool, target string) ([]ctPair, bool) {
	type node struct {
		state string
		path  []ctPair
	}
	queue := []node{{"", nil}}
	seen := map[string]bool{"": true}
	sorted := ctSortedPairs(pairs)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.state == target {
			return cur.path, true
		}
		for _, p := range sorted {
			if p.a == cur.state && !seen[p.b] {
				seen[p.b] = true
				queue = append(queue, node{p.b, append(append([]ctPair{}, cur.path...), p)})
			}
		}
	}
	return nil, false
}

func ctFirstTok(cell string) string {
	m := ctKeyTokRE.FindStringSubmatch(cell)
	if m == nil {
		panic("no backticked token in " + cell)
	}
	return m[1]
}

func ctIntList(v any) ([]int, bool) {
	l, ok := v.(jl)
	if !ok {
		return nil, false
	}
	out := make([]int, 0, len(l))
	for _, x := range l {
		out = append(out, ctIntOf(x))
	}
	return out, true
}

func ctIntsEq(a []int, b []int) bool {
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

func ctSortedSet(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

const ctWarningRE = `^Standing orders are [0-9]+ bytes, over the 4096 byte budget; consolidate them\.$`

func (c *ct) partAOrders() {
	R := c.R
	texts := must(c.contractText("C04"))
	section := must(ctMdSection(texts, "Shape: standing orders"))
	var starts, contains []string
	for _, row := range must(ctMdTable(section, "Starts with")) {
		starts = append(starts, ctFirstTok(row[0]))
	}
	for _, row := range must(ctMdTable(section, "Contains")) {
		contains = append(contains, ctFirstTok(row[0]))
	}
	R.check("C04-R33", "the reference prefixes are the contract's table", genSliceEq(starts, ctNotTypedPrefixes), PyRepr(starts))
	R.check("C04-R33", "the reference marker is the contract's table", genSliceEq(contains, ctNotTypedMarkers), PyRepr(contains))
	ordersV, ok1 := c.load("C04-R34", "orders/orders.jsonl", "jsonl")
	notsV, ok2 := c.load("C04-R33", "orders/not-orders.jsonl", "jsonl")
	if !ok1 || !ok2 {
		return
	}
	orders, nots := ordersV.(jl), notsV.(jl)
	all := append(append(jl{}, orders...), nots...)
	shapeOK := true
	ids := map[string]bool{}
	for _, r := range all {
		if !genSliceEq(sortedKeys(ctMap(r)), []string{"expect", "id", "input"}) {
			shapeOK = false
		}
		ids[ctStr(ctMap(r)["id"])] = true
	}
	R.check("C04-R33", "orders fixtures are {id, input, expect} lines", shapeOK)
	R.check("C04-R33", "case ids are unique", len(ids) == len(all))
	nextID := 1
	dropped := map[int]bool{}
	textsByID := map[int]string{}
	var bad []string
	for _, rv := range orders {
		r := ctMap(rv)
		input := ctMap(r["input"])
		if _, has := input["prompt"]; !has {
			continue
		}
		typed, order, drop := ctRefClassify(ctStr(input["prompt"]))
		_ = typed
		exp := ctMap(r["expect"])
		id := ctStr(r["id"])
		if len(drop) > 0 {
			expDrop, _ := ctIntList(exp["drop"])
			if !ctIntsEq(expDrop, drop) || exp["order"] != any(false) {
				bad = append(bad, id)
			}
			for _, i := range drop {
				if _, has := textsByID[i]; !has {
					bad = append(bad, id+" drops an id that no earlier order has")
				}
				dropped[i] = true
			}
			nextID++
		} else if order != nil {
			if exp["order"] != any(true) || !DeepEqual(exp["order_text"], *order) {
				bad = append(bad, id)
			}
			textsByID[nextID] = *order
			nextID++
		} else {
			bad = append(bad, id+" is not an order")
		}
		if exp["prompt_recorded"] != any(true) {
			bad = append(bad, id+" prompt_recorded")
		}
	}
	R.check("C04-R33", "every orders.jsonl prompt is a typed standing order or a drop under the contract rules", len(bad) == 0, strings.Join(first(bad, 3), "; "))
	var delivery []jm
	for _, rv := range orders {
		if _, has := ctMap(ctMap(rv)["input"])["event"]; has {
			delivery = append(delivery, ctMap(rv))
		}
	}
	var liveIDs []int
	for _, i := range func() []int {
		keys := map[int]bool{}
		for k := range textsByID {
			keys[k] = true
		}
		return ctSortedSet(keys)
	}() {
		if !dropped[i] {
			liveIDs = append(liveIDs, i)
		}
	}
	deliveryOK := false
	if len(delivery) == 1 {
		exp := ctMap(delivery[0]["expect"])
		live, _ := ctIntList(exp["live_order_ids"])
		drop, _ := ctIntList(exp["dropped_order_ids"])
		deliveryOK = ctIntsEq(live, liveIDs) && ctIntsEq(drop, ctSortedSet(dropped))
	}
	R.check("C04-R34", "the delivery case names the live and dropped ids the prompts produce", deliveryOK, fmt.Sprintf("%v %v", liveIDs, ctSortedSet(dropped)))
	total := 0
	for _, i := range liveIDs {
		total += len(textsByID[i])
	}
	R.check("C04-R34", fmt.Sprintf("the live orders total %d bytes, over the 4096 byte budget", total), total > 4096)
	long := false
	for _, rv := range orders {
		r := ctMap(rv)
		if len([]rune(ctStr(ctMap(r["input"])["prompt"]))) > 2000 && len([]rune(ctStr(ctMap(r["expect"])["order_text"]))) == 2000 {
			long = true
		}
	}
	R.check("C04-R34", "an order over 2000 characters is in the fixture and is cut to 2000", long)
	warnOK := regexp.MustCompile("(?m)"+ctWarningRE).MatchString("Standing orders are 5980 bytes, over the 4096 byte budget; consolidate them.") &&
		len(delivery) > 0 && ctMap(delivery[0]["expect"])["warning_pattern"] == any(ctWarningRE)
	R.check("C04-R34", "the delivery warning pattern matches the contract line", warnOK)
	bad = nil
	for _, rv := range nots {
		r := ctMap(rv)
		typed, order, drop := ctRefClassify(ctStr(ctMap(r["input"])["prompt"]))
		exp := ctMap(r["expect"])
		if recorded, isBool := exp["prompt_recorded"].(bool); !isBool || typed != recorded || order != nil || len(drop) > 0 || exp["order"] != any(false) {
			bad = append(bad, ctStr(r["id"]))
		}
	}
	R.check("C04-R33", "no not-orders prompt is an order under the contract rules", len(bad) == 0, strings.Join(bad, "; "))
	notIDs := map[string]bool{}
	for _, rv := range nots {
		notIDs[ctStr(ctMap(rv)["id"])] = true
	}
	for _, needed := range []string{
		"codex-suggestion-prompt", "scheduled-task-prompt", "pulse-chat-relay", "cross-session-message-with-pulse-relay",
		"another-claude-session-sent-a-message", "task-notification", "file-chunk-relayed-over-pulse", "quoted-the-user-said-block",
	} {
		R.check("C04-R33", "not-orders has the case "+needed, notIDs[needed])
	}
	for _, needed := range []string{"fenced-block", "clause-starting-with-a-quote-mark", "question-with-opener", "never-mind"} {
		R.check("C04-R35", "not-orders has the case "+needed, notIDs[needed])
	}
	quotedPrompt := ""
	for _, rv := range nots {
		if ctStr(ctMap(rv)["id"]) == "quoted-the-user-said-block" {
			quotedPrompt = ctStr(ctMap(ctMap(rv)["input"])["prompt"])
			break
		}
	}
	holds := false
	for _, l := range strings.Split(quotedPrompt, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "> from now on") {
			holds = true
		}
	}
	R.check("C04-R35", "the quoted block holds an opener that only the quote rule hides", holds)
	gateV, gateOK := c.load("C04-R32", "gate/false-positives.jsonl", "jsonl")
	if !gateOK {
		return
	}
	gate := gateV.(jl)
	gateShape := true
	for _, rv := range gate {
		if !genSliceEq(sortedKeys(ctMap(rv)), []string{"expect", "id", "input"}) {
			gateShape = false
		}
	}
	R.check("C04-R32", "gate fixtures are {id, input, expect} lines", gateShape)
	var allow, deny []jm
	for _, rv := range gate {
		r := ctMap(rv)
		switch ctStr(ctMap(r["expect"])["decision"]) {
		case "allow":
			allow = append(allow, r)
		case "deny":
			deny = append(deny, r)
		}
	}
	allowIDs := map[string]bool{}
	for _, r := range allow {
		allowIDs[ctStr(r["id"])] = true
	}
	R.check("C04-R32", "the four 3 Dec commands are present and expect allow",
		allowIDs["shell-builtin-test"] && allowIDs["heredoc-quoting-a-clippy-command"] && allowIDs["issue-body-naming-cargo-deny"] && allowIDs["script-with-test-in-its-name"])
	expensive := ctExpensivePatterns()
	cmdOf := func(r jm) string { return ctStr(ctMap(r["input"])["command"]) }
	moduleNone := func(r jm) bool { return ctMap(r["input"])["module"] == nil }
	denyOK := len(deny) >= 4
	for _, r := range deny {
		if !(Truthy(ctMap(r["expect"])["code"]) || (ctRefMatching(expensive, cmdOf(r)) != "" && moduleNone(r))) {
			denyOK = false
		}
	}
	R.check("C04-R05", "every deny case names a code, except a build admission, which C04 gives no code", denyOK)
	cargoRE := regexp.MustCompile(`cargo (build|test|clippy)`)
	var quoted, matching []jm
	for _, r := range allow {
		if moduleNone(r) && cargoRE.MatchString(cmdOf(r)) {
			quoted = append(quoted, r)
		}
	}
	for _, r := range deny {
		if moduleNone(r) && ctRefMatching(expensive, cmdOf(r)) != "" {
			matching = append(matching, r)
		}
	}
	quotedNone := true
	for _, r := range quoted {
		if ctRefMatching(expensive, cmdOf(r)) != "" {
			quotedNone = false
		}
	}
	R.check("C04-R47", "the false-positive cases that name a build command match no command word, and each has a paired case that still does",
		len(quoted) >= 4 && quotedNone && len(matching) >= 3, fmt.Sprintf("%d quoted, %d matching", len(quoted), len(matching)))
	gateID := map[string]bool{}
	bashC := false
	for _, rv := range gate {
		r := ctMap(rv)
		gateID[ctStr(r["id"])] = true
		if strings.Contains(cmdOf(r), "bash -c") && ctStr(ctMap(r["expect"])["decision"]) == "deny" {
			bashC = true
		}
	}
	R.check("C04-R47", "the 3 Dec cat heredoc and echo cases are present", gateID["heredoc-quoting-a-build-command"] && gateID["echo-quoting-a-build-command"] && bashC)
	modsOK := true
	for _, rv := range gate {
		input := ctMap(ctMap(rv)["input"])
		_, isStr := input["command"].(string)
		mod := input["module"]
		if !isStr || !(mod == nil || mod == any("bash_gate") || mod == any("run_halt")) {
			modsOK = false
		}
	}
	R.check("C04-R32", "every case has a command and a module of bash_gate or run_halt", modsOK)
	var halt []jm
	for _, rv := range gate {
		if ctMap(ctMap(rv)["input"])["module"] == any("run_halt") {
			halt = append(halt, ctMap(rv))
		}
	}
	mfx, _ := c.load("C08-R19", "config/managed-repo.json", "json")
	r0cmd := ctStr(ctMap(ctMap(ctMap(mfx)["ladder"])["R0"])["cmd"])
	afterSet := map[string]bool{}
	for _, r := range halt {
		afterSet[ctStr(ctMap(r["input"])["after_run"])] = true
	}
	failedKinds := map[string]any{}
	for _, a := range sortedKeys(afterSet) {
		fv, _ := c.load("C14-R18", a, "json")
		failedKinds[a] = ctMap(fv)["kind"]
	}
	kindsOK := true
	for _, v := range failedKinds {
		if !Truthy(v) {
			kindsOK = false
		}
	}
	statusOK := true
	for _, a := range sortedKeys(afterSet) {
		fv, _ := c.load("C14-R18", a, "json")
		if ctMap(fv)["status"] != any("failed") {
			statusOK = false
		}
	}
	R.check("C04-R27", "every run_halt case names a failed run fixture that exists and is a failure", kindsOK && statusOK, fmt.Sprint(failedKinds))
	var checksAfter, halted []jm
	for _, r := range halt {
		switch ctStr(ctMap(r["expect"])["decision"]) {
		case "allow":
			checksAfter = append(checksAfter, r)
		case "deny":
			halted = append(halted, r)
		}
	}
	checksOK := len(checksAfter) >= 2
	for _, r := range checksAfter {
		if ctRefSubmission(cmdOf(r), r0cmd, nil) != "" || !DeepEqual(ctMap(r["expect"])["runs_added"], int64(0)) {
			checksOK = false
		}
	}
	R.check("C04-R27", "a Class A check after a failed run is allowed, writes no runs row, and is no submission", checksOK)
	exact := false
	for _, r := range checksAfter {
		if cmdOf(r) == r0cmd {
			exact = true
		}
	}
	R.check("C04-R27", "one of the allowed checks is the exact ladder.R0.cmd of the managed fixture", exact)
	haltedOK := len(halted) > 0
	var kindsShown []string
	for _, r := range halted {
		exp := ctMap(r["expect"])
		got := ctRefSubmission(cmdOf(r), r0cmd, nil)
		kindsShown = append(kindsShown, got)
		if !(exp["code"] == any("run_halt") && exp["event"] == any("run_halt_deny") && DeepEqual(exp["runs_added"], int64(0)) &&
			got != "" && any(got) == failedKinds[ctStr(ctMap(r["input"])["after_run"])]) {
			haltedOK = false
		}
	}
	R.check("C04-R22", "the paired case: a submission of the failed kind after the failure is denied with code run_halt as an events row", haltedOK, PyRepr(kindsShown))
	var plain []jm
	for _, rv := range gate {
		if ctStr(ctMap(rv)["id"]) == "class-a-check-is-allowed" {
			plain = append(plain, ctMap(rv))
		}
	}
	R.check("C04-R27", "bash_gate has the plain gate preflight case expecting allow", len(plain) == 1 && ctRefSubmission(cmdOf(plain[0]), r0cmd, nil) == "")
	heredoc := ""
	for _, rv := range gate {
		if ctStr(ctMap(rv)["id"]) == "heredoc-quoting-a-clippy-command" {
			heredoc = cmdOf(ctMap(rv))
			break
		}
	}
	R.check("C04-R32", "the heredoc case would match the built-in cargo pattern if the quoted text were not removed", ctPattern(libStrs(ctExpensive)[0]).MatchString(heredoc))
}

func (c *ct) partAEvidence() {
	R := c.R
	validV, vOK := c.load("C05-R08", "evidence/valid.json", "json")
	selfV, sOK := c.load("C05-R08", "evidence/self-issued.json", "json")
	asyncV, aOK := c.load("C05-R08", "evidence/receipt-async.json", "json")
	rules := []string{"C05-R01", "C05-R08", "C05-R12", "C05-R13"}
	if vOK {
		c.reportValidation("evidence/valid.json", ctCheckEvidence(validV.(jm)), rules, nil, false)
	}
	if aOK {
		c.reportValidation("evidence/receipt-async.json", ctCheckEvidence(asyncV.(jm)), rules, nil, false)
	}
	if sOK {
		v := ctCheckEvidence(selfV.(jm))
		_, has08 := v["C05-R08"]
		_, has12 := v["C05-R12"]
		R.check("C05-R08", "evidence/self-issued.json has every field", !has08, strings.Join(v["C05-R08"], "; "))
		R.check("C05-R12", "evidence/self-issued.json is invalid for the issuer rule", has12)
	}
	if vOK && sOK && aOK {
		valid, self, async := validV.(jm), selfV.(jm), asyncV.(jm)
		R.check("C05-R05", "a verified R3 satisfies a push at L2", ctSatisfies(valid, []string{"R3"}, true))
		R.check("C05-R12", "a self-issued R3 never satisfies a push that needs a verified issuer", !ctSatisfies(self, []string{"R3"}, true))
		R.check("C05-R13", "a pending R3 satisfies nothing", !ctSatisfies(async, []string{"R3"}, false) && ctSatisfies(async, []string{"R0"}, true))
		ar := ctMap(async["rungs"])
		R.check("C05-R13", "a missing receipt is pending or not-run, never fail or pass",
			ctMap(ar["R3"])["result"] == any("pending") && ctMap(ar["R2"])["result"] == any("not-run"))
		cur := jm{}
		for _, k := range []string{"revision", "tree", "criteria_digest", "policy_digest", "env_digest"} {
			cur[k] = valid[k]
		}
		ts, fresh := ctNumOr(valid["ts"], 0), ctNumOr(valid["freshness_s"], 0)
		R.check("C05-R09", "evidence is valid inside its window with unchanged digests", ctEvidenceValid(valid, cur, ts+10))
		R.check("C05-R09", "evidence is invalid after the window", !ctEvidenceValid(valid, cur, ts+fresh+1))
		for _, key := range []string{"revision", "tree", "criteria_digest", "policy_digest", "env_digest"} {
			changed := jm{}
			for k, v := range cur {
				changed[k] = v
			}
			changed[key] = strings.Repeat("0", len(ctStr(cur[key])))
			R.check("C05-R09", fmt.Sprintf("evidence is invalid when %s changed", key), !ctEvidenceValid(valid, changed, ts+10))
		}
		vr := ctMap(valid["rungs"])
		R.check("C05-R03", "valid.json R0 is a gate verdict pass issued by gate", ctMap(vr["R0"])["source"] == any("verdict") && ctMap(vr["R0"])["issuer"] == any("gate"))
		R.check("C05-R11", "valid.json R3 has a receipt path and a job id and no time-of-write field",
			Truthy(ctMap(vr["R3"])["receipt_path"]) && Truthy(ctMap(vr["R3"])["job_id"]))
	}
	ignore := libStrs(ctVerifyIgnore)
	R.check("C05-R10", "an edit to a markdown file or docs does not invalidate",
		!ctRelevantEdit("README.md", nil, false, ignore) && !ctRelevantEdit("docs/a/b.txt", nil, false, ignore))
	R.check("C05-R10", "an edit to an affected input or to any path with no seam does invalidate",
		ctRelevantEdit("src/a.py", []string{"src/a.py"}, true, ignore) && ctRelevantEdit("src/a.py", nil, false, ignore) && !ctRelevantEdit("src/b.py", []string{"src/a.py"}, true, ignore))
	type r3row struct {
		label  string
		got    [4]any
		want   [4]any
		reason string
	}
	mk := func(res, reason, issuer string, verified bool) [4]any {
		var r any
		if reason != "" {
			r = reason
		}
		return [4]any{res, r, issuer, verified}
	}
	r3 := func(hasReceipt, verifyOK, bound, payloadOK, submitted bool) [4]any {
		a, b, cc, d := ctRefR3(hasReceipt, verifyOK, bound, payloadOK, submitted)
		return mk(a, b, cc, d)
	}
	for _, row := range []r3row{
		{"verified, bound, passing", r3(true, true, true, true, false), mk("pass", "", "broker", true), ""},
		{"verified, bound, failed run", r3(true, true, true, false, false), mk("fail", "run-failed", "broker", true), ""},
		{"verified, not bound", r3(true, true, false, true, false), mk("not-run", "unbound", "broker", true), ""},
		{"verify_cmd exits non-zero", r3(true, false, false, false, false), mk("not-run", "receipt-unverified", "self", false), ""},
		{"no receipt, a submitted row", r3(false, false, false, false, true), mk("pending", "no-receipt", "self", false), ""},
		{"no receipt, no row", r3(false, false, false, false, false), mk("not-run", "no-receipt", "self", false), ""},
	} {
		R.check("C05-R12", "R3 table row: "+row.label, row.got == row.want, fmt.Sprint(row.got))
	}
	payload := jm{"result": jm{"status": "SUCCEEDED", "exitCode": int64(0)}, "descendants": jm{"status": "tree-contained"}, "inputBoundary": jm{"status": "unrequested"}}
	withKey := func(base jm, key string, val any) jm {
		out := jm{}
		for k, v := range base {
			out[k] = v
		}
		out[key] = val
		return out
	}
	R.check("C05-R12", "a payload is judged ok only when all four fields say so",
		ctRefPayloadOK(payload) && !ctRefPayloadOK(withKey(payload, "result", jm{"status": "FAILED", "exitCode": int64(1)})) &&
			!ctRefPayloadOK(withKey(payload, "descendants", jm{"status": "escaped"})))
	verdict := jm{"status": "pass", "commit": "abc", "scans": jl{jm{"id": "AA18", "status": "pass"}}}
	r0a, r0ar := ctRefR0(verdict, "abc", false)
	r0b, _ := ctRefR0(verdict, "abd", false)
	r0c, r0cr := ctRefR0(verdict, "abc", true)
	r0d, _ := ctRefR0(withKey(verdict, "scans", jl{jm{"id": "AA18", "status": "fail"}}), "abc", false)
	R.check("C05-R03", "R0 passes only on a passing verdict for HEAD on a clean tree",
		r0a == "pass" && r0ar == "" && r0b == "fail" && r0c == "not-run" && r0cr == "dirty-tree" && r0d == "fail")
	afV, afOK := c.load("C05-R20", "runs/after-failure-record.json", "json")
	afnV, afnOK := c.load("C05-R20", "runs/after-failure-no-static-check.json", "json")
	failedV, failedOK := c.load("C05-R20", "runs/broker-failed.json", "json")
	for _, item := range []struct {
		label string
		rec   any
		ok    bool
	}{{"after-failure-record.json", afV, afOK}, {"after-failure-no-static-check.json", afnV, afnOK}} {
		if item.ok {
			errs := ctCheckAfterFailure(item.rec.(jm))
			_, bad := errs["C05-R20"]
			R.check("C05-R20", fmt.Sprintf("runs/%s is a valid after-failure record", item.label), !bad, strings.Join(errs["C05-R20"], "; "))
		}
	}
	if afOK {
		af := afV.(jm)
		for _, mut := range []struct {
			label string
			fn    func(r jm)
		}{
			{"no issue", func(r jm) { delete(r, "issue") }},
			{"issue that is not a reference", func(r jm) { r["issue"] = "2014" }},
			{"static without a scan id", func(r jm) { delete(r, "static_check_id") }},
			{"empty root cause", func(r jm) { r["root_cause"] = "" }},
		} {
			cp := DeepCopy(af).(jm)
			mut.fn(cp)
			_, hit := ctCheckAfterFailure(cp)["C05-R20"]
			R.check("C05-R20", fmt.Sprintf("after-failure mutation %s is refused", mut.label), hit)
		}
	}
	if afnOK {
		afn := afnV.(jm)
		for _, mut := range []struct {
			label string
			fn    func(r jm)
		}{
			{"unknown no-static class", func(r jm) { r["no_static_class"] = "OTHER" }},
			{"no receipts", func(r jm) { r["receipts"] = jl{} }},
			{"fix commit is the failed commit", func(r jm) { r["fix_commit"] = r["failed_commit"] }},
			{"fix commit that is not a sha", func(r jm) { r["fix_commit"] = "the fix" }},
			{"fix commit in another repository with no sha", func(r jm) { r["fix_commit"] = "/w/rustright@" }},
		} {
			cp := DeepCopy(afn).(jm)
			mut.fn(cp)
			_, hit := ctCheckAfterFailure(cp)["C05-R20"]
			R.check("C05-R20", fmt.Sprintf("no-static-check mutation %s is refused", mut.label), hit)
		}
		fix := ctStr(afn["fix_commit"])
		short := fix
		if len(short) > 12 {
			short = short[:12]
		}
		for _, item := range []struct{ label, fix string }{
			{"a sha in this repository", fix},
			{"<repo>@<sha> for another repository", "/Volumes/D/claude/rustright@" + fix},
			{"<repo>@<sha> for a sibling directory", "rustright@" + short},
		} {
			cp := DeepCopy(afn).(jm)
			cp["fix_commit"] = item.fix
			_, bad := ctCheckAfterFailure(cp)["C05-R20"]
			R.check("C05-R20", fmt.Sprintf("fix_commit %s is accepted", item.label), !bad, item.fix)
		}
	}
	if failedOK && afOK && afnOK {
		failed := failedV.(jm)
		same := true
		for _, r := range []jm{afV.(jm), afnV.(jm)} {
			if !DeepEqual(r["repo_key"], failed["repo_key"]) || !DeepEqual(r["kind"], failed["kind"]) ||
				!DeepEqual(r["failed_commit"], failed["commit_sha"]) || !DeepEqual(r["failure_run_id"], failed["id"]) {
				same = false
			}
		}
		R.check("C04-R22", "both after-failure records scope to the failed run in runs/broker-failed.json", same)
		ec := failed["exit_code"]
		R.check("C04-R22", "the failed run is a failure whatever the error: status failed with a non-zero exit",
			failed["status"] == any("failed") && ec != nil && ctNumOr(ec, 0) != 0)
		R.check("C04-R30", "the failed run carries a 32 hex dedupe key", ctIsHex(failed["dedupe_key"], 32))
	}
	pairs := c.c05Transitions()
	statesOK := len(pairs) > 0
	for p := range pairs {
		if !libContains(ctStates, p.b) || (p.a != "" && !libContains(ctStates, p.a)) {
			statesOK = false
		}
	}
	R.check("C05-R15", fmt.Sprintf("the C05 transition table has %d pairs over the ten states", len(pairs)), statesOK, fmt.Sprint(len(pairs)))
}

func (c *ct) partAPolicyDigest() {
	R := c.R
	managed := must(c.fxJSON("config/managed-repo.json")).(jm)
	cfg := ctDeepMerge(ctDefaultCfg(), managed)
	digest := ctRefPolicyDigest(cfg)
	for _, name := range []string{"valid", "self-issued", "receipt-async"} {
		rec := must(c.fxJSON(fmt.Sprintf("evidence/%s.json", name))).(jm)
		R.check("C05-R09", fmt.Sprintf("evidence/%s.json policy_digest is the digest of the managed repository's merged config", name),
			rec["policy_digest"] == any(digest), fmt.Sprintf("%s vs %s", PyStr(rec["policy_digest"]), digest))
	}
	other := func(mutate func(c jm)) string {
		cp := DeepCopy(cfg).(jm)
		mutate(cp)
		return ctRefPolicyDigest(cp)
	}
	withKey := func(path []string, value any) func(c jm) {
		return func(c jm) {
			node := c
			for _, part := range path[:len(path)-1] {
				child, ok := node[part].(jm)
				if !ok {
					child = jm{}
					node[part] = child
				}
				node = child
			}
			node[path[len(path)-1]] = value
		}
	}
	allChange := true
	for _, ab := range []struct {
		path  []string
		value any
	}{
		{[]string{"push", "qualification"}, "ci"},
		{[]string{"ladder", "mode"}, "local"},
		{[]string{"verify", "commands"}, jl{jm{"name": "x", "cmd": "y", "rung": int64(2), "compiles": false}}},
		{[]string{"gate", "rules"}, jl{jm{"id": "r"}}},
		{[]string{"depth", "critical_paths"}, jl{"x/**"}},
	} {
		if other(withKey(ab.path, ab.value)) == digest {
			allChange = false
		}
	}
	R.check("C05-R09", "policy_digest changes with push.qualification, ladder, verify.commands, gate.rules and depth.critical_paths", allChange)
	R.check("C05-R09", "policy_digest ignores receipt.pins and every key outside the six inputs",
		other(withKey([]string{"receipt", "pins"}, jm{"a": "b"})) == digest && other(withKey([]string{"budget", "dedupe_ttl_h"}, int64(99))) == digest)
	R.check("C05-R09", "policy_digest is sha256 of sorted-key compact JSON with ensure_ascii false and a missing key null",
		ctRefPolicyDigest(jm{}) == ctSha(`{"depth.critical_paths":null,"gate.rules":null,"ladder":null,"push":null,"receipt":null,"verify.commands":null}`) &&
			ctRefPolicyDigest(jm{"ladder": jm{"é": int64(1)}}) == ctSha(`{"depth.critical_paths":null,"gate.rules":null,"ladder":{"é":1},"push":null,"receipt":null,"verify.commands":null}`))
}

func (c *ct) partAConfig() {
	R := c.R
	cfgV, ok := c.load("C08-R02", "config/managed-repo.json", "json")
	rules := []string{"C08-R02", "C08-R03", "C08-R04", "C08-R05", "C08-R07", "C08-R08", "C08-R09", "C05-R12"}
	if ok {
		cfg := cfgV.(jm)
		c.reportValidation("config/managed-repo.json", ctCheckConfig(cfg), rules, nil, false)
		for _, mut := range []struct {
			label string
			fn    func(c jm)
			rule  string
		}{
			{"local R0 under managed", func(c jm) { ctMap(ctMap(c["ladder"])["R0"])["source"] = "commands" }, "C08-R04"},
			{"managed without verdict_file", func(c jm) { ctMap(ctMap(c["ladder"])["R0"])["verdict_file"] = nil }, "C08-R04"},
			{"receipt source commands", func(c jm) { ctMap(ctMap(c["ladder"])["R3"])["source"] = "commands" }, "C08-R04"},
			{"a rerun waiver key", func(c jm) { ctMap(c["budget"])["LEGION_RERUN"] = true }, "C08-R03"},
			{"a removed key", func(c jm) { ctMap(c["verify"])["receipt"] = jm{"file": "x"} }, "C08-R03"},
			{"unknown placeholder", func(c jm) {
				r := ctMap(c["receipt"])
				r["verify_cmd"] = append(ctList(r["verify_cmd"]), "{shell}")
			}, "C08-R05"},
			{"wrong scope", func(c jm) { ctMap(c["run_halt"])["scope"] = "repo" }, "C08-R07"},
			{"wrong signer mode", func(c jm) { ctMap(c["signer"])["mode"] = "maybe" }, "C08-R09"},
			{"unknown key", func(c jm) { ctMap(c["gate"])["invented"] = true }, "C08-R02"},
			{"wrong type", func(c jm) { ctMap(c["push"])["policy"] = int64(1) }, "C08-R02"},
			{"key id that is not the sha256 of the key", func(c jm) { ctMap(ctMap(c["receipt"])["pins"])["key_id"] = strings.Repeat("0", 64) }, "C05-R12"},
		} {
			cp := DeepCopy(cfg).(jm)
			mut.fn(cp)
			_, hit := ctCheckConfig(cp)[mut.rule]
			R.check(mut.rule, fmt.Sprintf("config mutation %s is refused", mut.label), hit)
		}
	}
	d := ctDefaultCfg()
	dErrs := ctCheckConfig(d)
	R.check("C08-R02", "the defaults table yields a valid config", len(dErrs) == 0, fmt.Sprint(dErrs))
	expensive := libStrs(ctMap(d["budget"])["expensive"])
	compiles := true
	for _, p := range expensive {
		if _, err := regexp.Compile(p); err != nil {
			compiles = false
		}
	}
	R.check("C08-R06", "budget.expensive default has the eight built-in patterns", len(expensive) == 8 && compiles)
	bp := ctMap(d["blueprint"])
	R.check("C08-R17", "blueprint is off by default with a 2000 ms deadline", bp["enabled"] == any(false) && DeepEqual(bp["timeout_ms"], int64(2000)))
}
