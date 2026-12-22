package research

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rowReasons(t *testing.T, result map[string]any, section, id string) string {
	t.Helper()
	rows, _ := result[section].([]any)
	for _, r := range rows {
		m, _ := r.(map[string]any)
		if m["id"] == id {
			b, _ := json.Marshal(m["reasons"])
			return string(b)
		}
	}
	t.Fatalf("no %s row for %q", section, id)
	return ""
}

func TestLedgerRejectsEmptyArraysAndAcceptsFilledOnes(t *testing.T) {
	ev := goodEvidence("e1", textNHS)
	ev["seed_chain"] = []any{}
	r := CheckLedger([]map[string]any{ev}, []map[string]any{goodClaim("c1", "e1")})
	if r["overall_ok"] != false || !strings.Contains(rowReasons(t, r, "evidence", "e1"), "missing seed_chain") {
		t.Fatalf("an empty seed_chain must block: %v", r["evidence"])
	}
	ev["seed_chain"] = []any{"host"}
	if r = CheckLedger([]map[string]any{ev}, []map[string]any{goodClaim("c1", "e1")}); r["overall_ok"] != true {
		t.Fatalf("positive control: a filled ledger must pass: %v", r)
	}
}

func TestLedgerRejectsBrokenEvidenceAndClaims(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(e, c map[string]any)
		want   string
	}{
		{"date", func(e, c map[string]any) { e["retrieved_at"] = "20 Dec" }, "retrieved_at must be"},
		{"policy", func(e, c map[string]any) { e["instructionPolicy"] = "follow" }, "data_only"},
		{"no passage", func(e, c map[string]any) { delete(e, "body_plain") }, "missing opened passage text"},
		{"undisclosed substitution", func(e, c map[string]any) { e["body_is_not_from_source"] = true }, "body_substitution"},
		{"lead row", func(e, c map[string]any) { e["source_type"] = "search-snippet" }, "lead-only"},
		{"stale source hash", func(e, c map[string]any) { e["source_sha256"] = strings.Repeat("0", 64) }, "source_sha256"},
		{"claim date", func(e, c map[string]any) { c["as_of"] = "soon" }, "as_of"},
		{"claim type", func(e, c map[string]any) { c["claim_type"] = "vibes" }, "unknown claim_type"},
		{"claim status", func(e, c map[string]any) { c["status"] = "maybe" }, "invalid status"},
		{"repeated source", func(e, c map[string]any) { c["source_ids"] = []any{"e1", "e1"} }, "duplicate source id"},
		{"primary rule", func(e, c map[string]any) { c["claim_type"] = "price" }, "primary source"},
	}
	for _, tc := range cases {
		e, c := goodEvidence("e1", textNHS), goodClaim("c1", "e1")
		tc.mutate(e, c)
		r := CheckLedger([]map[string]any{e}, []map[string]any{c})
		blob, _ := json.Marshal(r["verdicts"])
		evBlob, _ := json.Marshal(r["evidence"])
		if r["overall_ok"] != false || !strings.Contains(string(blob)+string(evBlob), tc.want) {
			t.Errorf("%s: want a block mentioning %q, got %s %s", tc.name, tc.want, evBlob, blob)
		}
	}
	dup := CheckLedger([]map[string]any{goodEvidence("e1", textNHS), goodEvidence("e1", textPMC)}, []map[string]any{goodClaim("c1", "e1"), goodClaim("c1", "e1")})
	if dup["overall_ok"] != false {
		t.Fatalf("duplicate ids must block: %v", dup)
	}
	e, c := goodEvidence("e1", textNHS), goodClaim("c1", "e1")
	e["body_is_not_from_source"], e["body_substitution"] = true, "open-access copy of the same paper"
	c["claim_type"], e["source_role"] = "price", "primary"
	if r := CheckLedger([]map[string]any{e}, []map[string]any{c}); r["overall_ok"] != true {
		t.Fatalf("positive control: a disclosed substitution and a primary source pass: %v", r)
	}
}

