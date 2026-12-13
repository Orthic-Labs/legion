package productstatus

import (
	"encoding/json"
	"fmt"
	"strings"
)

func validatePolicy(raw json.RawMessage) error {
	var p policyPack
	if err := decodeStrict("policy pack", raw, &p); err != nil {
		return err
	}
	if p.SchemaVersion != 1 {
		return fmt.Errorf("policy pack: unsupported schema_version %d", p.SchemaVersion)
	}
	if p.Kind != "arcane-policy-pack" {
		return fmt.Errorf("policy pack: kind must be arcane-policy-pack")
	}
	if strings.TrimSpace(p.PolicyID) == "" {
		return fmt.Errorf("policy pack: policy_id must be non-empty")
	}
	if p.Version == 0 {
		return fmt.Errorf("policy pack: version must be positive")
	}
	if p.UnclassifiedEffect != "deny" {
		return fmt.Errorf("policy pack: unclassified_effect must deny")
	}

	for i, c := range p.Contracts {
		if strings.TrimSpace(c.Name) == "" {
			return fmt.Errorf("policy pack: contract_versions[%d] name must be non-empty", i)
		}
		if c.Major == 0 {
			return fmt.Errorf("policy pack: contract_versions[%d] major must be positive", i)
		}
	}
	seen := map[string]bool{}
	for i, r := range p.Rules {
		if r.SchemaVersion != 1 {
			return fmt.Errorf("policy pack: effect_rules[%d] unsupported schema_version %d", i, r.SchemaVersion)
		}
		if strings.TrimSpace(r.ID) == "" {
			return fmt.Errorf("policy pack: effect_rules[%d] id must be non-empty", i)
		}
		if !policyEnum(r.EffectClass, effectClasses) || !policyEnum(r.Rule, map[string]struct{}{"allow": {}, "deny": {}}) || !policyEnum(r.TrustMinimum, trustLevels) {
			return fmt.Errorf("policy pack: effect_rules[%d] contains an invalid enum", i)
		}
		if seen[r.ID] {
			return fmt.Errorf("policy pack: duplicate policy rule id %s", r.ID)
		}
		seen[r.ID] = true
		if !policyEnum(r.Enforcement, enforcementLevels) {
			return fmt.Errorf("invalid enforcement for rule %s", r.ID)
		}
		pred := r.Predicate
		if (pred.Effect != nil && !policyEnum(*pred.Effect, effectClasses)) ||
			(pred.Trust != nil && !policyEnum(*pred.Trust, trustLevels)) ||
			(pred.Approval != nil && !policyEnum(*pred.Approval, map[string]struct{}{"none": {}, "user": {}, "authority": {}})) {
			return fmt.Errorf("invalid predicate for %s", r.ID)
		}
		for _, op := range pred.Operations {
			switch op {
			case "read", "write", "delete", "move", "execute":
			default:
				return fmt.Errorf("invalid path operation for rule %s", r.ID)
			}
		}
	}
	for _, e := range p.Capability.Effects {
		if !policyEnum(e, effectClasses) {
			return fmt.Errorf("unknown capability effect %q", e)
		}
	}
	if p.Capability.MaxTTL == 0 || p.Capability.MaxUses == 0 || p.Leases.MaxTTL == 0 || p.Leases.MaxUses == 0 {
		return fmt.Errorf("policy pack: lease ceilings must be positive")
	}
	if !policyEnum(p.Capability.Trust, trustLevels) || !policyEnum(p.TrustMinima.Mutation, trustLevels) || !policyEnum(p.TrustMinima.ReadOnly, trustLevels) || !policyEnum(p.TrustMinima.ClaimRelease, trustLevels) || !policyEnum(p.TrustMinima.LegacyImport, trustLevels) {
		return fmt.Errorf("policy pack: invalid trust level")
	}
	if !policyEnum(p.HostEnforcement.Mutation, enforcementLevels) || !policyEnum(p.HostEnforcement.ReadOnly, enforcementLevels) {
		return fmt.Errorf("policy pack: invalid enforcement level")
	}
	if p.Capability.MaxTTL > p.Leases.MaxTTL || p.Capability.MaxUses > p.Leases.MaxUses || p.Capability.Delegable && !p.Leases.Delegable {
		return fmt.Errorf("policy pack: capability ceiling exceeds lease policy")
	}
	return nil
}

