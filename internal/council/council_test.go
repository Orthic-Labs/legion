package council

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "skills", "council", "lib", "schemas")); err != nil {
		t.Skipf("repository root not found from %s: %v", root, err)
	}
	return root
}

func testdata(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	return dir + string(filepath.Separator)
}

type run struct {
	code int
	out  string
	err  string
}

func (r run) golden() string {
	return fmt.Sprintf("exit=%d\n--stdout--\n%s--stderr--\n%s", r.code, r.out, r.err)
}

func runCLI(t *testing.T, deps Deps, args ...string) run {
	t.Helper()
	var out, errOut bytes.Buffer
	deps.Stdout, deps.Stderr = &out, &errOut
	if deps.Stdin == nil {
		deps.Stdin = strings.NewReader("")
	}
	if deps.Lookup == nil {
		deps.Lookup = func(string) (string, bool) { return "", false }
	}
	code := Run(args, deps)
	return run{code: code, out: out.String(), err: errOut.String()}
}

// The golden files in testdata are the output of tools/council/seats.py, run with
// python -I and captured as exit status, standard output and standard error.
func TestCLIMatchesPythonGolden(t *testing.T) {
	root := repoRoot(t)
	td := testdata(t)
	template := filepath.Join(root, "skills", "council", "assets", "external-review-packet-template.md")
	cases := []struct {
		golden string
		args   []string
	}{
		{"digest", []string{"digest", td + "request.json"}},
		{"validate-record-valid", []string{"validate-record", td + "record-valid.json", "--request", td + "request.json"}},
		{"validate-record-norequest", []string{"validate-record", td + "record-valid.json"}},
		{"validate-record-bad", []string{"validate-record", td + "record-bad.json", "--request", td + "request.json"}},
		{"mix-code", []string{"mix", "code"}},
		{"mix-blogs", []string{"mix", "blogs"}},
		{"mix-unknown", []string{"mix", "nope"}},
		{"seats", []string{"seats"}},
		{"seats-blocker-codex", []string{"seats", "--mode", "BLOCKER_CONSULT", "--seat", "red-team=codex:gpt-6-astra"}},
		{"lens", []string{"lens", "red-team", "code", "Security/Reliability Reviewer"}},
		{"boundaries", []string{"boundaries"}},
		{"packet-template", []string{"validate-packet", "--template-self-check", template}},
		{"packet-inline", []string{"validate-packet", "--inline", td + "packet-inline.md"}},
		{"packet-inline-bad", []string{"validate-packet", "--inline", td + "packet-inline-bad.md"}},
		{"isolation-ok", []string{"check-isolation", td + "payload-a.txt", td + "payload-b.txt"}},
		{"isolation-bad", []string{"check-isolation", td + "payload-a.txt", td + "payload-c.txt"}},
		{"seat-payload-norole", []string{"seat-payload", "--instructions", td + "instructions.txt", "--packet", td + "packet.txt",
			"--stance", "red-team", "--domain", "code", "--role", "Nobody", "--rubric", td + "rubric.txt"}},
	}
	for _, c := range cases {
		want, err := os.ReadFile(filepath.Join("testdata", c.golden+".golden"))
		if err != nil {
			t.Errorf("%s: %v", c.golden, err)
			continue
		}
		got := runCLI(t, Deps{PluginRoot: root}, c.args...)
		if got.golden() != string(want) {
			t.Errorf("%s differs from the Python output.\n--- got ---\n%s\n--- want ---\n%s", c.golden, got.golden(), want)
		}
	}
}

func TestSeatPayloadMatchesPython(t *testing.T) {
	root := repoRoot(t)
	td := testdata(t)
	for _, c := range []struct{ name, stance, role string }{
		{"payload-a.txt", "red-team", "Lead Architect"},
		{"payload-b.txt", "minimize", "Senior Developer"},
	} {
		out := filepath.Join(t.TempDir(), c.name)
		got := runCLI(t, Deps{PluginRoot: root}, "seat-payload", "--instructions", td+"instructions.txt", "--packet", td+"packet.txt",
			"--stance", c.stance, "--domain", "code", "--role", c.role, "--rubric", td+"rubric.txt", "--out", out)
		if got.code != 0 || got.out != "" || got.err != "" {
			t.Fatalf("%s: %#v", c.name, got)
		}
		have, _ := os.ReadFile(out)
		want, _ := os.ReadFile(filepath.Join("testdata", c.name))
		if !bytes.Equal(have, want) {
			t.Errorf("%s differs from the Python payload.\n--- got ---\n%s\n--- want ---\n%s", c.name, have, want)
		}
	}
	// Without --out the payload goes to standard output.
	got := runCLI(t, Deps{PluginRoot: root}, "seat-payload", "--instr", td+"instructions.txt", "--packet", td+"packet.txt",
		"--stance=red-team", "--domain", "code", "--role", "Lead Architect", "--rubric", td+"rubric.txt")
	want, _ := os.ReadFile(filepath.Join("testdata", "payload-a.txt"))
	if got.code != 0 || got.out != string(want) {
		t.Errorf("stdout payload (with an option prefix and --name=value) differs: code=%d", got.code)
	}
}

