package productstatus

import (
	"encoding/json"
	"strings"
	"testing"
)

const validPolicy = `{"schema_version":1,"kind":"arcane-policy-pack","policy_id":"p","version":1,"contract_versions":[{"name":"m1","major":1,"minor":0}],"unclassified_effect":"deny","effect_rules":[{"schema_version":1,"id":"r","effect_class":"FILE_WRITE","rule":"allow","predicate":{"effect_class":"FILE_WRITE"},"approval_required":false,"trust_minimum":"capability-signature","required_enforcement":"strong","receipt_required":true,"exception_capable":false,"note":null}],"capability":{"effects":[],"operations":[],"targets":[],"max_ttl_seconds":60,"max_uses":1,"delegable":false,"trust":"unauthenticated"},"leases":{"max_ttl_seconds":60,"max_uses":1,"delegable":false},"trust_minima":{"mutation":"capability-signature","read_only":"unauthenticated","claim_release":"capability-signature","legacy_import":"capability-signature"},"host_enforcement":{"required_for_mutation":"strong","required_for_read_only":"read_only"},"receipt_requirements":{"effect_receipt":true,"bind_policy_digest":true,"bind_capability_id":true}}`

func TestValidatePolicyAcceptsRustPackShape(t *testing.T) {
	if err := validatePolicy(json.RawMessage(validPolicy)); err != nil {
		t.Fatalf("valid policy rejected: %v", err)
	}
}

func TestValidatePolicyRejectsRustPackFailures(t *testing.T) {
	cases := map[string]string{
		"unknown field":          `"extra":true,`,
		"duplicate rule":         `"effect_rules":[{"schema_version":1,"id":"r","effect_class":"FILE_WRITE","rule":"allow","predicate":{"effect_class":"FILE_WRITE"},"approval_required":false,"trust_minimum":"capability-signature","required_enforcement":"strong","receipt_required":true,"exception_capable":false,"note":null},{"schema_version":1,"id":"r","effect_class":"FILE_WRITE","rule":"allow","predicate":{"effect_class":"FILE_WRITE"},"approval_required":false,"trust_minimum":"capability-signature","required_enforcement":"strong","receipt_required":true,"exception_capable":false,"note":null}],`,
		"ceiling exceeds lease":  `"capability":{"effects":[],"operations":[],"targets":[],"max_ttl_seconds":61,"max_uses":1,"delegable":false,"trust":"unauthenticated"},`,
		"missing required field": `"kind":"arcane-policy-pack","`,
	}
	for name, replacement := range cases {
		t.Run(name, func(t *testing.T) {
			var raw string
			switch name {
			case "unknown field":
				raw = strings.Replace(validPolicy, `"schema_version":1,`, replacement+`"schema_version":1,`, 1)
			case "duplicate rule":
				raw = strings.Replace(validPolicy, `"effect_rules":[{"schema_version":1,"id":"r","effect_class":"FILE_WRITE","rule":"allow","predicate":{"effect_class":"FILE_WRITE"},"approval_required":false,"trust_minimum":"capability-signature","required_enforcement":"strong","receipt_required":true,"exception_capable":false,"note":null}],`, replacement, 1)
			case "ceiling exceeds lease":
				raw = strings.Replace(validPolicy, `"capability":{"effects":[],"operations":[],"targets":[],"max_ttl_seconds":60,"max_uses":1,"delegable":false,"trust":"unauthenticated"},`, replacement, 1)
			default:
				raw = strings.Replace(validPolicy, `"kind":"arcane-policy-pack",`, ``, 1)
			}
			if err := validatePolicy(json.RawMessage(raw)); err == nil {
				t.Fatal("accepted invalid policy")
			}
		})
	}
}
