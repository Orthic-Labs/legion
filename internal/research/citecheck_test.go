package research

import (
	"encoding/json"
	"strings"
	"testing"
)

const lipidSource = "Drug alpha lowered LDL cholesterol by 30 percent in adults. Drug beta lowered LDL cholesterol by 12 percent in adults. The dose was 5 mg twice daily. Treatment X did not reduce mortality in the trial."

func labelOf(t *testing.T, draft string, rows ...map[string]any) string {
	t.Helper()
	if len(rows) == 0 {
		rows = []map[string]any{goodEvidence("s1", lipidSource)}
	}
	res := citecheck(draft, rows)
	findings, _ := res["findings"].([]any)
	if len(findings) != 1 {
		t.Fatalf("want one finding for %q, got %v", draft, findings)
	}
	label, _ := findings[0].(map[string]any)["label"].(string)
	return label
}

// Positive controls come first: a checker that abstains on every input must fail these.
func TestCitecheckPassesFaithfulSentences(t *testing.T) {
	for _, s := range []string{
		"Drug alpha lowered LDL cholesterol by 30 percent in adults [+s1].",
		"Drug beta lowered LDL cholesterol by 12 percent in adults [+s1].",
		"The dose was 5 mg twice daily [+s1].",
		"Treatment X did not reduce mortality in the trial [+s1].",
	} {
		if got := labelOf(t, s); got != "lexically_consistent" {
			t.Errorf("%q: got %s, want lexically_consistent", s, got)
		}
	}
	res := citecheck("Drug alpha lowered LDL cholesterol by 30 percent in adults [+s1].", []map[string]any{goodEvidence("s1", lipidSource)})
	if res["ok"] != true {
		t.Fatalf("a faithful draft must pass: %v", res)
	}
}

func TestCitecheckFlagsLookalikesWithoutCertifyingThem(t *testing.T) {
	cases := map[string]struct{ draft, want string }{
		"negated":      {"Treatment X reduced mortality in the trial [+s1].", "suspicious"},
		"unit changed": {"The dose was 5 g twice daily [+s1].", "suspicious"},
		"number swap":  {"Drug alpha lowered LDL cholesterol by 12 percent in adults [+s1].", "needs_review"},
		"new number":   {"Drug alpha lowered LDL cholesterol by 45 percent in adults [+s1].", "suspicious"},
		"direction":    {"Drug alpha raised LDL cholesterol by 30 percent in adults [+s1].", "suspicious"},
	}
	for name, tc := range cases {
		got := labelOf(t, tc.draft)
		if got != tc.want {
			t.Errorf("%s: got %s, want %s", name, got, tc.want)
		}
		res := citecheck(tc.draft, []map[string]any{goodEvidence("s1", lipidSource)})
		blob, _ := json.Marshal(res)
		if res["ok"] != false || strings.Contains(string(blob), "semantically_supported") {
			t.Errorf("%s: must not pass or claim semantic support: %s", name, blob)
		}
	}
}

func TestCitecheckSupportingSpan(t *testing.T) {
	good := goodEvidence("s1", lipidSource)
	good["supporting_span"] = "lowered LDL cholesterol by 30 percent"
	if got := labelOf(t, "Drug alpha lowered LDL cholesterol by 30 percent in adults [+s1].", good); got != "span_matched" {
		t.Errorf("an exact span in the source must label span_matched, got %s", got)
	}
	bad := goodEvidence("s1", lipidSource)
	bad["supporting_span"] = "lowered LDL cholesterol by 99 percent"
	if got := labelOf(t, "Drug alpha lowered LDL cholesterol by 30 percent in adults [+s1].", bad); got != "suspicious" {
		t.Errorf("a span that is not in the source must be suspicious, got %s", got)
	}
}

