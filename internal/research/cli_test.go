package research

import (
	"path/filepath"
	"strings"
	"testing"
)

func dig(v any, path ...string) any {
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

func routeFile(t *testing.T, dir string, mutate func(r map[string]any)) string {
	t.Helper()
	r := defaultRoute(Options{Query: "q"})
	if mutate != nil {
		mutate(r)
	}
	return writeJSON(t, dir, "route.json", r)
}

func threeRecords(t *testing.T, dir string) []string {
	t.Helper()
	return []string{
		recordFile(t, dir, "a", "https://www.nhs.uk/conditions/hypertension/", textNHS, nil),
		recordFile(t, dir, "b", "https://pmc.ncbi.nlm.nih.gov/articles/PMC1111111/", textPMC, map[string]any{"metadata": map[string]any{"pmid": "11111112"}}),
		recordFile(t, dir, "c", "https://europepmc.org/article/MED/22222222", textEPMC, nil),
	}
}

// Issue 243: repeated --source-record, --domain and --sensitivity, three https domains, a run id.
func TestRepeatedSourceRecordAccumulatesAndFlagsApply(t *testing.T) {
	p := threeRecords(t, t.TempDir())
	code, v := runCLI(t, "--query", "q", "--domain", "medical", "--sensitivity", "private",
		"--source-record", p[0], "--source-record", p[1], "--source-record", p[2])
	if code != 0 || v["status"] != "ok" {
		t.Fatalf("expected ok, got exit %d: %v", code, v)
	}
	if v["availableSourceRecords"] != float64(3) || v["independentProviders"] != float64(3) {
		t.Fatalf("records and origins not counted: %v", v)
	}
	if dig(v, "route", "domain") != "medical" || dig(v, "route", "sensitivity") != "private" || dig(v, "route", "subject", "patient", "kind") != "anonymous" {
		t.Fatalf("flags did not reach the route: %v", v["route"])
	}
	if dig(v, "route", "subject", "patient", "history_available") != false || dig(v, "route", "subject", "issue") != "q" {
		t.Fatalf("medical subject not synthesised: %v", dig(v, "route", "subject"))
	}
	if id, _ := v["runId"].(string); !strings.HasPrefix(id, "run-") {
		t.Fatalf("missing run id: %v", v["runId"])
	}
	if v["kind"] != "legion-research" {
		t.Fatalf("kind = %v", v["kind"])
	}
	if digest, _ := dig(v, "receipt", "route_digest").(string); !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("the receipt must bind the route digest: %v", v["receipt"])
	}
}

func TestRouteQueryMustEqualTheQuery(t *testing.T) {
	path := routeFile(t, t.TempDir(), nil)
	if code, _ := runCLI(t, "--query", "a different question", "--route-json", path); code != 4 {
		t.Fatalf("a route bound to another query must exit 4, got %d", code)
	}
}

func TestNestedRouteExtensionsAreKeptAndBoundToTheDigest(t *testing.T) {
	dir := t.TempDir()
	run := func(threshold float64) (any, any) {
		path := routeFile(t, dir, func(r map[string]any) {
			r["domain"] = "medical"
			r["subject"] = map[string]any{"query": "q", "issue": "q",
				"subject_extension": map[string]any{"enabled": true, "items": []any{nil, 7, "nested"}},
				"patient":           map[string]any{"kind": "anonymous", "patient_extension": map[string]any{"enabled": false, "threshold": threshold}}}
		})
		code, v := runCLI(t, "--query", "q", "--route-json", path)
		if code != 2 || v["status"] != "unproven" {
			t.Fatalf("exit %d %v", code, v)
		}
		return dig(v, "route", "subject"), dig(v, "receipt", "route_digest")
	}
	subject, first := run(1.25)
	want := `{"issue":"q","patient":{"kind":"anonymous","patient_extension":{"enabled":false,"threshold":1.25}},"query":"q","subject_extension":{"enabled":true,"items":[null,7,"nested"]}}`
	if got := string(mustJSON(subject)); got != want {
		t.Errorf("subject = %s", got)
	}
	if _, again := run(1.25); again != first {
		t.Errorf("the same route must keep its digest: %v %v", first, again)
	}
	if _, changed := run(1.5); changed == first {
		t.Error("a change inside a nested extension must change the digest")
	}
}

