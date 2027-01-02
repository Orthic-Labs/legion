// Package skillprofile builds Legion's controlled skill presentation.
//
// The package owns presentation policy only. Skill source remains in the
// shared library, while host tools and Membrane remain the providers.
package skillprofile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const Schema = "legion.skill-profile.v2"
const legacySchema = "legion.skill-profile.v1"

// CoreFamilies are the proposed visible method families. Roles are deliberately
// absent because a role is an execution identity, not a skill surface.
var CoreFamilies = []string{"architect", "workorder", "debug", "test", "qa", "review", "audit", "writing", "designer"}

// GuideDefs are conditioned tool-use guides. A guide may be visible in a
// projection when its condition is present, but never becomes another core
// family or a role.
var GuideDefs = []Guide{
	{ID: "blueprint", Methods: []string{"graph", "docs"}, Conditions: []string{"code-change", "architecture", "documentation-drift"}, Provider: "membrane.blueprint"},
	{ID: "adapt", Methods: []string{"taste", "insights"}, Conditions: []string{"learning-review", "explicit-learning"}, Provider: "membrane.adapt"},
	{ID: "ledger", Methods: []string{"history", "report"}, Conditions: []string{"history", "telemetry"}, Provider: "membrane.ledger"},
	{ID: "cortex", Methods: []string{"admit", "recall"}, Conditions: []string{"memory", "context"}, Provider: "membrane.cortex"},
	{ID: "pull", Methods: []string{"context"}, Conditions: []string{"context"}, Provider: "membrane.pull"},
	{ID: "push", Methods: []string{"archive"}, Conditions: []string{"archive", "learning"}, Provider: "membrane.push"},
}

// ProjectInputs are the compact project inputs injected into relevant sessions.
var ProjectInputs = []ProjectInput{
	{ID: "principles", Description: "durable project principles"},
	{ID: "goals", Description: "measurable ordered goals"},
	{ID: "evidence", Description: "empirical research and evidence-backed decisions"},
}

// ReferenceFile binds one portable supporting document to its exact bytes.
// Path is relative to the projection root, never an additional skill entry point.
type ReferenceFile struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Content string `json:"-"`
}

type SourceSkill struct {
	ID                     string          `json:"id"`
	Version                string          `json:"version"`
	Digest                 string          `json:"digest"`
	Domain                 string          `json:"domain"`
	Triggers               []string        `json:"triggers,omitempty"`
	DisableModelInvocation bool            `json:"disable_model_invocation,omitempty"`
	Path                   string          `json:"path,omitempty"`
	Content                string          `json:"-"`
	References             []ReferenceFile `json:"references,omitempty"`
}

type Guide struct {
	ID                     string          `json:"id"`
	Methods                []string        `json:"methods"`
	Conditions             []string        `json:"conditions"`
	Provider               string          `json:"provider"`
	Version                string          `json:"version,omitempty"`
	SourceDigest           string          `json:"source_digest,omitempty"`
	SourceDomain           string          `json:"source_domain,omitempty"`
	SourcePath             string          `json:"source_path,omitempty"`
	ContentSHA256          string          `json:"content_sha256,omitempty"`
	Triggers               []string        `json:"triggers,omitempty"`
	DisableModelInvocation bool            `json:"disable_model_invocation,omitempty"`
	External               bool            `json:"external,omitempty"`
	Content                string          `json:"-"`
	References             []ReferenceFile `json:"references,omitempty"`
}

type ProjectInput struct {
	ID            string  `json:"id"`
	Description   string  `json:"description"`
	Revision      int     `json:"revision,omitempty"`
	SourceDigest  string  `json:"source_digest,omitempty"`
	Scope         string  `json:"scope,omitempty"`
	ContentSHA256 string  `json:"content_sha256,omitempty"`
	Tokens        int     `json:"tokens,omitempty"`
	TokensKnown   bool    `json:"tokens_known"`
	CostUSD       float64 `json:"cost_usd,omitempty"`
	CostKnown     bool    `json:"cost_known"`
	Content       string  `json:"-"`
}

type MethodBinding struct {
	Method string `json:"method"`
	Family string `json:"family,omitempty"`
	Target string `json:"target,omitempty"`
	Reason string `json:"reason"`
	Status string `json:"status"`
}

type InputExposure struct {
	ID           string  `json:"id"`
	Revision     int     `json:"revision,omitempty"`
	SourceDigest string  `json:"source_digest,omitempty"`
	Status       string  `json:"status"`
	Tokens       int     `json:"tokens,omitempty"`
	TokensKnown  bool    `json:"tokens_known"`
	CostUSD      float64 `json:"cost_usd,omitempty"`
	CostKnown    bool    `json:"cost_known"`
}

type ExposureUsage struct {
	Tokens      int     `json:"tokens,omitempty"`
	TokensKnown bool    `json:"tokens_known"`
	CostUSD     float64 `json:"cost_usd,omitempty"`
	CostKnown   bool    `json:"cost_known"`
	Note        string  `json:"note,omitempty"`
}

type VisibleSkill struct {
	ID                     string          `json:"id"`
	Version                string          `json:"version"`
	Digest                 string          `json:"digest"`
	Family                 string          `json:"family"`
	Domain                 string          `json:"domain,omitempty"`
	Path                   string          `json:"path,omitempty"`
	ContentSHA256          string          `json:"content_sha256,omitempty"`
	Triggers               []string        `json:"triggers,omitempty"`
	DisableModelInvocation bool            `json:"disable_model_invocation,omitempty"`
	Content                string          `json:"-"`
	References             []ReferenceFile `json:"references,omitempty"`
}

type Projection struct {
	Schema       string          `json:"schema"`
	Name         string          `json:"name"`
	Revision     int             `json:"revision"`
	SourceHash   string          `json:"source_hash"`
	Skills       []VisibleSkill  `json:"skills"`
	Guides       []Guide         `json:"guides"`
	Inputs       []ProjectInput  `json:"inputs"`
	Methods      []MethodBinding `json:"methods"`
	Conditions   []string        `json:"conditions"`
	ReceiptHash  string          `json:"receipt_hash"`
	PreviousHash string          `json:"previous_hash,omitempty"`
}

type Request struct {
	Name       string
	Revision   int
	Conditions []string
	Families   []string
	Guides     []string
	Kind       string
	Target     string
	Inputs     []ProjectInput
}

// Receipt proves what was exposed, including omitted conditional guides. It is
// separate from a skill's content and cannot grant execution authority.
type Receipt struct {
	Schema         string          `json:"schema"`
	Projection     string          `json:"projection"`
	Revision       int             `json:"revision"`
	ProjectionHash string          `json:"projection_hash"`
	SourceHash     string          `json:"source_hash"`
	Visible        []string        `json:"visible"`
	Guides         []string        `json:"guides"`
	ExternalGuides []string        `json:"external_guides,omitempty"`
	Inputs         []string        `json:"inputs"`
	InputExposure  []InputExposure `json:"input_exposure"`
	MethodBindings []MethodBinding `json:"method_bindings"`
	Usage          ExposureUsage   `json:"usage"`
	Conditions     []string        `json:"conditions"`
	OmittedGuides  []string        `json:"omitted_guides"`
	RollbackHash   string          `json:"rollback_hash,omitempty"`
}

