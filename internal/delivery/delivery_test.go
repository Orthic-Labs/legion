package delivery

import (
	"strconv"
	"strings"
	"testing"
)

const (
	tipA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tipB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	zero = "0000000000000000000000000000000000000000"
)

type fake struct {
	fresh    map[string]bool
	paths    map[string]string
	stored   map[string]string
	gateCode int
	noGate   bool
	asked    []string
	plans    map[string]string
}

const onePlan = `{"workspaces":[{"id":"root","reads":["."]}]}`

func (f *fake) runner() Runner {
	return Runner{
		Git: func(dir string, args ...string) (string, bool) {
			tip := args[len(args)-4]
			switch args[0] {
			case "rev-list":
				if f.fresh[tip] {
					return tip + "\n", true
				}
				return "", true
			case "log":
				return f.paths[tip], true
			}
			return "", false
		},
		Gate: func(dir string, args ...string) (string, int, bool) {
			if f.noGate {
				return "", 0, false
			}
			f.asked = append(f.asked, strings.Join(args, " "))
			if args[0] == "preflight" {
				if plan, ok := f.plans[args[3]]; ok {
					return plan, 0, true
				}
				return onePlan, 0, true
			}
			return f.stored[args[3]], f.gateCode, true
		},
	}
}

const (
	built   = `{"class_a":"pass","tests_status":"pass","tree":"t","workspaces":{"root":{"not_stored":[],"stored":[{}]}}}`
	unbuilt = `{"class_a":"none","tests_status":"missing","tree":"t","workspaces":{"root":{"not_stored":["test:1","test:2"],"stored":[]}}}`
	red     = `{"class_a":"pass","tests_status":"fail","tree":"t","workspaces":{"root":{"not_stored":[],"stored":[{}]}}}`
	checked = `{"class_a":"pass","tests_status":"not-required","tree":"t","workspaces":{"root":{"not_stored":[],"stored":[]}}}`
)

func mdOnly(p string) bool { return strings.HasSuffix(p, ".md") }

func TestParseRefsKeepsFourFieldLines(t *testing.T) {
	refs := ParseRefs("refs/heads/a " + tipA + " refs/heads/a " + zero + "\nbroken line\n\n")
	if len(refs) != 1 || refs[0].LocalSHA != tipA || refs[0].RemoteRef != "refs/heads/a" {
		t.Fatalf("refs: %+v", refs)
	}
}

func TestPushIsJudgedByTheOutgoingCommitNotTheCheckout(t *testing.T) {
	f := &fake{fresh: map[string]bool{tipA: true, tipB: true}, paths: map[string]string{tipA: "a.go\n", tipB: "b.go\n"},
		stored: map[string]string{tipA: built, tipB: unbuilt}}
	ok := DecidePush(f.runner(), "/r", []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}}, Options{Ignored: mdOnly})
	if !ok.Allow || len(ok.Notes) != 0 {
		t.Fatalf("a built commit goes: %+v", ok)
	}
	bad := DecidePush(f.runner(), "/r", []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}, {"refs/heads/b", tipB, "refs/heads/b", zero}}, Options{Ignored: mdOnly})
	if bad.Allow || bad.Code != "not-built" || !strings.Contains(bad.Reason, "refs/heads/b at bbbbbbbbbb") || !strings.Contains(bad.Reason, "root test:1") {
		t.Fatalf("the unbuilt ref is named: %+v", bad)
	}
	if bad.Remedy != "run: gate build . --workspace root" {
		t.Fatalf("remedy: %q", bad.Remedy)
	}
}

func TestPushNeedsNothingForDeletesBackupsKnownCommitsAndIgnoredPaths(t *testing.T) {
	f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "README.md\ndocs.md\n"}, stored: map[string]string{tipA: unbuilt, tipB: unbuilt}}
	for name, refs := range map[string][]Ref{
		"delete":        {{"(delete)", zero, "refs/heads/gone", tipA}},
		"backup":        {{"refs/heads/x", tipA, "refs/heads/backup/x", zero}},
		"already there": {{"refs/heads/b", tipB, "refs/heads/b", zero}},
		"docs only":     {{"refs/heads/a", tipA, "refs/heads/a", zero}},
	} {
		if v := DecidePush(f.runner(), "/r", refs, Options{Ignored: mdOnly}); !v.Allow {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if len(f.asked) != 0 {
		t.Fatalf("the gate was asked for nothing: %v", f.asked)
	}
	f.paths[tipA] = "README.md\nmain.go\n"
	if v := DecidePush(f.runner(), "/r", []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}}, Options{Ignored: mdOnly}); v.Allow {
		t.Fatal("one built path among ignored ones still needs the build")
	}
}

