package council

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

const (
	fence         = "```"
	inventedQuote = "Every engine must eventually run on steam alone forever."
)

func TestUncitedQuotationsAreFlaggedAndNeverRefused(t *testing.T) {
	deps := quoteFixture(t)
	scare := `He calls it "an error message that no one ever reads aloud" in his notes.`
	got := runCheckQuotes(t, deps, scare)
	if got.code != 0 || !strings.Contains(got.out, "UNSOURCED: 1 quotation(s)") || !strings.Contains(got.out, "? ") || !strings.Contains(got.out, "PASS: 1 quote(s) checked, 1 unsourced") {
		t.Errorf("an uncited quotation that is not in the packet is listed as unsourced and passes: %s", got.golden())
	}
	mixed := scare + ` Then "` + inventedQuote + `" (S001).`
	if got := runCheckQuotes(t, deps, mixed); got.code != 1 || !strings.Contains(got.out, "UNSOURCED: 1 ") || !strings.Contains(got.out, "FAIL: 1 of 2 quote(s) are cited but not bound to ada-lovelace's sources; 1 unsourced") {
		t.Errorf("a cited quotation that does not bind still fails, beside the unsourced list: %s", got.golden())
	}
	card := jsonReply(t, `Seat two argues "the offer is a loss leader that never pays back" in its card.`)
	if got := runCheckQuotes(t, deps, card); got.code != 0 || !strings.Contains(got.out, "$.thesis") {
		t.Errorf("a rebuttal quoting another seat's card is flagged under its field: %s", got.golden())
	}
}

func TestEveryCiteFormBindsItsQuotation(t *testing.T) {
	deps := quoteFixture(t)
	forms := []string{" (S001)", " (see S001)", " [S001]", " (S001, S001)", " — S001", " – S001", " - S001", " (S001; S001)", " (cf. S001)", ", (S001 and S001)"}
	for _, form := range forms {
		if got := runCheckQuotes(t, deps, `"`+adaQuote+`"`+form); got.code != 0 || !strings.Contains(got.out, "PASS: 1 quote(s) checked, 0 unsourced") {
			t.Errorf("a real quote cited as %q must bind: %s", form, got.golden())
		}
		if got := runCheckQuotes(t, deps, `"`+inventedQuote+`"`+form); got.code != 1 || !strings.Contains(got.out, "it is in no quote of ada-lovelace") {
			t.Errorf("an invented quote cited as %q must fail: %s", form, got.golden())
		}
	}
	for _, form := range []string{" (S001, S002)", " [S001, S777]", " — S001, S002"} {
		if got := runCheckQuotes(t, deps, `"`+adaQuote+`"`+form); got.code != 1 || !strings.Contains(got.out, "is not a source of ada-lovelace") {
			t.Errorf("with several ids every id must exist, %q: %s", form, got.golden())
		}
	}
	usage := runCLI(t, deps, "check-quotes", "--help").out
	for _, want := range []string{"(see S014)", "[S014]", "(S014, S015)", "— S014", "every id must exist and at least one must hold the text"} {
		if !strings.Contains(usage, want) {
			t.Errorf("the usage text must say %q", want)
		}
	}
}

func TestJSONInsideProseOrAFenceIsStillRead(t *testing.T) {
	deps := quoteFixture(t)
	card := func(value string) string {
		data, _ := json.Marshal(map[string]any{"thesis": value})
		return string(data)
	}
	fenced := func(value string) string {
		return "Here is my card, see [S001] for the rule:\n" + fence + "json\n" + card(value) + "\n" + fence + "\nThat is all."
	}
	if got := runCheckQuotes(t, deps, fenced(`The rule is "`+inventedQuote+`" (S001).`)); got.code != 1 || !strings.Contains(got.out, "$.thesis") {
		t.Errorf("an invented cited quote in a fenced JSON card must be examined: %s", got.golden())
	}
	if got := runCheckQuotes(t, deps, fenced(`The rule is "`+adaQuote+`" (S001).`)); got.code != 0 || !strings.Contains(got.out, "PASS: 1 quote(s) checked, 0 unsourced") {
		t.Errorf("a real cited quote in a fenced JSON card passes and is counted: %s", got.golden())
	}
	if got := runCheckQuotes(t, deps, "My card follows. "+card(`The rule is "`+inventedQuote+`" (S001).`)+" Thanks."); got.code != 1 {
		t.Errorf("JSON inside prose must be examined: %s", got.golden())
	}
	key, _ := json.Marshal(map[string]any{`He said "` + inventedQuote + `" (S001)`: 1})
	if got := runCheckQuotes(t, deps, string(key)); got.code != 1 || !strings.Contains(got.out, "(key)") {
		t.Errorf("JSON keys are checked too: %s", got.golden())
	}
	broken := `{"thesis": "She said \"` + inventedQuote + `\" (S001)"`
	if got := runCheckQuotes(t, deps, broken); got.code != 1 {
		t.Errorf("a JSON reply cut off before its end falls back to raw text with \\\" unescaped: %s", got.golden())
	}
	if got := runCheckQuotes(t, deps, `She said \"`+inventedQuote+`\" (S001)`); got.code != 1 {
		t.Errorf("escaped quotation marks in raw text are unescaped before they are paired: %s", got.golden())
	}
}