func TestCommaListEqualsRepeatedFlag(t *testing.T) {
	p := threeRecords(t, t.TempDir())
	code, v := runCLI(t, "--query", "q", "--source-record", strings.Join(p, ","))
	if code != 0 || v["availableSourceRecords"] != float64(3) {
		t.Fatalf("comma list lost records: exit %d %v", code, v)
	}
}

func TestConvenienceFlagsConflictWithRouteJSON(t *testing.T) {
	dir := t.TempDir()
	path := routeFile(t, dir, nil)
	for _, args := range [][]string{{"--domain", "medical"}, {"--sensitivity", "private"}, {"--provider", "browser"}} {
		code, _ := runCLI(t, append([]string{"--query", "q", "--route-json", path}, args...)...)
		if code != 4 {
			t.Errorf("%v conflicting with the route file must exit 4, got %d", args, code)
		}
	}
	code, v := runCLI(t, "--query", "q", "--route-json", path, "--domain", "general", "--sensitivity", "public")
	if code != 2 || v["status"] != "unproven" {
		t.Errorf("agreeing flags must be accepted: exit %d %v", code, v)
	}
}

func TestInvalidRouteV2IsRefused(t *testing.T) {
	set := func(k string, v any) func(map[string]any) { return func(r map[string]any) { r[k] = v } }
	cases := map[string]func(map[string]any){
		"version":          set("route_version", float64(3)),
		"unknown key":      set("extra", true),
		"domain enum":      set("domain", "nope"),
		"empty methods":    set("methods", []any{}),
		"repeat methods":   set("methods", []any{"web", "web"}),
		"assurance enum":   set("assurance", "max"),
		"effect enum":      set("allowed_effects", []any{"teleport"}),
		"empty decision":   set("decision", ""),
		"browser no fetch": set("provider", "browser"),
		"medical no patient": func(r map[string]any) {
			r["domain"] = "medical"
		},
		"legal country": func(r map[string]any) {
			r["domain"] = "legal"
			r["subject"] = map[string]any{"query": "q", "country": "india", "area": "consumer", "issue": "x"}
		},
		"legal no issue": func(r map[string]any) {
			r["domain"] = "legal"
			r["subject"] = map[string]any{"query": "q", "country": "IN", "area": "consumer"}
		},
		"anonymous history": func(r map[string]any) {
			r["domain"] = "medical"
			r["subject"] = map[string]any{"query": "q", "issue": "q", "patient": map[string]any{"kind": "anonymous"}}
			r["allowed_effects"] = []any{"load-medical-history"}
		},
	}
	for name, mutate := range cases {
		path := routeFile(t, t.TempDir(), mutate)
		if code, _ := runCLI(t, "--query", "q", "--route-json", path); code != 4 {
			t.Errorf("%s: expected exit 4, got %d", name, code)
		}
	}
	if code, _ := runCLI(t, "--query", "q", "--domain", "legal"); code != 4 {
		t.Errorf("legal without route JSON must exit 4, got %d", code)
	}
	ok := map[string]func(map[string]any){
		"browser with fetch": func(r map[string]any) {
			r["provider"] = "browser"
			r["allowed_effects"] = []any{"fetch", "extract"}
		},
		"domain default": func(r map[string]any) {
			r["provider"], r["operation"] = "domain-default", "advise"
			r["methods"] = []any{"web", "authority"}
		},
		"legal complete": func(r map[string]any) {
			r["domain"] = "legal"
			r["subject"] = map[string]any{"query": "q", "country": "IN", "area": "consumer", "issue": "refund"}
		},
	}
	for name, mutate := range ok {
		path := routeFile(t, t.TempDir(), mutate)
		if code, v := runCLI(t, "--query", "q", "--route-json", path); code != 2 || v["status"] != "unproven" {
			t.Errorf("%s: a valid route must run and report unproven without records, got %d %v", name, code, v["status"])
		}
	}
}

