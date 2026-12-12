package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

const jsSelSeal = "sha256:" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func jsSelInventory(t *testing.T, entries []inventoryEntryDoc) ([]byte, string) {
	t.Helper()
	for i := range entries {
		if entries[i].Symbols == nil {
			entries[i].Symbols = []string{}
		}
		if entries[i].Dependencies == nil {
			entries[i].Dependencies = []string{}
		}
		if entries[i].PackageScripts == nil {
			entries[i].PackageScripts = []string{}
		}
	}
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g1", Entries: entries}
	sum := sha256.Sum256(canonicalInventoryTuple(&doc))
	doc.Digest = "sha256:" + hex.EncodeToString(sum[:])
	raw, err := json.Marshal(map[string]any{
		"schemaVersion": 1, "repositoryId": doc.RepositoryID, "generation": doc.Generation,
		"entries": doc.Entries, "digest": doc.Digest,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw, doc.Digest
}

func jsSelEntry(path string, sealed bool) inventoryEntryDoc {
	e := inventoryEntryDoc{Path: path}
	if sealed {
		d := jsSelSeal
		e.Digest = &d
	}
	return e
}

func jsSelSorted(es ...inventoryEntryDoc) []inventoryEntryDoc {
	for i := 1; i < len(es); i++ {
		for j := i; j > 0 && es[j-1].Path > es[j].Path; j-- {
			es[j-1], es[j] = es[j], es[j-1]
		}
	}
	return es
}

func jsSelPaths(u JSUnit) []string {
	var out []string
	for _, f := range u.Files {
		out = append(out, f.Path)
	}
	return out
}

func TestJSSelectorNestedOwnershipAndAllExtensions(t *testing.T) {
	var es []inventoryEntryDoc
	es = append(es, jsSelEntry("package.json", true), jsSelEntry("apps/web/package.json", true))
	for _, ext := range []string{"js", "jsx", "ts", "tsx", "mjs", "cjs", "mts", "cts", "TSX"} {
		es = append(es, jsSelEntry("apps/web/src/a_"+ext+"."+ext, true))
	}
	es = append(es,
		jsSelEntry("apps/web/types/x.d.ts", true),
		jsSelEntry("tools/run.cjs", true),
		jsSelEntry("README.md", true),
		jsSelEntry("apps/web/style.css", true),
	)
	raw, dig := jsSelInventory(t, jsSelSorted(es...))
	sel, err := SelectJSNativeFromInventory(raw, dig)
	if err != nil {
		t.Fatal(err)
	}
	if !sel.DigestVerified || sel.InventoryDigest != dig || len(sel.Units) != 2 {
		t.Fatalf("bad selection: %+v", sel)
	}
	root, web := sel.Units[0], sel.Units[1]
	if root.Dir != "" || web.Dir != "apps/web" {
		t.Fatalf("unit order: %q %q", root.Dir, web.Dir)
	}
	if got := jsSelPaths(root); len(got) != 1 || got[0] != "tools/run.cjs" {
		t.Fatalf("root files: %v", got)
	}
	if len(web.Files) != 10 { // 9 extension files incl. uppercase TSX + x.d.ts
		t.Fatalf("web files: %v", jsSelPaths(web))
	}
	got := strings.Join(jsSelPaths(web), ",")
	for _, want := range []string{"a_cts.cts", "a_mts.mts", "a_cjs.cjs", "a_tsx.tsx", "types/x.d.ts"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "css") || strings.Contains(got, "README") {
		t.Errorf("non-JS selected: %s", got)
	}
	if len(sel.Gaps) != 0 || len(sel.Unowned) != 0 {
		t.Fatalf("unexpected gaps: %+v", sel)
	}
}

func TestJSSelectorExclusionsUnownedAndUnsealed(t *testing.T) {
	es := jsSelSorted(
		jsSelEntry("pkg/package.json", true),
		jsSelEntry("pkg/node_modules/x/i.js", true),
		jsSelEntry("pkg/dist/o.js", true),
		jsSelEntry("pkg/.next/p.js", true),
		jsSelEntry("pkg/coverage/c.js", true),
		jsSelEntry("pkg/node_modules/package.json", true),
		jsSelEntry("pkg/src/ok.ts", true),
		jsSelEntry("pkg/src/unsealed.ts", false),
		jsSelEntry("loose/a.js", true),
		jsSelEntry("loose/b.ts", true),
	)
	raw, dig := jsSelInventory(t, es)
	sel, err := SelectJSNativeFromInventory(raw, dig)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Units) != 1 || sel.Units[0].Dir != "pkg" {
		t.Fatalf("units: %+v", sel.Units)
	}
	if got := jsSelPaths(sel.Units[0]); len(got) != 1 || got[0] != "pkg/src/ok.ts" {
		t.Fatalf("files: %v", got)
	}
	if len(sel.Excluded) != 4 || !strings.HasPrefix(sel.Excluded[0].Reason, "excluded-segment:") {
		t.Fatalf("excluded: %+v", sel.Excluded)
	}
	if len(sel.Unowned) != 2 || sel.Unowned[0].Reason != "no-owning-package" {
		t.Fatalf("unowned: %+v", sel.Unowned)
	}
	if len(sel.Gaps) != 1 || !strings.HasSuffix(sel.Gaps[0], "javascript-unowned-source:2") {
		t.Fatalf("gaps: %v", sel.Gaps)
	}
	ug := sel.Units[0].Gaps
	if len(ug) != 1 || !strings.HasSuffix(ug[0], "javascript-source-unsealed:pkg/src/unsealed.ts") {
		t.Fatalf("unit gaps: %v", ug)
	}
}

func TestJSSelectorZeroUnitsAndZeroFiles(t *testing.T) {
	raw, dig := jsSelInventory(t, jsSelSorted(jsSelEntry("a.ts", true)))
	sel, err := SelectJSNativeFromInventory(raw, dig)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Units) != 0 || len(sel.Unowned) != 1 || len(sel.Gaps) != 2 || !strings.HasSuffix(sel.Gaps[1], "javascript-not-applicable") {
		t.Fatalf("zero units: %+v", sel)
	}
	raw, dig = jsSelInventory(t, jsSelSorted(jsSelEntry("empty/package.json", true)))
	sel, err = SelectJSNativeFromInventory(raw, dig)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Units) != 1 || !sel.Units[0].ZeroFiles || len(sel.Units[0].Files) != 0 || len(sel.Units[0].Gaps) != 1 {
		t.Fatalf("zero files: %+v", sel.Units)
	}
}

