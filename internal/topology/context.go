package topology

var capabilityIDs = []string{
	"repository", "build", "browser", "desktop", "vm", "simulator-emulator",
	"physical-device", "service-deployment", "cloud-dns-store-provider", "operations",
	"reviewer", "human", "signing", "mutation", "external-evidence",
}

func mergeReleaseContract() M {
	v := M{
		"schemaVersion":             1,
		"kind":                      "legion-release-contract",
		"observed":                  M{},
		"declared":                  M{},
		"policy":                    M{},
		"externalEvidence":          M{},
		"conflicts":                 []any{},
		"missing":                   []any{},
		"claimLevel":                "source",
		"requestedClaimLevel":       "source",
		"targetIds":                 []any{},
		"supportedPlatforms":        []any{},
		"supportedVersions":         []any{},
		"architectures":             []any{},
		"browsers":                  []any{},
		"devices":                   []any{},
		"installationModes":         []any{},
		"environments":              []any{},
		"roles":                     []any{},
		"tenants":                   []any{},
		"plansAndEntitlements":      []any{},
		"criticalJourneyIds":        []any{},
		"dataClasses":               []any{},
		"crownJewelAssets":          []any{},
		"budgets":                   M{},
		"unsupportedScenarios":      []any{},
		"acceptedRiskAuthority":     nil,
		"releaseCandidates":         []any{},
		"observedDeclaredConflicts": []any{},
		"missingDeclarations":       []any{},
		"binding":                   nil,
	}
	v["digest"] = digest(v)
	return v
}

func buildProductContext(projection, contract M) M {
	bindings, _ := projection["actorBindings"]
	if bindings == nil {
		bindings = []any{}
	}
	assets, _ := projection["assets"]
	if assets == nil {
		assets = []any{}
	}
	risks, _ := projection["riskCandidates"]
	if risks == nil {
		risks = []any{}
	}
	return M{
		"roles":          []any{},
		"tenants":        []any{},
		"actors":         []any{},
		"accounts":       []any{},
		"permissions":    []any{},
		"bindings":       bindings,
		"gaps":           []any{},
		"plans":          []any{},
		"entitlements":   []any{},
		"dataClasses":    []any{},
		"assets":         assets,
		"riskCandidates": risks,
		"riskAuthority":  nested(contract, "declared", "riskAuthority"),
	}
}

func buildJourneys(portfolio M) M {
	targetIDs := ids(portfolio["targets"])
	v := M{
		"schemaVersion": 1,
		"kind":          "legion-journey-inventory",
		"journeys":      []any{},
		"gaps":          []any{M{"kind": "journey-denominator-missing", "targetIds": targetIDs}},
		"complete":      false,
		"binding":       nil,
	}
	v["digest"] = digest(v)
	return v
}

func compileBaseline() M {
	v := M{
		"schemaVersion": 1,
		"kind":          "legion-control-baseline",
		"controls":      []any{},
		"traces":        []any{},
		"binding":       nil,
		"denominator":   []any{},
		"unimplemented": []any{},
	}
	v["digest"] = digest(v)
	return v
}

func evidenceCapabilities() []any {
	out := make([]any, 0, len(capabilityIDs))
	for _, id := range capabilityIDs {
		out = append(out, M{"id": id, "available": false, "owner": "host", "receipt": nil, "reason": "host-capability-unavailable"})
	}
	return out
}

func compileScenarios() M {
	v := M{
		"schemaVersion": 1,
		"kind":          "legion-scenario-matrix",
		"axes":          M{},
		"scenarios":     []any{},
		"omitted": []any{M{
			"id":             "scenario-matrix:dimensions",
			"mandatory":      true,
			"reason":         "scenario-dimensions-missing",
			"coverageEffect": "unproven"},
		},
		"binding":  nil,
		"complete": false,
	}
	v["digest"] = digest(v)
	return v
}

func nested(m M, path ...string) any {
	var v any = m
	for _, p := range path {
		x, ok := v.(M)
		if !ok {
			return nil
		}
		v = x[p]
	}
	return v
}
