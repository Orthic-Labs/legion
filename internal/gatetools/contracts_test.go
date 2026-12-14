package gatetools

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestContractTestsRunPasses(t *testing.T) {
	repo := repoRootForTest(t)
	var out, errOut bytes.Buffer
	code := ContractTests(repo, nil, &out, &errOut)
	text := out.String()
	if code != 0 {
		var failures []string
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, " FAIL ") {
				failures = append(failures, line)
			}
		}
		t.Fatalf("contract-tests exit %d\nfailures:\n%s\nstderr: %s", code, strings.Join(failures, "\n"), errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	last := lines[len(lines)-1]
	var passed, failed int
	if _, err := fmt.Sscanf(last, "checks %d passed %d failed", &passed, &failed); err != nil {
		t.Fatalf("summary line %q: %v", last, err)
	}
	if failed != 0 || passed < 400 {
		t.Fatalf("summary %q: the Python runner reports 481 passing checks", last)
	}
}

func TestContractTestsFlags(t *testing.T) {
	repo := repoRootForTest(t)
	var out, errOut bytes.Buffer
	if code := ContractTests(repo, []string{"--lane", "L99"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "unknown lane: L99") {
		t.Fatalf("an unknown lane must exit 1: %d %s", code, errOut.String())
	}
	errOut.Reset()
	if code := ContractTests(repo, []string{"--module", "x.py"}, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "--module") {
		t.Fatalf("--module is not ported and must exit 2: %d %s", code, errOut.String())
	}
	if code := ContractTests(repo, []string{"--lane"}, &out, &errOut); code != 2 {
		t.Fatalf("a missing --lane value must exit 2, got %d", code)
	}
	if code := ContractTests(repo, []string{"--nope"}, &out, &errOut); code != 2 {
		t.Fatalf("an unknown flag must exit 2, got %d", code)
	}
}

func TestContractTestsMissingFixtureFails(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	if code := ContractTests(dir, nil, &out, &errOut); code == 0 {
		t.Fatalf("an empty tree must not pass: %s", out.String())
	}
}

func TestRefNormPathTable(t *testing.T) {
	for _, plat := range []string{"posix", "win32"} {
		for _, row := range ctPathTable {
			if !libContains(row.plats, plat) {
				continue
			}
			p := "linux"
			if plat == "win32" {
				p = "win32"
			}
			got, err := ctRefNormPath(row.path, row.proj, p, false)
			switch {
			case row.want == nil && err == nil:
				t.Errorf("%s %q: want an error, got %q", plat, row.path, got)
			case row.want != nil && err != nil:
				t.Errorf("%s %q: unexpected error %v", plat, row.path, err)
			case row.want != nil && got != *row.want:
				t.Errorf("%s %q: got %q, want %q", plat, row.path, got, *row.want)
			}
		}
	}
}

func TestRefCommandWordRows(t *testing.T) {
	patterns := ctExpensivePatterns()
	if len(patterns) != 8 {
		t.Fatalf("the eight built-in patterns, got %d", len(patterns))
	}
	for _, row := range ctCommandWordRows {
		if got := ctRefMatching(patterns, row.command) != ""; got != row.expensive {
			t.Errorf("%q: expensive = %v, want %v", row.command, got, row.expensive)
		}
		if got := ctRefSubmission(row.command, "", nil); got != row.kind {
			t.Errorf("%q: submission = %q, want %q", row.command, got, row.kind)
		}
	}
}

func TestRefSplitUnterminatedInput(t *testing.T) {
	for _, in := range []string{`echo "unterminated`, `echo 'unterminated`, "echo $(unterminated", "echo ${unterminated", "echo `unterminated", "", "   ", "\\"} {
		cmds := ctRefCommands(in, 0)
		if len(cmds) > 2 {
			t.Errorf("%q: unexpected commands %v", in, cmds)
		}
	}
	if got := ctRefCommands(`bash -c "bash -c \"cargo build\""`, 0); len(got) < 3 || got[len(got)-1] != "cargo build" {
		t.Errorf("nested -c payloads: %v", got)
	}
}

func TestRefClassifyOrders(t *testing.T) {
	cases := []struct {
		prompt string
		typed  bool
		order  string
		drop   []int
	}{
		{"From now on, never push to main.", true, "From now on, never push to main.", nil},
		{"drop order 3 and 4", true, "", []int{3, 4}},
		{"/order keep replies short", true, "keep replies short", nil},
		{"[Pulse Chat from x] from now on do this", false, "", nil},
		{"<system-reminder>from now on x</system-reminder>", false, "", nil},
		{"> from now on quoted\nplain text", true, "", nil},
		{"Never mind, that is fine.", true, "", nil},
		{"Always do this?", true, "", nil},
		{"", false, "", nil},
	}
	for _, c := range cases {
		typed, order, drop := ctRefClassify(c.prompt)
		got := ""
		if order != nil {
			got = *order
		}
		if typed != c.typed || got != c.order || !ctIntsEq(drop, c.drop) {
			t.Errorf("%q: typed %v order %q drop %v; want %v %q %v", c.prompt, typed, got, drop, c.typed, c.order, c.drop)
		}
	}
}

func TestCheckConfigDefaultsAndMutations(t *testing.T) {
	if errs := ctCheckConfig(ctDefaultCfg()); len(errs) != 0 {
		t.Fatalf("the defaults must validate: %v", errs)
	}
	cases := []struct {
		name string
		fn   func(c jm)
		rule string
	}{
		{"unknown key", func(c jm) { ctMap(c["gate"])["invented"] = true }, "C08-R02"},
		{"wrong type", func(c jm) { ctMap(c["push"])["policy"] = int64(1) }, "C08-R02"},
		{"rerun key", func(c jm) { ctMap(c["budget"])["rerun_ok"] = true }, "C08-R03"},
		{"removed key", func(c jm) { ctMap(c["verify"])["receipt"] = jm{"file": "x"} }, "C08-R03"},
		{"scope", func(c jm) { ctMap(c["run_halt"])["scope"] = "repo" }, "C08-R07"},
		{"signer", func(c jm) { ctMap(c["signer"])["mode"] = "maybe" }, "C08-R09"},
		{"managed without verdict", func(c jm) { ctMap(c["ladder"])["mode"] = "managed" }, "C08-R04"},
		{"placeholder", func(c jm) { ctMap(c["receipt"])["verify_cmd"] = sl("rustright", "{shell}") }, "C08-R05"},
		{"not rustright", func(c jm) { ctMap(c["receipt"])["verify_cmd"] = sl("other") }, "C08-R05"},
	}
	for _, c := range cases {
		cfg := ctDefaultCfg()
		c.fn(cfg)
		if _, hit := ctCheckConfig(cfg)[c.rule]; !hit {
			t.Errorf("%s: %s not reported", c.name, c.rule)
		}
	}
}

func TestCheckEvidenceNegatives(t *testing.T) {
	rung := func(result, issuer string, verified bool) jm {
		return jm{"result": result, "reason": nil, "source": "command", "issuer": issuer, "issuer_verified": verified,
			"receipt_path": nil, "job_id": nil, "started_at": nil, "ended_at": nil}
	}
	rec := func() jm {
		return jm{
			"id": int64(1), "task_id": "t", "revision": "abcdef1", "tree": "abcdef1",
			"criteria_digest": strings.Repeat("a", 64), "policy_digest": strings.Repeat("b", 64), "env_digest": strings.Repeat("c", 64),
			"rungs": jm{"R0": rung("pass", "gate", true), "R1": rung("not-run", "self", false), "R2": rung("not-run", "self", false), "R3": rung("not-run", "self", false)},
			"ts":    int64(1), "freshness_s": int64(10), "issuer": "gate", "issuer_verified": true, "artifact_hash": nil,
			"highest_rung": int64(0), "status": "verified@R0, R1 R2 R3 not run", "invalidated_at": nil,
		}
	}
	if errs := ctCheckEvidence(rec()); len(errs) != 0 {
		t.Fatalf("the base record must be valid: %v", errs)
	}
	selfIssued := rec()
	ctMap(ctMap(selfIssued["rungs"])["R0"])["issuer"] = "self"
	if _, hit := ctCheckEvidence(selfIssued)["C05-R12"]; !hit {
		t.Error("a self-issued pass must break C05-R12")
	}
	wrongTop := rec()
	wrongTop["highest_rung"] = int64(2)
	if _, hit := ctCheckEvidence(wrongTop)["C05-R01"]; !hit {
		t.Error("a highest_rung that is not the highest pass must break C05-R01")
	}
	missing := rec()
	delete(missing, "tree")
	if _, hit := ctCheckEvidence(missing)["C05-R08"]; !hit {
		t.Error("a missing field must break C05-R08")
	}
	pending := rec()
	ctMap(ctMap(pending["rungs"])["R3"])["result"] = "pending"
	if _, hit := ctCheckEvidence(pending)["C05-R13"]; !hit {
		t.Error("a pending rung without no-receipt must break C05-R13")
	}
}

func TestRefArbiterAndBlueprintLine(t *testing.T) {
	c := newCT(repoRootForTest(t), &bytes.Buffer{})
	results := jl{
		jm{"module": "stop_verify", "reopen": true, "reason": "A.", "kind": "verification"},
		jm{"module": "progress", "reopen": true, "reason": "B.", "kind": "progress", "bp_condition": "cond"},
		jm{"module": "named_skill", "reopen": false, "reason": "C.", "kind": "named_skill"},
	}
	if got := c.refArbiter(results, "implemented", false, 0, nil, false, nil); !DeepEqual(got, jm{"decision": "deny", "reason": "A. B."}) {
		t.Errorf("deny text = %v", got)
	}
	if got := c.refArbiter(results, "implemented", false, 0, nil, false, []string{"cond"}); !DeepEqual(got, jm{"decision": "deny", "reason": "A."}) {
		t.Errorf("a blocked condition is dropped: %v", got)
	}
	if got := c.refArbiter(results, "verified", false, 0, nil, false, nil); got["decision"] != "allow" {
		t.Errorf("a verified state never reopens: %v", got)
	}
	if got := c.refArbiter(results, "implemented", true, 0, nil, false, nil); got["decision"] != "allow" {
		t.Errorf("a re-entry never reopens: %v", got)
	}
	long := jm{"status": "ok", "revision": strings.Repeat("r", 40), "stale_paths": int64(1000000),
		"label":          jm{"freshness": strings.Repeat("f", 24), "coverage": strings.Repeat("c", 24), "precision": strings.Repeat("p", 24), "completeness": strings.Repeat("k", 24)},
		"query_commands": sl("pulse blueprint search "+strings.Repeat("y", 90), "pulse blueprint impact "+strings.Repeat("z", 90))}
	if line := ctRefBlueprintLine(long); len([]rune(line)) > 400 || strings.Contains(line, "query with") || !strings.Contains(line, "label:") {
		t.Errorf("an over-long line drops the queries first: %d %q", len([]rune(line)), line)
	}
	if errs := ctRefBlueprintErrors(jm{"marker": "x", "trust": "untrusted-data", "status": "ok", "query_commands": jl{}}); len(errs) == 0 {
		t.Error("a wrong marker must be refused")
	}
}

func TestEmbeddedStripAndHeredocs(t *testing.T) {
	if got := ctRefStripEmbedded("a <system-reminder>x</system-reminder>b"); got != "a b" {
		t.Errorf("embedded block: %q", got)
	}
	if got := ctRefStripEmbedded("keep\n[Pulse Chat from x]\nrest"); got != "keep\n" {
		t.Errorf("pulse relay runs to the end: %q", got)
	}
	if got := ctRefStripEmbedded("<task-notification-x>y"); got != "" {
		t.Errorf("a hyphen after the tag name is a word boundary, so the block runs to the end: %q", got)
	}
	if got := ctRefStripEmbedded("<task-notificationx>y"); got != "<task-notificationx>y" {
		t.Errorf("a longer tag name is not an embedded block: %q", got)
	}
	if got := ctRefStripHeredocs("cat <<EOF\ncargo build\nEOF\necho done"); got != "cat <<EOF\necho done" {
		t.Errorf("heredoc body: %q", got)
	}
	if got := ctRefStripHeredocs("cat <<< word\nnext"); got != "cat <<< word\nnext" {
		t.Errorf("here-string is not a heredoc: %q", got)
	}
}
