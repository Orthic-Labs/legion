package audit

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func shellInv(entries ...string) []byte {
	return []byte(`{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[` +
		strings.Join(entries, ",") + `],"digest":"d"}`)
}

func shellEnt(path string) string { return `{"path":"` + path + `"}` }

func TestShellScopePositive(t *testing.T) {
	big := `{"path":"huge.sh","digest":"oversize:33554433:sha1:` + strings.Repeat("a", 40) + `"}`
	edge := `{"path":"edge.sh","digest":"oversize:33554432:sha1:` + strings.Repeat("a", 40) + `"}`
	inv := shellInv(
		shellEnt(".bash"), shellEnt("a."), shellEnt("a.py"), shellEnt("b/run.BASH"),
		shellEnt("b/x.Sh"), shellEnt("c.dash"), edge, `{"path":"f.ksh","sourceFile":false,"digest":null}`,
		big, shellEnt("noext"), shellEnt("z.sh.bak"),
	)
	got, err := ShellScopeFor(inv, ShellDefaultSelector)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"b/run.BASH", "b/x.Sh", "c.dash", "edge.sh", "f.ksh"}
	if !reflect.DeepEqual(got.Paths, want) {
		t.Fatalf("paths %v want %v", got.Paths, want)
	}
	if !reflect.DeepEqual(got.Oversize, []string{"huge.sh"}) {
		t.Fatalf("oversize %v", got.Oversize)
	}
	if got.DigestVerified || got.RepositoryID != "r" || got.Generation != "g" || got.InventoryDigest != "d" {
		t.Fatalf("binding %+v", got)
	}
}

func TestShellScopeSelectorForms(t *testing.T) {
	inv := shellInv(shellEnt("a.sh"), shellEnt("b.py"), shellEnt("c.zsh"))
	cases := []struct {
		name, sel string
		want      []string
	}{
		{"always", `"always"`, []string{"a.sh", "b.py", "c.zsh"}},
		{"legacy ext", `{"ext":[".SH"]}`, []string{"a.sh"}},
		{"empty extension list", `{"op":"anyExtension","extensions":[]}`, nil},
		{"any union", `{"op":"any","selectors":[{"ext":["sh"]},{"ext":["zsh"]}]}`, []string{"a.sh", "c.zsh"}},
		{"legacy any", `{"any":[{"ext":["py"]},{"ext":["sh"]}]}`, []string{"a.sh", "b.py"}},
		{"all is union when none empty", `{"op":"all","selectors":[{"ext":["sh"]},{"ext":["py"]}]}`, []string{"a.sh", "b.py"}},
		{"all empty when one empty", `{"op":"all","selectors":[{"ext":["sh"]},{"ext":["rs"]}]}`, nil},
	}
	for _, c := range cases {
		got, err := ShellScopeFor(inv, []byte(c.sel))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(got.Paths) != len(c.want) || (len(c.want) > 0 && !reflect.DeepEqual(got.Paths, c.want)) {
			t.Fatalf("%s: %v want %v", c.name, got.Paths, c.want)
		}
	}
}

func TestShellScopeUnsupportedSelectors(t *testing.T) {
	inv := shellInv(shellEnt("a.sh"))
	for _, sel := range []string{
		`{"op":"anyPath","patterns":["*.sh"]}`,
		`{"paths":["*.sh"]}`,
		`{"deps":["x"]}`,
		`{"scripts":["x"]}`,
		`{"sourceAtLeast":1}`,
		`{"op":"sourceFilesAtLeast","count":1}`,
		`"securityCandidatesSelected"`,
		`"confirmedSecurityFinding"`,
		`{"op":"bogus"}`,
		`{"op":"any","selectors":[{"ext":["sh"]},{"op":"anyPath","patterns":["x"]}]}`,
	} {
		got, err := ShellScopeFor(inv, []byte(sel))
		if !errors.Is(err, ErrShellUnsupported) || got.Paths != nil {
			t.Fatalf("%s: %v %v", sel, err, got)
		}
	}
}

func TestShellScopeInvalidSelectors(t *testing.T) {
	inv := shellInv(shellEnt("a.sh"))
	for _, sel := range []string{
		``, `[]`, `7`, `"never"`, `{}`, `{"op":"any"}`, `{"op":"all","selectors":[]}`,
		`{"op":"anyExtension"}`, `{"op":"anyExtension","extensions":[1]}`,
		`{"op":"anyExtension","extensions":[""]}`, `{"op":"anyExtension","extensions":["."]}`,
		`{"op":"any","selectors":[{}]}`,
	} {
		got, err := ShellScopeFor(inv, []byte(sel))
		if !errors.Is(err, ErrShellSelector) || got.Paths != nil {
			t.Fatalf("%q: %v %v", sel, err, got)
		}
	}
}

