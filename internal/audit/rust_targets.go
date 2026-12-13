package audit

import (
	"fmt"
	"sort"
	"strings"
)

// Rust target planning is pure inventory logic: it never invokes Cargo, Miri or a linter.
const RustTargetsProviderID = "code.rust.targets"

type RustFeatureSelection struct {
	Mode     string   `json:"mode"`
	Features []string `json:"features,omitempty"`
}

func (s RustFeatureSelection) Label() string {
	f := sortedUniqueStrings(s.Features)
	switch s.Mode {
	case "default":
		return "default"
	case "all-features":
		return "all-features"
	case "no-default-features":
		return "no-default[" + strings.Join(f, "+") + "]"
	default:
		return "features[" + strings.Join(f, "+") + "]"
	}
}
func (s RustFeatureSelection) ExplicitFeatures() []string {
	if s.Mode == "default" {
		return nil
	}
	if s.Mode == "all-features" {
		return []string{"all-features"}
	}
	return sortedUniqueStrings(s.Features)
}

func sortedUniqueStrings(values []string) []string {
	f := append([]string(nil), values...)
	sort.Strings(f)
	if len(f) < 2 {
		return f
	}
	out := f[:1]
	for _, value := range f[1:] {
		if value != out[len(out)-1] {
			out = append(out, value)
		}
	}
	return out
}

type RustFeatureConstraints struct {
	DeclaredFeatures  []string   `json:"declaredFeatures,omitempty"`
	MutuallyExclusive [][]string `json:"mutuallyExclusive,omitempty"`
	AllFeaturesValid  *bool      `json:"allFeaturesValid,omitempty"`
}
type RustTestSelection struct {
	Digest  string   `json:"digest"`
	Filters []string `json:"filters,omitempty"`
}
type RustTargetSelection struct {
	Package           string               `json:"package"`
	TargetTriple      string               `json:"targetTriple"`
	Profile           string               `json:"profile"`
	Features          RustFeatureSelection `json:"features"`
	Toolchain         string               `json:"toolchain"`
	BuildConfigDigest string               `json:"buildConfigDigest"`
	TestSelection     *RustTestSelection   `json:"testSelection,omitempty"`
}

func (s RustTargetSelection) Variant() string {
	return s.Package + ":" + s.Profile + ":" + s.Features.Label()
}

type RustUnsafeSite struct {
	ID                string `json:"id"`
	Path              string `json:"path"`
	Line              uint32 `json:"line"`
	MiriSupported     bool   `json:"miriSupported"`
	UnsupportedReason string `json:"unsupportedReason,omitempty"`
}
type RustTargetMatrix struct {
	DeclaredBy  string                            `json:"declaredBy"`
	Entries     []RustTargetSelection             `json:"entries"`
	Constraints map[string]RustFeatureConstraints `json:"constraints,omitempty"`
	UnsafeSites []RustUnsafeSite                  `json:"unsafeSites,omitempty"`
}

type RustObligationKind string

const (
	RustBuild        RustObligationKind = "build"
	RustLint         RustObligationKind = "lint"
	RustTest         RustObligationKind = "test"
	RustMiri         RustObligationKind = "miri"
	RustUnsafeReview RustObligationKind = "unsafe-review"
)

func (k RustObligationKind) Concern() string { return "rust-" + string(k) }

type RustTargetObligation struct {
	ID                  string               `json:"id"`
	Kind                RustObligationKind   `json:"kind"`
	Package             string               `json:"package"`
	TargetTriple        string               `json:"targetTriple"`
	Profile             string               `json:"profile"`
	Features            RustFeatureSelection `json:"features"`
	Toolchain           string               `json:"toolchain"`
	BuildConfigDigest   string               `json:"buildConfigDigest"`
	TestSelectionDigest string               `json:"testSelectionDigest,omitempty"`
	ScopeItems          []string             `json:"scopeItems"`
	UnsafeSites         []RustUnsafeSite     `json:"unsafeSites,omitempty"`
	PlanGaps            []string             `json:"planGaps"`
}

func (o RustTargetObligation) Variant() string {
	return o.Package + ":" + o.Profile + ":" + o.Features.Label()
}