func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func sortedUnique(in []string) ([]string, error) {
	out := append([]string(nil), in...)
	sort.Strings(out)
	for i, v := range out {
		if strings.TrimSpace(v) == "" || (i > 0 && v == out[i-1]) {
			return nil, fmt.Errorf("duplicate or empty value %q", v)
		}
	}
	return out, nil
}

func sourceDigest(source []SourceSkill) string {
	copySource := append([]SourceSkill(nil), source...)
	sort.Slice(copySource, func(i, j int) bool { return copySource[i].ID < copySource[j].ID })
	type binding struct {
		ID                     string          `json:"id"`
		Version                string          `json:"version"`
		Digest                 string          `json:"digest"`
		Domain                 string          `json:"domain"`
		Path                   string          `json:"path"`
		Triggers               []string        `json:"triggers,omitempty"`
		DisableModelInvocation bool            `json:"disable_model_invocation,omitempty"`
		ContentSHA256          string          `json:"content_sha256"`
		References             []ReferenceFile `json:"references,omitempty"`
	}
	bindings := make([]binding, 0, len(copySource))
	for _, skill := range copySource {
		bindings = append(bindings, binding{ID: skill.ID, Version: skill.Version, Digest: skill.Digest, Domain: skill.Domain, Path: skill.Path, Triggers: skill.Triggers, DisableModelInvocation: skill.DisableModelInvocation, ContentSHA256: contentHash(skill.Content), References: skill.References})
	}
	return digest(bindings)
}

func visibleSource(source []SourceSkill) []SourceSkill {
	out := make([]SourceSkill, 0, len(source))
	for _, skill := range source {
		if allowedFamily(skill.ID) {
			out = append(out, skill)
		}
	}
	return out
}
func allowedFamily(id string) bool {
	for _, family := range CoreFamilies {
		if id == family {
			return true
		}
	}
	return false
}

// Only the portable v1 reader/writer accepts the exact historical family set.
// Build and LoadLibrary continue to expose only the current core families.
func allowedProfileFamily(schema, id string) bool {
	if schema == Schema {
		return allowedFamily(id)
	}
	if schema != legacySchema {
		return false
	}
	switch id {
	case "architect", "workorder", "build", "debug", "test", "review", "audit", "writing", "designer":
		return true
	default:
		return false
	}
}
func allowedGuide(id string) bool {
	for _, guide := range GuideDefs {
		if guide.ID == id {
			return true
		}
	}
	return false
}
func guideByID(id string) (Guide, bool) {
	for _, guide := range GuideDefs {
		if guide.ID == id {
			return guide, true
		}
	}
	return Guide{}, false
}
func containsAny(have, wanted []string) bool {
	for _, x := range have {
		for _, y := range wanted {
			if x == y {
				return true
			}
		}
	}
	return false
}

