package skillprofile

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func testLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	entries := make([]map[string]any, 0, len(CoreFamilies))
	for _, id := range CoreFamilies {
		content := "# " + id + "\n\nPortable source for " + id + ".\n"
		relative := filepath.Join("library", "core", id)
		if err := os.MkdirAll(filepath.Join(root, relative), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, relative, "SKILL.md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, map[string]any{
			"id":      id,
			"version": "1.0.1",
			"digest":  strings.Repeat("a", 64),
			"domain":  "core",
			"path":    filepath.ToSlash(relative),
			"files": []map[string]any{{
				"path":   "SKILL.md",
				"sha256": contentHash(content),
			}},
		})
	}
	for _, guide := range GuideDefs {
		if guide.ID == "pull" || guide.ID == "push" {
			continue
		}
		content := "# " + guide.ID + " guide\n\nConditioned source for " + guide.ID + ".\n"
		relative := filepath.Join("library", "engineering", guide.ID)
		if err := os.MkdirAll(filepath.Join(root, relative), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, relative, "SKILL.md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, map[string]any{
			"id":      guide.ID,
			"version": "1.0.1",
			"digest":  strings.Repeat("b", 64),
			"domain":  "engineering",
			"path":    filepath.ToSlash(relative),
			"files": []map[string]any{{
				"path":   "SKILL.md",
				"sha256": contentHash(content),
			}},
		})
	}
	manifest := map[string]any{"schema": 1, "skills": entries}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "library", "manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, diag bytes.Buffer
	code := RunCLI(args, &out, &diag)
	return code, out.String(), diag.String()
}

