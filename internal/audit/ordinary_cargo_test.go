package audit

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOfflineCargoStageKeepsOnlyPublicDataAndExplicitPacks(t *testing.T) {
	project, external, stage := t.TempDir(), t.TempDir(), t.TempDir()
	cache := "registry/cache/" + cargoPublicIndex + "/"
	index := "registry/index/" + cargoPublicIndex + "/"
	db := "git/db/example-0123456789abcdef/"
	object := strings.Repeat("a", 40)
	pack := db + "objects/pack/pack-" + object + ".pack"
	ref := db + "refs/remotes/origin/tags/v1"
	writeTree(t, external, map[string]string{cache + "demo-1.2.3.crate": "archive", index + ".cache/de/mo/demo": "metadata", index + "config.json": "untrusted", "config.toml": "project command", cache + "unknown.txt": "unknown", db + "hooks/post-checkout": "hook", db + "config": "external command", db + "objects/info/alternates": "external", ref: object + "\n", pack: "objects"})
	copyOne := func(dest string, explicit bool) {
		t.Helper()
		if err := copyCargoCache(context.Background(), project, external, dest, explicit); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{cache + "demo-1.2.3.crate": "archive", index + ".cache/de/mo/demo": "metadata"} {
			data, err := os.ReadFile(filepath.Join(dest, name))
			if err != nil || string(data) != want {
				t.Fatalf("%s missing: %v", name, err)
			}
		}
		for _, name := range []string{"config.toml", cache + "unknown.txt", db + "hooks/post-checkout", db + "objects/info/alternates"} {
			if _, err := os.Lstat(filepath.Join(dest, name)); !os.IsNotExist(err) {
				t.Fatalf("exposed %s", name)
			}
		}
		config, err := os.ReadFile(filepath.Join(dest, index+"config.json"))
		if err != nil || !strings.Contains(string(config), "static.crates.io") || strings.Contains(string(config), "untrusted") {
			t.Fatal("index config inherited")
		}
		for _, name := range []string{pack, ref, db + "config"} {
			data, err := os.ReadFile(filepath.Join(dest, name))
			if explicit && (err != nil || strings.Contains(string(data), "external")) || !explicit && !os.IsNotExist(err) {
				t.Fatalf("unexpected Git input for %q (explicit=%v)", name, explicit)
			}
		}
	}
	copyOne(stage, false)
	copyOne(t.TempDir(), true)
	if err := copyCargoCache(context.Background(), external, external, t.TempDir(), true); err == nil {
		t.Fatal("accepted project as Cargo cache")
	}
	writeTree(t, external, map[string]string{ref: "ref: refs/heads/untrusted\n"})
	if err := copyCargoCache(context.Background(), project, external, t.TempDir(), true); err == nil {
		t.Fatal("followed indirect ref")
	}
}

func TestRustScannerIsolationAndDatabaseReuse(t *testing.T) {
	var data cargoScannerData
	t.Setenv(cargoDataVariable, t.TempDir())
	home, err := data.prepare(context.Background(), t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer data.close()
	first := cargoScannerInvocation(ToolInvocation{Args: []string{"audit"}}, "cargo-audit", "", home, 0)
	later := cargoScannerInvocation(ToolInvocation{Args: []string{"audit"}}, "cargo-audit", "", home, 1)
	if !slices.Contains(first.Args, cargoScannerHome+rustSecDatabase) || slices.Contains(first.Args, "--no-fetch") || !slices.Contains(later.Args, "--no-fetch") {
		t.Fatal("database handling")
	}
	base := ToolInvocation{Args: []string{"--frozen", "check", "--disable-fetch"}}
	for version, old := range map[string]bool{"cargo-deny 0.18.3": true, "cargo-deny 0.22.3": false, "unknown": true} {
		check := cargoScannerInvocation(base, "cargo-deny", version, home, 0)
		if check.cargoHome != home || !slices.Contains(check.Args, "--frozen") || slices.Contains(check.Args, "--disable-fetch") != old || !slices.Contains(check.OKExits, 6) {
			t.Fatal(version, check)
		}
	}
	data.close()
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatal("scanner data survived cleanup")
	}
}

func TestRustWorkspaceReadersReconcileAllMembersAndTotals(t *testing.T) {
	first := `{"crate_name":"first","dependencies":[]}`
	second := `{"crate_name":"second","dependencies":[{"name":"x","project":"1","latest":"2"}]}`
	in := ToolReadInput{Stdout: []byte(first + "\n" + second)}
	if hits, err := readCargoOutdated(in); err != nil || len(hits) != 1 || !strings.Contains(hits[0].Message, "second") {
		t.Fatal(hits, err)
	}
	for _, bad := range []string{first + first, first + "{", first + `{"crate_name":"tail"}`, `{"crate_name":"only","dependencies":[{}]}`} {
		if _, err := readCargoOutdated(ToolReadInput{Stdout: []byte(bad)}); err == nil {
			t.Error("accepted partial workspace")
		}
	}
	if _, err := readCargoAudit(ToolReadInput{Stdout: []byte(`{"vulnerabilities":{"found":true,"count":1,"list":[]}}`)}); err == nil {
		t.Fatal("accepted lost advisory")
	}
	diagnostic := `{"type":"diagnostic","fields":{"severity":"error","message":"policy","code":"banned"}}`
	summary := `{"type":"summary","fields":{"advisories":{"errors":0,"warnings":0},"bans":{"errors":1,"warnings":0},"licenses":{"errors":1,"warnings":0},"sources":{"errors":0,"warnings":0}}}`
	in = ToolReadInput{Exit: 6, Stderr: []byte(diagnostic + diagnostic + summary)}
	if hits, err := readCargoDeny(in); err != nil || len(hits) != 2 {
		t.Fatal(hits, err)
	}
	for _, bad := range []string{diagnostic + summary, diagnostic + diagnostic + summary + summary, `{"type":"summary","fields":{}}`} {
		if _, err := readCargoDeny(ToolReadInput{Exit: 6, Stderr: []byte(bad)}); err == nil {
			t.Error("accepted inconsistent summary")
		}
	}
	in.Exit = 0
	if _, err := readCargoDeny(in); err == nil {
		t.Error("accepted contradictory exit")
	}
}

func TestOutdatedManifestsOnlyWritableInPrivateStage(t *testing.T) {
	project := t.TempDir()
	checkout := map[string]string{"nested/Cargo.toml": "[package]\n", "nested/Cargo.lock": "version = 4\n", "nested/src/lib.rs": "pub fn f() {}\n"}
	writeTree(t, project, checkout)
	in := toolPlanInput{digests: map[string]string{}}
	for name, body := range checkout {
		in.Paths = append(in.Paths, name)
		in.digests[name] = bytesDigest([]byte(body))
	}
	shared, private := scannerInputs{root: project}, scannerInputs{root: project, outdated: true}
	defer shared.close()
	defer private.close()
	for _, stage := range []*scannerInputs{&shared, &private} {
		dir, err := stage.prepare(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		for name := range checkout {
			info, err := os.Stat(filepath.Join(dir, name))
			writable := stage.outdated && !strings.HasSuffix(name, ".rs")
			if err != nil || (info.Mode().Perm()&0200 != 0) != writable {
				t.Fatalf("%s permissions (private=%v): %v", name, stage.outdated, err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(private.dir, "nested/Cargo.lock"), []byte("disposable"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{project, shared.dir} {
		raw, err := os.ReadFile(filepath.Join(dir, "nested/Cargo.lock"))
		if err != nil || string(raw) != checkout["nested/Cargo.lock"] {
			t.Fatal("manifest shared across scanners")
		}
	}
}
