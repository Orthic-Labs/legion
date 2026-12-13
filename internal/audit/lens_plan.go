package audit

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ExcerptMode is the source window shape required by a reasoning lens.
type ExcerptMode string

const (
	ExcerptRaw      ExcerptMode = "raw"
	ExcerptSkeleton ExcerptMode = "skeleton"
	ExcerptRegions  ExcerptMode = "regions"
)

// ModelTier is the minimum reasoning tier for a lens.
type ModelTier string

const (
	TierJudgment   ModelTier = "judgment"
	TierSpecialist ModelTier = "specialist"
	TierMechanical ModelTier = "mechanical"
)

// Applicability records deterministic activation policy; it is never inferred
// from packet content.
type Applicability struct {
	Kind    string `json:"kind"`
	Trigger string `json:"trigger,omitempty"`
}

type LensPlan struct {
	Lens               string        `json:"lens"`
	Question           string        `json:"question"`
	Applicability      Applicability `json:"applicability"`
	ExcerptMode        ExcerptMode   `json:"excerptMode"`
	ReportSchema       string        `json:"reportSchema"`
	ModelTier          ModelTier     `json:"modelTier"`
	RequiresVerifyPass bool          `json:"requiresVerifyPass"`
	PonytailTags       []string      `json:"ponytailTags"`
	Cues               []string      `json:"cues"`
}

type BundleInfo struct {
	ID            string      `json:"id"`
	Tier          ModelTier   `json:"tier"`
	BudgetShareBP uint32      `json:"budgetShareBp"`
	SampledMode   ExcerptMode `json:"-"`
	RawMandatory  bool        `json:"-"`
}

var bundleTable = map[string]BundleInfo{
	"J1":  {"J1", TierJudgment, 4000, ExcerptRegions, true},
	"J2":  {"J2", TierJudgment, 1500, ExcerptRegions, true},
	"S1":  {"S1", TierSpecialist, 700, ExcerptRegions, false},
	"S2":  {"S2", TierSpecialist, 800, ExcerptRegions, false},
	"S3":  {"S3", TierSpecialist, 500, ExcerptRaw, false},
	"M1":  {"M1", TierMechanical, 1500, ExcerptSkeleton, false},
	"ADJ": {"ADJ", TierJudgment, 1000, ExcerptRaw, false},
}

