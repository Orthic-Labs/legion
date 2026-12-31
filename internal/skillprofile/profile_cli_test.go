package skillprofile

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