func TestCitecheckUnboundDanglingAndSections(t *testing.T) {
	ev := []map[string]any{goodEvidence("s1", lipidSource)}
	res := citecheck("Drug alpha lowered LDL cholesterol by 30 percent in adults.\n", ev)
	if res["ok"] != false || len(res["unbound"].([]string)) != 1 {
		t.Fatalf("an uncited factual sentence is unbound: %v", res)
	}
	res = citecheck("Drug alpha lowered LDL cholesterol by 30 percent in adults [+ghost].\n", ev)
	if res["ok"] != false || len(res["dangling"].([]string)) != 1 {
		t.Fatalf("an unknown id is dangling: %v", res)
	}
	draft := "# Findings\n\nDrug alpha lowered LDL cholesterol by 30 percent in adults [+s1].\n\n## Sources\n\n- [s1] A long uncited line about the page and where it was opened — Example — https://s1.example.org/page\n"
	if res = citecheck(draft, ev); res["ok"] != true || res["sentences_checked"] != 1 {
		t.Fatalf("the Sources section must be skipped and a cited sentence pass: %v", res)
	}
	res = citecheck("Drug alpha lowered LDL cholesterol by 30 percent in adults. [+s1]\n", ev)
	if res["ok"] != true {
		t.Fatalf("a citation after the full stop belongs to the sentence: %v", res)
	}
}

func TestCitecheckChecksRenderedBriefs(t *testing.T) {
	e, c := goodEvidence("s1", lipidSource), goodClaim("c1", "s1")
	c["text"] = "Drug alpha lowered LDL cholesterol by 30 percent in adults"
	b, err := renderLedger([]map[string]any{e}, []map[string]any{c}, "Brief")
	if err != nil {
		t.Fatal(err)
	}
	if res := citecheck(b, []map[string]any{e}); res["ok"] != true {
		t.Fatalf("a rendered brief must pass its own citecheck: %v\n%s", res, b)
	}
}

func TestCitecheckReadsTablesAndShortAssertions(t *testing.T) {
	ev := []map[string]any{goodEvidence("s1", lipidSource)}
	table := "| Drug | LDL cholesterol |\n|---|---|\n| Drug alpha | lowered 30 percent [+s1] |\n| Drug beta | lowered 45 percent [+s1] |\n| Drug gamma | lowered 9 percent |\n"
	res := citecheck(table, ev)
	if res["sentences_checked"] != 3 || len(res["suspicious"].([]string)) != 1 || len(res["unbound"].([]string)) != 1 || len(res["lexically_consistent"].([]string)) != 1 {
		t.Fatalf("one good row, one wrong number, one row without a source: %v", res)
	}
	if got := labelOf(t, "LDL fell 99% [+s1]."); got != "suspicious" {
		t.Errorf("a short cited assertion must be checked, got %s", got)
	}
	if res = citecheck("LDL fell 99%.\n", ev); len(res["unbound"].([]string)) != 1 {
		t.Errorf("a short uncited number is unbound: %v", res)
	}
	res = citecheck("Alpha cures cancer.\n\n_Alpha is the best drug of all._\n\n```\nalpha 30\n```\n", ev)
	if len(res["not_checked"].([]string)) != 3 {
		t.Errorf("what was not judged must be listed: %v", res["not_checked"])
	}
}

func TestANumberElsewhereDoesNotRescueTheCitedSpan(t *testing.T) {
	e := goodEvidence("s1", lipidSource)
	e["supporting_span"] = "Drug alpha lowered LDL cholesterol by 30 percent"
	for draft, want := range map[string]string{
		"Drug alpha lowered LDL cholesterol by 12 percent in adults [+s1].": "needs_review",
		"Drug beta lowered LDL cholesterol by 12 percent in adults [+s1].":  "needs_review",
		"Drug alpha lowered LDL cholesterol by 30 percent in adults [+s1].": "span_matched",
	} {
		if got := labelOf(t, draft, e); got != want {
			t.Errorf("%s: got %s, want %s", draft, got, want)
		}
	}
	e["supporting_span"] = []any{"Drug alpha lowered LDL cholesterol by 30 percent", "Drug beta lowered LDL cholesterol by 12 percent"}
	if got := labelOf(t, "Drug beta lowered LDL cholesterol by 12 percent in adults [+s1].", e); got != "span_matched" {
		t.Errorf("the span that fits the sentence is the one compared, got %s", got)
	}
}