var lensPlans = map[string]LensPlan{
	"doc-drift":         {"doc-drift", "Where has documentation drifted from the actual code, and does any shipped claim disprove the code?", Applicability{Kind: "always"}, ExcerptRaw, "audit.lens.doc-drift.v1", TierJudgment, false, nil, []string{"compare documented parameters against signatures", "check setup commands and environment variables still exist", "plan symbols with zero code hits", "business constants diverge across code, tests, docs, or config"}},
	"architecture":      {"architecture", "Is the implementation's decomposition the right shape for its responsibilities, and does every runtime candidate resolve to not-needed/confirmed/undetermined with evidence?", Applicability{Kind: "always"}, ExcerptRaw, "audit.lens.architecture.v1", TierJudgment, false, nil, []string{"stack suitability", "negative-space missing tests, CI, lockfile, or license", "interface depth and deletion test", "contextual Fowler smells", "respect ADRs and documented repo standards"}},
	"correctness":       {"correctness", "Logic bugs in changed, oversized, or entrypoint code: unhandled failures, edge cases, races, resource leaks, or wrong conditionals?", Applicability{Kind: "always"}, ExcerptRaw, "audit.lens.correctness.v1", TierJudgment, true, nil, []string{"business-constant drift", "spec fidelity", "async lock and IPC hazards", "behavior-level assertions with real seams", "critical-subtree code/test skew", "unsafe-site error-path tests"}},
	"ai-slop":           {"ai-slop", "Where does this code carry LLM-fingerprint smells, and would a competent human plausibly have written it this way on purpose?", Applicability{Kind: "always"}, ExcerptRaw, "audit.lens.ai-slop.v1", TierJudgment, false, nil, []string{"swallowed exceptions", "functions with more than three boolean args", "single-implementation forwarding interfaces", "commented-out code", "hallucinated APIs", "style drift", "test quality and deletion test"}},
	"naming":            {"naming", "Does any identifier, file, or symbol name mislead about what it does, collide in meaning, or fail repo conventions?", Applicability{Kind: "always"}, ExcerptSkeleton, "audit.lens.naming.v1", TierJudgment, false, nil, nil},
	"dead-file":         {"dead-file", "Which files or exports are orphaned, citing a declaration or route locus or marking inferred?", Applicability{Kind: "always"}, ExcerptSkeleton, "audit.lens.dead-file.v1", TierMechanical, false, nil, []string{"orphan proof requires a supplied declaring root", "an absent declaring root is unproven", "report only orphaned files"}},
	"schema":            {"schema", "Do type and serialization contracts match actual data shapes, and where has schema drift crept in?", Applicability{Kind: "always"}, ExcerptRaw, "audit.lens.schema.v1", TierJudgment, false, nil, nil},
	"security":          {"security", "Beyond scanners, does application logic contain secret, injection, or auth defects, and do stated security invariants hold?", Applicability{Kind: "always"}, ExcerptRaw, "audit.lens.security.v1", TierJudgment, false, nil, []string{"secrets, injection, authn/authz, and IDOR", "positive assurance with grep evidence", "invariant falsification", "retained pattern-card groups", "scanner absence is not a clean answer"}},
	"minimize":          {"minimize", "Where is this codebase over-engineered: dead code, hand-rolled equivalents, one-implementation abstractions, or logic expressible in fewer lines?", Applicability{Kind: "always"}, ExcerptRaw, "audit.lens.minimize.v1", TierJudgment, false, []string{"delete", "stdlib", "native", "yagni", "shrink"}, []string{"duplicate dependencies", "ponytail debt markers", "package and script sprawl", "preserve valid testing and extension seams", "mechanical include splits"}},
	"performance":       {"performance", "Does static code carry performance hazards, and does runtime evidence confirm a measured regression?", Applicability{Kind: "always"}, ExcerptRaw, "audit.lens.performance.v1", TierJudgment, false, nil, []string{"IPC and lock discipline", "embedded DB posture", "React re-render hazards", "N+1, missing indexes, waterfalls, and bundle size"}},
	"a11y":              {"a11y", "Does the UI surface fail semantic accessibility through labels, ARIA, focus, keyboard, semantics, or contrast policy?", Applicability{Kind: "conditional", Trigger: "UI target present (JSX/HTML/templates in scope)"}, ExcerptRaw, "audit.lens.a11y.v1", TierMechanical, false, nil, nil},
	"data-safety":       {"data-safety", "Do migrations, SQL, ORM operations, storage, or telemetry risk data loss, unsafe locking, PII leakage, or unencrypted secrets?", Applicability{Kind: "conditional", Trigger: "migration, SQL, payment/state-machine seam, client storage, or telemetry in scope"}, ExcerptRaw, "audit.lens.data-safety.v1", TierJudgment, false, nil, []string{"embedded DB posture", "silent catches without log or telemetry", "PII or secrets in logs or telemetry"}},
	"resilience":        {"resilience", "Can this app or daemon recover from child death, hangs, corrupt files, offline states, and diagnose field failure post-hoc?", Applicability{Kind: "conditional", Trigger: "sidecar/child-process/server/queue code present"}, ExcerptRaw, "audit.lens.resilience.v1", TierJudgment, false, nil, []string{"concurrency and IPC waterfalls", "silent catches and missing crash reporting"}},
	"platform-parity":   {"platform-parity", "Does every per-OS branch cover every shipped OS with real behavior and matching CI coverage?", Applicability{Kind: "conditional", Trigger: "cfg(target_os or usePlatform present"}, ExcerptRaw, "audit.lens.platform-parity.v1", TierMechanical, false, nil, nil},
	"release-readiness": {"release-readiness", "Is the release surface complete and symmetric across shipped platforms?", Applicability{Kind: "conditional", Trigger: "publish/signing/updater scripts or bundle config present"}, ExcerptRaw, "audit.lens.release-readiness.v1", TierJudgment, false, nil, nil},
	"variant-analysis":  {"variant-analysis", "Given a confirmed security finding, do sibling call sites share its vulnerable shape?", Applicability{Kind: "conditional", Trigger: "a surviving security-adjudication verdict exists for this run"}, ExcerptRaw, "audit.lens.variant-analysis.v1", TierJudgment, false, nil, nil},
}

func LensIDForProvider(providerID string) (string, bool) {
	for _, prefix := range []string{"reasoning.", "legacy.security."} {
		if lens := trimPrefix(providerID, prefix); lens != "" {
			if _, ok := lensPlans[lens]; ok {
				return lens, true
			}
		}
	}
	return "", false
}

func trimPrefix(value, prefix string) string {
	if len(value) > len(prefix) && value[:len(prefix)] == prefix {
		return value[len(prefix):]
	}
	return ""
}

func IsConditionalLensProvider(providerID string) bool {
	lens, ok := LensIDForProvider(providerID)
	return ok && lensPlans[lens].Applicability.Kind == "conditional"
}

