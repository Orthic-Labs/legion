package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	lockSum  = "00000000000000000000000000000000000000000000000000000000000000aa"
	storeFn  = "pub fn persist(body: &str) -> bool {\n    body.is_empty()\n}\n"
	otherReg = "registry+https://crates.example.com/index"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func scanTree(t *testing.T, files map[string]string, depRoot string) flowScan {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, files)
	var frozen FrozenFiles
	for name, body := range files {
		frozen.Files = append(frozen.Files, FrozenFile{Path: name, Digest: bytesDigest([]byte(body)), Judged: true})
	}
	slices.SortFunc(frozen.Files, func(a, b FrozenFile) int { return strings.Compare(a.Path, b.Path) })
	return scanFlows(root, frozen, depRoot)
}

func lockEntry(name, version, source string) string {
	return "\n[[package]]\nname = \"" + name + "\"\nversion = \"" + version + "\"\nsource = \"" + source + "\"\nchecksum = \"" + lockSum + "\"\n"
}

// callerApp is one handler that calls crate::persist, with the given dependency line and lock entries.
func callerApp(crate, dependency, lock string) map[string]string {
	return map[string]string{
		"src-tauri/Cargo.toml":      "[package]\nname = \"mail\"\nversion = \"0.1.0\"\n\n[dependencies]\n" + dependency + "\n",
		"src-tauri/Cargo.lock":      "version = 3\n" + lock,
		"src-tauri/tauri.conf.json": "{}\n",
		"src-tauri/src/main.rs":     "#[tauri::command]\nfn save(body: String) -> bool {\n    " + crate + "::persist(&body)\n}\n\nfn main() {\n    run(tauri::generate_handler![save]);\n}\n",
	}
}

func storePackage(lib string) map[string]string {
	return map[string]string{
		"store-0.3.1/Cargo.toml": "[package]\nname = \"store\"\nversion = \"0.3.1\"\n",
		"store-0.3.1/src/lib.rs": lib,
	}
}

func checksumRecord(t *testing.T, sum string, files map[string]string) string {
	t.Helper()
	sums := map[string]string{}
	for name, body := range files {
		sums[strings.TrimPrefix(name, "store-0.3.1/")] = strings.TrimPrefix(bytesDigest([]byte(body)), "sha256:")
	}
	raw, err := json.Marshal(map[string]any{"package": sum, "files": sums})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func onlyFlow(t *testing.T, s flowScan) *flow {
	t.Helper()
	if len(s.flows) != 1 {
		t.Fatalf("want one flow, got %d", len(s.flows))
	}
	for _, fl := range s.flows {
		return fl
	}
	return nil
}

func dependencySites(fl *flow) (out []string) {
	for _, site := range fl.Sites {
		if site.Role == "dependency" {
			out = append(out, site.Path)
		}
	}
	return out
}

func TestDependencyFolderMustProveItIsTheLockedPackage(t *testing.T) {
	const unpacked = "index.crates.io-1949cf8c6b5b557f"
	record := func(sum string) func(*testing.T, map[string]string) {
		return func(t *testing.T, files map[string]string) {
			files["store-0.3.1/.cargo-checksum.json"] = checksumRecord(t, sum, files)
		}
	}
	for name, c := range map[string]struct {
		source, folder string
		prepare        func(*testing.T, map[string]string)
		want           string // empty when the source must be read
	}{
		"checksum record equals the lock":           {otherReg, "vendor", record(lockSum), ""},
		"cargo unpacked it from crates.io":          {cratesIOSource, unpacked, nil, ""},
		"same name and version, nothing else":       {cratesIOSource, "vendor", nil, "nothing on disk proves"},
		"crates.io folder, lock names another host": {otherReg, unpacked, nil, "nothing on disk proves"},
		"checksum record of another package":        {cratesIOSource, "vendor", record(strings.Repeat("b", 64)), "does not equal the checksum"},
		"file altered after the checksum record": {cratesIOSource, "vendor", func(t *testing.T, files map[string]string) {
			record(lockSum)(t, files)
			files["store-0.3.1/src/lib.rs"] += "// changed\n"
		}, "differs from the checksum record"},
	} {
		depRoot := filepath.Join(t.TempDir(), c.folder)
		files := storePackage(storeFn)
		if c.prepare != nil {
			c.prepare(t, files)
		}
		writeFiles(t, depRoot, files)
		scan := scanTree(t, callerApp("store", `store = "0.3.1"`, lockEntry("store", "0.3.1", c.source)), depRoot)
		sites := dependencySites(onlyFlow(t, scan))
		_, _, _, limits, withheld := scan.context([]string{"src-tauri/src/main.rs"})
		if c.want == "" {
			if !slices.Equal(sites, []string{"~dep/cargo/store@0.3.1/src/lib.rs"}) || len(withheld) != 0 {
				t.Errorf("%s: sites %v, withheld %v", name, sites, withheld)
			}
			continue
		}
		if len(sites) != 0 || !strings.Contains(strings.Join(withheld, "\n"), c.want) {
			t.Errorf("%s: sites %v, withheld %v, limits %v", name, sites, withheld, limits)
		}
	}
}

func TestPackageFolderThatLinksOutOfTheDependencyRootIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need a privilege on Windows")
	}
	base := t.TempDir()
	depRoot, outside := filepath.Join(base, "deps"), filepath.Join(base, "outside")
	files := storePackage(storeFn)
	files["store-0.3.1/.cargo-checksum.json"] = checksumRecord(t, lockSum, files)
	writeFiles(t, outside, files)
	if err := os.MkdirAll(depRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "store-0.3.1"), filepath.Join(depRoot, "store-0.3.1")); err != nil {
		t.Skip("symbolic links are not available")
	}
	scan := scanTree(t, callerApp("store", `store = "0.3.1"`, lockEntry("store", "0.3.1", cratesIOSource)), depRoot)
	pkg := scan.packages["~dep/cargo/store@0.3.1"]
	if pkg == nil || pkg.Available || !strings.Contains(pkg.Limitation, "is not under the dependency folder") || len(dependencySites(onlyFlow(t, scan))) != 0 {
		t.Fatalf("a package folder outside the authorized root was opened: %+v", pkg)
	}
	plan := ReviewPlan{Dependencies: []DependencyPackage{{Name: "store", Version: "0.3.1", Prefix: "~dep/cargo/store@0.3.1", Root: depRoot, Available: true}}}
	if _, err := plan.readDependencyFile("~dep/cargo/store@0.3.1/src/lib.rs", bytesDigest([]byte(storeFn))); err == nil {
		t.Fatal("a recheck read through the link")
	}
}