func canonicalInputs(req Request) ([]ProjectInput, error) {
	inputs := req.Inputs
	if inputs == nil {
		inputs = append([]ProjectInput(nil), ProjectInputs...)
	}
	seen := make(map[string]struct{}, len(inputs))
	known := make(map[string]struct{}, len(ProjectInputs))
	for _, input := range ProjectInputs {
		known[input.ID] = struct{}{}
	}
	out := make([]ProjectInput, 0, len(inputs))
	for _, input := range inputs {
		if input.ID == "" {
			return nil, errors.New("project input has no id")
		}
		if _, ok := known[input.ID]; !ok {
			return nil, fmt.Errorf("unknown project input %s", input.ID)
		}
		if _, exists := seen[input.ID]; exists {
			return nil, fmt.Errorf("duplicate project input %s", input.ID)
		}
		seen[input.ID] = struct{}{}
		if input.Content != "" && contentHash(input.Content) != input.ContentSHA256 {
			return nil, fmt.Errorf("project input %s content hash mismatch", input.ID)
		}
		out = append(out, input)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func inputExposure(inputs []ProjectInput) ([]InputExposure, ExposureUsage) {
	exposure := make([]InputExposure, 0, len(inputs))
	allTokens, allCost := len(inputs) > 0, len(inputs) > 0
	usage := ExposureUsage{Note: "token and cost accounting is unavailable unless supplied by the source record"}
	for _, input := range inputs {
		bound := input.Revision > 0 && input.SourceDigest != "" && input.ContentSHA256 != "" && input.Content != "" && contentHash(input.Content) == input.ContentSHA256
		status := "unavailable"
		if bound {
			status = "bound"
		}
		exposure = append(exposure, InputExposure{ID: input.ID, Revision: input.Revision, SourceDigest: input.SourceDigest, Status: status, Tokens: input.Tokens, TokensKnown: input.TokensKnown, CostUSD: input.CostUSD, CostKnown: input.CostKnown})
		if !input.TokensKnown {
			allTokens = false
		} else {
			usage.Tokens += input.Tokens
		}
		if !input.CostKnown {
			allCost = false
		} else {
			usage.CostUSD += input.CostUSD
		}
	}
	usage.TokensKnown, usage.CostKnown = allTokens, allCost
	return exposure, usage
}

func methodBindings(req Request, visible []VisibleSkill) []MethodBinding {
	available := make(map[string]struct{}, len(visible))
	for _, skill := range visible {
		available[skill.Family] = struct{}{}
		if skill.Family == "workorder" {
			for _, ref := range skill.References {
				if ref.Path == "skills/workorder/references/internal/test/procedure.md" {
					available["test"] = struct{}{}
				}
			}
		}
	}
	add := func(method, family, target, reason, status string) MethodBinding {
		if family != "" {
			if _, ok := available[family]; ok {
				status = "bound"
			} else {
				status = "unavailable"
			}
		}
		return MethodBinding{Method: method, Family: family, Target: target, Reason: reason, Status: status}
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	bindings := make([]MethodBinding, 0, 3)
	switch kind {
	case "qualification":
		bindings = append(bindings, add("qa", "qa", req.Target, "qualification requires integrated target proof", "unavailable"))
		targetMethod := targetMethod(req.Target)
		if targetMethod == "" {
			bindings = append(bindings, add("target-specific", "", req.Target, "qualification target is missing or unsupported", "unavailable"))
		} else {
			bindings = append(bindings, add(targetMethod, "", req.Target, "qualification requires target-specific method", "external"))
		}
	case "architecture", "engineering-design", "clarify", "grill", "spec", "acceptance":
		bindings = append(bindings, add("architect", "architect", req.Target, "clarification, technical decisions and acceptance belong to Architect", "unavailable"))
	case "regression", "historical-regression", "regression-proof", "test", "tdd":
		bindings = append(bindings, add("test", "test", req.Target, "executable test authoring, proof and regression coverage belong to Test", "unavailable"))
	case "qa", "visual-test", "audit-visual":
		bindings = append(bindings, add("qa", "qa", req.Target, "integrated customer journey and visual proof belong to QA", "unavailable"))
	case "debug":
		bindings = append(bindings, add("debug", "debug", req.Target, "unknown causal diagnosis belongs to Debug", "unavailable"))
	case "plan", "planning", "workorder":
		bindings = append(bindings, add("prepare", "workorder", req.Target, "planning requires Workorder", "unavailable"))
	case "implementation", "settled-implementation", "build", "dispatch":
		bindings = append(bindings, add("build", "workorder", req.Target, "settled implementation uses Workorder context and the internal implementation method", "unavailable"))
		bindings = append(bindings, add("test-first", "test", req.Target, "Workorder freezes Test-defined acceptance before edits", "unavailable"))
		bindings = append(bindings, add("qa", "qa", req.Target, "required integrated QA is separate from worker evidence", "unavailable"))
	case "review":
		bindings = append(bindings, add("review", "review", req.Target, "scoped review requires Review", "unavailable"))
		bindings = append(bindings, add("qa", "qa", req.Target, "review requires applicable integrated QA evidence", "unavailable"))
	case "audit", "full-audit":
		bindings = append(bindings, add("audit", "audit", req.Target, "full-system assessment requires Audit", "unavailable"))
	}
	return bindings
}

func targetMethod(target string) string {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "mac", "macos", "darwin":
		return "macos-development"
	case "windows", "win":
		return "windows-development"
	case "linux":
		return "linux-development"
	case "ios":
		return "ios-development"
	case "android":
		return "android-development"
	default:
		return ""
	}
}

// Build creates an immutable projection. It does not read or mutate the
// library, launch a worker, or invoke a host capability.
func Build(req Request, source []SourceSkill, previous *Projection) (Projection, Receipt, error) {
	if strings.TrimSpace(req.Name) == "" || req.Revision < 1 {
		return Projection{}, Receipt{}, errors.New("skill profile requires name and positive revision")
	}
	conditions, err := sortedUnique(req.Conditions)
	if err != nil {
		return Projection{}, Receipt{}, fmt.Errorf("conditions: %w", err)
	}
	families := append([]string(nil), req.Families...)
	if len(families) == 0 {
		families = append([]string(nil), CoreFamilies...)
	}
	if _, err := sortedUnique(families); err != nil {
		return Projection{}, Receipt{}, fmt.Errorf("families: %w", err)
	}
	// Explicit legacy family names normalize to their consolidated methods; the
	// compatibility stubs retain their manual command semantics.
	for i, family := range families {
		switch family {
		case "plan", "build", "dispatch", "tasklist":
			families[i] = "workorder"
		case "grill", "spec":
			families[i] = "architect"
		case "audit-visual":
			families[i] = "qa"
		case "tdd", "regression":
			families[i] = "test"
		}
	}
	sort.Strings(families)
	uniqueFamilies := families[:0]
	for _, family := range families {
		if len(uniqueFamilies) == 0 || uniqueFamilies[len(uniqueFamilies)-1] != family {
			uniqueFamilies = append(uniqueFamilies, family)
		}
	}
	families = uniqueFamilies
	if families, err = sortedUnique(families); err != nil {
		return Projection{}, Receipt{}, fmt.Errorf("families: %w", err)
	}
	for _, family := range families {
		if !allowedFamily(family) {
			return Projection{}, Receipt{}, fmt.Errorf("%s is a role or unknown skill, not a core family", family)
		}
	}
	inputs, err := canonicalInputs(req)
	if err != nil {
		return Projection{}, Receipt{}, err
	}
	byID := make(map[string]SourceSkill, len(source))
	for _, skill := range source {
		if !allowedFamily(skill.ID) {
			continue
		}
		if _, exists := byID[skill.ID]; exists {
			return Projection{}, Receipt{}, fmt.Errorf("duplicate source skill %s", skill.ID)
		}
		byID[skill.ID] = skill
	}
	visible := make([]VisibleSkill, 0, len(families))
	for _, family := range families {
		skill, ok := byID[family]
		if !ok {
			return Projection{}, Receipt{}, fmt.Errorf("core family %s is missing from source library", family)
		}
		visible = append(visible, VisibleSkill{ID: skill.ID, Version: skill.Version, Digest: skill.Digest, Family: family, Domain: skill.Domain, Path: skill.Path, ContentSHA256: contentHash(skill.Content), Triggers: append([]string(nil), skill.Triggers...), DisableModelInvocation: skill.DisableModelInvocation, Content: skill.Content, References: append([]ReferenceFile(nil), skill.References...)})
	}
	requestedGuides, err := sortedUnique(req.Guides)
	if err != nil {
		return Projection{}, Receipt{}, fmt.Errorf("guides: %w", err)
	}
	requested := make(map[string]struct{}, len(requestedGuides))
	for _, id := range requestedGuides {
		if _, ok := guideByID(id); !ok {
			return Projection{}, Receipt{}, fmt.Errorf("unknown guide %s", id)
		}
		requested[id] = struct{}{}
	}
	byGuideID := make(map[string]SourceSkill, len(source))
	for _, skill := range source {
		if allowedGuide(skill.ID) {
			if _, exists := byGuideID[skill.ID]; exists {
				return Projection{}, Receipt{}, fmt.Errorf("duplicate source guide %s", skill.ID)
			}
			byGuideID[skill.ID] = skill
		}
	}
	guides, omitted := make([]Guide, 0, len(GuideDefs)), make([]string, 0, len(GuideDefs))
	for _, definition := range GuideDefs {
		eligible := containsAny(conditions, definition.Conditions)
		selected := eligible
		if req.Guides != nil {
			_, selected = requested[definition.ID]
		}
		if !selected {
			omitted = append(omitted, definition.ID)
			continue
		}
		if !eligible {
			return Projection{}, Receipt{}, fmt.Errorf("guide %s is not enabled by conditions", definition.ID)
		}
		guide := definition
		if skill, ok := byGuideID[guide.ID]; ok {
			guide.Version, guide.SourceDigest, guide.SourceDomain, guide.SourcePath = skill.Version, skill.Digest, skill.Domain, skill.Path
			guide.Triggers, guide.DisableModelInvocation = append([]string(nil), skill.Triggers...), skill.DisableModelInvocation
			guide.ContentSHA256, guide.Content = contentHash(skill.Content), skill.Content
			guide.References = append([]ReferenceFile(nil), skill.References...)
		} else {
			guide.External = true
		}
		guides = append(guides, guide)
	}
	methods := methodBindings(req, visible)
	exposures, usage := inputExposure(inputs)
	projection := Projection{Schema: Schema, Name: req.Name, Revision: req.Revision, Skills: visible, Guides: guides, Inputs: inputs, Methods: methods, Conditions: conditions}
	if err := validateProjectionReferences(projection, true); err != nil {
		return Projection{}, Receipt{}, err
	}
	projection.SourceHash = sourceDigest(projectedSources(visible, guides))
	receipt := Receipt{Schema: Schema, Projection: req.Name, Revision: req.Revision, SourceHash: projection.SourceHash, Conditions: conditions, OmittedGuides: omitted, InputExposure: exposures, Usage: usage, MethodBindings: methods}
	for _, skill := range visible {
		receipt.Visible = append(receipt.Visible, skill.ID)
	}
	for _, input := range inputs {
		receipt.Inputs = append(receipt.Inputs, input.ID)
	}
	for _, guide := range guides {
		receipt.Guides = append(receipt.Guides, guide.ID)
		if guide.External {
			receipt.ExternalGuides = append(receipt.ExternalGuides, guide.ID)
		}
	}
	if previous != nil {
		projection.PreviousHash = digest(previous)
		receipt.RollbackHash = projection.PreviousHash
	}
	receipt.ProjectionHash = projectionHash(projection)
	projection.ReceiptHash = digest(receipt)
	return projection, receipt, nil
}

func contentHash(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:])
}