func LensPlanForProvider(providerID string) (LensPlan, bool) {
	lens, ok := LensIDForProvider(providerID)
	if !ok {
		return LensPlan{}, false
	}
	return clonePlan(lensPlans[lens]), true
}

func clonePlan(plan LensPlan) LensPlan {
	plan.PonytailTags = append([]string{}, plan.PonytailTags...)
	plan.Cues = append([]string{}, plan.Cues...)
	return plan
}

func LensPlanPacketValue(providerID string) (map[string]any, bool) {
	plan, ok := LensPlanForProvider(providerID)
	if !ok {
		return nil, false
	}
	b, err := json.Marshal(plan)
	if err != nil {
		return nil, false
	}
	var packet map[string]any
	if json.Unmarshal(b, &packet) != nil {
		return nil, false
	}
	if bundle, ok := BundleForProvider(providerID); ok {
		packet["bundle"] = bundlePacket(bundle)
	}
	if plan.Lens == "security" || plan.Lens == "architecture" || plan.Lens == "correctness" {
		packet["minimumModelTier"] = "balanced-executor"
	}
	return packet, true
}

func bundlePacket(bundle BundleInfo) map[string]any {
	return map[string]any{"id": bundle.ID, "tier": bundle.Tier, "budgetShareBp": bundle.BudgetShareBP}
}

func LensPlanExcerptMode(providerID string) (ExcerptMode, bool) {
	plan, ok := LensPlanForProvider(providerID)
	return plan.ExcerptMode, ok
}

func BundleForLens(lens string) (BundleInfo, bool) {
	id := ""
	switch lens {
	case "security", "correctness", "schema", "variant-analysis":
		id = "J1"
	case "architecture", "doc-drift":
		id = "J2"
	case "performance", "resilience", "data-safety", "platform-parity", "release-readiness":
		id = "S1"
	case "minimize":
		id = "S3"
	case "ai-slop", "a11y", "naming":
		id = "S2"
	case "dead-file":
		id = "M1"
	default:
		return BundleInfo{}, false
	}
	return bundleTable[id], true
}

func BundleForProvider(providerID string) (BundleInfo, bool) {
	if providerID == "legacy.security.adjudication" {
		return bundleTable["ADJ"], true
	}
	lens, ok := LensIDForProvider(providerID)
	if !ok {
		return BundleInfo{}, false
	}
	return BundleForLens(lens)
}

func IsCoveragePlannedProvider(providerID string) bool {
	return len(providerID) > len("reasoning.") && providerID[:len("reasoning.")] == "reasoning." && func() bool {
		lens, ok := LensIDForProvider(providerID)
		return ok && func() bool { _, ok := BundleForLens(lens); return ok }()
	}()
}

// ValidateLensPlanPacket rules out packets that look complete but omit the
// fixed planning metadata required by the host contract.
func ValidateLensPlanPacket(providerID string, packet map[string]any) error {
	plan, ok := LensPlanForProvider(providerID)
	if !ok {
		return errors.New("provider has no lens plan")
	}
	for _, key := range []string{"lens", "question", "applicability", "excerptMode", "reportSchema", "modelTier", "requiresVerifyPass", "ponytailTags", "cues"} {
		if _, exists := packet[key]; !exists {
			return fmt.Errorf("lens plan packet missing %s", key)
		}
	}
	if packet["lens"] != plan.Lens || packet["reportSchema"] != plan.ReportSchema {
		return errors.New("lens plan packet identity mismatch")
	}
	return nil
}

func SemanticReviewContract(lens string) (map[string]any, bool) {
	axis, instruction := "", ""
	switch lens {
	case "correctness":
		axis, instruction = "spec", "Review public behavior against independent expected values; flag missing, partial, wrong, or unrequested behavior."
	case "ai-slop":
		axis, instruction = "standards", "Review contextual repo standards and design heuristics; logic findings require raw source excerpts."
	default:
		return nil, false
	}
	return map[string]any{"axis": axis, "resultField": "semanticReview", "required": true, "statuses": []string{"pass", "findings", "unproven", "not-applicable"}, "instruction": instruction}, true
}

func ChangeRiskContract(lens string) (map[string]any, bool) {
	if lens != "architecture" {
		return nil, false
	}
	return map[string]any{"fields": map[string]any{"reversibility": []string{"reversible", "one-way", "unknown"}, "blastRadius": "nonempty string", "reason": "nonempty string", "beforeEvidence": "string array", "afterEvidence": "string array", "evidenceItem": "file:line or file:start-end", "nonUnknownRequiresEvidence": true}, "instruction": "Assess change risk from supplied diff context; whole-repo runs without change context must use unknown."}, true
}