func TestShellScopeInvalidInventory(t *testing.T) {
	ok := func(entries string) string {
		return `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[` + entries + `],"digest":"d"}`
	}
	cases := map[string]string{
		"empty":            ``,
		"not object":       `[]`,
		"trailing":         ok(``) + ` {}`,
		"unknown top":      `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[],"digest":"d","x":1}`,
		"wrong case":       `{"schemaVersion":1,"repositoryID":"r","generation":"g","entries":[],"digest":"d"}`,
		"duplicate key":    `{"schemaVersion":1,"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[],"digest":"d"}`,
		"missing digest":   `{"schemaVersion":1,"repositoryId":"r","generation":"g","entries":[]}`,
		"schema 2":         strings.Replace(ok(``), `"schemaVersion":1`, `"schemaVersion":2`, 1),
		"schema float":     strings.Replace(ok(``), `"schemaVersion":1`, `"schemaVersion":1.0`, 1),
		"blank repo":       strings.Replace(ok(``), `"r"`, `" "`, 1),
		"null entries":     strings.Replace(ok(``), `[]`, `null`, 1),
		"null generation":  strings.Replace(ok(``), `"g"`, `null`, 1),
		"unknown entry":    ok(`{"path":"a.sh","x":1}`),
		"entry no path":    ok(`{}`),
		"unsorted":         ok(shellEnt("b.sh") + `,` + shellEnt("a.sh")),
		"duplicate":        ok(shellEnt("a.sh") + `,` + shellEnt("a.sh")),
		"leading slash":    ok(shellEnt("/a.sh")),
		"backslash":        ok(`{"path":"a\\b.sh"}`),
		"drive":            ok(shellEnt("C:/a.sh")),
		"dot component":    ok(shellEnt("./a.sh")),
		"dotdot":           ok(shellEnt("a/../b.sh")),
		"empty component":  ok(shellEnt("a//b.sh")),
		"blank path":       ok(shellEnt(" ")),
		"nul":              ok(`{"path":"a\u0000.sh"}`),
		"unsorted symbols": ok(`{"path":"a.sh","symbols":["b","a"]}`),
		"null deps":        ok(`{"path":"a.sh","dependencies":null}`),
		"bad scripts":      ok(`{"path":"a.sh","packageScripts":[1]}`),
		"bad sourceFile":   ok(`{"path":"a.sh","sourceFile":"yes"}`),
		"bad digest":       ok(`{"path":"a.sh","digest":5}`),
	}
	for name, data := range cases {
		got, err := ShellScopeFor([]byte(data), ShellDefaultSelector)
		if !errors.Is(err, ErrShellInventory) || got.Paths != nil {
			t.Fatalf("%s: %v %v", name, err, got)
		}
	}
}

func TestShellScopeOversizeRequiresValidDigest(t *testing.T) {
	for _, d := range []string{
		"oversize:33554433:sha1:" + strings.Repeat("A", 40),
		"oversize:33554433:sha1:" + strings.Repeat("a", 39),
		"oversize:33554433:md5:" + strings.Repeat("a", 32),
		"oversize:x:sha1:" + strings.Repeat("a", 40),
		"oversize:33554433",
		"other:33554433:sha1:" + strings.Repeat("a", 40),
	} {
		got, err := ShellScopeFor(shellInv(`{"path":"a.sh","digest":"`+d+`"}`), ShellDefaultSelector)
		if err != nil || len(got.Paths) != 1 || got.Oversize != nil {
			t.Fatalf("%s: %v %+v", d, err, got)
		}
	}
	d := "oversize:+33554433:sha256:" + strings.Repeat("0", 64)
	got, err := ShellScopeFor(shellInv(`{"path":"a.sh","digest":"`+d+`"}`), ShellDefaultSelector)
	if err != nil || len(got.Paths) != 0 || len(got.Oversize) != 1 {
		t.Fatalf("plus sign: %v %+v", err, got)
	}
}

func TestShellScopeRejectsInvalidUTF8(t *testing.T) {
	cases := []struct {
		name string
		inv  []byte
		sel  []byte
		want error
	}{
		{"inventory path with extension", shellInv("{\"path\":\"a\xff.sh\"}"), ShellDefaultSelector, ErrShellInventory},
		{"selector extension", shellInv(shellEnt("a.sh")), []byte("{\"op\":\"anyExtension\",\"extensions\":[\"sh\xff\"]}"), ErrShellSelector},
		{"selector byte outside string", shellInv(shellEnt("a.sh")), []byte("{\"op\":\"anyExtension\",\"extensions\":[\"sh\"]}\xff"), ErrShellSelector},
	}
	for _, c := range cases {
		got, err := ShellScopeFor(c.inv, c.sel)
		if !errors.Is(err, c.want) || got.Paths != nil {
			t.Fatalf("%s: %v %+v", c.name, err, got)
		}
	}
}

func TestShellScopeLimitationsStated(t *testing.T) {
	if len(ShellScopeLimitations) == 0 {
		t.Fatal("limitations must be explicit")
	}
}

func TestBoundShellScopeNeedsIndependentDigest(t *testing.T) {
	sum := digestOf(`[1,"r","g",[{"dependencies":[],"digest":null,"packageScripts":[],"path":"a.sh","sourceFile":false,"symbols":[]}]]`)
	data := []byte(strings.Replace(string(shellInv(shellEnt("a.sh"))), `"digest":"d"`, `"digest":"`+sum+`"`, 1))
	got, err := BoundShellScope(data, ShellDefaultSelector, sum)
	if err != nil || !got.DigestVerified || !reflect.DeepEqual(got.Paths, []string{"a.sh"}) {
		t.Fatalf("valid: %+v %v", got, err)
	}
	for _, bad := range []string{"", sum + " "} {
		if got, err := BoundShellScope(data, ShellDefaultSelector, bad); !errors.Is(err, ErrInventoryDigest) || got.DigestVerified || got.Paths != nil {
			t.Fatalf("wrong identity: %+v %v", got, err)
		}
	}
}

func TestShellScopeIgnoresUnselectedOversize(t *testing.T) {
	big := `{"path":"b.py","digest":"oversize:33554433:sha1:` + strings.Repeat("a", 40) + `"}`
	got, err := ShellScopeFor(shellInv(shellEnt("a.sh"), big), ShellDefaultSelector)
	if err != nil || len(got.Oversize) != 0 || len(got.Paths) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
}