func TestStoredFailureRefusesAndCIQualificationAsksOnlyForPreflight(t *testing.T) {
	f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "a.go\n"}, stored: map[string]string{tipA: red}}
	v := DecidePush(f.runner(), "/r", []Ref{{"", tipA, "refs/heads/a", zero}}, Options{})
	if v.Allow || v.Code != "gate-failed" || !strings.HasPrefix(v.Reason, "HEAD at ") {
		t.Fatalf("a stored failure refuses: %+v", v)
	}
	f.stored[tipA] = checked
	if v := DecidePush(f.runner(), "/r", []Ref{{"", tipA, "refs/heads/a", zero}}, Options{}); !v.Allow {
		t.Fatalf("a workspace with no test step passes on its preflight: %+v", v)
	}
	f.stored[tipA], f.asked = unbuilt, nil
	v = DecidePush(f.runner(), "/r", []Ref{{"", tipA, "refs/heads/a", zero}}, Options{Qualification: "ci"})
	if v.Allow || !strings.HasPrefix(v.Remedy, "run: gate preflight . (") || !strings.HasSuffix(f.asked[0], "--to preflight") || len(f.asked) != 1 {
		t.Fatalf("ci qualification: %+v asked %v", v, f.asked)
	}
	f.stored[tipA] = `{"class_a":"pass","tests_status":"missing","workspaces":{"root":{"not_stored":["test:1"]}}}`
	if v := DecidePush(f.runner(), "/r", []Ref{{"", tipA, "refs/heads/a", zero}}, Options{Qualification: "ci"}); !v.Allow {
		t.Fatalf("a ci-qualified push goes on a passing preflight: %+v", v)
	}
}

func TestPushGoesWithANoteWhenTheGateCannotAnswer(t *testing.T) {
	f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "a.go\n"}, noGate: true}
	v := DecidePush(f.runner(), "/r", []Ref{{"", tipA, "refs/heads/a", zero}}, Options{})
	if !v.Allow || len(v.Notes) != 1 || !strings.Contains(v.Notes[0], "not installed") {
		t.Fatalf("no gate: %+v", v)
	}
	f.noGate, f.gateCode, f.stored = false, 2, map[string]string{tipA: "gate stored: no manifest\n"}
	v = DecidePush(f.runner(), "/r", []Ref{{"", tipA, "refs/heads/a", zero}}, Options{})
	if !v.Allow || len(v.Notes) != 1 || !strings.Contains(v.Notes[0], "exit 2: gate stored: no manifest") {
		t.Fatalf("no answer: %+v", v)
	}
}

// rightkitLike has one shared lockfile every Rust workspace reads, two crates
// and a package no workspace reads.
const rightkitLike = `{"workspaces":[
{"id":"crate-a","reads":[".cargo","Cargo.lock","Cargo.toml","crates/crate-a"]},
{"id":"crate-b","reads":[".cargo","Cargo.lock","Cargo.toml","crates/crate-b"]},
{"id":"crate-c","reads":[".cargo","Cargo.lock","Cargo.toml","crates/crate-c"]}]}`

const nothingStored = `{"class_a":"pass","tests_status":"missing","workspaces":{
"crate-a":{"not_stored":["build:1","test:1"]},"crate-b":{"not_stored":["build:1","test:1"]},"crate-c":{"not_stored":["build:1","test:1"]}}}`

const onlyAStored = `{"class_a":"pass","tests_status":"missing","workspaces":{
"crate-a":{"not_stored":[]},"crate-b":{"not_stored":["build:1","test:1"]},"crate-c":{"not_stored":["build:1","test:1"]}}}`

func TestPushAsksOnlyForTheWorkspacesItTouches(t *testing.T) {
	ref := []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}}
	f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "crates/crate-a/src/lib.rs\n"},
		stored: map[string]string{tipA: onlyAStored}, plans: map[string]string{tipA: rightkitLike}}
	if v := DecidePush(f.runner(), "/r", ref, Options{}); !v.Allow {
		t.Fatalf("a one-crate change needs only that crate: %+v", v)
	}
	f.stored[tipA] = nothingStored
	v := DecidePush(f.runner(), "/r", ref, Options{})
	if v.Allow || !strings.Contains(v.Reason, "1 of the 1 workspaces") || v.Remedy != "run: gate build . --workspace crate-a" {
		t.Fatalf("only the touched crate is named: %+v", v)
	}
	f.paths[tipA] = "docs/guide.md\npackages/release/x.mjs\n"
	if v := DecidePush(f.runner(), "/r", ref, Options{}); !v.Allow {
		t.Fatalf("a change no workspace reads needs only the preflight: %+v", v)
	}
	f.paths[tipA] = "Cargo.lock\n"
	v = DecidePush(f.runner(), "/r", ref, Options{})
	if v.Allow || !strings.Contains(v.Reason, "3 of the 3 workspaces") {
		t.Fatalf("a shared lockfile stays broad until the gate can narrow it: %+v", v)
	}
}