func TestUnimplementedRoutesAreUnavailableNotUsageErrors(t *testing.T) {
	addEffect := func(name string) func(map[string]any) {
		return func(r map[string]any) { r["allowed_effects"] = append(r["allowed_effects"].([]any), name) }
	}
	personal := func(kind string) func(map[string]any) {
		return func(r map[string]any) {
			r["domain"] = "medical"
			r["sensitivity"] = "private"
			r["subject"] = map[string]any{"query": "q", "issue": "q", "patient": map[string]any{"kind": kind}}
		}
	}
	cases := map[string]func(map[string]any){
		"notebooklm":      func(r map[string]any) { r["provider"] = "notebooklm" },
		"manage-corpus":   func(r map[string]any) { r["operation"] = "manage-corpus" },
		"generate":        func(r map[string]any) { r["operation"] = "generate-artifact" },
		"upload":          addEffect("upload-notebooklm"),
		"create-artifact": addEffect("create-artifact"),
		"patch draft":     addEffect("patch-sourced-draft"),
		"spawn worker":    addEffect("spawn-worker"),
		"self":            personal("self"),
		"other":           personal("other-identified"),
	}
	for name, mutate := range cases {
		path := routeFile(t, t.TempDir(), mutate)
		code, v := runCLI(t, "--query", "q", "--route-json", path)
		if code != 2 || v["status"] != "unavailable" || v["verdict"] != "UNAVAILABLE" {
			t.Errorf("%s: want exit 2 and UNAVAILABLE, got %d %v", name, code, v["status"])
			continue
		}
		if v["domain"] == nil || v["sensitivity"] == nil || v["route"] == nil || v["runId"] == nil {
			t.Errorf("%s: unavailable result must keep domain, sensitivity, route and run id: %v", name, v)
		}
	}
	code, v := runCLI(t, "--query", "q", "--provider", "notebooklm")
	if code != 2 || v["status"] != "unavailable" {
		t.Errorf("--provider notebooklm: got %d %v", code, v["status"])
	}
}

func TestBadRecordsAreIsolatedAndCapStatus(t *testing.T) {
	dir := t.TempDir()
	p := threeRecords(t, dir)
	bad := writeTemp(t, dir, "bad.json", "not-json")
	missing := filepath.Join(dir, "missing.json")

	code, v := runCLI(t, "--query", "q", "--min-independent-providers", "1", "--source-record", p[0], "--source-record", bad, "--source-record", missing)
	failures, _ := v["failures"].([]any)
	if code != 2 || v["status"] != "partial" || len(failures) != 2 || len(v["evidence"].([]any)) != 1 {
		t.Fatalf("one good record with two bad ones must be partial: exit %d %v", code, v)
	}
	code, v = runCLI(t, "--query", "q", "--source-record", p[0], "--source-record", bad)
	if code != 2 || v["status"] != "unproven" || len(v["evidence"].([]any)) != 1 || v["independentProviders"] != float64(1) {
		t.Fatalf("too few origins after a rejection must be unproven: exit %d %v", code, v)
	}
	code, v = runCLI(t, "--query", "q", "--source-record", p[0], "--source-record", p[1])
	if code != 0 || v["status"] != "ok" {
		t.Fatalf("positive control: two good records on two domains must be ok: exit %d %v", code, v)
	}
}

func TestRecordRejections(t *testing.T) {
	cases := []struct {
		name, text, want string
		extra            map[string]any
	}{
		{"unknown key", textNHS, "unknown key colour", map[string]any{"colour": "red"}},
		{"lead provider", textNHS, "lead-only", map[string]any{"provider": "notebooklm"}},
		{"lead status", textNHS, "lead-only", map[string]any{"metadata": map[string]any{"evidence_status": "search-hit"}}},
		{"forbidden page", "403 Forbidden", "fetch error", nil},
		{"challenge page", "Just a moment... Checking your browser before accessing the site.", "fetch error", nil},
		{"scheme", textNHS, "not allowed", map[string]any{"uri": "ftp://files.example.org/a"}},
		{"no host", textNHS, "no host", map[string]any{"uri": "https:///path"}},
		{"retrieved_at", textNHS, "retrieved_at", map[string]any{"retrieved_at": "yesterday"}},
		{"digest", textNHS, "content_digest", map[string]any{"content_digest": "sha256:" + strings.Repeat("0", 64)}},
		{"byte_length", textNHS, "byte_length", map[string]any{"byte_length": 3}},
		{"authority", textNHS, "authority", map[string]any{"metadata": map[string]any{"authority": "blog"}}},
		{"blank text", "   ", "text is required", nil},
	}
	for _, c := range cases {
		path := recordFile(t, t.TempDir(), "r", "https://www.example.org/a", c.text, c.extra)
		code, v := runCLI(t, "--query", "q", "--source-record", path)
		failures, _ := v["failures"].([]any)
		reason, _ := dig(failuresFirst(failures), "reason").(string)
		if code != 2 || len(failures) != 1 || !strings.Contains(reason, c.want) {
			t.Errorf("%s: want a failure containing %q, got exit %d %v", c.name, c.want, code, failures)
		}
	}
	path := recordFile(t, t.TempDir(), "r", "https://www.example.org/a", textNHS, nil)
	_, v := runCLI(t, "--query", "q", "--source-record", path)
	if failures, _ := v["failures"].([]any); len(failures) != 0 || v["availableSourceRecords"] != float64(1) {
		t.Errorf("positive control: a sound record must be accepted: %v", v)
	}
}