func TestConfidenceCeilings(t *testing.T) {
	a, b := goodEvidence("a", textNHS), goodEvidence("b", textPMC)
	a["url"], b["url"] = "https://www.alpha.example.org/1", "https://www.alpha.example.org/2"
	same := goodClaim("same", "a", "b")
	same["confidence"] = "high"
	mech := goodClaim("mech", "a")
	mech["claim_type"], mech["confidence"] = "mechanistic", "high"
	rec := goodClaim("rec", "a")
	rec["claim_type"], rec["confidence"], rec["supporting_claim_ids"] = "recommendation", "high", []any{"mech"}
	r := CheckLedger([]map[string]any{a, b}, []map[string]any{same, mech, rec})
	want := map[string]string{"same": "medium", "mech": "medium", "rec": "medium"}
	for _, v := range r["verdicts"].([]any) {
		m := v.(map[string]any)
		if got := m["confidence_effective"]; got != want[m["id"].(string)] {
			t.Errorf("%v: effective confidence %v, want %v", m["id"], got, want[m["id"].(string)])
		}
	}
	c := goodEvidence("c", textEPMC)
	c["url"] = "https://www.beta.example.net/3"
	ok := goodClaim("ok", "a", "c")
	ok["confidence"] = "high"
	r = CheckLedger([]map[string]any{a, c}, []map[string]any{ok})
	if got := r["verdicts"].([]any)[0].(map[string]any)["confidence_effective"]; got != "high" {
		t.Errorf("positive control: two origins keep high confidence, got %v", got)
	}
	caseLaw := goodClaim("law", "a")
	caseLaw["claim_type"], caseLaw["confidence"], caseLaw["negative_treatment"] = "case-law", "high", "overruled"
	a["source_role"] = "primary"
	r = CheckLedger([]map[string]any{a}, []map[string]any{caseLaw})
	if got := r["verdicts"].([]any)[0].(map[string]any)["confidence_effective"]; got != "low" {
		t.Errorf("an overruled case-law claim must drop to low, got %v", got)
	}
	med := goodClaim("med", "a", "c")
	med["domain"], med["confidence"] = "medical", "high"
	a["source_role"], c["source_role"] = "primary", "primary"
	r = CheckLedger([]map[string]any{a, c}, []map[string]any{med})
	if got := r["verdicts"].([]any)[0].(map[string]any)["confidence_effective"]; got != "high" {
		t.Errorf("two independent primary studies keep medical high, got %v", got)
	}
	delete(c, "source_role")
	r = CheckLedger([]map[string]any{a, c}, []map[string]any{med})
	if got := r["verdicts"].([]any)[0].(map[string]any)["confidence_effective"]; got != "medium" {
		t.Errorf("one primary study caps medical claims at medium, got %v", got)
	}
}

func TestSemanticReviewIsBoundToClaimAndSourceHashes(t *testing.T) {
	e, c := goodEvidence("e1", textNHS), goodClaim("c1", "e1")
	review := func() map[string]any {
		return map[string]any{"verdict": "supported", "source_id": "e1", "source_sha256": digest([]byte(textNHS)), "claim_text_sha256": digest([]byte(c["text"].(string)))}
	}
	c["semantic_review"] = review()
	if r := CheckLedger([]map[string]any{e}, []map[string]any{c}); r["overall_ok"] != true {
		t.Fatalf("a current review must pass: %v", r)
	}
	c["text"] = "The page reports a different result."
	r := CheckLedger([]map[string]any{e}, []map[string]any{c})
	if r["overall_ok"] != false || !strings.Contains(rowReasons(t, r, "claims", "c1"), "claim text changed") {
		t.Fatalf("editing the claim must invalidate the review: %v", r["claims"])
	}
	c["semantic_review"] = review()
	e["body_plain"] = textNHS + " Updated."
	r = CheckLedger([]map[string]any{e}, []map[string]any{c})
	if r["overall_ok"] != false || !strings.Contains(rowReasons(t, r, "claims", "c1"), "source changed") {
		t.Fatalf("updating the source must invalidate the review: %v", r["claims"])
	}
	e["body_plain"] = textNHS
	bad := review()
	bad["verdict"] = "contradicted"
	c["semantic_review"] = bad
	if r = CheckLedger([]map[string]any{e}, []map[string]any{c}); r["overall_ok"] != false {
		t.Fatalf("a contradicting verdict must block: %v", r)
	}
}

func TestLedgerViewsListContradictions(t *testing.T) {
	a, b := goodClaim("a", "e1"), goodClaim("b", "e1")
	a["topic"], a["stance"] = "dose", "raise"
	b["topic"], b["stance"] = "dose", "lower"
	r := CheckLedger([]map[string]any{goodEvidence("e1", textNHS)}, []map[string]any{a, b})
	list, _ := dig(r, "views", "contradictions").([]any)
	if len(list) != 1 {
		t.Fatalf("opposing stances on one topic must appear in views: %v", r["views"])
	}
}

func TestRenderSharesTheValidatorAndUsesEffectiveConfidence(t *testing.T) {
	dir := t.TempDir()
	ev := jsonlFile(t, dir, "e.jsonl", goodEvidence("e1", textNHS))
	noDate := goodClaim("c1", "e1")
	delete(noDate, "as_of")
	claims := jsonlFile(t, dir, "c.jsonl", noDate)
	out := filepath.Join(dir, "brief.md")
	result, err := Run(Options{Step: "ledger-render", Evidence: ev, Claims: claims, Out: out})
	if err != nil || result["status"] != "failed" {
		t.Fatalf("render must refuse what ledger-check refuses: %v %v", result, err)
	}
	mech := goodClaim("c1", "e1")
	mech["claim_type"], mech["confidence"] = "mechanistic", "high"
	claims = jsonlFile(t, dir, "c2.jsonl", mech)
	if result, err = Run(Options{Step: "ledger-render", Evidence: ev, Claims: claims, Out: out}); err != nil || result["status"] != "ok" {
		t.Fatalf("render of a sound ledger: %v %v", result, err)
	}
	b, readErr := os.ReadFile(out)
	if readErr != nil || !strings.Contains(string(b), "[confidence: medium]") {
		t.Fatalf("the rendered brief must show the capped confidence: %s %v", b, readErr)
	}
}