func TestRefusalListIsBounded(t *testing.T) {
	var plan, stored strings.Builder
	plan.WriteString(`{"workspaces":[`)
	stored.WriteString(`{"class_a":"pass","tests_status":"missing","workspaces":{`)
	for i := 0; i < 300; i++ {
		if i > 0 {
			plan.WriteString(",")
			stored.WriteString(",")
		}
		id := "w" + strconv.Itoa(i)
		plan.WriteString(`{"id":"` + id + `","reads":["Cargo.lock"]}`)
		stored.WriteString(`"` + id + `":{"not_stored":["build:1","test:1"]}`)
	}
	plan.WriteString("]}")
	stored.WriteString("}}")
	f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "Cargo.lock\n"},
		stored: map[string]string{tipA: stored.String()}, plans: map[string]string{tipA: plan.String()}}
	v := DecidePush(f.runner(), "/r", []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}}, Options{})
	if v.Allow || !strings.Contains(v.Reason, "300 of the 300") || !strings.Contains(v.Reason, "and 292 more") {
		t.Fatalf("bounded reason: %+v", v)
	}
	if strings.Count(v.Remedy, "--workspace") != listLimit+1 || len(v.Reason)+len(v.Remedy) > 2000 {
		t.Fatalf("bounded remedy (%d chars): %s", len(v.Reason)+len(v.Remedy), v.Remedy)
	}
}

func TestEmptyPlanIsNotZeroWork(t *testing.T) {
	ref := []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}}
	for _, empty := range []string{`{}`, `{"workspaces":[]}`, `{"steps":[]}`} {
		f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "crates/crate-a/x.rs\n"},
			stored: map[string]string{tipA: nothingStored}, plans: map[string]string{tipA: empty}}
		v := DecidePush(f.runner(), "/r", ref, Options{})
		if !v.Allow || len(v.Notes) != 1 || !strings.Contains(v.Notes[0], "names no workspace") {
			t.Fatalf("%s: an empty plan is reported as unchecked, never as nothing to build: %+v", empty, v)
		}
	}
}

func TestChangedPathsReadNulSeparatedListsAndReadsInsideChangedPaths(t *testing.T) {
	got := changedPaths("crates/a/café.rs\x00crates/b/x.rs\x00\ncrates/a/café.rs\x00")
	if len(got) != 2 || got[0] != "crates/a/café.rs" || got[1] != "crates/b/x.rs" {
		t.Fatalf("paths: %q", got)
	}
	if !touches([]string{"vendor/x/src"}, []string{"vendor/x"}) {
		t.Fatal("a submodule pointer change reaches a read inside it")
	}
	if touches([]string{"crates/ab"}, []string{"crates/a"}) {
		t.Fatal("a sibling with a shared prefix is not inside")
	}
}

func TestUnprovableScopeIsANoteNeverAnEmptySet(t *testing.T) {
	f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "crates/crate-a/x.rs\n"},
		stored: map[string]string{tipA: onlyAStored}, plans: map[string]string{tipA: "not json"}}
	v := DecidePush(f.runner(), "/r", []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}}, Options{})
	if !v.Allow || len(v.Notes) != 1 || !strings.Contains(v.Notes[0], "no plan") || !strings.Contains(v.Notes[0], "was not checked") {
		t.Fatalf("an unreadable plan is reported as unchecked: %+v", v)
	}
	f.plans[tipA] = `{"workspaces":[{"id":"crate-b","reads":[]}]}`
	if v := DecidePush(f.runner(), "/r", []Ref{{"refs/heads/a", tipA, "refs/heads/a", zero}}, Options{}); v.Allow {
		t.Fatalf("a workspace with no declared inputs counts as touched: %+v", v)
	}
}

func TestSecretInDiffReadsAddedLinesOnly(t *testing.T) {
	key := "AKIA" + "ABCDEFGHIJKLMNOP"
	if _, _, found := SecretInDiff("--- a/x\n+++ b/x\n-aws=" + key + "\n"); found {
		t.Fatal("a removed line is not a new secret")
	}
	if name, sample, found := SecretInDiff("+aws=" + key + "\n"); !found || name != "AWS access key" || sample != "AKIAABCDEFGH..." {
		t.Fatalf("added key: %q %q %v", name, sample, found)
	}
}

func TestTheRemedyNamesTheWorkspacesWhoseChecksAreMissing(t *testing.T) {
	f := &fake{fresh: map[string]bool{tipA: true}, paths: map[string]string{tipA: "crates/crate-b/src/lib.rs\n"}, plans: map[string]string{tipA: rightkitLike},
		stored: map[string]string{tipA: `{"class_a":"none","tests_status":"pass","workspaces":{"crate-a":{"not_stored":[]},"crate-b":{"not_stored":[]},"crate-c":{"not_stored":[]}}}`}}
	v := DecidePush(f.runner(), "/r", []Ref{{"", tipA, "refs/heads/a", zero}}, Options{})
	if v.Allow || v.Remedy != "run: gate build . --workspace crate-b" {
		t.Fatalf("a build that is stored without its checks: %+v", v)
	}
}