func projectionHash(p Projection) string {
	copyProjection := p
	copyProjection.ReceiptHash = ""
	return digest(copyProjection)
}

// Write stores a portable projection in an isolated directory. It refuses to
// replace a non-empty directory and never mutates a source library.
func Write(dir string, p Projection, r Receipt) error {
	if strings.TrimSpace(dir) == "" || filepath.Clean(dir) == "." {
		return errors.New("projection destination is empty")
	}
	if err := ensureEmptyDestination(dir); err != nil {
		return err
	}
	if (p.Schema != Schema && p.Schema != legacySchema) || r.Schema != p.Schema || p.ReceiptHash != digest(r) || r.ProjectionHash != projectionHash(p) {
		return errors.New("projection receipt does not match profile")
	}
	if err := validateProjectionReferences(p, true); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills"), 0o755); err != nil {
		return err
	}
	for _, skill := range p.Skills {
		if !allowedProfileFamily(p.Schema, skill.ID) || skill.Family != skill.ID || !filepath.IsLocal(filepath.FromSlash(skill.ID)) || skill.Content == "" || contentHash(skill.Content) != skill.ContentSHA256 {
			return fmt.Errorf("skill %s has no portable content", skill.ID)
		}
		path := filepath.Join(dir, "skills", skill.ID, "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(skill.Content), 0o644); err != nil {
			return err
		}
	}
	for _, guide := range p.Guides {
		if !allowedGuide(guide.ID) {
			return fmt.Errorf("unknown projected guide %s", guide.ID)
		}
		if guide.External {
			if guide.External && (guide.SourceDigest != "" || guide.ContentSHA256 != "" || guide.Content != "") {
				return fmt.Errorf("external guide %s unexpectedly has source content", guide.ID)
			}
			continue
		}
		if guide.SourceDigest == "" || guide.Content == "" || contentHash(guide.Content) != guide.ContentSHA256 || !filepath.IsLocal(filepath.FromSlash(guide.ID)) {
			return fmt.Errorf("guide %s has no portable content", guide.ID)
		}
		path := filepath.Join(dir, "guides", guide.ID, "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(guide.Content), 0o644); err != nil {
			return err
		}
	}
	if err := writeProjectionReferences(dir, p); err != nil {
		return err
	}
	for _, input := range p.Inputs {
		if input.Content == "" {
			continue
		}
		if input.Revision < 1 || input.SourceDigest == "" || input.ContentSHA256 == "" || contentHash(input.Content) != input.ContentSHA256 || !filepath.IsLocal(filepath.FromSlash(input.ID)) {
			return fmt.Errorf("project input %s has invalid source binding", input.ID)
		}
		path := filepath.Join(dir, "inputs", input.ID+".md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(input.Content), 0o644); err != nil {
			return err
		}
	}
	profile, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	receipt, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "profile.json"), append(profile, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "receipt.json"), append(receipt, '\n'), 0o644)
}

func ensureEmptyDestination(dir string) error {
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return os.MkdirAll(dir, 0o755)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("projection destination is not a directory: %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("projection destination is not empty: %s", dir)
	}
	return nil
}

// validateProjectionInventory rejects unbound files and directories, not just
// altered declared bytes. This matters because a harness can discover a copied
// SKILL.md even when it was never included in the profile's receipt. Shared
// references may have multiple equal bindings but are stored once. V1 has the
// same portable file layout, without the V2 reference bindings.
func validateProjectionInventory(dir string, p Projection) error {
	files := map[string]bool{"profile.json": true, "receipt.json": true}
	dirs := map[string]bool{".": true, "skills": true}
	add := func(rel string) error {
		if !canonicalRelative(rel) {
			return fmt.Errorf("invalid projected inventory path %q", rel)
		}
		files[rel] = true
		for parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(rel))); parent != "."; parent = filepath.ToSlash(filepath.Dir(filepath.FromSlash(parent))) {
			dirs[parent] = true
		}
		return nil
	}
	for _, skill := range p.Skills {
		if !allowedProfileFamily(p.Schema, skill.ID) {
			return fmt.Errorf("unknown projected skill %s", skill.ID)
		}
		if err := add("skills/" + skill.ID + "/SKILL.md"); err != nil {
			return err
		}
	}
	for _, guide := range p.Guides {
		if !allowedGuide(guide.ID) {
			return fmt.Errorf("unknown projected guide %s", guide.ID)
		}
		if !guide.External {
			if err := add("guides/" + guide.ID + "/SKILL.md"); err != nil {
				return err
			}
		}
	}
	for _, input := range p.Inputs {
		if input.ContentSHA256 != "" {
			if err := add("inputs/" + input.ID + ".md"); err != nil {
				return err
			}
		}
	}
	if err := visitReferences(&p, func(_, _ string, ref *ReferenceFile) error {
		return add(ref.Path)
	}); err != nil {
		return err
	}
	// WalkDir never follows symlinks; expected files must be regular, and
	// expected directory components must be actual directories.
	return filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if dirs[rel] {
				return nil
			}
		} else if entry.Type().IsRegular() && files[rel] {
			return nil
		}
		return fmt.Errorf("unexpected projection content %s", rel)
	})
}