func failuresFirst(f []any) any {
	if len(f) == 0 {
		return nil
	}
	return f[0]
}

func TestDigestIsComputedOnlyWhenBothAreOmitted(t *testing.T) {
	dir := t.TempDir()
	plain := recordFile(t, dir, "p", "https://www.example.org/p", textNHS, nil)
	_, v := runCLI(t, "--query", "q", "--min-independent-providers", "1", "--source-record", plain)
	if v["digestComputedByRoute"] != true || len(v["digestComputedSourceIds"].([]any)) != 1 {
		t.Fatalf("omitted digest and length must be computed and flagged: %v", v)
	}
	full := recordFile(t, dir, "f", "https://www.example.org/f", textNHS, map[string]any{"content_digest": "sha256:" + digest([]byte(textNHS)), "byte_length": len(textNHS)})
	_, v = runCLI(t, "--query", "q", "--min-independent-providers", "1", "--source-record", full)
	if v["digestComputedByRoute"] != false || v["status"] != "ok" {
		t.Fatalf("a correct digest and length must be accepted and not flagged: %v", v)
	}
}

func TestAnAuthoritySettlesOnlyTheClaimItIsBoundTo(t *testing.T) {
	dir := t.TempDir()
	const law = "So far as it is possible to do so, primary legislation must be read and given effect in a way which is compatible with the Convention rights."
	page := func(id, uri, text, authority string, controls map[string]any) string {
		meta := map[string]any{"authority": authority}
		if controls != nil {
			meta["controls"] = controls
		}
		return recordFile(t, dir, id, uri, text, map[string]any{"metadata": meta})
	}
	const act = "https://www.legislation.gov.uk/ukpga/1998/42/section/3"
	statute := page("s", act, law, "statute", map[string]any{"claim_type": "legal", "text": "primary legislation must be read and given effect"})
	code, v := runCLI(t, "--query", "q", "--source-record", statute)
	if code != 0 || v["status"] != "ok" || v["requiredIndependentProviders"] != float64(1) || v["requiredBasis"] != "single-authority" {
		t.Fatalf("one statute is enough for what it says: exit %d %v", code, v)
	}
	claim, ev := v["claims"].([]any)[0], v["evidence"].([]any)[0]
	if dig(claim, "claim_type") != "legal" || dig(claim, "text") != "primary legislation must be read and given effect" || dig(ev, "source_role") != "primary" || dig(ev, "authority_verified") != false {
		t.Fatalf("the claim must be the bound one and the label must stay unverified: %v %v", claim, ev)
	}
	code, v = runCLI(t, "--query", "q", "--min-independent-providers", "2", "--source-record", statute)
	if code != 2 || v["status"] != "unproven" {
		t.Fatalf("an explicit requirement overrides the authority default: exit %d %v", code, v["status"])
	}
	bare := page("bare", act, law, "statute", nil)
	code, v = runCLI(t, "--query", "q", "--source-record", bare)
	if code != 2 || v["requiredIndependentProviders"] != float64(2) || dig(v["evidence"].([]any)[0], "source_role") != "unclassified" {
		t.Fatalf("a label without a claim keeps the ordinary floor: exit %d %v", code, v)
	}
	local := recordFile(t, dir, "local", "https://www.legislation.gov.uk/notes", textNHS, nil)
	if code, v = runCLI(t, "--query", "q", "--source-record", statute, "--source-record", local); code != 2 || v["requiredIndependentProviders"] != float64(2) {
		t.Fatalf("a bound statute must not lower the floor for a record beside it: exit %d %v", code, v)
	}
	const price = "The plan costs 20 dollars a month. Customers who switch lose 5 kg in a year."
	for name, bad := range map[string]string{
		"causal claim":     page("p1", "https://vendor.example.com/pricing", price, "vendor-official", map[string]any{"claim_type": "causal", "text": "Customers who switch lose 5 kg in a year."}),
		"not in the text":  page("p2", "https://vendor.example.com/pricing", price, "vendor-official", map[string]any{"claim_type": "price", "text": "The plan costs 10 dollars a month."}),
		"no such power":    page("p3", "https://vendor.example.com/pricing", price, "publisher-of-record", map[string]any{"claim_type": "price", "text": "The plan costs 20 dollars a month."}),
		"no authority set": recordFile(t, dir, "p4", "https://vendor.example.com/pricing", price, map[string]any{"metadata": map[string]any{"controls": map[string]any{"claim_type": "price", "text": "The plan costs 20 dollars a month."}}}),
	} {
		if code, v = runCLI(t, "--query", "q", "--source-record", bad); code != 2 || len(v["failures"].([]any)) != 1 {
			t.Errorf("%s: the binding must be refused: exit %d %v", name, code, v)
		}
	}
	good := page("p5", "https://vendor.example.com/pricing", price, "vendor-official", map[string]any{"claim_type": "price", "text": "The plan costs 20 dollars a month."})
	if code, _ = runCLI(t, "--query", "q", "--source-record", good); code != 0 {
		t.Errorf("positive control: a vendor page settles its own price, exit %d", code)
	}
}