func TestEveryKindOfQuotationMarkIsRead(t *testing.T) {
	deps := quoteFixture(t)
	pairs := map[string][2]string{
		"guillemets":                    {"«", "»"},
		"German":                        {"„", "“"},
		"smart opened, straight closed": {"“", `"`},
		"straight opened, smart closed": {`"`, "”"},
		"backticks":                     {"`", "`"},
	}
	for name, p := range pairs {
		if got := runCheckQuotes(t, deps, "She wrote "+p[0]+inventedQuote+p[1]+" (S001)"); got.code != 1 || !strings.Contains(got.out, "it is in no quote of ada-lovelace") {
			t.Errorf("%s: an invented cited quote must fail: %s", name, got.golden())
		}
		if got := runCheckQuotes(t, deps, "She wrote "+p[0]+adaQuote+p[1]+" (S001)"); got.code != 0 || !strings.Contains(got.out, "PASS: 1 quote(s) checked") {
			t.Errorf("%s: a real cited quote must bind: %s", name, got.golden())
		}
	}
	if got := runCheckQuotes(t, deps, fence+"json\n"+`{"n": 1}`+"\n"+fence+"\n"); got.code != 0 || strings.Contains(got.out, "UNSOURCED") {
		t.Errorf("a code fence is not a quotation: %s", got.golden())
	}
}

func TestLongAndMultiParagraphQuotationsAreNeverSkipped(t *testing.T) {
	deps := quoteFixture(t)
	long := strings.Repeat("alpha beta gamma delta ", 35)
	if got := runCheckQuotes(t, deps, `"`+long+`" (S001)`); got.code != 1 || !strings.Contains(got.out, "it is in no quote of ada-lovelace") {
		t.Errorf("a cited quotation over 600 characters cannot be inside a passage and fails: %s", got.golden())
	}
	if got := runCheckQuotes(t, deps, `He wrote "`+long+`" and left it there.`); got.code != 0 || !strings.Contains(got.out, "UNSOURCED: 1 ") {
		t.Errorf("an uncited quotation over 600 characters is flagged as unsourced: %s", got.golden())
	}
	blank := "She wrote \"the first paragraph is long enough alone\n\nthe second paragraph is long enough alone\""
	if got := runCheckQuotes(t, deps, blank+" (S001)"); got.code != 1 {
		t.Errorf("a cited quotation across a blank line is examined and fails: %s", got.golden())
	}
	if got := runCheckQuotes(t, deps, blank); got.code != 0 || !strings.Contains(got.out, "UNSOURCED: 1 ") {
		t.Errorf("an uncited quotation across a blank line is flagged as unsourced: %s", got.golden())
	}
}

func TestResultCarriesTheVersionAndLegacyRecordsSayTheyAre(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t)}
	chair := []chairNote{{AfterRound: 1, Text: "We cannot refund more than 20 percent of annual revenue."}}
	moves := []debateMove{{Option: "A", From: 8, To: 6, Evidence: "cannot refund more than 20 percent"}}
	debatePath, requestPath, db := writeDebateRecord(t, debateSchemaV1, chair, moves)
	if db.Result.SchemaVersion != "" {
		t.Fatalf("a legacy result carries no version: %+v", db.Result)
	}
	if got := runCLI(t, deps, "validate-debate", debatePath, "--request", requestPath); got.code != 0 || got.out != "legacy record: untyped moves counted under the v1 rule\nPASS: Council debate is valid\n" {
		t.Errorf("validating a v1 record must say so: %s", got.golden())
	}
	out := runCLI(t, deps, "debate-result", debatePath, "--request", requestPath)
	if out.code != 0 || !strings.Contains(out.out, `"schemaVersion": "council-debate-v2"`) || !strings.Contains(out.out, "no typed reference") {
		t.Fatalf("debate-result always emits the v2 version and counts under the v2 rule: %s", out.golden())
	}
	var result debateResult
	if err := json.Unmarshal([]byte(out.out), &result); err != nil {
		t.Fatal(err)
	}
	db.Result = &result
	data, _ := json.MarshalIndent(db, "", "  ")
	writeFile(t, debatePath, string(data))
	if got := runCLI(t, deps, "validate-debate", debatePath, "--request", requestPath); got.code != 1 {
		t.Errorf("a new record written as v1 cannot carry a v2 result and validate: %s", got.golden())
	}
	_, _, current := writeDebateRecord(t, debateSchemaVersion, []chairNote{{ID: "C1", AfterRound: 1, Text: "x"}}, nil)
	if current.Result.SchemaVersion != debateSchemaVersion {
		t.Errorf("a v2 result carries its version: %+v", current.Result)
	}
	if got := runCLI(t, deps, "validate-debate", filepath.Join(t.TempDir(), "missing.json")); got.code != 2 {
		t.Errorf("a missing record is a usage error: %s", got.golden())
	}
}