func TestJSSelectorRequiresCanonicalSourceDigest(t *testing.T) {
	es := jsSelSorted(jsSelEntry("package.json", true), jsSelEntry("bad.ts", true))
	bad := "sha256:" + strings.Repeat("A", 64)
	es[0].Digest = &bad
	raw, dig := jsSelInventory(t, es)
	sel, err := SelectJSNativeFromInventory(raw, dig)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Units) != 1 || len(sel.Units[0].Files) != 0 || len(sel.Units[0].Gaps) != 2 || !strings.Contains(sel.Units[0].Gaps[0], "source-unsealed") {
		t.Fatalf("malformed source digest selected: %+v", sel)
	}
}

func TestJSSelectorVerifiesNestedSourceBytesOnly(t *testing.T) {
	data := []byte("export const nested = true;\n")
	digest := blobContentDigest(data)
	es := jsSelSorted(jsSelEntry("package.json", true), inventoryEntryDoc{Path: "app/src/nested.ts", Digest: &digest})
	raw, expected := jsSelInventory(t, es)
	sel, err := SelectJSNativeFromInventory(raw, expected)
	if err != nil {
		t.Fatal(err)
	}
	if sel.Evidence != JSInventoryOnly {
		t.Fatalf("selection claimed byte evidence: %q", sel.Evidence)
	}
	verified, err := VerifyJSNativeSelection(sel, map[string][]byte{"app/src/nested.ts": data})
	if err != nil || verified.Evidence != JSVerifiedSourceBytes {
		t.Fatalf("nested verification failed: %v %+v", err, verified)
	}
	tampered := append([]byte(nil), data...)
	tampered[0] = 'i'
	if _, err := VerifyJSNativeSelection(sel, map[string][]byte{"app/src/nested.ts": tampered}); err == nil {
		t.Fatal("tampered source accepted")
	}
	if _, err := VerifyJSNativeSelection(sel, map[string][]byte{}); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestJSSelectorFileCap(t *testing.T) {
	build := func(n int) JSUnit {
		es := []inventoryEntryDoc{jsSelEntry("package.json", true)}
		for i := 0; i < n; i++ {
			es = append(es, jsSelEntry(fmt.Sprintf("s/f%05d.ts", i), true))
		}
		raw, dig := jsSelInventory(t, jsSelSorted(es...))
		sel, err := SelectJSNativeFromInventory(raw, dig)
		if err != nil {
			t.Fatal(err)
		}
		return sel.Units[0]
	}
	at := build(JSMaxFilesPerUnit)
	if at.OverCap || len(at.Gaps) != 0 || len(at.Files) != JSMaxFilesPerUnit {
		t.Fatalf("at cap: over=%v gaps=%v n=%d", at.OverCap, at.Gaps, len(at.Files))
	}
	over := build(JSMaxFilesPerUnit + 1)
	if !over.OverCap || len(over.Gaps) != 1 || !strings.HasSuffix(over.Gaps[0], "javascript-file-cap:.:2001") {
		t.Fatalf("over cap: %+v", over.Gaps)
	}
}

func TestJSSelectorTamperAndExpectedDigest(t *testing.T) {
	raw, dig := jsSelInventory(t, jsSelSorted(jsSelEntry("package.json", true), jsSelEntry("a.ts", true)))
	tampered := []byte(strings.Replace(string(raw), `"a.ts"`, `"b.ts"`, 1))
	sel, err := SelectJSNativeFromInventory(tampered, dig)
	if !errors.Is(err, ErrInventoryDigest) || sel.DigestVerified || len(sel.Units) != 0 {
		t.Fatalf("tamper accepted: %v %+v", err, sel)
	}
	wrong := "sha256:" + strings.Repeat("0", 64)
	if _, err := SelectJSNativeFromInventory(raw, wrong); !errors.Is(err, ErrInventoryDigest) {
		t.Fatalf("wrong expected digest accepted: %v", err)
	}
	if _, err := SelectJSNativeFromInventory([]byte(`{"x":1}`), dig); !errors.Is(err, ErrShellInventory) {
		t.Fatalf("malformed accepted: %v", err)
	}
}