// Read validates a portable projection and returns its receipt. Every skill
// file is checked against the profile's content hash and the profile against
// its receipt hash before the projection is returned.
func Read(dir string) (Projection, Receipt, error) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return Projection{}, Receipt{}, errors.New("projection root is missing or not a directory")
	}
	pb, err := regularFile(dir, "profile.json")
	if err != nil {
		return Projection{}, Receipt{}, err
	}
	rb, err := regularFile(dir, "receipt.json")
	if err != nil {
		return Projection{}, Receipt{}, err
	}
	var p Projection
	var r Receipt
	dec := json.NewDecoder(bytes.NewReader(pb))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Projection{}, Receipt{}, fmt.Errorf("profile: %w", err)
	}
	dec = json.NewDecoder(bytes.NewReader(rb))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Projection{}, Receipt{}, fmt.Errorf("receipt: %w", err)
	}
	if (p.Schema != Schema && p.Schema != legacySchema) || r.Schema != p.Schema || p.ReceiptHash != digest(r) || r.ProjectionHash != projectionHash(p) {
		return Projection{}, Receipt{}, errors.New("profile receipt hash mismatch")
	}
	if err := validateProjectionInventory(dir, p); err != nil {
		return Projection{}, Receipt{}, err
	}
	if p.Name != r.Projection || p.Revision != r.Revision || p.SourceHash != r.SourceHash || !equalStrings(p.Conditions, r.Conditions) {
		return Projection{}, Receipt{}, errors.New("profile receipt metadata mismatch")
	}
	if !equalStrings(projectInputIDs(p.Inputs), r.Inputs) || !equalStrings(guideIDs(p.Guides), r.Guides) || digest(p.Methods) != digest(r.MethodBindings) {
		return Projection{}, Receipt{}, errors.New("profile receipt exposure mismatch")
	}
	selectedGuideIDs := make(map[string]struct{}, len(p.Guides))
	for _, guide := range p.Guides {
		if _, exists := selectedGuideIDs[guide.ID]; exists {
			return Projection{}, Receipt{}, fmt.Errorf("duplicate guide %s", guide.ID)
		}
		selectedGuideIDs[guide.ID] = struct{}{}
	}
	omitted := make([]string, 0, len(GuideDefs))
	for _, guide := range GuideDefs {
		if _, selected := selectedGuideIDs[guide.ID]; !selected {
			omitted = append(omitted, guide.ID)
		}
	}
	expectedOmitted := append([]string(nil), r.OmittedGuides...)
	sort.Strings(omitted)
	sort.Strings(expectedOmitted)
	if !equalStrings(omitted, expectedOmitted) {
		return Projection{}, Receipt{}, errors.New("receipt omitted guide mismatch")
	}
	canonical, err := canonicalInputs(Request{Inputs: p.Inputs})
	if err != nil || digest(canonical) != digest(p.Inputs) {
		return Projection{}, Receipt{}, errors.New("profile project inputs drifted")
	}
	for i := range p.Inputs {
		input := &p.Inputs[i]
		if input.Content == "" {
			if input.ContentSHA256 != "" {
				path := filepath.Join(dir, "inputs", input.ID+".md")
				info, statErr := os.Lstat(path)
				if statErr != nil || !info.Mode().IsRegular() {
					return Projection{}, Receipt{}, fmt.Errorf("project input %s content is missing or not regular", input.ID)
				}
				content, readErr := os.ReadFile(path)
				if readErr != nil {
					return Projection{}, Receipt{}, readErr
				}
				input.Content = string(content)
			}
		}
		if input.Content != "" && contentHash(input.Content) != input.ContentSHA256 {
			return Projection{}, Receipt{}, fmt.Errorf("project input %s content drifted", input.ID)
		}
	}
	exposures, usage := inputExposure(p.Inputs)
	if digest(exposures) != digest(r.InputExposure) || digest(usage) != digest(r.Usage) {
		return Projection{}, Receipt{}, errors.New("profile input exposure receipt mismatch")
	}
	external := make([]string, 0, len(p.Guides))
	for i := range p.Guides {
		expected, ok := guideByID(p.Guides[i].ID)
		if !ok || !guideEqual(p.Guides[i], expected) {
			return Projection{}, Receipt{}, errors.New("profile guide definition drifted")
		}
		if p.Guides[i].External {
			if p.Guides[i].SourceDigest != "" || p.Guides[i].ContentSHA256 != "" {
				return Projection{}, Receipt{}, fmt.Errorf("external guide %s has source binding", p.Guides[i].ID)
			}
			external = append(external, p.Guides[i].ID)
			continue
		}
		if p.Guides[i].SourceDigest == "" || p.Guides[i].ContentSHA256 == "" || !filepath.IsLocal(filepath.FromSlash(p.Guides[i].ID)) {
			return Projection{}, Receipt{}, fmt.Errorf("guide %s has no source binding", p.Guides[i].ID)
		}
		path := filepath.Join(dir, "guides", p.Guides[i].ID, "SKILL.md")
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return Projection{}, Receipt{}, fmt.Errorf("guide %s content is missing or not regular", p.Guides[i].ID)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return Projection{}, Receipt{}, err
		}
		if contentHash(string(content)) != p.Guides[i].ContentSHA256 {
			return Projection{}, Receipt{}, fmt.Errorf("guide %s content drifted", p.Guides[i].ID)
		}
		p.Guides[i].Content = string(content)
	}
	sort.Strings(external)
	expectedExternal := append([]string(nil), r.ExternalGuides...)
	sort.Strings(expectedExternal)
	if !equalStrings(external, expectedExternal) {
		return Projection{}, Receipt{}, errors.New("receipt external guide mismatch")
	}
	seen := make(map[string]struct{}, len(p.Skills))
	for i := range p.Skills {
		skill := &p.Skills[i]
		if skill.ID == "" || skill.ContentSHA256 == "" || !allowedProfileFamily(p.Schema, skill.ID) || skill.Family != skill.ID || !filepath.IsLocal(filepath.FromSlash(skill.ID)) {
			return Projection{}, Receipt{}, fmt.Errorf("skill %s has no content hash", skill.ID)
		}
		if _, exists := seen[skill.ID]; exists {
			return Projection{}, Receipt{}, fmt.Errorf("duplicate skill %s", skill.ID)
		}
		seen[skill.ID] = struct{}{}
		path := filepath.Join(dir, "skills", skill.ID, "SKILL.md")
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return Projection{}, Receipt{}, fmt.Errorf("skill %s content is missing or not regular", skill.ID)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return Projection{}, Receipt{}, err
		}
		if contentHash(string(content)) != skill.ContentSHA256 {
			return Projection{}, Receipt{}, fmt.Errorf("skill %s content drifted", skill.ID)
		}
		skill.Content = string(content)
	}
	ids := make([]string, 0, len(p.Skills))
	for _, skill := range p.Skills {
		ids = append(ids, skill.ID)
	}
	sort.Strings(ids)
	expectedVisible := append([]string(nil), r.Visible...)
	sort.Strings(expectedVisible)
	if !equalStrings(ids, expectedVisible) {
		return Projection{}, Receipt{}, errors.New("receipt visible skills mismatch")
	}
	if err := readProjectionReferences(dir, &p); err != nil {
		return Projection{}, Receipt{}, err
	}
	if p.SourceHash != sourceDigest(projectedSources(p.Skills, p.Guides)) {
		return Projection{}, Receipt{}, errors.New("profile source binding mismatch")
	}
	return p, r, nil
}

func toSourceSkills(skills []VisibleSkill) []SourceSkill {
	out := make([]SourceSkill, 0, len(skills))
	for _, skill := range skills {
		out = append(out, SourceSkill{ID: skill.ID, Version: skill.Version, Digest: skill.Digest, Domain: skill.Domain, Path: skill.Path, Triggers: append([]string(nil), skill.Triggers...), DisableModelInvocation: skill.DisableModelInvocation, Content: skill.Content, References: skill.References})
	}
	return out
}

