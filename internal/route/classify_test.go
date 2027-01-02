package route

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type goldenRow struct {
	Prompt string `json:"prompt"`
	Route  struct {
		Role       *string `json:"role"`
		Intent     string  `json:"intent"`
		Risk       string  `json:"risk"`
		Conditions struct {
			Domain       string `json:"domain"`
			CriticalPath bool   `json:"critical_path"`
			Failure      bool   `json:"failure"`
		} `json:"conditions"`
		Why       string `json:"why"`
		TierUsed  int    `json:"tier_used"`
		Abstained bool   `json:"abstained"`
	} `json:"route"`
}

// TestClassifyMatchesGolden compares every route (tier 0, no facts) with the
// recorded one. The rows came from the Python classifier; those of a routine
// design were changed by hand when Sage stopped taking every design.
func TestClassifyMatchesGolden(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatalf("DefaultRules: %v", err)
	}
	f, err := os.Open("testdata/route_golden.jsonl")
	if err != nil {
		t.Fatalf("open golden: %v", err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		var row goldenRow
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatalf("golden row: %v", err)
		}
		got, err := Classify(row.Prompt, Config{}, rules, Facts{})
		if err != nil {
			t.Fatalf("Classify(%q): %v", row.Prompt, err)
		}
		wantRole := ""
		if row.Route.Role != nil {
			wantRole = *row.Route.Role
		}
		if got.Role != wantRole || got.Intent != row.Route.Intent || got.Risk != row.Route.Risk ||
			got.Conditions.Domain != row.Route.Conditions.Domain ||
			got.Conditions.CriticalPath != row.Route.Conditions.CriticalPath ||
			got.Conditions.Failure != row.Route.Conditions.Failure ||
			got.Why != row.Route.Why || got.TierUsed != row.Route.TierUsed || got.Abstained != row.Route.Abstained {
			t.Errorf("prompt %q:\n got  role=%q intent=%s risk=%s cond=%+v why=%q tier=%d abstained=%v\n want role=%q intent=%s risk=%s cond=%+v why=%q tier=%d abstained=%v",
				row.Prompt, got.Role, got.Intent, got.Risk, got.Conditions, got.Why, got.TierUsed, got.Abstained,
				wantRole, row.Route.Intent, row.Route.Risk, row.Route.Conditions, row.Route.Why, row.Route.TierUsed, row.Route.Abstained)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan golden: %v", err)
	}
}

