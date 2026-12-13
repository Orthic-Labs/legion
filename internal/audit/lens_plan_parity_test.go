package audit

import "testing"

// These values mirror the fixed metadata in engine/.../reasoning/lens_plan.rs.
// Keep this table structural: prose and cue wording may be refined without
// changing routing, packet schema, or execution tier.
func TestLensPlanRustParity(t *testing.T) {
	cases := []struct {
		provider, mode, tier, schema, kind, bundle string
		verify                                     bool
	}{
		{"reasoning.doc-drift", "raw", "judgment", "audit.lens.doc-drift.v1", "always", "J2", false},
		{"reasoning.architecture", "raw", "judgment", "audit.lens.architecture.v1", "always", "J2", false},
		{"reasoning.correctness", "raw", "judgment", "audit.lens.correctness.v1", "always", "J1", true},
		{"reasoning.ai-slop", "raw", "judgment", "audit.lens.ai-slop.v1", "always", "S2", false},
		{"reasoning.naming", "skeleton", "judgment", "audit.lens.naming.v1", "always", "S2", false},
		{"reasoning.dead-file", "skeleton", "mechanical", "audit.lens.dead-file.v1", "always", "M1", false},
		{"reasoning.schema", "raw", "judgment", "audit.lens.schema.v1", "always", "J1", false},
		{"reasoning.security", "raw", "judgment", "audit.lens.security.v1", "always", "J1", false},
		{"reasoning.minimize", "raw", "judgment", "audit.lens.minimize.v1", "always", "S3", false},
		{"reasoning.performance", "raw", "judgment", "audit.lens.performance.v1", "always", "S1", false},
		{"reasoning.a11y", "raw", "mechanical", "audit.lens.a11y.v1", "conditional", "S2", false},
		{"reasoning.data-safety", "raw", "judgment", "audit.lens.data-safety.v1", "conditional", "S1", false},
		{"reasoning.resilience", "raw", "judgment", "audit.lens.resilience.v1", "conditional", "S1", false},
		{"reasoning.platform-parity", "raw", "mechanical", "audit.lens.platform-parity.v1", "conditional", "S1", false},
		{"reasoning.release-readiness", "raw", "judgment", "audit.lens.release-readiness.v1", "conditional", "S1", false},
		{"legacy.security.variant-analysis", "raw", "judgment", "audit.lens.variant-analysis.v1", "conditional", "J1", false},
	}
	for _, tc := range cases {
		plan, ok := LensPlanForProvider(tc.provider)
		if !ok {
			t.Fatalf("Rust lens missing in Go: %s", tc.provider)
		}
		if string(plan.ExcerptMode) != tc.mode || string(plan.ModelTier) != tc.tier || plan.ReportSchema != tc.schema || plan.Applicability.Kind != tc.kind || plan.RequiresVerifyPass != tc.verify {
			t.Errorf("%s metadata mismatch: mode=%s tier=%s schema=%s kind=%s verify=%v", tc.provider, plan.ExcerptMode, plan.ModelTier, plan.ReportSchema, plan.Applicability.Kind, plan.RequiresVerifyPass)
		}
		bundle, ok := BundleForProvider(tc.provider)
		if !ok || bundle.ID != tc.bundle {
			t.Errorf("%s bundle mismatch: got %q", tc.provider, bundle.ID)
		}
	}
}