func TestDependencyNameIsBoundOrLeftUnresolved(t *testing.T) {
	const reg = cratesIOSource
	lib := map[string]string{"lib": storeFn}
	for name, c := range map[string]struct {
		crate, dependency, lock string
		src                     map[string]string
		want                    string // empty when the definition must be found
	}{
		"alias in Cargo.toml is followed": {"drafts", `drafts = { package = "store", version = "0.3.1" }`, lockEntry("store", "0.3.1", reg) + lockEntry("drafts", "9.9.9", reg), lib, ""},
		"re-exported from its module":     {"store", `store = "0.3.1"`, lockEntry("store", "0.3.1", reg), map[string]string{"lib": "mod disk;\npub use disk::persist;\n", "disk": storeFn}, ""},
		"two locked versions":             {"store", `store = "0.3.1"`, lockEntry("store", "0.3.1", reg) + lockEntry("store", "0.2.0", reg), lib, "several packages named store"},
		"declared but not locked":         {"store", `store = "0.3.1"`, "", lib, "no Cargo.lock entry"},
		"two public definitions":          {"store", `store = "0.3.1"`, lockEntry("store", "0.3.1", reg), map[string]string{"lib": "mod a;\nmod b;\npub use b::persist;\n", "a": storeFn, "b": storeFn}, "2 public functions"},
		"defined but not re-exported":     {"store", `store = "0.3.1"`, lockEntry("store", "0.3.1", reg), map[string]string{"lib": "mod a;\n", "a": storeFn}, "does not re-export"},
	} {
		depRoot := t.TempDir()
		files := storePackage("")
		for module, body := range c.src {
			files["store-0.3.1/src/"+module+".rs"] = body
		}
		files["store-0.3.1/.cargo-checksum.json"] = checksumRecord(t, lockSum, files)
		writeFiles(t, depRoot, files)
		scan := scanTree(t, callerApp(c.crate, c.dependency, c.lock), depRoot)
		sites := dependencySites(onlyFlow(t, scan))
		_, _, _, _, withheld := scan.context([]string{"src-tauri/src/main.rs"})
		if c.want == "" && (len(sites) != 1 || !strings.HasPrefix(sites[0], "~dep/cargo/store@0.3.1/src/") || len(withheld) != 0) {
			t.Errorf("%s: sites %v, withheld %v", name, sites, withheld)
		}
		if c.want != "" && (len(sites) != 0 || !strings.Contains(strings.Join(withheld, "\n"), c.want)) {
			t.Errorf("%s: sites %v, withheld %v", name, sites, withheld)
		}
	}
}