func TestQuickAssuranceNeedsOneOrigin(t *testing.T) {
	dir := t.TempDir()
	blog := recordFile(t, dir, "b", "https://www.example.org/blog", textNHS, nil)
	code, v := runCLI(t, "--query", "q", "--source-record", blog)
	if code != 2 || v["status"] != "unproven" || v["requiredIndependentProviders"] != float64(2) {
		t.Fatalf("control: one ordinary page must stay unproven: exit %d %v", code, v["status"])
	}
	quick := routeFile(t, dir, func(r map[string]any) { r["assurance"] = "quick" })
	code, v = runCLI(t, "--query", "q", "--route-json", quick, "--source-record", blog)
	if code != 0 || v["requiredBasis"] != "quick-assurance" {
		t.Fatalf("quick assurance needs one origin: exit %d %v", code, v["status"])
	}
}

// A printed route is a valid route file, and assurance is the only thing the host has to change in it.
func TestAPrintedRouteCarriesEachAssuranceLevel(t *testing.T) {
	dir := t.TempDir()
	one := recordFile(t, dir, "b", "https://www.example.org/blog", textNHS, nil)
	_, v := runCLI(t, "--query", "q", "--source-record", one)
	route, _ := v["route"].(map[string]any)
	if route["assurance"] != "standard" {
		t.Fatalf("the flags must build a standard route: %v", route)
	}
	for level, want := range map[string]float64{"quick": 1, "standard": 2, "verified": 2} {
		route["assurance"] = level
		_, v = runCLI(t, "--query", "q", "--route-json", writeJSON(t, dir, level+".json", route), "--source-record", one)
		if dig(v, "route", "assurance") != level || v["requiredIndependentProviders"] != want {
			t.Errorf("%s: route %v needs %v origins, want %v", level, v["route"], v["requiredIndependentProviders"], want)
		}
	}
}

func TestSelfDeclaredRecordsCountOnlyWhenAllowed(t *testing.T) {
	dir := t.TempDir()
	one := recordFile(t, dir, "l1", "corpus/doc-1.txt", textNHS, nil)
	two := recordFile(t, dir, "l2", "corpus/doc-2.txt", textPMC, nil)
	code, v := runCLI(t, "--query", "q", "--source-record", one, "--source-record", two)
	if code != 2 || v["independentProviders"] != float64(0) || dig(v, "independence", "selfDeclared") != true {
		t.Fatalf("URL-less records must not count by default: exit %d %v", code, v)
	}
	code, v = runCLI(t, "--query", "q", "--allow-self-declared-independence", "--source-record", one, "--source-record", two)
	if code != 0 || v["independentProviders"] != float64(2) || len(dig(v, "independence", "selfDeclaredKeys").([]any)) != 2 {
		t.Fatalf("allowed self-declared records must count and stay labelled: exit %d %v", code, v)
	}
}