func TestCleanPath(t *testing.T) {
	cases := []struct{ in, want string }{
		{`C:\repo\src\a.go`, "repo/src/a.go"},
		{"./src/x.go", "src/x.go"},
		{"`src/x.go`", "src/x.go"},
		{"/abs/path.go", "abs/path.go"},
		{"", ""},
	}
	for _, c := range cases {
		if got := cleanPath(c.in); got != c.want {
			t.Errorf("cleanPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCriticalPathGlobs(t *testing.T) {
	cases := []struct {
		path string
		cfg  Config
		want bool
	}{
		{"db/migrations/001.sql", Config{}, true},
		{"src/auth/session.go", Config{}, true},
		{`src\auth\session.go`, Config{}, true},
		{"src/app.go", Config{}, false},
		{"", Config{}, false},
		{"src/payments/x.go", Config{CriticalPaths: []string{}}, false},
		{"src/custom/x.go", Config{CriticalPaths: []string{"src/custom/**"}}, true},
	}
	for _, c := range cases {
		if got := isCriticalPath(c.path, c.cfg); got != c.want {
			t.Errorf("isCriticalPath(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestDepthAtEdit(t *testing.T) {
	cases := []struct{ path, want string }{
		{"docs/readme.md", "L0"},
		{"src/main.go", "L1"},
		{"db/migrations/002.sql", "L3"},
		{"assets/logo.png", "L0"},
	}
	for _, c := range cases {
		if got := DepthAtEdit(c.path, Config{}); got != c.want {
			t.Errorf("DepthAtEdit(%q) = %s, want %s", c.path, got, c.want)
		}
	}
}

func TestDepthFromDiff(t *testing.T) {
	cases := []struct {
		name   string
		paths  []string
		lines  int
		pkgs   []string
		newDep bool
		pubAPI bool
		want   string
	}{
		{"no paths", nil, 0, nil, false, false, "L0"},
		{"docs only small", []string{"README.md"}, 3, nil, false, false, "L0"},
		{"one code file", []string{"a/x.go"}, 5, []string{"a"}, false, false, "L1"},
		{"two packages", []string{"a/x.go"}, 5, []string{"a", "b"}, false, false, "L2"},
		{"three packages", []string{"a/x.go"}, 5, []string{"a", "b", "c"}, false, false, "L3"},
		{"new dependency", []string{"a/x.go"}, 5, []string{"a"}, true, false, "L2"},
		{"critical path", []string{"db/migrations/1.sql"}, 1, nil, false, false, "L3"},
	}
	for _, c := range cases {
		if got := DepthFromDiff(c.paths, c.lines, c.pkgs, c.newDep, c.pubAPI, Config{}); got != c.want {
			t.Errorf("%s: DepthFromDiff = %s, want %s", c.name, got, c.want)
		}
	}
}

func TestCheckRouteNegative(t *testing.T) {
	valid := makeRoute("alchemist", "do", "L1", "engineering", false, false, "bounded change", 0)
	if problems := CheckRoute(valid); len(problems) != 0 {
		t.Errorf("valid route reported problems: %v", problems)
	}
	bad := Route{Role: "", Intent: "do", Risk: "L0", Conditions: Conditions{Domain: "other"}, Abstained: false}
	if problems := CheckRoute(bad); !contains(problems, "role and abstained disagree") {
		t.Errorf("abstain mismatch not reported: %v", problems)
	}
	unknown := Route{Role: "arcane", Intent: "do", Risk: "L0", Conditions: Conditions{Domain: "other"}}
	if problems := CheckRoute(unknown); !contains(problems, "role") {
		t.Errorf("unknown role not reported: %v", problems)
	}
}

func TestRouteLine(t *testing.T) {
	r := Route{Role: "", Intent: "do", Risk: "L0", Conditions: Conditions{Domain: "other"}}
	if got, want := RouteLine(r), "legion route: role=none; intent=do; risk=L0; domain=other"; got != want {
		t.Errorf("RouteLine = %q, want %q", got, want)
	}
	r = Route{Role: "scout", Intent: "do", Risk: "L0", Conditions: Conditions{Domain: "engineering", CriticalPath: true, Failure: true}}
	if got, want := RouteLine(r), "legion route: role=scout; intent=do; risk=L0; domain=engineering; critical_path; failure"; got != want {
		t.Errorf("historical failure must report flags without selecting Debug: %q, want %q", got, want)
	}
	r.Skill = failureSkill
	if got, want := RouteLine(r), "legion route: role=scout; intent=do; risk=L0; domain=engineering; critical_path; failure; skill=legion:debug"; got != want {
		t.Errorf("explicitly selected Debug must be preserved: %q, want %q", got, want)
	}
	r.Skill = ""
	r.Conditions.Domain = "writing"
	if got := RouteLine(r); !strings.HasSuffix(got, "; failure") || strings.Contains(got, "skill=") {
		t.Errorf("historical writing failure must not select a method: %q", got)
	}
}

func TestTrimWhy(t *testing.T) {
	short := "short reason"
	if got := trimWhy(short); got != short {
		t.Errorf("trimWhy changed a short reason: %q", got)
	}
	long := strings.Repeat("a", 250)
	got := trimWhy(long)
	if RuneLen(got) != whyMax || !strings.HasSuffix(got, "~") {
		t.Errorf("trimWhy(long) len=%d suffix=%q", RuneLen(got), got[len(got)-1:])
	}
}

func TestIsTyped(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"fix the parser", true},
		{"", false},
		{"   ", false},
		{"<system-reminder>context</system-reminder>", false},
		{"Generate 0 to 3 hyperpersonalized suggestions now", false},
	}
	for _, c := range cases {
		if got := IsTyped(c.in); got != c.want {
			t.Errorf("IsTyped(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestCheckRulesAcceptsShippedRules(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatalf("DefaultRules: %v", err)
	}
	if problems := CheckRules(rules); len(problems) != 0 {
		t.Errorf("shipped rules report problems: %v", problems)
	}
	if _, err := LoadRules([]byte("{not json")); err == nil {
		t.Errorf("LoadRules accepted malformed JSON")
	}
}

// The lead must choose the qualification method rather than diagnose an old
// unrelated task/branch failure. This is advisory; QA is not a role.
func TestQualificationIntentBeatsFailureHistory(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{
		"No, you will test and close the 238.",
		"Please qualify the installed build on both machines.",
		"Qualify the 238.",
		"Run declared Go journeys through right-ctl.",
		"QA the actual app against the accepted journeys.",
		"Test the integrated app and verify the observed UX.",
		"/qa",
		"/legion:qa",
		"<command-name>/legion:qa</command-name>declared journeys",
	} {
		for _, facts := range []Facts{{}, {Failure: true}} {
			got, err := Classify(prompt, Config{}, rules, facts)
			if err != nil {
				t.Fatal(err)
			}
			line := RouteLine(got)
			if MethodHint(got) != qaSkill || !strings.Contains(line, "skill=legion:qa") ||
				strings.Contains(line, "skill=legion:debug") || got.Role != "" || got.Intent != "do" ||
				got.Conditions.Domain != "engineering" || got.Conditions.Failure != facts.Failure {
				t.Errorf("prompt %q facts %+v: %+v; %q", prompt, facts, got, line)
			}
			if problems := CheckRoute(got); len(problems) != 0 {
				t.Errorf("invalid QA route: %v", problems)
			}
		}
	}
}

func TestCanonicalTestAliases(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{"/test", "/test-author", "/qa test-author", "/legion:tdd", "/legion:regression"} {
		got, err := Classify(prompt, Config{}, rules, Facts{})
		if err != nil {
			t.Fatalf("%q: %v", prompt, err)
		}
		if MethodHint(got) != "legion:test" {
			t.Errorf("%q: method=%q, want legion:test", prompt, MethodHint(got))
		}
	}
}

func TestQualificationRoutingDoesNotSwallowDiagnosisOrOtherWork(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{
		"Debug why the login test is flaky on CI.",
		"Diagnose why the declared QA journey failed.",
		"The QA tests are red on main after the merge.",
		"QA keeps failing on the test profile.",
		"/legion:debug why the QA build failed?",
	} {
		got, err := Classify(prompt, Config{}, rules, Facts{Failure: true})
		if err != nil {
			t.Fatal(err)
		}
		if MethodHint(got) != failureSkill || !strings.Contains(RouteLine(got), "skill=legion:debug") {
			t.Errorf("diagnosis %q: %+v", prompt, got)
		}
	}
	// A direct diagnosis of a declared QA journey needs no pre-existing
	// failure record, and the journey itself is a recognised engineering artifact.
	got, err := Classify("Diagnose why the declared QA journey failed.", Config{}, rules, Facts{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Conditions.Domain != "engineering" || MethodHint(got) != failureSkill {
		t.Errorf("fresh journey diagnosis: %+v", got)
	}
	for _, prompt := range []string{
		"Add unit tests for the invoice rounding logic.",
		"Write QA documentation and update the README.",
		"Explain the QA skill.",
		"Qualify these marketing leads.",
		"Don't run QA; just review the code.",
		"No QA for this app.",
		"Compare the QA and debugging approaches.",
		"/oracle Review the QA tests.",
	} {
		got, err := Classify(prompt, Config{}, rules, Facts{})
		if err != nil {
			t.Fatal(err)
		}
		if MethodHint(got) == qaSkill {
			t.Errorf("non-execution request %q incorrectly routes QA: %+v", prompt, got)
		}
	}
}

// The frozen prompt baseline was routed through the actual CLI and Claude
// prompt hook before this fix. Preserve those utterances and add held-out
// actions, negations, distinctions and explicit compatibility commands.
func TestV5DirectMethodRoutes(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ prompt, skill string }{
		{"Design the architecture for a new onboarding flow.", "legion:architect"},
		{"Turn this approved plan into work orders.", "legion:workorder"},
		{"Implement this approved work order.", "legion:workorder"},
		{"Review this PR for code quality and correctness.", "legion:review"},
		{"Run the customer onboarding journey and visually check the UI.", "legion:qa"},
		{"Audit the codebase for regression coverage.", "legion:audit"},
		{"Diagnose why the declared QA journey failed.", "legion:debug"},
		{"No, you will test and close the 238.", "legion:qa"},
		{"/legion:qa", "legion:qa"},
		{"Write a release announcement.", "legion:writing"},
		{"Design a desktop settings screen.", "legion:designer"},
		{"hello", ""},
		{"Apply this approved work order.", "legion:workorder"},
		{"Exercise the installed desktop app.", "legion:qa"},
		{"Check the customer onboarding flow from sign-in to home screen.", "legion:qa"},
		{"Investigate why the build failed.", "legion:debug"},
		{"Apply this draft work order", ""},
		{"Exercise the desktop UI design", ""},
		{"Check the customer onboarding design", ""},
		{"Check the customer onboarding flow requirements", ""},
		{"Design an onboarding flow", ""},
		{"Investigate how the build works", ""},
		{"Compare the installed desktop app with the mockup", ""},
		{"Please write an engineering spec for the service.", "legion:architect"},
		{"Prepare independent work orders for these issues.", "legion:workorder"},
		{"Inspect the staged changes before merging.", "legion:review"},
		{"Assess project-wide regression coverage.", "legion:audit"},
		{"Measure our historical regression coverage.", "legion:audit"},
		{"Rewrite this email in plain language.", "legion:writing"},
		{"Restyle the responsive dashboard.", "legion:designer"},
		{"Run the user checkout journey.", "legion:qa"},
		{"Add unit tests for the invoice rounding logic.", "legion:test"},
		{"Explain the Architect skill.", ""},
		{"Compare the QA and debugging approaches.", ""},
		{"Don't run QA; just review the code.", ""},
		{"Do not debug the code.", ""},
		{"Review the whole repository.", ""},
		{"Audit this PR.", ""},
		{"Write code for the new API.", ""},
		{"Design or test?", ""},
		{"/oracle Review the QA tests.", ""},
		{"/legion:grill", "legion:architect"},
		{"/legion:spec", "legion:architect"},
		{"/legion:plan", "legion:workorder"},
		{"/legion:build", "legion:workorder"},
		{"/legion:dispatch", "legion:workorder"},
		{"/legion:tasklist", "legion:workorder"},
		{"/legion:test", "legion:test"},
		{"/legion:tdd", "legion:test"},
		{"/legion:regression", "legion:test"},
		{"Write a regression test for rounding.", "legion:test"},
		{"/legion:audit-visual", "legion:qa"},
		{"/legion:debugger", "legion:debug"},
		{"/legion:delivery", "legion:delivery"},
		{"Deliver this approved work order.", ""},
		{"Deliver this draft work order.", ""},
		{"Deliver this frozen work order; do not start.", ""},
	}
	for _, tc := range cases {
		t.Run(tc.prompt, func(t *testing.T) {
			got, err := Classify(tc.prompt, Config{}, rules, Facts{})
			if err != nil {
				t.Fatal(err)
			}
			if tc.prompt == "Apply this approved work order." && (got.Role != "alchemist" || got.Intent != "do") {
				t.Fatalf("approved execution was not a bounded Alchemist action: %+v", got)
			}
			if MethodHint(got) != tc.skill {
				t.Fatalf("got method %q want %q: %+v", MethodHint(got), tc.skill, got)
			}
			if problems := CheckRoute(got); len(problems) != 0 {
				t.Fatalf("invalid route: %v", problems)
			}
			if tc.skill != "" && !strings.Contains(RouteLine(got), "skill="+tc.skill) {
				t.Fatalf("method missing from route line: %s", RouteLine(got))
			}
		})
	}
	for _, tc := range cases {
		if tc.skill == "" {
			continue
		}
		got, err := Classify(tc.prompt, Config{}, rules, Facts{Failure: true})
		if tc.prompt == "Apply this approved work order." && (got.Role != "alchemist" || got.Intent != "do") {
			t.Fatalf("stale failure displaced approved execution: %+v", got)
		}
		if err != nil || MethodHint(got) != tc.skill {
			t.Errorf("unrelated failure displaced method for %q: %+v / %v", tc.prompt, got, err)
		}
	}
	for _, prompt := range []string{
		"Do not debug the code.",
		"Should I use QA or Review?",
		"Explain the QA skill.",
		"Compare the QA and debugging approaches.",
		"Write code for the new API.",
		"/oracle Review the QA tests.",
	} {
		got, err := Classify(prompt, Config{}, rules, Facts{Failure: true})
		if err != nil || MethodHint(got) != "" || !got.Conditions.Failure {
			t.Fatalf("unrelated failure selected Debug for %q: %+v / %v", prompt, got, err)
		}
	}
	for _, prompt := range []string{
		"Diagnose why the declared QA journey failed.",
		"The tests failed in CI.",
		"Fix the crash in the runtime.",
	} {
		got, err := Classify(prompt, Config{}, rules, Facts{})
		if err != nil || MethodHint(got) != failureSkill {
			t.Fatalf("current failure diagnosis missed Debug for %q: %+v / %v", prompt, got, err)
		}
	}
}

func TestTestScopeAndCancellation(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	check := func(prompt, want string) {
		t.Helper()
		got, err := Classify(prompt, Config{}, rules, Facts{})
		if err != nil || MethodHint(got) != want {
			t.Errorf("%q method=%q want=%q err=%v", prompt, MethodHint(got), want, err)
		}
	}
	const prefix = "Write tests for the parser; "
	for _, neg := range []string{"do not run ", "never run ", "no "} {
		for _, article := range []string{"", "the "} {
			if neg == "no " && article != "" {
				continue
			}
			for _, target := range []string{"against the live profile", "in production", "outside Gate"} {
				check(prefix+neg+article+"tests "+target+".", "legion:test")
			}
		}
	}
	check(prefix+"we have no tests for negative totals.", "legion:test")
	check(prefix+"there are no tests at all.", "legion:test")
	check(prefix+"there are no tests at all; do not run tests.", "")
	check(prefix+"actually don't write any yet.", "")
	check("Run the unit tests; do not run tests in any environment yet.", "")
	for _, sep := range []string{" and ", "; then ", "\n"} {
		check("Add a regression test for the date-range helper"+sep+"fix the off-by-one.", "legion:workorder")
	}
}

func TestV5MethodBoundariesAndRiskFloors(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		prompt string
		skill  string
		risk   string
	}{
		{"Add a test only for the Go handler's retry behavior.", "legion:test", "L1"},
		{"Add a browser regression test for the checkout flow.", "legion:test", "L1"},
		{"Write tests for the parser.", "legion:test", "L1"},
		{"Write tests for the parser; do not test against the live profile.", "legion:test", "L1"},
		{"Add unit tests for rounding; no test covers negative totals.", "legion:test", "L1"},
		{"Write tests for the parser; never run tests in production; actually do not run tests.", "", ""},
		{"Add a regression test and fix the off-by-one in the date-range helper.", "legion:workorder", ""},
		{"Fix the off-by-one in the date-range helper, test first.", "legion:workorder", ""},
		{"Write tests for the parser; never run tests against the live profile.", "legion:test", "L1"},
		{"add unit tests for the invoice rounding logic", "legion:test", "L1"},
		{"Create a test account for the demo.", "", ""},
		{"Run the test journeys through right-ctl.", "legion:qa", "L1"},
		{"Add unit tests for rounding; there are no tests today.", "legion:test", "L1"},
		{"Write tests for rounding; don’t run tests outside Gate.", "legion:test", "L1"},
		{"Write a regression test for rounding; do not run tests outside Gate.", "legion:test", "L1"},
		{"Write a regression test for rounding; actually do not run tests.", "", ""},
		{"Review the test suite changes in this PR.", "", ""},
		{"Audit the test suite; report historical gaps only.", "legion:audit", ""},
		{"Assess the legacy test suite for redundancy.", "legion:test", "L1"},
		{"Run the customer onboarding journey; do not test it yet.", "", ""},
		{"Diagnose why the build failed; do not rerun it.", "legion:debug", "L1"},
		{"Prepare independent work orders for these issues; do not implement them.", "legion:workorder", "L1"},
		{"/legion:grill challenge the architecture.", "legion:architect", ""},
		{"/legion:spec define the acceptance boundary.", "legion:architect", ""},
		{"/legion:plan split this into executable slices.", "legion:workorder", ""},
		{"/legion:build implement the frozen work order.", "legion:workorder", ""},
		{"/legion:dispatch execute the approved work order.", "legion:workorder", ""},
		{"/legion:tdd add a red-green unit test.", "legion:test", ""},
		{"/legion:regression replay the prior failure.", "legion:test", ""},
	}
	for _, tc := range cases {
		got, err := Classify(tc.prompt, Config{}, rules, Facts{})
		if err != nil {
			t.Fatalf("%q: %v", tc.prompt, err)
		}
		if MethodHint(got) != tc.skill || (tc.risk != "" && got.Risk != tc.risk) {
			t.Errorf("%q: got skill=%q risk=%q role=%q; want skill=%q risk=%q", tc.prompt, MethodHint(got), got.Risk, got.Role, tc.skill, tc.risk)
		}
		if problems := CheckRoute(got); len(problems) != 0 {
			t.Errorf("%q invalid route: %v", tc.prompt, problems)
		}
	}
}

func TestV5ConservativeMethodScope(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ prompt, skill string }{
		// These are meaningful requests, not successful automatic selections.
		// The general selector failed negative blind cases; abstain honestly.
		{"Partition the agreed requirements into independently testable tickets.", ""},
		{"Give the latest change patch an independent code review.", ""},
		{"Exercise our integrated signup sequence in the native app and record the outcome.", ""},
		{"Survey the whole repository for gaps in regression coverage; report only, never fix.", ""},
		{"Revise the short customer announcement to make it clear.", ""},
		{"Mock up a compact tablet account settings screen.", ""},
		{"Settle our background synchronization storage model.", ""},
		{"The tests are failing in CI; find the cause.", "legion:debug"},
		{"Apply this frozen work order.", "legion:workorder"},
		{"Apply this draft work order.", ""},
		{"Check PR status.", ""},
		{"Inspect the entire repository layout.", ""},
		{"Check the installed app version.", ""},
		{"Exercise the native app's unit tests.", ""},
		{"Write code to assemble the customer email.", ""},
		{"Polish the customer's dashboard announcement.", ""},
		{"Build the API handler.", ""},
		{"Locate missing regression coverage; don't fix it.", ""},
		{"Explain how the QA journey works.", ""},
		{"Don't review or audit; rename the helper.", ""},
		{"Review the architecture proposal, not the code diff.", ""},
		{"The earlier build failed, but do not debug or rerun it.", ""},
		{"Earlier the tests failed; write a release announcement.", ""},
		{"Review this PR; do not review the diff yet.", ""},
		{"Run the customer onboarding journey; do not test it yet.", ""},
		{"Apply this approved work order; never execute it yet.", ""},
		{"Design a desktop settings screen; avoid design for now.", ""},
		{"Write a release announcement; don't draft yet.", ""},
		{"Prepare independent work orders for these issues; do not implement them.", "legion:workorder"},
		{"Review this PR; don't audit the repository.", "legion:review"},
		{"Audit the codebase; report only, don't fix it.", "legion:audit"},
		{"Diagnose why the build failed; do not rerun it.", "legion:debug"},
	}
	for _, tc := range cases {
		for _, facts := range []Facts{{}, {Failure: true}} {
			got, err := Classify(tc.prompt, Config{}, rules, facts)
			if err != nil || MethodHint(got) != tc.skill {
				t.Errorf("%q facts %+v: got %q want %q / %v", tc.prompt, facts, MethodHint(got), tc.skill, err)
			}
			if facts.Failure && !got.Conditions.Failure {
				t.Errorf("%q lost historical failure fact", tc.prompt)
			}
			if strings.HasPrefix(tc.prompt, "Apply this frozen") && (got.Role != "alchemist" || got.Intent != "do") {
				t.Errorf("approved execution lost Alchemist role: %+v", got)
			}
		}
	}
}
