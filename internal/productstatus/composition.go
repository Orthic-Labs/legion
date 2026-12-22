package productstatus

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/Orthic-Labs/legion/internal/env"
)

const Version = "1.0.16"
const repair = "legion setup repair --confirm"

type composition struct {
	SchemaVersion       uint32 `json:"schemaVersion"`
	Kind                string `json:"kind"`
	ReleaseManifestPath string `json:"releaseManifestPath"`
	ReleaseBinding      struct {
		RuntimeProvenance string  `json:"runtimeProvenance"`
		CatalogPath       string  `json:"catalogPath"`
		AliasCatalogPath  *string `json:"aliasCatalogPath"`
		SchemaPath        string  `json:"mcpToolSchemaPath"`
		AssetsPath        string  `json:"declarativeAssetsPath"`
		AssetsKind        string  `json:"declarativeAssetsKind"`
	} `json:"releaseBinding"`
	CatalogRoot  string          `json:"catalogRoot"`
	CatalogIndex string          `json:"catalogIndexPath"`
	PolicyPack   json.RawMessage `json:"policyPack"`
	Providers    []struct {
		ID string `json:"id"`
	} `json:"providers"`
}

func (c composition) validate() error {
	if c.SchemaVersion != 1 {
		return fmt.Errorf("unsupported M1 composition schema version %d", c.SchemaVersion)
	}
	if len(c.Providers) == 0 {
		return fmt.Errorf("M1 composition must declare at least one provider")
	}
	ids := map[string]bool{}
	for _, p := range c.Providers {
		if strings.TrimSpace(p.ID) == "" || ids[p.ID] {
			return fmt.Errorf("M1 composition provider ids must be non-empty and unique")
		}
		ids[p.ID] = true
	}
	if c.Kind != "legion-m1-composition" {
		return fmt.Errorf("M1 composition kind must be legion-m1-composition")
	}
	binding := c.ReleaseBinding
	for _, path := range []string{c.ReleaseManifestPath, c.CatalogRoot, c.CatalogIndex, binding.CatalogPath, binding.SchemaPath, binding.AssetsPath} {
		if path == "" {
			return fmt.Errorf("M1 composition requires every release and catalog path")
		}
	}
	if binding.AliasCatalogPath != nil && *binding.AliasCatalogPath == "" {
		return fmt.Errorf("empty alias catalog path")
	}
	if binding.AssetsKind != "file" && binding.AssetsKind != "directory" {
		return fmt.Errorf("invalid declarative asset kind")
	}
	return validatePolicy(c.PolicyPack)
}

func checkAlias(assets, kind, alias string) error {
	base, err := filepath.EvalSymlinks(assets)
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(alias)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(base, resolved)
	if err != nil || (rel != "." && (kind != "directory" || !filepath.IsLocal(rel))) {
		return fmt.Errorf("alias catalog must be inside release-bound declarative assets")
	}
	return nil
}

func loadStatus(executable, configPath string) (object, Origin, error) {
	origin := Origin{Kind: "development", Executable: executable}
	installed := configPath == ""
	var manifestPath string
	var err error
	if installed {
		origin, manifestPath, err = installedManifest(executable)
		if err != nil {
			return nil, origin, fmt.Errorf("installed release binding unavailable: %w; run %s", err, repair)
		}
		m, err := loadManifest(manifestPath)
		if err != nil {
			return nil, origin, err
		}
		if err := verifyRuntime(m, executable); err != nil {
			return nil, origin, err
		}
		configPath = filepath.Join(filepath.Dir(manifestPath), "composition.json")
		if err := checkInstalledPath(origin, configPath); err != nil {
			return nil, origin, fmt.Errorf("installed composition binding unavailable: %w; run %s", err, repair)
		}
	}
	var c composition
	if err := readStrict(configPath, &c); err != nil {
		return nil, origin, err
	}
	if err := c.validate(); err != nil {
		return nil, origin, err
	}
	resolve := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(filepath.Dir(configPath), p)
	}
	bind := c.ReleaseBinding
	release := resolve(c.ReleaseManifestPath)
	catalog := resolve(c.CatalogRoot)
	aliases := ""
	if bind.AliasCatalogPath != nil {
		aliases = resolve(*bind.AliasCatalogPath)
	}
	inputs := BindingInputs{
		Version: Version, Executable: executable, Provenance: bind.RuntimeProvenance,
		CatalogPath: resolve(bind.CatalogPath), SchemaPath: resolve(bind.SchemaPath),
		AssetsPath: resolve(bind.AssetsPath), AssetsKind: bind.AssetsKind,
	}
	index, err := safeJoin(catalog, c.CatalogIndex)
	if err != nil {
		return nil, origin, err
	}
	if rel, err := filepath.Rel(inputs.CatalogPath, index); err != nil || rel != "." {
		return nil, origin, fmt.Errorf("catalog index differs from release-bound catalog")
	}
	checkPaths := func() error {
		if installed {
			if rel, err := filepath.Rel(manifestPath, release); err != nil || rel != "." {
				return fmt.Errorf("composition does not reference installed release manifest")
			}
			for _, path := range []string{configPath, release, catalog, index, inputs.CatalogPath, inputs.SchemaPath, inputs.AssetsPath, aliases} {
				if path != "" {
					if err := checkInstalledPath(origin, path); err != nil {
						return err
					}
				}
			}
		}
		if aliases != "" {
			return checkAlias(inputs.AssetsPath, inputs.AssetsKind, aliases)
		}
		return nil
	}
	if err := checkPaths(); err != nil {
		return nil, origin, err
	}
	m, err := loadManifest(release)
	if err != nil {
		return nil, origin, err
	}
	if err := verifyBinding(m, inputs); err != nil {
		return nil, origin, err
	}
	entries, err := loadCatalog(catalog, c.CatalogIndex, aliases, installed)
	if err != nil {
		return nil, origin, err
	}
	native := capabilityReport(entries, env.Capture())
	if installed {
		if err := checkPaths(); err != nil {
			return nil, origin, err
		}
		current, err := loadManifest(release)
		if err != nil {
			return nil, origin, err
		}
		if !reflect.DeepEqual(m, current) {
			return nil, origin, fmt.Errorf("release manifest changed after M1 composition")
		}
		if err := verifyBinding(current, inputs); err != nil {
			return nil, origin, err
		}
	}
	if installed {
		origin.Generation = stringPtr(m.ReleaseVersion)
	}
	native["scope"] = "m1-vertical-slice"
	native["sliceStatus"] = "complete"
	native["releaseVersion"] = m.ReleaseVersion
	native["development"] = nil
	return native, origin, nil
}

func Status(configPath string) object {
	exe, err := os.Executable()
	if err != nil {
		exe = "<current_exe>"
	}
	native, origin, err := loadStatus(exe, configPath)
	if err != nil {
		origin = detectOrigin(exe)
	}
	report := object{
		"schemaVersion": 1, "kind": "legion-m1-status", "fidelity": "unknown", "scope": "legion-product",
		"version": Version,
	}
	for key, value := range (object{"origin": origin.Kind, "executable": origin.Executable, "installRoot": origin.InstallRoot, "generation": origin.Generation}) {
		report[key] = value
		if native != nil {
			native[key] = value
		}
	}
	if err != nil {
		report["status"] = "failed"
		report["gaps"] = []string{err.Error()}
	} else {
		report["native"] = native
		report["status"] = "unknown"
		report["unverifiedChecks"] = []string{
			"Codex hook enforcement qualification has not been observed",
			"native CLI projection qualification has not been observed",
			"installed product qualification has not been observed",
		}
	}
	return report
}