func TestHostReceiptsAreNotPromotedToExternalRequests(t *testing.T) {
	path := recordFile(t, t.TempDir(), "r", "https://www.example.org/a", textNHS, map[string]any{"metadata": map[string]any{"request_receipt": "webfetch 2026-12-20 https://www.example.org/a"}})
	_, v := runCLI(t, "--query", "q", "--min-independent-providers", "1", "--source-record", path)
	ev := v["evidence"].([]any)[0]
	if v["externalRequests"] != float64(0) || dig(ev, "host_request_receipt_verified") != false || dig(v, "receipt", "unverified_host_receipts") != float64(1) {
		t.Fatalf("a caller-supplied receipt is unverified host metadata: %v", v)
	}
}

func TestMaxHitsAndProviderFlags(t *testing.T) {
	p := threeRecords(t, t.TempDir())
	code, v := runCLI(t, "--query", "q", "--max-hits", "2", "--source-record", p[0], "--source-record", p[1], "--source-record", p[2])
	failures, _ := v["failures"].([]any)
	if code != 2 || v["status"] != "partial" || v["availableSourceRecords"] != float64(2) || len(failures) != 1 {
		t.Fatalf("--max-hits must cap accepted records and report the rest: exit %d %v", code, v)
	}
	if code, _ = runCLI(t, "--query", "q", "--max-hits", "0"); code != 4 {
		t.Errorf("--max-hits 0 must exit 4, got %d", code)
	}
	code, v = runCLI(t, "--query", "q", "--provider", "browser", "--source-record", p[0], "--source-record", p[1])
	if code != 0 || dig(v, "route", "provider") != "browser" {
		t.Fatalf("--provider browser must reach the route: exit %d %v", code, dig(v, "route"))
	}
}

func TestStepsExitNonZeroUnlessOK(t *testing.T) {
	dir := t.TempDir()
	ev := jsonlFile(t, dir, "e.jsonl", goodEvidence("e1", textNHS))
	good := jsonlFile(t, dir, "good.jsonl", goodClaim("c1", "e1"))
	bad := jsonlFile(t, dir, "bad.jsonl", goodClaim("c1", "zzz"))
	code, v := runCLI(t, "--step", "ledger-check", "--evidence", ev, "--claims", good)
	if code != 0 || v["status"] != "ok" || v["kind"] != "legion-research-step" {
		t.Fatalf("sound ledger: exit %d %v", code, v)
	}
	if code, v = runCLI(t, "--step", "ledger-check", "--evidence", ev, "--claims", bad); code != 2 || v["status"] != "failed" {
		t.Fatalf("broken ledger must exit 2, got %d %v", code, v["status"])
	}
	out := filepath.Join(dir, "brief.md")
	if code, _ = runCLI(t, "--step", "ledger-render", "--evidence", ev, "--claims", bad, "--out", out); code != 2 {
		t.Fatalf("render of a broken ledger must exit 2, got %d", code)
	}
	draft := writeTemp(t, dir, "d.md", "Invented source [+nope].\n")
	if code, _ = runCLI(t, "--step", "citecheck", "--draft", draft, "--evidence", ev); code != 2 {
		t.Fatalf("citecheck with a dangling id must exit 2, got %d", code)
	}
	dois := writeTemp(t, dir, "dois.txt", "10.1000/abc\n")
	if code, v = runCLI(t, "--step", "retraction", "--dois", dois, "--offline"); code != 2 || v["status"] != "unavailable" {
		t.Fatalf("offline retraction must exit 2, got %d %v", code, v["status"])
	}
	state := writeTemp(t, dir, "m.json", `{"budget":{"external_requests":1,"workers":1},"usage":{"external_requests":1,"workers_active":0,"workers_started":0}}`)
	if code, _ = runCLI(t, "--step", "meter", "--meter-state", state, "--effect", "external_request", "--units", "1"); code != 2 {
		t.Fatalf("a refused meter must exit 2, got %d", code)
	}
	if code, _ = runCLI(t, "--step", "meter", "--meter-state", state, "--effect", "external_request", "--units", "0"); code != 0 {
		t.Fatalf("positive control: an allowed meter must exit 0, got %d", code)
	}
	for _, args := range [][]string{{}, {"--step", "bogus"}, {"--bogus"}, {"--query", "q", "stray"}} {
		if code, _ = runCLI(t, args...); code != 4 {
			t.Errorf("%v must be a usage error (4), got %d", args, code)
		}
	}
	if code, _ = runCLI(t, "--query", "q"); code != 2 {
		t.Errorf("no source records must exit 2, got %d", code)
	}
}