func projectedSources(skills []VisibleSkill, guides []Guide) []SourceSkill {
	out := toSourceSkills(skills)
	for _, guide := range guides {
		if guide.SourceDigest == "" {
			continue
		}
		out = append(out, SourceSkill{ID: guide.ID, Version: guide.Version, Digest: guide.SourceDigest, Domain: guide.SourceDomain, Path: guide.SourcePath, Triggers: append([]string(nil), guide.Triggers...), DisableModelInvocation: guide.DisableModelInvocation, Content: guide.Content, References: guide.References})
	}
	return out
}

func projectInputIDs(inputs []ProjectInput) []string {
	ids := make([]string, 0, len(inputs))
	for _, input := range inputs {
		ids = append(ids, input.ID)
	}
	return ids
}

func guideIDs(guides []Guide) []string {
	ids := make([]string, 0, len(guides))
	for _, guide := range guides {
		ids = append(ids, guide.ID)
	}
	return ids
}

func guideEqual(a, b Guide) bool {
	return a.ID == b.ID && a.Provider == b.Provider && equalStrings(a.Methods, b.Methods) && equalStrings(a.Conditions, b.Conditions)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Apply copies a validated portable projection into a new isolated directory.
func Apply(from, to string) error {
	if filepath.Clean(from) == filepath.Clean(to) {
		return errors.New("projection source and destination must differ")
	}
	if err := ensureOutside(from, to); err != nil {
		return err
	}
	p, r, err := Read(from)
	if err != nil {
		return err
	}
	return Write(to, p, r)
}

func ensureOutside(source, destination string) error {
	sourceAbs, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	destinationAbs, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(sourceAbs, destinationAbs)
	if err != nil {
		return err
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return errors.New("projection destination must be outside its source")
	}
	return nil
}

// librarySkill is the manifest entry used for both visible skills and the few
// supporting files from internal methods. A method's SKILL.md is never copied
// merely because a visible family references one of its supporting documents.
type librarySkill struct {
	ID                     string   `json:"id"`
	Version                string   `json:"version"`
	Digest                 string   `json:"digest"`
	Domain                 string   `json:"domain"`
	Path                   string   `json:"path"`
	Triggers               []string `json:"triggers"`
	DisableModelInvocation bool     `json:"disable_model_invocation"`
	Files                  []struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
}

func canonicalRelative(rel string) bool {
	return rel != "" && !strings.Contains(rel, "\\") && filepath.IsLocal(filepath.FromSlash(rel)) &&
		filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel))) == rel && rel != "."
}

func ownSupportPath(rel string) bool {
	if !canonicalRelative(rel) {
		return false
	}
	if !strings.HasPrefix(rel, "references/") && !strings.HasPrefix(rel, "specialists/") && !strings.HasPrefix(rel, "engine/") {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if strings.EqualFold(part, "SKILL.md") || part == "evals" || part == ".git" {
			return false
		}
	}
	return true
}

var workorderSupport = []struct{ id, file string }{
	{"build", "references/checks.md"},
	{"build", "references/parallel.md"},
	{"plan", "references/modes.md"},
}

// These are scoped procedural documents, not new visible families. Rename the
// entry document to procedure.md and retain its relative reference layout.
var internalProcedures = map[string][]struct{ id, marker string }{
	"qa":        {{"audit-visual", "Audit Visual"}},
	"audit":     {{"test", "canonical Test"}},
	"workorder": {{"test", "canonical Test"}},
}

var directReference = regexp.MustCompile(`(^|[^[:alnum:]_./-])((references|specialists|engine)/[[:alnum:]_./-]+\.(md|json|jsx|js|svg|html))\b`)

func requiredReferencePaths(group, id, content string) []string {
	paths := []string{}
	for _, match := range directReference.FindAllStringSubmatch(content, -1) {
		paths = append(paths, group+"/"+id+"/"+match[2])
	}
	return paths
}

var sharedSupport = map[string][]string{
	"review":   {"review-evidence.md"},
	"writing":  {"anti-slop.md", "parametric-design.md"},
	"designer": {"anti-slop.md", "parametric-design.md"},
}

func allowedReference(group, id, rel string) bool {
	if !canonicalRelative(rel) {
		return false
	}
	prefix := group + "/" + id + "/"
	if strings.HasPrefix(rel, prefix) && ownSupportPath(strings.TrimPrefix(rel, prefix)) {
		return true
	}
	if group != "skills" {
		return false
	}
	for _, name := range sharedSupport[id] {
		if rel == "_shared/"+name {
			return true
		}
	}
	if id == "workorder" {
		for _, ref := range workorderSupport {
			if rel == "skills/"+ref.id+"/"+ref.file {
				return true
			}
		}
	}
	return false
}

// regularFile reads only an explicitly named regular file beneath root, never
// following symlinked components. No directory walking or implicit copies.
func regularFile(root, rel string) ([]byte, error) {
	if !canonicalRelative(rel) {
		return nil, fmt.Errorf("unsafe reference path %q", rel)
	}
	parts := strings.Split(rel, "/")
	path := root
	for i, part := range parts {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("reference %s is missing or unreadable: %w", rel, err)
		}
		if i == len(parts)-1 {
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("reference %s is not a regular file", rel)
			}
		} else if !info.IsDir() {
			return nil, fmt.Errorf("reference %s has a non-directory component", rel)
		}
	}
	return os.ReadFile(path)
}

func manifestReference(root string, item librarySkill, file, destination string) (ReferenceFile, error) {
	if !canonicalRelative(item.Path) || (!ownSupportPath(file) && file != "SKILL.md") {
		return ReferenceFile{}, fmt.Errorf("unsafe support path %s/%s", item.ID, file)
	}
	expected := ""
	for _, entry := range item.Files {
		if entry.Path == file {
			if expected != "" {
				return ReferenceFile{}, fmt.Errorf("duplicate reference manifest entry %s/%s", item.ID, file)
			}
			expected = entry.SHA256
		}
	}
	if expected == "" {
		return ReferenceFile{}, fmt.Errorf("missing reference manifest entry %s/%s", item.ID, file)
	}
	data, err := regularFile(root, item.Path+"/"+file)
	if err != nil {
		return ReferenceFile{}, err
	}
	if contentHash(string(data)) != expected {
		return ReferenceFile{}, fmt.Errorf("reference %s/%s source hash mismatch", item.ID, file)
	}
	return ReferenceFile{Path: destination, SHA256: expected, Content: string(data)}, nil
}