// Both apps name a command save and a module db. Each lacks an edge that the other has.
func TestTwoAppsNeverFillEachOthersMissingEdge(t *testing.T) {
	scan := scanTree(t, map[string]string{
		"apps/one/src-tauri/tauri.conf.json": "{}\n",
		"apps/one/src/a.ts":                  "invoke(\"save\");\n",
		"apps/one/src-tauri/src/db.rs":       "pub fn store() {}\n",
		"apps/two/src-tauri/tauri.conf.json": "{}\n",
		"apps/two/src-tauri/src/main.rs":     "#[tauri::command]\nfn save() {\n    db::store()\n}\n\nfn main() {\n    run(tauri::generate_handler![save]);\n}\n",
		"shared/b.ts":                        "invoke(\"save\");\n",
	}, "")
	one, two := scan.flows["apps/one\x00save"], scan.flows["apps/two\x00save"]
	if len(scan.flows) != 2 || one == nil || two == nil {
		t.Fatalf("the two apps do not keep their own flows: %v", scan.flows)
	}
	for app, fl := range map[string]*flow{"apps/one/": one, "apps/two/": two} {
		for _, site := range fl.Sites {
			if !strings.HasPrefix(site.Path, app) {
				t.Errorf("the flow of %s holds %s", app, site.Path)
			}
		}
	}
	if !strings.Contains(strings.Join(one.Missing, "\n"), "no #[tauri::command]") {
		t.Errorf("the handler of the other app hid a missing one: %v", one.Missing)
	}
	if !strings.Contains(strings.Join(two.Missing, "\n"), "no literal frontend caller") {
		t.Errorf("the caller of the other app hid a missing one: %v", two.Missing)
	}
	if !strings.Contains(strings.Join(scan.unresolved["shared/b.ts"], "\n"), "outside every Tauri app") {
		t.Errorf("a caller whose app cannot be told is not reported: %v", scan.unresolved)
	}
}

func TestWithheldEvidenceKeepsALensAGapAndOmittedGuidesDoNot(t *testing.T) {
	id := "reasoning.correctness"
	scopes := LensScopes{Lenses: map[string]LensScope{id: {Paths: []string{"one.rs"}}}}
	all := map[string]bool{"one.rs": true}
	row := func(ref InvocationRef) CheckRow {
		ref.Lens, ref.Unit = id, "u001"
		plan := &ReviewPlan{Lenses: []ReviewLens{{ID: id, Units: []string{"u001"}}}, Invocations: []InvocationRef{ref}}
		return settleLensRow(t.TempDir(), CheckRow{ID: id}, scopes, plan, all, all, false)
	}
	if got := row(InvocationRef{OmittedGuides: []string{"rubric-rust"}}); got.Status != CheckChecked {
		t.Fatalf("an optional guide blocked a complete review: %+v", got)
	}
	got := row(InvocationRef{Withheld: []string{"dependency store@0.3.1: not there"}})
	if got.Status != CheckGap || len(got.Gaps) != 1 || !strings.Contains(got.Gaps[0], "store@0.3.1") || !strings.Contains(got.Close, "--dependency-root") {
		t.Fatalf("withheld evidence did not leave a usable gap: %+v", got)
	}
}

