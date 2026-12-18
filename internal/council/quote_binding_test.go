package council

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const adaPassage = "She wrote that the engine might compose elaborate pieces of music of any degree of complexity and of any extent, which surprised her readers."

func quoteFixture(t *testing.T) Deps {
	t.Helper()
	root := builtinRelease(t)
	writeFile(t, filepath.Join(root, "skills", "council", "brains", "ada-lovelace", "principles.md"), "# Principles\n"+adaPassage+"\n")
	return Deps{PluginRoot: root, Home: t.TempDir()}
}

func runCheckQuotes(t *testing.T, deps Deps, reply string, extra ...string) run {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reply.json")
	if err := os.WriteFile(path, []byte(reply), 0o600); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"check-quotes", "--brain", "ada-lovelace"}, extra...)
	return runCLI(t, deps, append(args, path)...)
}

func jsonReply(t *testing.T, field string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{"lens": "red-team/brain:ada-lovelace", "thesis": field})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCheckQuotesReadsJSONRepliesStringByString(t *testing.T) {
	deps := quoteFixture(t)
	genuine := jsonReply(t, `Per the brain, the rule is "`+adaQuote+`" (S001) and nothing more.`)
	if got := runCheckQuotes(t, deps, genuine); got.code != 0 || !strings.HasPrefix(got.out, "PASS: 1 ") {
		t.Errorf("a real quote inside a JSON field must be found and checked: %s", got.golden())
	}
	invented := jsonReply(t, `Per the brain, the rule is "Every engine must eventually run on steam alone forever." (S001) and nothing more.`)
	if got := runCheckQuotes(t, deps, invented); got.code != 1 || !strings.Contains(got.out, "$.thesis") || !strings.Contains(got.out, "Every engine must eventually run on steam") {
		t.Errorf("an invented quote inside a JSON field must fail: %s", got.golden())
	}
	nested := `{"moves": [{"evidence": "x"}], "concedes": {"point": "He said \"Every engine must eventually run on steam alone forever.\" (S001)"}}`
	if got := runCheckQuotes(t, deps, nested); got.code != 1 || !strings.Contains(got.out, "$.concedes.point") {
		t.Errorf("every string value of the reply is checked: %s", got.golden())
	}
}

func TestCheckQuotesFailsWhatItCannotBind(t *testing.T) {
	deps := quoteFixture(t)
	const invented = "Every engine must eventually run on steam alone forever."
	cases := []struct {
		name, reply, want string
	}{
		{"an invented quotation with no source id", `The brain says "` + invented + `" and that is all.`, "carries no source id"},
		{"a source id too far after the quotation", `"` + adaQuote + `" and then a long digression of more than forty characters follows (S001)`, "no source id"},
		{"single quotation marks", `She wrote '` + invented + `' (S001)`, "it is in no quote of ada-lovelace"},
		{"smart quotation marks", "She wrote “" + invented + "” (S001)", "it is in no quote of ada-lovelace"},
		{"a quotation that spans a line", "She wrote \"Every engine must eventually\nrun on steam alone forever.\" (S001)", "it is in no quote of ada-lovelace"},
		{"quotation marks around text that normalises to nothing", `"- - - - - - - - - - - - - -"`, "no quotation could be checked"},
	}
	for _, c := range cases {
		if got := runCheckQuotes(t, deps, c.reply); got.code != 1 || !strings.Contains(got.out, c.want) {
			t.Errorf("%s: want exit 1 with %q: %s", c.name, c.want, got.golden())
		}
	}
	packet := filepath.Join(t.TempDir(), "packet.txt")
	writeFile(t, packet, "The owner wrote: "+invented+" That is the whole brief.\n")
	if got := runCheckQuotes(t, deps, `The packet says "`+invented+`"`, "--packet", packet); got.code != 0 || !strings.HasPrefix(got.out, "PASS: 1 ") {
		t.Errorf("a quotation found verbatim in the packet passes and is counted: %s", got.golden())
	}
	request := filepath.Join(t.TempDir(), "request.json")
	writeFile(t, request, `{"question": "`+invented+`"}`)
	if got := runCheckQuotes(t, deps, `The packet says "`+invented+`"`, "--request", request); got.code != 0 {
		t.Errorf("a quotation found in a request string passes: %s", got.golden())
	}
	if got := runCheckQuotes(t, deps, `The packet says "`+invented+` And then more."`, "--packet", packet); got.code != 1 {
		t.Errorf("a quotation that runs past the packet's words fails: %s", got.golden())
	}
	if got := runCheckQuotes(t, deps, `She wrote '`+adaQuote+`' (S001)`); got.code != 0 {
		t.Errorf("a real quote in single quotation marks with its id passes: %s", got.golden())
	}
}

func TestCheckQuotesNeverLetsAReplyExtendTheCitedPassage(t *testing.T) {
	deps := quoteFixture(t)
	cases := []struct {
		name, reply string
		code        int
		want        string
	}{
		{"a part of the passage", `"pieces of music of any degree of complexity" (S001)`, 0, "PASS: 1 "},
		{"the passage with an ellipsis", `"The engine might compose ... of any degree of complexity." (S001)`, 0, "PASS: 1 "},
		{"words of the same brain that follow the cited passage", `"the engine might compose elaborate pieces of music of any degree of complexity and of any extent" (S001)`, 1, "runs past the cited passage"},
		{"two parts joined without an ellipsis", `"The engine might compose of any degree of complexity." (S001)`, 1, "runs past the cited passage"},
		{"a real id beside an unknown one", `"` + adaQuote + `" (S001, S999)`, 1, "S999 is not a source of ada-lovelace"},
	}
	for _, c := range cases {
		if got := runCheckQuotes(t, deps, c.reply); got.code != c.code || !strings.Contains(got.out, c.want) {
			t.Errorf("%s: want exit %d with %q: %s", c.name, c.code, c.want, got.golden())
		}
	}
}