func loadReferences(root string, item librarySkill, byID map[string]librarySkill, skillContent string) ([]ReferenceFile, error) {
	group := "skills"
	if allowedGuide(item.ID) {
		group = "guides"
	}
	var refs []ReferenceFile
	texts := []string{skillContent}
	for _, file := range item.Files {
		if !canonicalRelative(file.Path) {
			return nil, fmt.Errorf("skill %s has unsafe manifest file path %q", item.ID, file.Path)
		}
		if !ownSupportPath(file.Path) {
			continue
		}
		dst := group + "/" + item.ID + "/" + file.Path
		ref, err := manifestReference(root, item, file.Path, dst)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
		if strings.HasSuffix(file.Path, ".md") {
			texts = append(texts, ref.Content)
		}
	}
	contains := func(path string) bool {
		for _, body := range texts {
			if strings.Contains(body, path) {
				return true
			}
		}
		return false
	}
	// A source's declared supporting files are manifest-pinned. These shared
	// files are not represented by skill entries in the current manifest; bind
	// the exact selected snapshot bytes to the profile and its source digest.
	for _, name := range sharedSupport[item.ID] {
		if !contains("_shared/" + name) {
			continue
		}
		data, err := regularFile(root, "library/_shared/"+name)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ReferenceFile{Path: "_shared/" + name, SHA256: contentHash(string(data)), Content: string(data)})
	}
	if item.ID == "workorder" {
		for _, support := range workorderSupport {
			if !contains(support.id + "/" + support.file) {
				continue
			}
			source, ok := byID[support.id]
			if !ok {
				return nil, fmt.Errorf("missing internal reference source %s", support.id)
			}
			ref, err := manifestReference(root, source, support.file, "skills/"+support.id+"/"+support.file)
			if err != nil {
				return nil, err
			}
			refs = append(refs, ref)
		}
	}
	for _, procedure := range internalProcedures[item.ID] {
		prefix := "references/internal/" + procedure.id + "/"
		if !strings.Contains(skillContent, procedure.marker) && !strings.Contains(skillContent, prefix) {
			continue
		}
		source, ok := byID[procedure.id]
		if !ok {
			return nil, fmt.Errorf("missing internal procedure source %s", procedure.id)
		}
		destination := "skills/" + item.ID + "/" + prefix
		ref, err := manifestReference(root, source, "SKILL.md", destination+"procedure.md")
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
		procedureContent := ref.Content
		procedureBound := map[string]bool{}
		for _, file := range source.Files {
			if !strings.HasPrefix(file.Path, "references/") || !ownSupportPath(file.Path) {
				continue
			}
			ref, err := manifestReference(root, source, file.Path, destination+file.Path)
			if err != nil {
				return nil, err
			}
			refs = append(refs, ref)
			procedureBound["skills/"+procedure.id+"/"+file.Path] = true
		}
		for _, path := range requiredReferencePaths("skills", procedure.id, procedureContent) {
			if !procedureBound[path] {
				return nil, fmt.Errorf("missing internal procedure reference %s", path)
			}
		}
	}
	bound := map[string]bool{}
	for _, ref := range refs {
		bound[ref.Path] = true
	}
	for _, path := range requiredReferencePaths(group, item.ID, skillContent) {
		if !bound[path] {
			return nil, fmt.Errorf("missing required reference %s", path)
		}
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Path < refs[j].Path })
	return refs, nil
}