func TestInspectedDependencySourceCarriesItsProvenanceAndStaysCitable(t *testing.T) {
	const unpacked = "index.crates.io-1949cf8c6b5b557f"
	for name, c := range map[string]struct {
		folder, source, provenance string
		record                     bool
	}{
		"cache folder, no checksum record": {unpacked, cratesIOSource, provenanceName, false},
		"checksum record beside the files": {"vendor", otherReg, provenanceRecord, true},
	} {
		depRoot := filepath.Join(t.TempDir(), c.folder)
		files := storePackage(storeFn)
		if c.record {
			files["store-0.3.1/.cargo-checksum.json"] = checksumRecord(t, lockSum, files)
		}
		writeFiles(t, depRoot, files)
		scan := scanTree(t, callerApp("store", `store = "0.3.1"`, lockEntry("store", "0.3.1", c.source)), depRoot)
		pkg := scan.packages["~dep/cargo/store@0.3.1"]
		if pkg == nil || !pkg.Available || pkg.Provenance != c.provenance {
			t.Errorf("%s: package %+v", name, pkg)
			continue
		}
		_, cps, _, limits, withheld := scan.context([]string{"src-tauri/src/main.rs"})
		if len(cps) != 1 || cps[0].Kind != "dependency" || cps[0].Provenance != c.provenance || len(withheld) != 0 {
			t.Errorf("%s: counterparts %+v, withheld %v", name, cps, withheld)
			continue
		}
		plan := ReviewPlan{Dependencies: []DependencyPackage{*pkg}}
		if _, err := plan.readDependencyFile(cps[0].Path, cps[0].Digest); err != nil {
			t.Errorf("%s: the source cannot be cited: %v", name, err)
		}
		said := strings.ToLower(strings.Join(limits, "\n") + provenanceNote(c.provenance))
		if !strings.Contains(said, "not shown to be the locked package") || strings.Contains(said, "exact") || strings.Contains(said, "shipped") {
			t.Errorf("%s: the packet does not say the source is unverified: %v", name, limits)
		}
	}
	if !strings.Contains(provenanceNote(provenanceRecord), "not proof") || !strings.Contains(provenanceNote(provenanceName), "not checked against Cargo.lock") {
		t.Errorf("the provenance notes overstate what is known")
	}
}

// flowRows freezes the invocations of the save flow for the given units and
// returns the row of each lens, each of which reads the files listed for it.
func flowRows(t *testing.T, files map[string]string, depRoot string, units [][]string, lenses []flowLens) map[string]CheckRow {
	t.Helper()
	t.Setenv("LEGION_PLUGIN_ROOT", "")
	t.Setenv("CLAUDE_PLUGIN_ROOT", "")
	root := t.TempDir()
	writeFiles(t, root, files)
	var frozen FrozenFiles
	for name, body := range files {
		frozen.Files = append(frozen.Files, FrozenFile{Path: name, Digest: bytesDigest([]byte(body)), Judged: true})
	}
	slices.SortFunc(frozen.Files, func(a, b FrozenFile) int { return strings.Compare(a.Path, b.Path) })
	scan := scanFlows(root, frozen, depRoot)
	plan := &ReviewPlan{FilesDigest: bytesDigest([]byte("files"))}
	for i, unitFiles := range units {
		id := "u00" + strconv.Itoa(i+1)
		plan.Units = append(plan.Units, ReviewUnit{ID: id, Digest: bytesDigest([]byte(id)), Files: unitFiles})
	}
	scopes := LensScopes{Lenses: map[string]LensScope{}}
	covered := map[string]bool{}
	for name := range files {
		covered[name] = true
	}
	for _, l := range lenses {
		lens := ReviewLens{ID: l.id}
		for _, u := range plan.Units {
			if slices.ContainsFunc(u.Files, func(p string) bool { return slices.Contains(l.paths, p) }) {
				lens.Units = append(lens.Units, u.ID)
			}
		}
		plan.Lenses = append(plan.Lenses, lens)
		scopes.Lenses[l.id] = LensScope{Paths: l.paths}
	}
	if _, err := plan.freezeGuidance(root, frozen, "", scan); err != nil {
		t.Fatal(err)
	}
	rows := map[string]CheckRow{}
	for _, l := range lenses {
		rows[l.id] = settleLensRow(t.TempDir(), CheckRow{ID: l.id}, scopes, plan, covered, covered, false)
	}
	return rows
}

type flowLens struct {
	id    string
	paths []string
}

