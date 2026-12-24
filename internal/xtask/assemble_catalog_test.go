package xtask

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type catalogFixture struct {
	Bundles []struct {
		ID, Description, Kind, Source string
		HostRequirements              []string
		HostRequirementDetails        []struct{ ID, Remedy string }
		ScopedRequirementDetails      []struct{ ID, Scope, ScopeKind string }
	}
}

func TestTheCatalogComesFromTheSkillsThemselves(t *testing.T) {
	repo := newAssembleRepo(t)
	writeAssembleFile(t, repo, "skills/alchemist/dependencies.json", `{"kind":"legion-skill-dependencies","resources":[{"class":"HOST_CAPABILITY","capability":"okf"}]}`)
	catalog, err := assembleCatalog(repo)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	var got catalogFixture
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Bundles) != 2 {
		t.Fatalf("want the command and the library skill, got %s", raw)
	}
	command, skill := got.Bundles[0], got.Bundles[1]
	if command.ID != "alchemist" || command.Kind != "entrypoint" || command.Description != "Builds the change." || !slices.Equal(command.HostRequirements, []string{"okf"}) {
		t.Errorf("command = %+v", command)
	}
	if skill.ID != "plan" || skill.Kind != "capability" || skill.Description != "From the manifest." || skill.Source != "skills/plan/SKILL.md" ||
		len(skill.HostRequirementDetails) != 1 || skill.HostRequirementDetails[0].Remedy != "add a shell" {
		t.Errorf("skill = %+v", skill)
	}
	if len(skill.ScopedRequirementDetails) != 1 || skill.ScopedRequirementDetails[0].Scope != "method:export" || skill.ScopedRequirementDetails[0].ScopeKind != "method" {
		t.Errorf("scoped = %+v", skill.ScopedRequirementDetails)
	}

	writeAssembleFile(t, repo, "skills/alchemist/dependencies.json", `{"kind":"legion-skill-dependencies","resources":[{"class":"HOST_CAPABILITY","capability":"nowhere"}]}`)
	if _, err := assembleCatalog(repo); err == nil || !strings.Contains(err.Error(), `"nowhere"`) {
		t.Errorf("an undeclared capability passed: %v", err)
	}
}

// The status of the real release names each skill once, with the requirements
// its own files declare.
func TestTheRealCatalogMatchesTheManifest(t *testing.T) {
	repo := filepath.Join("..", "..")
	catalog, err := assembleCatalog(repo)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(catalog)
	var got catalogFixture
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	have := map[string][]string{}
	for _, b := range got.Bundles {
		have[b.ID] = b.HostRequirements
	}
	manifest, err := os.ReadFile(filepath.Join(repo, "skill-library", "library", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var library struct {
		Skills []struct {
			ID           string   `json:"id"`
			Requirements []string `json:"host_requirements"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(manifest, &library); err != nil {
		t.Fatal(err)
	}
	for _, s := range library.Skills {
		if reqs, ok := have[s.ID]; !ok || !slices.Equal(reqs, s.Requirements) {
			t.Errorf("%s: catalog %v, manifest %v", s.ID, reqs, s.Requirements)
		}
	}
	for _, id := range []string{"alchemist", "council", "debugger", "oracle", "wake", "watchdog"} {
		if _, ok := have[id]; !ok {
			t.Errorf("the command %s is not in the catalog", id)
		}
	}
}