func TestRunCLIRenderReadApplyAndDriftGuard(t *testing.T) {
	library := testLibrary(t)
	rendered := filepath.Join(t.TempDir(), "rendered")
	code, _, diag := runCLI(t, "render", "--library", library, "--out", rendered, "--name", "default", "--revision", "1", "--condition", "code-change")
	if code != 0 {
		t.Fatalf("render code=%d diag=%s", code, diag)
	}
	p, receipt, err := Read(rendered)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "default" || len(p.Skills) != len(CoreFamilies) || len(p.Guides) != 1 || p.Guides[0].ID != "blueprint" || p.Guides[0].Content == "" || receipt.Projection != "default" || p.Skills[0].Content == "" {
		t.Fatalf("readback = %+v / %+v", p, receipt)
	}
	if len(receipt.OmittedGuides) != len(GuideDefs)-1 || strings.Contains(strings.Join(receipt.OmittedGuides, ","), "blueprint") {
		t.Fatalf("omitted guides = %v", receipt.OmittedGuides)
	}
	if _, err := os.Stat(filepath.Join(rendered, "guides", "blueprint", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	applied := filepath.Join(t.TempDir(), "applied")
	code, output, diag := runCLI(t, "apply", "--from", rendered, "--to", applied)
	if code != 0 {
		t.Fatalf("apply code=%d diag=%s", code, diag)
	}
	if !strings.Contains(output, `"projection"`) {
		t.Fatalf("apply output = %s", output)
	}
	if _, _, err := Read(applied); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(applied, "guides", "blueprint", "SKILL.md"), []byte("guide drift\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, diag = runCLI(t, "read", "--dir", applied)
	if code != 1 || !strings.Contains(diag, "guide blueprint content drifted") {
		t.Fatalf("guide drift code=%d diag=%s", code, diag)
	}

	if err := os.WriteFile(filepath.Join(rendered, "skills", p.Skills[0].ID, "SKILL.md"), []byte("drift\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, diag = runCLI(t, "read", "--dir", rendered)
	if code != 1 || !strings.Contains(diag, "content drifted") {
		t.Fatalf("drift code=%d diag=%s", code, diag)
	}
}

func TestBuildAutoGuidesAndExternalPullPush(t *testing.T) {
	source := source()
	p, receipt, err := Build(Request{Name: "context", Revision: 1, Conditions: []string{"archive", "code-change", "context"}}, source, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Guides) != 4 || !strings.Contains(strings.Join(receipt.Guides, ","), "blueprint") {
		t.Fatalf("guides = %+v receipt = %+v", p.Guides, receipt)
	}
	if !strings.Contains(strings.Join(receipt.ExternalGuides, ","), "pull") || !strings.Contains(strings.Join(receipt.ExternalGuides, ","), "push") {
		t.Fatalf("external guides = %v", receipt.ExternalGuides)
	}
	if len(receipt.OmittedGuides) != len(GuideDefs)-4 {
		t.Fatalf("omitted guides = %v", receipt.OmittedGuides)
	}
}

func TestBuildBindsMethodsAndSourceBoundInputs(t *testing.T) {
	content := "principles source\n"
	inputs := []ProjectInput{{ID: "principles", Description: "durable project principles", Revision: 7, SourceDigest: strings.Repeat("c", 64), Scope: "project", ContentSHA256: contentHash(content), Content: content}}
	src, err := LoadLibrary(testLibrary(t))
	if err != nil {
		t.Fatal(err)
	}
	p, receipt, err := Build(Request{Name: "review", Revision: 2, Kind: "review", Target: "macos", Inputs: inputs}, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Methods) != 2 || p.Methods[0].Status != "bound" || p.Methods[1].Status != "bound" {
		t.Fatalf("method bindings = %+v", p.Methods)
	}
	if len(receipt.InputExposure) != 1 || receipt.InputExposure[0].Status != "bound" || receipt.Usage.TokensKnown || receipt.Usage.CostKnown {
		t.Fatalf("input exposure = %+v usage = %+v", receipt.InputExposure, receipt.Usage)
	}
	dir := filepath.Join(t.TempDir(), "projection")
	if err := Write(dir, p, receipt); err != nil {
		t.Fatal(err)
	}
	read, _, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if read.Inputs[0].Content != content {
		t.Fatalf("input content = %q", read.Inputs[0].Content)
	}
}

func TestRollbackPreservesEightFamilyProjection(t *testing.T) {
	source, err := LoadLibrary(testLibrary(t))
	if err != nil {
		t.Fatal(err)
	}
	families := []string{"architect", "workorder", "debug", "qa", "review", "audit", "writing", "designer"}
	old, receipt, err := Build(Request{Name: "prior", Revision: 1, Families: families}, source, nil)
	if err != nil {
		t.Fatal(err)
	}
	current, next, err := Build(Request{Name: "current", Revision: 2}, source, &old)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	prior, active, out := filepath.Join(root, "prior"), filepath.Join(root, "active"), filepath.Join(root, "restored")
	if err := Write(prior, old, receipt); err != nil {
		t.Fatal(err)
	}
	if err := Write(active, current, next); err != nil {
		t.Fatal(err)
	}
	if code, _, diag := runCLI(t, "rollback", "--current", active, "--prior", prior, "--out", out); code != 0 {
		t.Fatalf("rollback: %s", diag)
	}
	got, _, err := Read(out)
	if err != nil || len(got.Skills) != 8 || got.ReceiptHash != old.ReceiptHash {
		t.Fatalf("restored %d families, receipt %s, error %v", len(got.Skills), got.ReceiptHash, err)
	}
}

func TestRunCLIRollbackUsesReceiptGuard(t *testing.T) {
	library := testLibrary(t)
	source, err := LoadLibrary(library)
	if err != nil {
		t.Fatal(err)
	}
	prior, priorReceipt, err := Build(Request{Name: "old", Revision: 1, Conditions: []string{"code-change"}}, source, nil)
	if err != nil {
		t.Fatal(err)
	}
	current, currentReceipt, err := Build(Request{Name: "new", Revision: 2, Conditions: []string{"code-change"}}, source, &prior)
	if err != nil {
		t.Fatal(err)
	}
	priorDir := filepath.Join(t.TempDir(), "prior")
	currentDir := filepath.Join(t.TempDir(), "current")
	if err := Write(priorDir, prior, priorReceipt); err != nil {
		t.Fatal(err)
	}
	if err := Write(currentDir, current, currentReceipt); err != nil {
		t.Fatal(err)
	}

	rolledBack := filepath.Join(t.TempDir(), "rolled-back")
	code, _, diag := runCLI(t, "rollback", "--current", currentDir, "--prior", priorDir, "--out", rolledBack)
	if code != 0 {
		t.Fatalf("rollback code=%d diag=%s", code, diag)
	}
	result, _, err := Read(rolledBack)
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "old" || result.Revision != 1 || len(result.Guides) != 1 || result.Guides[0].Content == "" {
		t.Fatalf("rollback result = %+v", result)
	}

	wrongDir := filepath.Join(t.TempDir(), "wrong")
	wrong, wrongReceipt, err := Build(Request{Name: "wrong", Revision: 3}, source, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(wrongDir, wrong, wrongReceipt); err != nil {
		t.Fatal(err)
	}
	code, _, diag = runCLI(t, "rollback", "--current", currentDir, "--prior", wrongDir, "--out", filepath.Join(t.TempDir(), "rejected"))
	if code != 1 || !strings.Contains(diag, "does not match") {
		t.Fatalf("rollback guard code=%d diag=%s", code, diag)
	}
}

func TestCLIInputPacketAndPrior(t *testing.T) {
	root := t.TempDir()
	lib, one, two := testLibrary(t), filepath.Join(root, "p1"), filepath.Join(root, "p2")
	input := filepath.Join(root, "packet.json")
	content := "Approved excerpt"
	raw, _ := json.Marshal([]map[string]any{{"id": "goals", "scope": "test", "revision": 2, "source_digest": strings.Repeat("f", 64), "excerpt": content, "content_sha256": contentHash(content)}})
	if err := os.WriteFile(input, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if c, _, d := runCLI(t, "render", "--library", lib, "--out", one, "--name", "core", "--revision", "1"); c != 0 {
		t.Fatal(d)
	}
	if c, _, d := runCLI(t, "render", "--library", lib, "--out", two, "--name", "core", "--revision", "2", "--prior", one, "--inputs", input); c != 0 {
		t.Fatal(d)
	}
	p, r, err := Read(two)
	if err != nil || p.PreviousHash == "" || len(r.InputExposure) != 3 {
		t.Fatal(err, r)
	}
	for _, v := range r.InputExposure {
		if v.ID == "goals" && v.Status != "bound" {
			t.Fatal(v)
		}
	}
	if c, _, d := runCLI(t, "rollback", "--current", two, "--prior", one, "--out", filepath.Join(root, "back")); c != 0 {
		t.Fatal(d)
	}
}

// The real manifest and canonical skills must render with their named support
// files; internal procedure copies never appear as discoverable SKILL.md files.
func TestActualLibraryPortableReferences(t *testing.T) {
	library := filepath.Join("..", "..", "skill-library")
	src, err := LoadLibrary(library)
	if err != nil {
		t.Fatal(err)
	}
	compact, _, err := Build(Request{Name: "compact", Revision: 1, Families: []string{"workorder"}, Kind: "implementation"}, src, nil)
	if err != nil || len(compact.Methods) != 3 || compact.Methods[1].Status != "bound" || compact.Methods[2].Status != "unavailable" {
		t.Fatalf("compact Workorder must bind its Test procedure without claiming QA: %+v, %v", compact.Methods, err)
	}
	p, r, err := Build(Request{Name: "actual", Revision: 1}, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "profile")
	if err := Write(dir, p, r); err != nil {
		t.Fatal(err)
	}
	for _, skill := range p.Skills {
		if skill.Family != "workorder" {
			continue
		}
		only := []VisibleSkill{skill}
		if got := methodBindings(Request{Kind: "implementation"}, only); got[1].Status != "bound" {
			t.Fatalf("missing inline test-first procedure: %v", got)
		}
		for _, kind := range []string{"test", "regression"} {
			if got := methodBindings(Request{Kind: kind}, only); got[0].Status != "unavailable" {
				t.Fatalf("inline procedure exposed as standalone %s: %v", kind, got)
			}
		}
	}
	for _, path := range []string{
		"skills/architect/references/intake-and-acceptance.md",
		"skills/workorder/references/implementation.md",
		"skills/workorder/references/ledger.md",
		"skills/workorder/references/internal/test/procedure.md",
		"skills/workorder/references/internal/test/references/test-quality.md",
		"skills/workorder/references/checks.md",
		"skills/workorder/references/parallel.md",
		"skills/qa/references/manual.md",
		"skills/test/SKILL.md",
		"skills/test/references/regression/procedure.md",
		"skills/test/references/test-first.md",
		"skills/qa/references/visual/procedure.md",
		"skills/qa/references/visual/visual-qa-capture.md",
		"skills/audit/references/internal/test/procedure.md",
		"skills/audit/references/internal/test/references/regression/register.schema.json",
		"_shared/review-evidence.md",
	} {
		if data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path))); err != nil || len(data) == 0 {
			t.Fatalf("required reference %s: %v", path, err)
		}
	}
	for _, path := range []string{"skills/tdd/SKILL.md", "skills/grill/SKILL.md", "skills/spec/SKILL.md", "skills/dispatch/SKILL.md", "skills/tasklist/SKILL.md", "skills/build/SKILL.md", "skills/plan/SKILL.md", "skills/audit-visual/SKILL.md", "skills/regression/SKILL.md", "skills/qa/references/internal/test/procedure.md", "skills/qa/references/internal/test/SKILL.md", "skills/qa/evals/evals.json"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(path))); !os.IsNotExist(err) {
			t.Fatalf("unexpected exposed file %s: %v", path, err)
		}
	}
	if _, _, err := Read(dir); err != nil {
		t.Fatal(err)
	}
}

func libraryWithReference(t *testing.T) (string, string) {
	t.Helper()
	lib := testLibrary(t)
	manifest := filepath.Join(lib, "library", "manifest.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Schema int            `json:"schema"`
		Skills []librarySkill `json:"skills"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var architect *librarySkill
	for i := range doc.Skills {
		if doc.Skills[i].ID == "architect" {
			architect = &doc.Skills[i]
		}
	}
	if architect == nil {
		t.Fatal("architect missing")
	}
	root := filepath.Join(lib, filepath.FromSlash(architect.Path))
	content := "# Architect\nRead `references/intake.md`.\n"
	if err := os.WriteFile(filepath.Join(root, "SKILL.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	architect.Files[0].SHA256 = contentHash(content)
	refContent := "frozen reference\n"
	architect.Files = append(architect.Files, struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}{Path: "references/intake.md", SHA256: contentHash(refContent)})
	path := filepath.Join(root, "references", "intake.md")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(refContent), 0644); err != nil {
		t.Fatal(err)
	}
	// An unlisted file and an unrelated skill must not be copied.
	if err := os.WriteFile(filepath.Join(root, "references", "unlisted.md"), []byte("unlisted"), 0644); err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, data, 0644); err != nil {
		t.Fatal(err)
	}
	return lib, path
}

func TestReferenceSourceMissingAndDriftFailClosed(t *testing.T) {
	for _, mode := range []string{"drift", "missing", "manifest-omission"} {
		t.Run(mode, func(t *testing.T) {
			lib, path := libraryWithReference(t)
			switch mode {
			case "drift":
				if err := os.WriteFile(path, []byte("changed"), 0644); err != nil {
					t.Fatal(err)
				}
			case "missing":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "manifest-omission":
				manifest := filepath.Join(lib, "library", "manifest.json")
				data, err := os.ReadFile(manifest)
				if err != nil {
					t.Fatal(err)
				}
				var doc struct {
					Schema int            `json:"schema"`
					Skills []librarySkill `json:"skills"`
				}
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Fatal(err)
				}
				for i := range doc.Skills {
					if doc.Skills[i].ID == "architect" {
						doc.Skills[i].Files = doc.Skills[i].Files[:1]
					}
				}
				data, err = json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(manifest, data, 0644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := LoadLibrary(lib); err == nil {
				t.Fatalf("accepted %s reference", mode)
			}
		})
	}
}

func TestReferenceReadApplyAndUnlistedExclusion(t *testing.T) {
	lib, _ := libraryWithReference(t)
	src, err := LoadLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	p, r, err := Build(Request{Name: "only-architect", Revision: 1, Families: []string{"architect"}}, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "profile")
	if err := Write(dir, p, r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "skills", "architect", "references", "unlisted.md")); !os.IsNotExist(err) {
		t.Fatalf("unlisted reference copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "skills", "qa")); !os.IsNotExist(err) {
		t.Fatalf("unselected skill copied: %v", err)
	}
	applied := filepath.Join(t.TempDir(), "applied")
	if err := Apply(dir, applied); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(applied, "skills", "architect", "references", "intake.md")
	if data, err := os.ReadFile(path); err != nil || string(data) != "frozen reference\n" {
		t.Fatalf("apply content %q: %v", data, err)
	}
	if err := os.WriteFile(path, []byte("drift"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(applied); err == nil {
		t.Fatal("read accepted altered reference")
	}
	if err := Apply(applied, filepath.Join(t.TempDir(), "rejected")); err == nil {
		t.Fatal("apply accepted altered reference")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(applied); err == nil {
		t.Fatal("read accepted missing reference")
	}
	if err := Apply(applied, filepath.Join(t.TempDir(), "rejected")); err == nil {
		t.Fatal("apply accepted missing reference")
	}
}

func TestProjectionRejectsUnboundInventory(t *testing.T) {
	lib, _ := libraryWithReference(t)
	src, err := LoadLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	content := "approved goal"
	p, r, err := Build(Request{
		Name: "inventory", Revision: 1, Families: []string{"grill", "spec", "architect"},
		Conditions: []string{"code-change", "archive"},
		Inputs: []ProjectInput{{ID: "goals", Description: "measurable ordered goals", Revision: 1,
			SourceDigest: strings.Repeat("c", 64), Scope: "project", ContentSHA256: contentHash(content), Content: content}},
	}, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Skills) != 1 || p.Skills[0].ID != "architect" {
		t.Fatalf("compatibility families became discoverable: %+v", p.Skills)
	}
	for _, tc := range []struct {
		name, extra string
		directory   bool
	}{
		{"extra legacy skill", "skills/grill/SKILL.md", false},
		{"extra nested skill", "skills/architect/references/SKILL.md", false},
		{"extra omitted guide", "guides/adapt/SKILL.md", false},
		{"external guide materialized", "guides/push/SKILL.md", false},
		{"extra unbound input", "inputs/principles.md", false},
		{"extra support", "skills/architect/references/unbound.md", false},
		{"extra shared support", "_shared/unbound.md", false},
		{"extra root file", "unbound.md", false},
		{"extra empty directory", "skills/unbound", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "profile")
			if err := Write(dir, p, r); err != nil {
				t.Fatal(err)
			}
			read, _, err := Read(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(read.Guides) != 2 || len(read.Skills) != 1 {
				t.Fatalf("unexpected bound inventory: %+v", read)
			}
			if _, err := os.Stat(filepath.Join(dir, "guides", "blueprint", "SKILL.md")); err != nil {
				t.Fatal("bound conditional guide missing:", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "guides", "push")); !os.IsNotExist(err) {
				t.Fatal("external guide unexpectedly packaged:", err)
			}
			if err := Apply(dir, filepath.Join(t.TempDir(), "valid")); err != nil {
				t.Fatal("exact inventory failed apply:", err)
			}
			extra := filepath.Join(dir, filepath.FromSlash(tc.extra))
			if tc.directory {
				if err := os.MkdirAll(extra, 0755); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.MkdirAll(filepath.Dir(extra), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(extra, []byte("unbound content"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err := Read(dir); err == nil || !strings.Contains(err.Error(), "unexpected projection content") {
				t.Fatalf("read admitted %s: %v", tc.extra, err)
			}
			if err := Apply(dir, filepath.Join(t.TempDir(), "rejected")); err == nil {
				t.Fatalf("apply admitted %s", tc.extra)
			}
		})
	}
}

// Golden v1 profile uses the exact pre-consolidation field ordering, schema,
// source digest and receipt hashes. It is not generated by the v2 writer.
func TestLegacyV1ProfileRollbackByteIdentical(t *testing.T) {
	prior := filepath.Join(t.TempDir(), "prior")
	files := map[string]string{
		"profile.json": `{
  "schema": "legion.skill-profile.v1",
  "name": "historical",
  "revision": 1,
  "source_hash": "f5f8e59058abd822e76da99f9654734eb0b12f39e76c7307265b9e55655660a7",
  "skills": [
    {
      "id": "build",
      "version": "1.0.1",
      "digest": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "family": "build",
      "domain": "engineering",
      "path": "library/engineering/build",
      "content_sha256": "e2824b547eab952da1f090d78a01e5354c309b1e0141c2a4c98ec49265492cef"
    },
    {
      "id": "test",
      "version": "1.0.1",
      "digest": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "family": "test",
      "domain": "engineering",
      "path": "library/engineering/test",
      "content_sha256": "e621bcce928241db8b0609ac56504cd1e81a1d7d9625d6c00eca21d2de76295d"
    }
  ],
  "guides": [],
  "inputs": [],
  "methods": [],
  "conditions": null,
  "receipt_hash": "29d9345324add39cae707056b778becc551b380641007f350e87858f3785851f"
}
`,
		"receipt.json": `{
  "schema": "legion.skill-profile.v1",
  "projection": "historical",
  "revision": 1,
  "projection_hash": "46e2010225fa6f9bf68fef44cd84ab87fa7f80fc2324e94498f89e1a048b0259",
  "source_hash": "f5f8e59058abd822e76da99f9654734eb0b12f39e76c7307265b9e55655660a7",
  "visible": [
    "build",
    "test"
  ],
  "guides": null,
  "inputs": null,
  "input_exposure": [],
  "method_bindings": [],
  "usage": {
    "tokens_known": false,
    "cost_known": false,
    "note": "token and cost accounting is unavailable unless supplied by the source record"
  },
  "conditions": null,
  "omitted_guides": [
    "blueprint",
    "adapt",
    "ledger",
    "cortex",
    "pull",
    "push"
  ]
}
`,
		"skills/build/SKILL.md": "# build\n",
		"skills/test/SKILL.md":  "# test\n",
	}
	for name, content := range files {
		path := filepath.Join(prior, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	old, _, err := Read(prior)
	if err != nil {
		t.Fatal(err)
	}
	if old.Schema != legacySchema || len(old.Skills) != 2 || old.Skills[0].ID != "build" || old.Skills[1].ID != "test" {
		t.Fatalf("legacy read: %+v", old)
	}
	lib := testLibrary(t)
	current := filepath.Join(t.TempDir(), "current")
	if c, _, d := runCLI(t, "render", "--library", lib, "--out", current, "--name", "historical", "--revision", "2", "--prior", prior); c != 0 {
		t.Fatal(d)
	}
	newProfile, _, err := Read(current)
	if err != nil {
		t.Fatal(err)
	}
	canonicalTest := false
	for _, skill := range newProfile.Skills {
		if skill.ID == "build" || skill.ID == "tdd" || skill.ID == "regression" {
			t.Fatalf("legacy family in v2: %s", skill.ID)
		}
		if skill.ID == "test" {
			canonicalTest = skill.Family == "test" && skill.ContentSHA256 != old.Skills[1].ContentSHA256
		}
	}
	if !canonicalTest {
		t.Fatal("v2 must render the current Test method, not reuse the v1 file")
	}
	back := filepath.Join(t.TempDir(), "back")
	if c, _, d := runCLI(t, "rollback", "--current", current, "--prior", prior, "--out", back); c != 0 {
		t.Fatal(d)
	}
	for name, content := range files {
		data, err := os.ReadFile(filepath.Join(back, filepath.FromSlash(name)))
		if err != nil || string(data) != content {
			t.Fatalf("rollback changed %s: %v", name, err)
		}
	}
	if _, _, err := Read(back); err != nil {
		t.Fatal(err)
	}
	// The historical nine-family allowance is not permission to add an
	// unbound legacy skill to a specific prior projection.
	extra := filepath.Join(back, "skills", "architect", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(extra), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extra, []byte("unbound historical skill"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(back); err == nil || !strings.Contains(err.Error(), "unexpected projection content") {
		t.Fatalf("legacy read admitted extra skill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(prior, "skills", "build", "SKILL.md"), []byte("drift"), 0644); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := runCLI(t, "rollback", "--current", current, "--prior", prior, "--out", filepath.Join(t.TempDir(), "bad")); c == 0 {
		t.Fatal("rollback accepted altered historical byte content")
	}
}

// The Mac qualification lane can supply its original V5 nine-family profile.
// Never embed the owner's profile or content in the public repo.
func TestLegacyV1ActualProfileRollback(t *testing.T) {
	prior := os.Getenv("LEGION_V1_PROFILE_FIXTURE")
	if prior == "" {
		t.Skip("set LEGION_V1_PROFILE_FIXTURE to an authorized original nine-family v1 projection")
	}
	old, _, err := Read(prior)
	if err != nil {
		t.Fatal(err)
	}
	if old.Schema != legacySchema || len(old.Skills) != 9 {
		t.Fatal("expected an original nine-family v1 profile")
	}
	library := filepath.Join("..", "..", "skill-library")
	current := filepath.Join(t.TempDir(), "current")
	if c, _, d := runCLI(t, "render", "--library", library, "--out", current, "--name", old.Name, "--revision", strconv.Itoa(old.Revision+1), "--prior", prior); c != 0 {
		t.Fatal(d)
	}
	back := filepath.Join(t.TempDir(), "back")
	if c, _, d := runCLI(t, "rollback", "--current", current, "--prior", prior, "--out", back); c != 0 {
		t.Fatal(d)
	}
	if err := filepath.WalkDir(prior, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			t.Fatal("original profile contains a non-regular file")
		}
		rel, err := filepath.Rel(prior, path)
		if err != nil {
			return err
		}
		before, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		after, err := os.ReadFile(filepath.Join(back, rel))
		if err != nil {
			return err
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("rollback changed %s", rel)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(back); err != nil {
		t.Fatal(err)
	}
}