func TestUnresolvedEffectIsAGapForEveryLensThatHoldsTheHandlerPackedOrSplit(t *testing.T) {
	const caller, handler = "src/App.tsx", "src-tauri/src/main.rs"
	lenses := []flowLens{
		{"reasoning.security", []string{caller}},
		{"reasoning.correctness", []string{caller, handler}},
		{"reasoning.minimize", []string{caller}},
	}
	layouts := map[string][][]string{
		"packed": {{caller, handler}},
		"split":  {{caller}, {handler}},
	}
	for _, withDependency := range []bool{false, true} {
		files := callerApp("store", `store = "0.3.1"`, lockEntry("store", "0.3.1", cratesIOSource))
		files[caller] = "invoke(\"save\");\n"
		depRoot := ""
		if withDependency {
			depRoot = t.TempDir()
			pkg := storePackage(storeFn)
			pkg["store-0.3.1/.cargo-checksum.json"] = checksumRecord(t, lockSum, pkg)
			writeFiles(t, depRoot, pkg)
		}
		counts := map[string]map[string]int{}
		for layout, units := range layouts {
			rows := flowRows(t, files, depRoot, units, lenses)
			counts[layout] = map[string]int{}
			for _, l := range lenses {
				row := rows[l.id]
				counts[layout][l.id] = row.Files
				needsIt := !withDependency && l.id != "reasoning.minimize"
				switch {
				case needsIt && (row.Status != CheckGap || len(row.Gaps) == 0 || !strings.Contains(row.Gaps[0], "evidence-withheld") || !strings.Contains(row.Gaps[0], "store@0.3.1")):
					t.Errorf("%s %s: the missing effect did not leave a gap: %+v", layout, l.id, row)
				case !needsIt && row.Status != CheckChecked:
					t.Errorf("%s %s dependency=%v: a lens with nothing missing is not checked: %+v", layout, l.id, withDependency, row)
				}
			}
		}
		for _, l := range lenses {
			if counts["packed"][l.id] != len(l.paths) || counts["split"][l.id] != len(l.paths) {
				t.Errorf("%s: reviewed files differ between packed %d and split %d, want %d", l.id, counts["packed"][l.id], counts["split"][l.id], len(l.paths))
			}
		}
	}
}

func TestAHandlerBeyondTheLimitIsWithheldUnlessTheLensReadsItElsewhere(t *testing.T) {
	scan := flowScan{flows: map[string]*flow{}}
	var handlers []string
	for i := range maxCounterparts + 1 {
		n := strconv.Itoa(i)
		handlers = append(handlers, "src-tauri/src/h"+n+".rs")
		scan.flows["c"+n] = &flow{Command: "c" + n, Sites: []flowSite{
			{Role: "caller", Path: "src/App.tsx", Line: i + 1}, {Role: "handler", Path: handlers[i], Line: 1}}}
	}
	_, cps, omitted, _, withheld := scan.context([]string{"src/App.tsx"})
	if len(cps) != maxCounterparts || omitted != 1 || len(withheld) != 1 || !strings.Contains(withheld[0], handlers[maxCounterparts]) {
		t.Errorf("a handler nobody showed the lens must be named: %d counterparts, %d omitted, %v", len(cps), omitted, withheld)
	}
	if _, _, _, _, withheld = scan.context([]string{"src/App.tsx"}, handlers...); len(withheld) != 0 {
		t.Errorf("a handler the lens reads in another unit is not missing: %v", withheld)
	}
}

func TestSecurityTopicsNotAssessedAreShownApartFromNotApplicable(t *testing.T) {
	lens := "reasoning.security"
	plan := &ReviewPlan{Lenses: []ReviewLens{{ID: lens, Units: []string{"u1", "u2", "u3"}, Questions: []string{"security.a — first?", "security.b — second?", "a plain question"}}}}
	topics := securityTopics(plan, []ReviewRecord{
		{Lens: lens, Unit: "u1", Topics: map[string]string{"security.a": "Input is validated in parse.", "security.b": "Not applicable: no network."}},
		{Lens: lens, Unit: "u2", Topics: map[string]string{"security.a": "not assessed: source withheld", "security.b": "Not applicable: no network."}},
	})
	want := []SecurityTopic{{ID: "security.a", Units: 3, Assessed: 1, NotAssessed: 2}, {ID: "security.b", Units: 3, NotApplicable: 2, NotAssessed: 1}}
	if !slices.Equal(topics, want) {
		t.Fatalf("got %+v, want %+v", topics, want)
	}
	var b strings.Builder
	renderSecurityTopics(&b, topics)
	open, ruledOut, found := strings.Cut(b.String(), "not applicable")
	if !found || !strings.Contains(open, "not assessed") || !strings.Contains(open, "security.a") || strings.Contains(ruledOut, "security.a") || !strings.Contains(ruledOut, "security.b") {
		t.Fatalf("the report does not keep the two apart:\n%s", b.String())
	}
}