func visitReferences(p *Projection, visit func(group, id string, ref *ReferenceFile) error) error {
	for i := range p.Skills {
		for j := range p.Skills[i].References {
			if err := visit("skills", p.Skills[i].ID, &p.Skills[i].References[j]); err != nil {
				return err
			}
		}
	}
	for i := range p.Guides {
		for j := range p.Guides[i].References {
			if p.Guides[i].External {
				return fmt.Errorf("external guide %s unexpectedly has references", p.Guides[i].ID)
			}
			if err := visit("guides", p.Guides[i].ID, &p.Guides[i].References[j]); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateProjectionReferences(p Projection, checkBytes bool) error {
	seen := map[string]string{}
	bound := map[string]bool{}
	if err := visitReferences(&p, func(group, id string, ref *ReferenceFile) error {
		key := group + "/" + id + "/" + ref.Path
		decoded, err := hex.DecodeString(ref.SHA256)
		if p.Schema != Schema || !allowedReference(group, id, ref.Path) || err != nil || len(decoded) != sha256.Size || bound[key] {
			return fmt.Errorf("invalid or duplicate projected reference %s for %s", ref.Path, id)
		}
		bound[key] = true
		if prior, exists := seen[ref.Path]; exists && prior != ref.SHA256 {
			return fmt.Errorf("conflicting projected reference %s", ref.Path)
		}
		seen[ref.Path] = ref.SHA256
		if checkBytes && contentHash(ref.Content) != ref.SHA256 {
			return fmt.Errorf("reference %s content drifted", ref.Path)
		}
		return nil
	}); err != nil {
		return err
	}
	if p.Schema == Schema {
		check := func(group, id, content string) error {
			for _, path := range requiredReferencePaths(group, id, content) {
				if !bound[group+"/"+id+"/"+path] {
					return fmt.Errorf("missing required reference %s", path)
				}
			}
			return nil
		}
		for _, skill := range p.Skills {
			if err := check("skills", skill.ID, skill.Content); err != nil {
				return err
			}
		}
		for _, guide := range p.Guides {
			if err := check("guides", guide.ID, guide.Content); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeProjectionReferences(dir string, p Projection) error {
	return visitReferences(&p, func(_, _ string, ref *ReferenceFile) error {
		path := filepath.Join(dir, filepath.FromSlash(ref.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(ref.Content), 0o644)
	})
}

func readProjectionReferences(dir string, p *Projection) error {
	if err := validateProjectionReferences(*p, false); err != nil {
		return err
	}
	if err := visitReferences(p, func(_, _ string, ref *ReferenceFile) error {
		data, err := regularFile(dir, ref.Path)
		if err != nil {
			return err
		}
		ref.Content = string(data)
		return nil
	}); err != nil {
		return err
	}
	return validateProjectionReferences(*p, true)
}

// LoadLibrary reads actual SKILL.md content and validates each selected
// manifest file before it can enter a projection.
func LoadLibrary(root string) ([]SourceSkill, error) {
	manifestPath := filepath.Join(root, "library", "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Skills []librarySkill `json:"skills"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("library manifest: %w", err)
	}
	byID := make(map[string]librarySkill, len(manifest.Skills))
	for _, item := range manifest.Skills {
		if _, exists := byID[item.ID]; exists {
			return nil, fmt.Errorf("duplicate manifest skill %s", item.ID)
		}
		byID[item.ID] = item
	}
	var out []SourceSkill
	for _, item := range manifest.Skills {
		if !allowedFamily(item.ID) && !allowedGuide(item.ID) {
			continue
		}
		if item.Path == "" || !filepath.IsLocal(filepath.FromSlash(item.Path)) {
			return nil, fmt.Errorf("skill %s has unsafe source path", item.ID)
		}
		var expected string
		for _, file := range item.Files {
			if file.Path == "SKILL.md" {
				expected = file.SHA256
				break
			}
		}
		if expected == "" {
			return nil, fmt.Errorf("skill %s has no SKILL.md manifest entry", item.ID)
		}
		content, err := regularFile(root, item.Path+"/SKILL.md")
		if err != nil {
			return nil, err
		}
		if contentHash(string(content)) != expected {
			return nil, fmt.Errorf("skill %s source hash mismatch", item.ID)
		}
		refs, err := loadReferences(root, item, byID, string(content))
		if err != nil {
			return nil, err
		}
		out = append(out, SourceSkill{References: refs, ID: item.ID, Version: item.Version, Digest: item.Digest, Domain: item.Domain, Path: item.Path, Triggers: item.Triggers, DisableModelInvocation: item.DisableModelInvocation, Content: string(content)})
	}
	coreCount := 0
	for _, skill := range out {
		if allowedFamily(skill.ID) {
			coreCount++
		}
	}
	if coreCount != len(CoreFamilies) {
		return nil, fmt.Errorf("library has %d core families, want %d", coreCount, len(CoreFamilies))
	}
	return out, nil
}

type cliArgs struct {
	library, out, dir, from, to, name, current, prior, kind, target, inputs string
	revision                                                                int
	conditions, guides, families                                            []string
}

func parseArgs(args []string) (string, cliArgs, error) {
	if len(args) == 0 {
		return "", cliArgs{}, errors.New(usage)
	}
	command := args[0]
	var a cliArgs
	for i := 1; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "--") || i+1 >= len(args) {
			return "", a, fmt.Errorf("%s: expected --key value", usage)
		}
		key, value := strings.TrimPrefix(args[i], "--"), args[i+1]
		i++
		switch key {
		case "library":
			a.library = value
		case "out":
			a.out = value
		case "dir":
			a.dir = value
		case "from":
			a.from = value
		case "to":
			a.to = value
		case "current":
			a.current = value
		case "inputs":
			a.inputs = value
		case "prior":
			a.prior = value
		case "name":
			a.name = value
		case "kind":
			a.kind = value
		case "target":
			a.target = value
		case "revision":
			n, err := strconv.Atoi(value)
			if err != nil {
				return "", a, fmt.Errorf("revision: %w", err)
			}
			a.revision = n
		case "condition":
			a.conditions = append(a.conditions, value)
		case "guide":
			a.guides = append(a.guides, value)
		case "family":
			a.families = append(a.families, value)
		default:
			return "", a, fmt.Errorf("unknown option --%s", key)
		}
	}
	return command, a, nil
}

const usage = "usage: legion skill-profile render --library DIR --out DIR --name NAME --revision N [--prior DIR] [--inputs FILE] [--kind K] [--target T] [--condition C] [--guide G] [--family F] | read --dir DIR | apply --from DIR --to DIR | rollback --current DIR --prior DIR --out DIR"

// RunCLI exposes opt-in profile operations. It never writes an installed
// library or generated manifest and requires explicit isolated destinations.
func RunCLI(args []string, out, diag io.Writer) int {
	command, a, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(diag, err)
		return 2
	}
	var p Projection
	var r Receipt
	switch command {
	case "render":
		if a.library == "" || a.out == "" || a.name == "" || a.revision < 1 {
			fmt.Fprintln(diag, usage)
			return 2
		}
		if err = ensureOutside(a.library, a.out); err == nil {
			source, loadErr := LoadLibrary(a.library)
			err = loadErr
			var prior *Projection
			var inputs []ProjectInput
			if err == nil && a.prior != "" {
				var old Projection
				old, _, err = Read(a.prior)
				if err == nil && old.Revision >= a.revision {
					err = errors.New("profile revision must advance")
				}
				prior = &old
			}
			if err == nil && a.inputs != "" {
				inputs, err = readInputPacket(a.inputs)
			}
			if err == nil {
				p, r, err = Build(Request{Name: a.name, Revision: a.revision, Conditions: a.conditions, Families: a.families, Guides: a.guides, Kind: a.kind, Target: a.target, Inputs: inputs}, source, prior)
			}
		}
		if err == nil {
			err = Write(a.out, p, r)
		}
	case "read":
		if a.dir == "" {
			fmt.Fprintln(diag, usage)
			return 2
		}
		p, r, err = Read(a.dir)
	case "apply":
		if a.from == "" || a.to == "" {
			fmt.Fprintln(diag, usage)
			return 2
		}
		err = Apply(a.from, a.to)
		if err == nil {
			p, r, err = Read(a.to)
		}
	case "rollback":
		if a.current == "" || a.prior == "" || a.out == "" {
			fmt.Fprintln(diag, usage)
			return 2
		}
		current, _, readErr := Read(a.current)
		if readErr != nil {
			err = readErr
			break
		}
		prior, priorReceipt, readErr := Read(a.prior)
		if readErr != nil {
			err = readErr
			break
		}
		p, err = Rollback(current, &prior)
		if err == nil {
			err = ensureOutside(a.current, a.out)
		}
		if err == nil {
			err = ensureOutside(a.prior, a.out)
		}
		if err == nil {
			r = priorReceipt
			err = Write(a.out, p, r)
		}
	default:
		fmt.Fprintln(diag, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(diag, "skill-profile:", err)
		return 1
	}
	if command == "read" || command == "apply" {
		json.NewEncoder(out).Encode(struct {
			Projection Projection `json:"projection"`
			Receipt    Receipt    `json:"receipt"`
		}{p, r})
	}
	return 0
}

// Rollback returns the prior projection only when the receipt names that exact
// projection. It never invents a previous state.
func Rollback(current Projection, prior *Projection) (Projection, error) {
	if prior == nil {
		return Projection{}, errors.New("no prior projection is available")
	}
	if current.PreviousHash == "" || current.PreviousHash != digest(prior) {
		return Projection{}, errors.New("rollback target does not match current projection receipt")
	}
	return *prior, nil
}

// readInputPacket accepts only the approved excerpts in the packet. It never
// follows references into owner documents or asks a model for missing data.
func readInputPacket(path string) ([]ProjectInput, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var packet []struct {
		ProjectInput
		Excerpt string `json:"excerpt"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&packet); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF || len(packet) == 0 {
		return nil, errors.New("expected one nonempty input array")
	}
	out := append([]ProjectInput(nil), ProjectInputs...)
	seen := map[string]bool{}
	for _, record := range packet {
		in := record.ProjectInput
		digest, err := hex.DecodeString(strings.TrimPrefix(in.SourceDigest, "sha256:"))
		if err != nil || len(digest) != sha256.Size || seen[in.ID] || in.Revision < 1 || strings.TrimSpace(in.Scope) == "" || strings.TrimSpace(record.Excerpt) == "" || in.ContentSHA256 != contentHash(record.Excerpt) || in.Tokens < 0 || in.CostUSD < 0 {
			return nil, fmt.Errorf("invalid project input %q", in.ID)
		}
		in.Content = record.Excerpt
		for i, known := range out {
			if known.ID == in.ID {
				out[i] = in
				seen[in.ID] = true
				break
			}
		}
		if !seen[in.ID] {
			return nil, fmt.Errorf("unknown project input %q", in.ID)
		}
	}
	return out, nil
}
