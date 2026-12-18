package audit

import (
	"sort"
	"strings"
)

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
type RustObligationKind string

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