var effectClasses = map[string]struct{}{"FILE_WRITE": {}, "FILE_DELETE": {}, "FILE_MOVE": {}, "COMMAND_EXEC": {}, "NETWORK_EGRESS": {}, "PROCESS_SPAWN": {}, "CREDENTIAL_ACCESS": {}, "DEPENDENCY_INSTALL": {}, "VCS_COMMIT": {}, "VCS_PUSH": {}, "PUBLISH": {}, "EXTERNAL_SIDE_EFFECT": {}}
var trustLevels = map[string]struct{}{"unauthenticated": {}, "host-connection-trust": {}, "capability-signature": {}}
var enforcementLevels = map[string]struct{}{"unsupported": {}, "read_only": {}, "observed": {}, "strong": {}}

func policyEnum(value string, allowed map[string]struct{}) bool { _, ok := allowed[value]; return ok }

type policyPack struct {
	SchemaVersion       uint32              `json:"schema_version"`
	Kind                string              `json:"kind"`
	PolicyID            string              `json:"policy_id"`
	Version             uint32              `json:"version"`
	Contracts           []contractVersion   `json:"contract_versions"`
	UnclassifiedEffect  string              `json:"unclassified_effect"`
	Rules               []policyRule        `json:"effect_rules"`
	Capability          capability          `json:"capability"`
	Leases              leasePolicy         `json:"leases"`
	TrustMinima         trustMinima         `json:"trust_minima"`
	HostEnforcement     hostEnforcement     `json:"host_enforcement"`
	ReceiptRequirements receiptRequirements `json:"receipt_requirements"`
}
type contractVersion struct {
	Name  string `json:"name"`
	Major uint32 `json:"major"`
	Minor uint32 `json:"minor"`
}
type policyRule struct {
	SchemaVersion uint32          `json:"schema_version"`
	ID            string          `json:"id"`
	EffectClass   string          `json:"effect_class"`
	Rule          string          `json:"rule"`
	Predicate     policyPredicate `json:"predicate"`
	TrustMinimum  string          `json:"trust_minimum"`
	Approval      bool            `json:"approval_required"`
	Enforcement   string          `json:"required_enforcement"`
	Receipt       bool            `json:"receipt_required"`
	Exception     bool            `json:"exception_capable"`
	Note          *string         `json:"note"`
}
type policyPredicate struct {
	Effect       *string          `json:"effect_class"`
	Operations   []string         `json:"operations,omitempty"`
	Repositories []string         `json:"repositories,omitempty"`
	Worktrees    []string         `json:"worktrees,omitempty"`
	Prefixes     []string         `json:"path_prefixes,omitempty"`
	Tags         []string         `json:"required_tags,omitempty"`
	Contract     *contractVersion `json:"contract"`
	Trust        *string          `json:"trust"`
	Approval     *string          `json:"approval"`
}
type capability struct {
	Effects    []string `json:"effects"`
	Operations []string `json:"operations"`
	Targets    []string `json:"targets"`
	MaxTTL     uint64   `json:"max_ttl_seconds"`
	MaxUses    uint32   `json:"max_uses"`
	Delegable  bool     `json:"delegable"`
	Trust      string   `json:"trust"`
}
type leasePolicy struct {
	MaxTTL    uint64 `json:"max_ttl_seconds"`
	MaxUses   uint32 `json:"max_uses"`
	Delegable bool   `json:"delegable"`
}
type trustMinima struct {
	Mutation     string `json:"mutation"`
	ReadOnly     string `json:"read_only"`
	ClaimRelease string `json:"claim_release"`
	LegacyImport string `json:"legacy_import"`
}
type hostEnforcement struct {
	Mutation string `json:"required_for_mutation"`
	ReadOnly string `json:"required_for_read_only"`
}
type receiptRequirements struct {
	EffectReceipt    bool `json:"effect_receipt"`
	BindPolicyDigest bool `json:"bind_policy_digest"`
	BindCapabilityID bool `json:"bind_capability_id"`
}
