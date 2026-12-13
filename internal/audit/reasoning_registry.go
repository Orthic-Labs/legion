package audit

// ReasoningProviderContract is the frozen host contract for one reasoning lens.
// It is deliberately data-only: registry entries are not inferred from packets.
type ReasoningProviderContract struct {
	ProviderID string
	Contract   string
}

var reasoningProviderContracts = []ReasoningProviderContract{
	{"reasoning.doc-drift", "audit-lens-doc-drift-v1"},
	{"reasoning.architecture", "audit-lens-architecture-v1"},
	{"reasoning.correctness", "audit-lens-correctness-v1"},
	{"reasoning.ai-slop", "audit-lens-ai-slop-v1"},
	{"reasoning.naming", "audit-lens-naming-v1"},
	{"reasoning.dead-file", "audit-lens-dead-file-v1"},
	{"reasoning.schema", "audit-lens-schema-v1"},
	{"reasoning.security", "audit-lens-security-v1"},
	{"reasoning.minimize", "audit-lens-minimize-v1"},
	{"reasoning.performance", "audit-lens-performance-v1"},
	{"reasoning.a11y", "audit-lens-a11y-v1"},
	{"reasoning.data-safety", "audit-lens-data-safety-v1"},
	{"reasoning.resilience", "audit-lens-resilience-v1"},
	{"reasoning.platform-parity", "audit-lens-platform-parity-v1"},
	{"reasoning.release-readiness", "audit-lens-release-readiness-v1"},
	{"legacy.security.adjudication", "security-adjudication-v1"},
	{"legacy.security.variant-analysis", "security-variant-analysis-v1"},
}

// ReasoningProviderContracts returns a copy of frozen registry contracts.
func ReasoningProviderContracts() []ReasoningProviderContract {
	return append([]ReasoningProviderContract(nil), reasoningProviderContracts...)
}

func reasoningContractFor(id string) (ReasoningProviderContract, bool) {
	for _, c := range reasoningProviderContracts {
		if c.ProviderID == id {
			return c, true
		}
	}
	return ReasoningProviderContract{}, false
}