func TestCanonicalAndDigest(t *testing.T) {
	v, err := pyjson.Parse([]byte(`{"b": 1, "a": [2, {"d": 1, "c": 2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := canonical(v); got != `{"a":[2,{"c":2,"d":1}],"b":1}` {
		t.Errorf("canonical = %s", got)
	}
	number, _ := pyjson.Parse([]byte(`{"x": [1.0, 1e16, -0.5, 1e-7, 10, "\u00e9\n", null, true]}`))
	if got := canonical(number); got != `{"x":[1.0,1e+16,-0.5,1e-07,10,"é\n",null,true]}` {
		t.Errorf("canonical numbers = %s", got)
	}
	parse := func(text string) *pyjson.Object {
		o, err := pyjson.Parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return o.(*pyjson.Object)
	}
	base := parse(`{"requestId": "r", "question": "q", "packetDigest": "sha256:old"}`)
	digest := RequestDigest(base)
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		t.Fatalf("digest = %s", digest)
	}
	if RequestDigest(parse(`{"requestId": "r", "question": "q", "packetDigest": "sha256:other"}`)) != digest {
		t.Errorf("the top-level packetDigest must not change the digest")
	}
	if RequestDigest(parse(`{"requestId": "r", "question": "Another?", "packetDigest": "sha256:old"}`)) == digest {
		t.Errorf("a changed field must change the digest")
	}
	if RequestDigest(parse(`{"requestId": "r", "question": "q", "extra": {"packetDigest": "x"}}`)) == digest {
		t.Errorf("a nested packetDigest is content and must change the digest")
	}
	if base.Value("packetDigest") != "sha256:old" {
		t.Errorf("RequestDigest must not modify its argument")
	}
}

func TestDecideVerdict(t *testing.T) {
	s := func(v string) *string { return &v }
	cases := []struct {
		name     string
		mode     string
		failed   bool
		verdict  *string
		forced   bool
		want     string
		wantKnow bool
	}{
		{"supported", "DECISION_CHALLENGE", false, s("SUPPORTED"), false, "SUPPORTED", true},
		{"forced revise", "DECISION_CHALLENGE", false, s("SUPPORTED"), true, "REVISE", true},
		{"revise", "DECISION_CHALLENGE", false, s("REVISE"), false, "REVISE", true},
		{"unresolved verdict", "DECISION_CHALLENGE", false, s("UNRESOLVED"), false, "UNRESOLVED", true},
		{"junk verdict", "DECISION_CHALLENGE", false, s("MAYBE"), false, "UNRESOLVED", true},
		{"seat failed", "DECISION_CHALLENGE", true, s("SUPPORTED"), false, "UNRESOLVED", true},
		{"no adjudication", "DECISION_CHALLENGE", false, nil, false, "UNRESOLVED", true},
		{"blocker safe", "BLOCKER_CONSULT", false, s("CONTRACT_SAFE"), false, "CONTRACT_SAFE", true},
		{"blocker forced", "BLOCKER_CONSULT", false, s("CONTRACT_SAFE"), true, "AMENDMENT_REQUIRED", true},
		{"blocker none", "BLOCKER_CONSULT", false, nil, false, "INSUFFICIENT_EVIDENCE", true},
		{"unknown mode", "PACKET_ONLY", false, s("SUPPORTED"), false, "", false},
	}
	for _, c := range cases {
		got, known := DecideVerdict(c.mode, c.failed, c.verdict, c.forced)
		if got != c.want || known != c.wantKnow {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", c.name, got, known, c.want, c.wantKnow)
		}
	}
}

func TestSeatMixEveryArtifactHasSixDistinctLenses(t *testing.T) {
	if len(seatMix) != 16 {
		t.Errorf("artifact types = %d, want 16", len(seatMix))
	}
	want := append(append([]string(nil), helpfulStances...), challengingStances...)
	for artifact := range seatMix {
		mix, ok := SeatMix(artifact)
		if !ok || len(mix) != 6 {
			t.Errorf("%s: ok=%v len=%d", artifact, ok, len(mix))
			continue
		}
		lenses := map[string]bool{}
		for i, m := range mix {
			if m.Stance != want[i] {
				t.Errorf("%s: seat %d stance %s, want %s", artifact, i, m.Stance, want[i])
			}
			lenses[m.Lens] = true
		}
		if len(lenses) != 6 {
			t.Errorf("%s: %d distinct lenses, want 6", artifact, len(lenses))
		}
	}
	if _, ok := SeatMix("no-such-artifact"); ok {
		t.Errorf("an unknown artifact type must report false")
	}
	if got := LensID("red-team", "code", "Security/Reliability Reviewer"); got != "red-team/code:security-reliability-reviewer" {
		t.Errorf("LensID = %s", got)
	}
	if got := LensID("minimize", "plan", "  Q & A --- Lead! "); got != "minimize/plan:q-a-lead" {
		t.Errorf("LensID with punctuation = %s", got)
	}
}

func TestSeatRosterAndCommands(t *testing.T) {
	plain, err := SeatRoster("DECISION_CHALLENGE", nil)
	if err != nil || len(plain.Order) != 6 || plain.Adjudicator != hostSeat {
		t.Fatalf("plain roster = %#v, %v", plain, err)
	}
	for _, stance := range plain.Order {
		if plain.Seats[stance] != hostSeat {
			t.Errorf("%s must default to the host's subagent model, got %#v", stance, plain.Seats[stance])
		}
	}
	if SeatCommand(hostSeat, "in.md", "out.md", "high") != nil {
		t.Error("a host seat has no command line: the host launches its own subagent")
	}
	assigned, err := SeatRoster("DECISION_CHALLENGE", []SeatAssignment{
		{"all", "", "opus"}, {"red-team", "codex", ""}, {"minimize", "nim", "z-ai/glm-5.3-flash"}, {"adjudicator", "", "fable"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for stance, want := range map[string]Seat{
		"user-outcome": {"host opus", "opus", "host"},
		"red-team":     {"codex default", "default", "codex"},
		"minimize":     {"nim z-ai/glm-5.3-flash", "z-ai/glm-5.3-flash", "nim"},
	} {
		if assigned.Seats[stance] != want {
			t.Errorf("%s = %#v, want %#v", stance, assigned.Seats[stance], want)
		}
	}
	if assigned.Adjudicator != (Seat{"host fable", "fable", "host"}) {
		t.Errorf("adjudicator = %#v", assigned.Adjudicator)
	}
	blocker, _ := SeatRoster("BLOCKER_CONSULT", []SeatAssignment{{"minimize", "claude", ""}})
	if strings.Join(blocker.Order, ",") != "improvement-path,red-team,security-ops" || len(blocker.Seats) != 3 {
		t.Errorf("blocker roster = %#v", blocker)
	}
	for _, bad := range [][]SeatAssignment{{{"all", "ftp", ""}}, {{"nobody", "claude", ""}}, {{"red-team", "nim", ""}}} {
		if _, err := SeatRoster("DECISION_CHALLENGE", bad); err == nil {
			t.Errorf("%v must be refused", bad)
		}
	}
	if a, err := ParseSeatAssignment("red-team=:gpt-6"); err != nil || a != (SeatAssignment{"red-team", "", "gpt-6"}) {
		t.Errorf("model-only assignment = %#v, %v", a, err)
	}
	if _, err := ParseSeatAssignment("red-team="); err == nil {
		t.Error("an assignment with neither provider nor model must be refused")
	}
	commands := []struct {
		seat Seat
		want string
	}{
		{Seat{Model: "muse-wonder", Transport: "muse"}, "muse exec --model muse-wonder --disable-write --disable-shell --prompt-file in.md"},
		{Seat{Model: "default", Transport: "claude"}, "claude -p --permission-mode plan"},
		{Seat{Model: "gpt-6-astra", Transport: "codex"}, "codex exec -m gpt-6-astra -s read-only --skip-git-repo-check -"},
		{Seat{Model: "moonshotai/kimi", Transport: "nim"}, "legion council nim-seat --model moonshotai/kimi --prompt-file in.md --out out.md --reasoning-effort high"},
	}
	for _, c := range commands {
		if got := strings.Join(SeatCommand(c.seat, "in.md", "out.md", "high"), " "); got != c.want {
			t.Errorf("SeatCommand = %s, want %s", got, c.want)
		}
	}
	if SeatCommand(Seat{Transport: "ftp"}, "a", "b", "low") != nil {
		t.Errorf("an unknown transport has no command")
	}
}

func TestSeatsCommandAssignments(t *testing.T) {
	file := filepath.Join(t.TempDir(), "seats.json")
	if err := os.WriteFile(file, []byte(`{"all": {"provider": "claude"}, "adjudicator": {"provider": "codex", "model": "gpt-6-astra"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	deps := Deps{Lookup: func(name string) (string, bool) {
		if name == seatsFileEnv {
			return file, true
		}
		return "", false
	}}
	got := runCLI(t, deps, "seats", "--mode", "DEBATE", "--seat", "red-team=:claude-fable-5-1", "--seat", "minimize=host")
	if got.code != 0 {
		t.Fatalf("seats: %s", got.golden())
	}
	for _, want := range []string{
		`"improvement-path": {\n      "name": "claude default",\n      "model": "default",\n      "transport": "claude"`,
		`"red-team": {\n      "name": "claude claude-fable-5-1"`,
		`"minimize": {\n      "name": "Host default",\n      "model": "default",\n      "transport": "host"`,
		`"adjudicator": {\n    "name": "codex gpt-6-astra"`,
	} {
		if !strings.Contains(got.out, strings.ReplaceAll(want, `\n`, "\n")) {
			t.Errorf("seats output lacks %s:\n%s", want, got.out)
		}
	}
	if bad := runCLI(t, Deps{}, "seats", "--seat", "red-team=ftp"); bad.code != 2 || !strings.Contains(bad.err, "unknown provider ftp") {
		t.Errorf("unknown provider: %s", bad.golden())
	}
}

func payloadFor(t *testing.T, lens, packet string) string {
	t.Helper()
	return BuildSeatPayload("Review blind.", lens, packet, "Stance text.", "Card text.", "Rubric text.")
}

func TestCheckIsolationNegativePaths(t *testing.T) {
	packet := `{"question": "q"}`
	a := payloadFor(t, "red-team/code:lead-architect", packet)
	b := payloadFor(t, "minimize/code:senior-developer", packet)
	if errs := CheckIsolation([]string{a, b}); len(errs) != 0 {
		t.Fatalf("a clean pair has defects: %v", errs)
	}
	cases := []struct {
		name     string
		payloads []string
		want     string
	}{
		{"one payload", []string{a}, "isolation needs at least two seat payloads"},
		{"repeated lens", []string{a, a}, "payload 2 repeats lens red-team/code:lead-architect"},
		{"different packets", []string{a, payloadFor(t, "minimize/code:senior-developer", `{"question": "other"}`)}, "seat payloads do not share one identical packet"},
		{"record fields", []string{a, payloadFor(t, "minimize/code:senior-developer", `{"question": "q", "outcome": "x", "lane": 1}`)}, "payload 2 packet carries seat or record fields outcome,lane"},
		{"mentions peer lens", []string{a, strings.Replace(b, "Card text.", "see red-team/code:lead-architect", 1)}, "payload 2 mentions the lens of payload 1"},
		{"reply field", []string{a, payloadFor(t, "minimize/code:senior-developer", `{"top_concern": "x"}`)}, "payload 2 packet carries a seat reply field top_concern"},
		{"missing section", []string{a, strings.Replace(b, "=== RUBRIC ===", "=== OTHER ===", 1)}, "payload 2 has 0 RUBRIC sections"},
		{"no lens", []string{a, strings.Replace(b, "LENS: ", "lens ", 1)}, "payload 2 names no lens"},
	}
	for _, c := range cases {
		errs := CheckIsolation(c.payloads)
		if !contains(errs, c.want) {
			t.Errorf("%s: defects %q do not include %q", c.name, errs, c.want)
		}
	}
}

func TestExtractCard(t *testing.T) {
	text := "# Lenses\n\n## Lead Architect  \nOwns structure.\nSecond line.\n\n## QA/Test Lead\nTests.\n"
	card, ok := ExtractCard(text, "  lead architect ")
	if !ok || card != "## Lead Architect  \nOwns structure.\nSecond line." {
		t.Errorf("card = %q ok=%v", card, ok)
	}
	last, ok := ExtractCard(text, "QA/Test Lead")
	if !ok || last != "## QA/Test Lead\nTests." {
		t.Errorf("last card = %q ok=%v", last, ok)
	}
	if _, ok := ExtractCard(text, "Nobody"); ok {
		t.Errorf("a missing card must report false")
	}
}

func TestValidatePacketDurableAndTemplate(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "packet-inline.md"))
	if err != nil {
		t.Fatal(err)
	}
	inline := string(data)
	durable := strings.Replace(inline, "**Packet path:** INLINE", "**Packet path:** /work/packets/review.md", 1)
	if errs := ValidatePacket(durable, "/work/packets/review.md", false, false, false); len(errs) != 0 && !onlyAbsPathDefects(errs) {
		t.Errorf("a durable packet with a matching path has defects: %v", errs)
	}
	cases := []struct {
		name     string
		text     string
		path     string
		inline   bool
		template bool
		want     string
	}{
		{"path mismatch", durable, "/work/packets/other.md", false, false, "declared Packet path does not match validated file"},
		{"scratch storage", strings.Replace(inline, "INLINE", "/work/scratch/review.md", 1), "/work/scratch/review.md", false, false, "durable packet cannot use temporary/cache/review-run storage"},
		{"not markdown", strings.Replace(inline, "INLINE", "/work/packets/review.txt", 1), "/work/packets/review.txt", false, false, "durable packet must be Markdown"},
		{"inline needs INLINE", durable, "/work/packets/review.md", true, false, "inline packet must declare Packet path INLINE"},
		{"unfilled placeholder", strings.Replace(inline, "All files kept.", "{{CONCRETE_END_STATE}}", 1), "", true, false, "unfilled placeholder remains"},
		{"no verdicts", strings.ReplaceAll(inline, "REVISE_PACKET", "OTHER"), "", true, false, "response contract lacks required verdict values"},
		{"thin evidence", strings.Replace(inline, "pack.sh: line 12: cp: cannot stat 'a.txt': No such file or directory; exit status 1 after the third retry attempt.", "short", 1), "", true, false, "Evidence Bundle requires substantive embedded evidence"},
		{"private key", inline + "\n-----BEGIN RSA PRIVATE KEY-----\n", "", true, false, "possible secret detected: private key"},
		{"template skips content checks", strings.Replace(inline, "INLINE", "{{X}}", 1), "", true, true, ""},
	}
	for _, c := range cases {
		errs := ValidateExternalReviewPacket(c.text, c.path, c.inline, c.template, false)
		if c.want != "" && !contains(errs, c.want) {
			t.Errorf("%s: defects %q do not include %q", c.name, errs, c.want)
		}
		if c.template && len(errs) != 0 {
			t.Errorf("%s: a template self-check must only check headings and labels, got %v", c.name, errs)
		}
	}
	if errs := ValidateExternalReviewPacket("no mode here", "", true, false, false); len(errs) != 1 || !strings.HasPrefix(errs[0], "Mode must be PACKET_ONLY") {
		t.Errorf("a packet without the mode line fails at once: %v", errs)
	}
	if errs := ValidatePacket(strings.Replace(inline, "## 4. Current System & State", "", 1), "", true, true, false); !contains(errs, "missing or out-of-order heading: ## 4. Current System & State") {
		t.Errorf("a missing heading must be reported: %v", errs)
	}
	if value, found := labelValue("intro\n- **Audience:**", "**Audience:**"); !found || value != "" {
		t.Errorf("a label at the end of the text is empty: %q %v", value, found)
	}
	if errs := ValidatePacket(strings.Replace(inline, "- **Audience:** outside reviewer\n", "", 1), "", true, true, false); !contains(errs, "missing label: **Audience:**") {
		t.Errorf("a missing label must be reported: %v", errs)
	}
}

func onlyAbsPathDefects(errs []string) bool {
	for _, e := range errs {
		if e != "durable packet validator requires absolute file path" {
			return false
		}
	}
	return true
}

func TestValidateRecordFieldsWithoutRequest(t *testing.T) {
	data, _ := os.ReadFile(filepath.Join("testdata", "record-valid.json"))
	v, err := pyjson.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	record := v.(*pyjson.Object)
	errs := ValidateRecordFields(record, nil)
	if !contains(errs, "$.request is required to verify packet digest") || !contains(errs, "$.integrity.digestVerified cannot be accepted without a matching request digest") {
		t.Errorf("a record without a request must fail digest verification: %v", errs)
	}
	record.Set("mode", "PACKET_ONLY")
	if errs := ValidateRecordFields(record, nil); !contains(errs, "$.mode PACKET_ONLY cannot produce a CouncilRecord") {
		t.Errorf("PACKET_ONLY must be refused: %v", errs)
	}
}

func TestSchemaWalk(t *testing.T) {
	schema := mustParse(t, `{"type": "object", "additionalProperties": false, "required": ["a"], "properties": {
		"a": {"type": ["string", "null"], "minLength": 2, "pattern": "^x\\d+$"},
		"n": {"type": "number", "minimum": 1, "maximum": 2.5},
		"k": {"const": 2},
		"e": {"enum": [1, "b"]},
		"l": {"type": "array", "items": {"type": "integer"}}}}`)
	cases := []struct {
		doc  string
		want []string
	}{
		{`{"a": "x1"}`, nil},
		{`{"a": null}`, nil},
		{`{}`, []string{"$.a is required"}},
		{`{"a": 5}`, []string{"$.a has the wrong type"}},
		{`{"a": "x"}`, []string{"$.a is shorter than 2", "$.a does not match ^x\\d+$"}},
		{`{"a": "x1\n"}`, nil},
		{`{"a": "x1", "n": 0.5}`, []string{"$.n is below 1"}},
		{`{"a": "x1", "n": 3}`, []string{"$.n is above 2.5"}},
		{`{"a": "x1", "n": true}`, []string{"$.n has the wrong type"}},
		{`{"a": "x1", "k": 3}`, []string{"$.k must equal 2"}},
		{`{"a": "x1", "k": 2.0}`, nil},
		{`{"a": "x1", "e": 1.0}`, nil},
		{`{"a": "x1", "e": "c"}`, []string{"$.e is not an allowed value"}},
		{`{"a": "x1", "l": [1, "z", 2.5]}`, []string{"$.l[1] has the wrong type", "$.l[2] has the wrong type"}},
		{`{"a": "x1", "zz": 1, "yy": 2}`, []string{"$.zz is not an allowed property", "$.yy is not an allowed property"}},
	}
	for _, c := range cases {
		got := ValidateAgainstSchema(mustParse(t, c.doc), schema)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: got %q, want %q", c.doc, got, c.want)
		}
	}
	if got := ValidateAgainstSchema(mustParse(t, `{"a": 1}`), mustParse(t, `{"type": []}`)); len(got) != 1 {
		t.Errorf("an empty type list matches nothing: %v", got)
	}
	if got := ValidateAgainstSchema(mustParse(t, `"x"`), mustParse(t, `{"pattern": "(?=x)"}`)); len(got) != 0 {
		t.Errorf("a pattern Go cannot compile is ignored: %v", got)
	}
}

func mustParse(t *testing.T, text string) any {
	t.Helper()
	v, err := pyjson.Parse([]byte(text))
	if err != nil {
		t.Fatalf("parse %s: %v", text, err)
	}
	return v
}

func TestUsageAndExitStatus(t *testing.T) {
	cases := []struct {
		name string
		args []string
		code int
		err  string
	}{
		{"no arguments", nil, 2, ""},
		{"help", []string{"--help"}, 0, ""},
		{"unknown command", []string{"nonsense"}, 2, "error: unknown command nonsense\nusage: legion council <digest|"},
		{"digest without argument", []string{"digest"}, 2, "error: expected one argument <file|->"},
		{"digest missing file", []string{"digest", "no-such-file.json"}, 2, "error: cannot read no-such-file.json: [Errno 2] No such file or directory: 'no-such-file.json'"},
		{"lens arity", []string{"lens", "a", "b"}, 2, "error: usage: legion council lens <stance> <domain> <role>"},
		{"mix arity", []string{"mix"}, 2, "error: usage: legion council mix <artifact-type>"},
		{"seats bad flag", []string{"seats", "--bogus"}, 2, "error: usage: legion council seats"},
		{"seats bad mode", []string{"seats", "--mode", "PACKET_ONLY"}, 2, "error: mode must be DECISION_CHALLENGE, BLOCKER_CONSULT, DEBATE or IDEATE"},
		{"validate-record needs path", []string{"validate-record"}, 2, "error: record path is required"},
		{"validate-record dangling flag", []string{"validate-record", "r.json", "--request"}, 2, "error: --request needs a path"},
		{"validate-record extra", []string{"validate-record", "a.json", "b.json"}, 2, "error: unexpected argument b.json"},
		{"validate-packet needs path", []string{"validate-packet", "--inline"}, 2, "error: packet path is required"},
		{"validate-packet missing", []string{"validate-packet", "no-such.md"}, 2, "FAIL: packet file not found: no-such.md"},
		{"isolation arity", []string{"check-isolation", "one"}, 2, "error: usage: legion council check-isolation"},
		{"seat-payload no args", []string{"seat-payload"}, 2, "legion council seat-payload: error: the following arguments are required: --instructions, --packet, --stance"},
		{"nim-seat bad choice", []string{"nim-seat", "--model", "m", "--prompt-file", "p", "--out", "o", "--reasoning-effort", "huge"}, 2, "argument --reasoning-effort: invalid choice: 'huge' (choose from 'low', 'high', 'max')"},
		{"nim-seat bad int", []string{"nim-seat", "--model", "m", "--prompt-file", "p", "--out", "o", "--max-tokens", "many"}, 2, "argument --max-tokens: invalid int value: 'many'"},
		{"nim-seat zero", []string{"nim-seat", "--model", "m", "--prompt-file", "p", "--out", "o", "--timeout-secs", "0"}, 2, "error: --max-tokens and --timeout-secs must be positive integers"},
		{"nim-seat dangling", []string{"nim-seat", "--model"}, 2, "argument --model: expected one argument"},
		{"nim-seat unrecognized", []string{"nim-seat", "--model", "m", "--prompt-file", "p", "--out", "o", "extra"}, 2, "unrecognized arguments: extra"},
		{"nim-seat ambiguous", []string{"nim-seat", "--m", "x"}, 2, "ambiguous option: --m could match --model, --max-tokens"},
	}
	for _, c := range cases {
		got := runCLI(t, Deps{PluginRoot: "."}, c.args...)
		if got.code != c.code || !strings.Contains(got.err, c.err) {
			t.Errorf("%s: code=%d stderr=%q, want code %d and stderr containing %q", c.name, got.code, got.err, c.code, c.err)
		}
	}
	help := runCLI(t, Deps{}, "nim-seat", "-h")
	if help.code != 0 || !strings.HasPrefix(help.out, "usage: legion council nim-seat") {
		t.Errorf("nim-seat -h: %#v", help)
	}
	if usage := runCLI(t, Deps{}); !strings.HasPrefix(usage.out, "usage: legion council <digest|validate-record|validate-packet|nim-seat|lens|mix|seats|seat-payload|check-isolation|boundaries|board|check-quotes|brain-fetch|brain-check|brain-sources|brain-add|cruxes|debate-payload|debate-result|debate-events|validate-debate|ideas-payload|ideas-result|ideas-events|validate-ideas|record-dir> [args]") {
		t.Errorf("usage line = %q", usage.out)
	}
}

func TestReadTextNormalizesLineEndings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crlf.txt")
	if err := os.WriteFile(path, []byte("a\r\nb\rc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readText(path)
	if err != nil || got != "a\nb\nc\n" {
		t.Errorf("readText = %q, %v", got, err)
	}
	if err := os.WriteFile(path, []byte{0xff, 0xfe, 'a'}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readText(path); err == nil {
		t.Errorf("invalid UTF-8 must be an error")
	}
}

func TestDigestFromStdin(t *testing.T) {
	deps := Deps{Stdin: strings.NewReader(`{"requestId": "r", "packetDigest": "x"}`)}
	got := runCLI(t, deps, "digest", "-")
	want := RequestDigest(mustParse(t, `{"requestId": "r"}`))
	if got.code != 0 || strings.TrimSpace(got.out) != want {
		t.Errorf("digest from stdin: %#v, want %s", got, want)
	}
	bad := runCLI(t, Deps{Stdin: strings.NewReader(`{"a": `)}, "digest", "-")
	if bad.code != 2 || !strings.Contains(bad.err, "error: cannot read -: Expecting value: line 1 column 7 (char 6)") {
		t.Errorf("malformed stdin: %#v", bad)
	}
}

// fakeStream is an HTTP transport that serves a fixed reply.
type fakeStream struct {
	status  int
	body    string
	chunks  []string
	handler func(req *http.Request) (*http.Response, error)
	last    *http.Request
	sent    string
}

func (f *fakeStream) Do(req *http.Request) (*http.Response, error) {
	f.last = req
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		f.sent = string(b)
	}
	if f.handler != nil {
		return f.handler(req)
	}
	body := f.body
	if f.chunks != nil {
		body = strings.Join(f.chunks, "")
	}
	return &http.Response{StatusCode: f.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func nimDeps(t *testing.T, doer HTTPDoer, env map[string]string) Deps {
	t.Helper()
	return Deps{
		HTTP:   doer,
		Lookup: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		Credential: func(string) string {
			return ""
		},
	}
}

func nimArgs(dir string, extra ...string) []string {
	args := []string{"nim-seat", "--model", "z-ai/glm-5.3", "--prompt-file", filepath.Join(dir, "prompt.md"), "--out", filepath.Join(dir, "reply.md")}
	return append(args, extra...)
}

func writePrompt(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "prompt.md"), []byte("Review this."), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNimSeatSuccess(t *testing.T) {
	dir := writePrompt(t)
	stream := &fakeStream{status: 200, chunks: []string{
		"data: {\"model\": \"z-ai/glm-5.3\", \"choices\": [{\"delta\": {\"reasoning_content\": \"think \"}}]}\n\n",
		"data: {\"choices\": [{\"delta\": {\"content\": \"Hel\"}}]}\ndata: {\"choices\": [{\"delta\": {\"content\": \"lo\\u00e9\"}, \"finish_reason\": \"stop\"}]}\n",
		"data: not json\n: comment\ndata: [DONE]\n",
	}}
	clock := time.Unix(1_700_000_000, 0)
	deps := nimDeps(t, stream, map[string]string{"NIM_API_KEY": " nim-secret "})
	deps.Now = func() time.Time { clock = clock.Add(250 * time.Millisecond); return clock }
	got := runCLI(t, deps, nimArgs(dir, "--reasoning-effort", "high", "--max-tokens", "100")...)
	if got.code != 0 {
		t.Fatalf("code=%d out=%s err=%s", got.code, got.out, got.err)
	}
	want := `{"requestedModel": "z-ai/glm-5.3", "reportedModel": "z-ai/glm-5.3", "finishReason": "stop", "contentChars": 6, "reasoningChars": 6, "firstTokenSecs": 0.25, "totalSecs": 0.5, "httpStatus": 200, "skippedLines": 1}` + "\n"
	if got.out != want {
		t.Errorf("status =\n%s\nwant\n%s", got.out, want)
	}
	if content, _ := os.ReadFile(filepath.Join(dir, "reply.md")); string(content) != "Hello\u00e9" {
		t.Errorf("reply = %q", content)
	}
	if reasoning, _ := os.ReadFile(filepath.Join(dir, "reply.md.reasoning")); string(reasoning) != "think " {
		t.Errorf("reasoning = %q", reasoning)
	}
	if stream.last.Header.Get("Authorization") != "Bearer nim-secret" || stream.last.Header.Get("Accept") != "text/event-stream" || stream.last.URL.Host != "integrate.api.nvidia.com" {
		t.Errorf("request = %s %v", stream.last.URL, stream.last.Header)
	}
	if !strings.Contains(stream.sent, `"stream": true`) || !strings.Contains(stream.sent, `"reasoning_effort": "high"`) || !strings.Contains(stream.sent, `"max_tokens": 100`) {
		t.Errorf("request body = %s", stream.sent)
	}
}

func TestNimSeatFailures(t *testing.T) {
	cases := []struct {
		name      string
		doer      *fakeStream
		env       map[string]string
		wantCode  int
		wantInOut string
		wantErr   string
		partial   string
	}{
		{"http error redacts the key", &fakeStream{status: 401, body: "bad key nim-secret rejected"}, map[string]string{"NVIDIA_API_KEY": "nim-secret"},
			1, `"error": "HTTP 401: bad key [redacted] rejected"`, "", ""},
		{"transport error", &fakeStream{handler: func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF }}, map[string]string{"NIM_API_KEY": "k"},
			1, `"error": "request failed: unexpected EOF"`, "", ""},
		{"stream error keeps partial text", &fakeStream{status: 200, body: "data: {\"choices\": [{\"delta\": {\"content\": \"half\"}}]}\ndata: {\"error\": {\"message\": \"overloaded\"}}\n"},
			map[string]string{"NIM_API_KEY": "k"}, 1, `"error": "overloaded"`, "", "half"},
		{"empty content", &fakeStream{status: 200, body: "data: [DONE]\n"}, map[string]string{"NIM_API_KEY": "k"},
			1, `"error": "empty content"`, "", ""},
		{"no key", &fakeStream{status: 200, body: ""}, nil, 2, `{"requestedModel": "z-ai/glm-5.3", "error": "NIM_API_KEY unavailable"}`,
			"error: NIM_API_KEY or NVIDIA_API_KEY not found in the environment or the OS credential store", ""},
	}
	for _, c := range cases {
		dir := writePrompt(t)
		got := runCLI(t, nimDeps(t, c.doer, c.env), nimArgs(dir)...)
		if got.code != c.wantCode || !strings.Contains(got.out, c.wantInOut) || !strings.Contains(got.err, c.wantErr) {
			t.Errorf("%s: code=%d out=%s err=%s", c.name, got.code, got.out, got.err)
		}
		partial, err := os.ReadFile(filepath.Join(dir, "reply.md.partial"))
		if c.partial != "" && string(partial) != c.partial {
			t.Errorf("%s: partial = %q, %v", c.name, partial, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "reply.md")); err == nil {
			t.Errorf("%s: a failed seat must not write the reply file", c.name)
		}
	}
	missing := runCLI(t, nimDeps(t, &fakeStream{status: 200}, map[string]string{"NIM_API_KEY": "k"}),
		"nim-seat", "--model", "m", "--prompt-file", filepath.Join(t.TempDir(), "absent.md"), "--out", "o")
	if missing.code != 2 || !strings.Contains(missing.err, "error: cannot read ") || !strings.Contains(missing.err, "[Errno 2] No such file or directory") {
		t.Errorf("missing prompt file: %#v", missing)
	}
}

func TestNimSeatTimeout(t *testing.T) {
	dir := writePrompt(t)
	blocked := &fakeStream{handler: func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, context.DeadlineExceeded
	}}
	got := runCLI(t, nimDeps(t, blocked, map[string]string{"NIM_API_KEY": "k"}), nimArgs(dir, "--timeout-secs", "1")...)
	if got.code != 1 || !strings.Contains(got.out, `"error": "timeout after 1s"`) {
		t.Errorf("timeout: code=%d out=%s", got.code, got.out)
	}
}

func TestSSEAccumulatorSplitsAcrossChunks(t *testing.T) {
	var acc sseAccumulator
	stream := "data: {\"choices\": [{\"delta\": {\"content\": \"ab\"}}]}\r\ndata: {\"choices\": [{\"delta\": {\"reasoning\": \"r\", \"content\": \"cd\"}}]}\n\ndata: [DONE]\n"
	grew := 0
	for i := 0; i < len(stream); i += 7 {
		end := i + 7
		if end > len(stream) {
			end = len(stream)
		}
		if acc.push([]byte(stream[i:end])) {
			grew++
		}
	}
	acc.finish()
	if acc.content != "abcd" || acc.reasoning != "r" || !acc.done || grew != 2 {
		t.Errorf("content=%q reasoning=%q done=%v grew=%d", acc.content, acc.reasoning, acc.done, grew)
	}
	var tail sseAccumulator
	tail.push([]byte("data: {\"model\": \"m\", \"error\": {\"message\": \"" + strings.Repeat("x", 400) + "\"}}"))
	tail.finish()
	if !tail.hasModel || tail.model != "m" || len(tail.streamError) != 300 {
		t.Errorf("a last line without a newline must be read at finish: %#v", tail)
	}
	var odd sseAccumulator
	odd.push([]byte("data: {\"error\": 5}\ndata: [1]\ndata: {\"choices\": 3}\n"))
	if odd.streamError != "stream error" || odd.skipped != 1 {
		t.Errorf("odd chunks: error=%q skipped=%d", odd.streamError, odd.skipped)
	}
}

func TestRedactAndRound(t *testing.T) {
	if got := redact("token abc and abc", "abc"); got != "token [redacted] and [redacted]" {
		t.Errorf("redact = %s", got)
	}
	if got := redact(strings.Repeat("y", 700), ""); len(got) != 600 {
		t.Errorf("redact must cut to 600, got %d", len(got))
	}
	if roundSecs(1.23456) != 1.235 || roundSecs(0.0004) != 0 {
		t.Errorf("roundSecs wrong: %v %v", roundSecs(1.23456), roundSecs(0.0004))
	}
}

func TestPluginRootResolution(t *testing.T) {
	claude, legion, other, repo := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	mkdirs(t, filepath.Join(claude, "skills", "council"), filepath.Join(legion, "skills", "council"), filepath.Join(repo, "skills", "council"), filepath.Join(repo, "bin"))
	exe := func() (string, error) { return filepath.Join(repo, "bin", "lg-council"), nil }
	env := func(values map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := values[k]; return v, ok }
	}
	d := &Deps{Executable: exe, Lookup: env(map[string]string{"CLAUDE_PLUGIN_ROOT": claude})}
	if d.pluginRoot() != claude {
		t.Errorf("CLAUDE_PLUGIN_ROOT must be used, got %s", d.pluginRoot())
	}
	d.Lookup = env(map[string]string{"LEGION_PLUGIN_ROOT": legion, "CLAUDE_PLUGIN_ROOT": claude})
	if d.pluginRoot() != legion {
		t.Errorf("LEGION_PLUGIN_ROOT must win, got %s", d.pluginRoot())
	}
	d.Lookup = env(map[string]string{"LEGION_PLUGIN_ROOT": other, "CLAUDE_PLUGIN_ROOT": claude})
	if d.pluginRoot() != claude {
		t.Errorf("a LEGION_PLUGIN_ROOT without council assets must fall through to CLAUDE_PLUGIN_ROOT, got %s", d.pluginRoot())
	}
	d.Lookup = env(map[string]string{"LEGION_PLUGIN_ROOT": other, "CLAUDE_PLUGIN_ROOT": other})
	if d.pluginRoot() != repo {
		t.Errorf("another plugin's root must not win over the executable's assets, got %s", d.pluginRoot())
	}
}

func TestPySplitExtAndNormalized(t *testing.T) {
	for in, want := range map[string]string{"a.md": ".md", ".md": "", "a.b.MD": ".MD", "dir.d/file": "", "x": "", "a..md": ".md"} {
		if got := pySplitExt(in); got != want {
			t.Errorf("pySplitExt(%q) = %q, want %q", in, got, want)
		}
	}
	if got := normalized(" `C:\\Work\\Packets\\` ", true); got != "c:/work/packets" {
		t.Errorf("normalized drive path = %s", got)
	}
	if got := normalized("/a/b/", false); !strings.HasSuffix(got, "/a/b") {
		t.Errorf("normalized posix path = %s", got)
	}
}