type RustTargetPlan struct {
	Obligations []RustTargetObligation `json:"obligations"`
	Gaps        []string               `json:"gaps"`
}

func RustSelectionProblems(s RustTargetSelection, c *RustFeatureConstraints) []string {
	var out []string
	for n, v := range map[string]string{"package": s.Package, "target-triple": s.TargetTriple, "profile": s.Profile, "toolchain": s.Toolchain} {
		if strings.TrimSpace(v) == "" {
			out = append(out, n+"-empty")
		}
	}
	if !strings.HasPrefix(s.BuildConfigDigest, "sha256:") {
		out = append(out, "build-config-digest-invalid")
	}
	if c == nil {
		if s.Features.Mode != "default" {
			out = append(out, "feature-constraints-undeclared")
		}
		return out
	}
	decl := map[string]bool{}
	for _, f := range c.DeclaredFeatures {
		decl[f] = true
	}
	chosen := map[string]bool{}
	for _, f := range s.Features.Features {
		chosen[f] = true
	}
	if s.Features.Mode == "all-features" {
		if len(c.MutuallyExclusive) > 0 {
			out = append(out, "all-features-invalid-mutually-exclusive-features")
		}
		if c.AllFeaturesValid == nil {
			out = append(out, "all-features-validity-undeclared")
		} else if !*c.AllFeaturesValid {
			out = append(out, "all-features-declared-invalid")
		}
	} else if s.Features.Mode != "default" {
		for f := range chosen {
			if !decl[f] {
				out = append(out, "unknown-feature:"+f)
			}
		}
		for _, g := range c.MutuallyExclusive {
			var hit []string
			for _, f := range g {
				if chosen[f] {
					hit = append(hit, f)
				}
			}
			if len(hit) > 1 {
				out = append(out, "mutually-exclusive-features:"+strings.Join(hit, "+"))
			}
		}
	}
	sort.Strings(out)
	return out
}

func PlanRustObligations(m RustTargetMatrix, kinds []RustObligationKind) RustTargetPlan {
	p := RustTargetPlan{}
	if len(m.Entries) == 0 {
		p.Gaps = []string{"no-declared-target-matrix: code.rust does not claim every target or feature set"}
		return p
	}
	if strings.TrimSpace(m.DeclaredBy) == "" {
		p.Gaps = append(p.Gaps, "matrix-declarer-missing")
	}
	seen := map[string]bool{}
	for _, e := range m.Entries {
		var constraints *RustFeatureConstraints
		if declared, ok := m.Constraints[e.Package]; ok {
			constraints = &declared
		}
		gaps := RustSelectionProblems(e, constraints)
		for _, k := range kinds {
			id := fmt.Sprintf("rust:%s:%s:%s:%s:%s", k, e.TargetTriple, e.Package, e.Profile, e.Features.Label())
			if seen[id] {
				p.Gaps = append(p.Gaps, "duplicate-matrix-entry:"+id)
				continue
			}
			seen[id] = true
			g := append([]string(nil), gaps...)
			scope := []string{id}
			var unsafeSites []RustUnsafeSite
			digest := ""
			if k == RustTest {
				if e.TestSelection == nil || !strings.HasPrefix(e.TestSelection.Digest, "sha256:") {
					g = append(g, "test-selection-undeclared")
				} else {
					digest = e.TestSelection.Digest
				}
			}
			if k == RustMiri || k == RustUnsafeReview {
				if len(m.UnsafeSites) == 0 {
					continue
				}
				unsafeSites = append(unsafeSites, m.UnsafeSites...)
				for _, u := range unsafeSites {
					scope = append(scope, "unsafe:"+u.ID)
				}
			}
			p.Obligations = append(p.Obligations, RustTargetObligation{ID: id, Kind: k, Package: e.Package, TargetTriple: e.TargetTriple, Profile: e.Profile, Features: e.Features, Toolchain: e.Toolchain, BuildConfigDigest: e.BuildConfigDigest, TestSelectionDigest: digest, ScopeItems: scope, UnsafeSites: unsafeSites, PlanGaps: g})
		}
	}
	return p
}
