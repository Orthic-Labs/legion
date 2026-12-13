package audit

import "testing"

func unionPart(number, total uint64, finding string) lensPart {
	part := map[string]any{"number": number, "total": total}
	return lensPart{
		number: number, total: total, packet: map[string]any{"part": part},
		result: map[string]any{
			"provider": "reasoning", "status": "complete", "complete": true,
			"coverage":      map[string]any{"expected": float64(2), "examined": float64(1), "gaps": []any{}},
			"coverage_gaps": []any{}, "findings": []any{map[string]any{"id": finding}},
			"details": map[string]any{"packetCoverage": map[string]any{"part": part, "examinedPaths": []any{finding}}},
		},
	}
}

func TestMergeLensPartsLeavesMissingPending(t *testing.T) {
	merged, err := mergeLensParts("reasoning", []lensPart{unionPart(1, 3, "one")})
	if err != nil {
		t.Fatal(err)
	}
	if merged["complete"] != false {
		t.Fatalf("missing part incorrectly complete: %#v", merged)
	}
	if got := merged["coverage_gaps"].([]any); len(got) != 1 || got[0] != "reasoning-parts-pending:reasoning:1/3" {
		t.Fatalf("unexpected pending gap: %#v", got)
	}
}

func TestMergeLensPartsRejectsDuplicateOrConflictingParts(t *testing.T) {
	if _, err := mergeLensParts("reasoning", []lensPart{unionPart(1, 2, "one"), unionPart(1, 2, "other")}); err == nil {
		t.Fatal("duplicate part accepted")
	}
	part := unionPart(2, 2, "two")
	part.result["details"].(map[string]any)["packetCoverage"].(map[string]any)["part"] = map[string]any{"number": uint64(2), "total": uint64(3)}
	if _, err := mergeLensParts("reasoning", []lensPart{unionPart(1, 2, "one"), part}); err == nil {
		t.Fatal("conflicting part identity accepted")
	}
}

func TestMergeLensPartsRejectsDuplicateFinding(t *testing.T) {
	if _, err := mergeLensParts("reasoning", []lensPart{unionPart(1, 2, "same"), unionPart(2, 2, "same")}); err == nil {
		t.Fatal("duplicate finding accepted")
	}
}

func TestMergeLensPartsUnionsChunkCoverageAndPreservesGaps(t *testing.T) {
	one, two := unionPart(1, 2, "one"), unionPart(2, 2, "two")
	one.result["details"].(map[string]any)["packetCoverage"].(map[string]any)["examinedPaths"] = []any{}
	one.result["coverage"].(map[string]any)["denominator_digest"] = "sha256:run"
	two.result["coverage"].(map[string]any)["denominator_digest"] = "sha256:run"
	one.result["details"].(map[string]any)["lensIds"] = []any{"scope"}
	two.result["details"].(map[string]any)["lensIds"] = []any{"scope"}
	one.result["details"].(map[string]any)["packetCoverage"].(map[string]any)["chunkedPaths"] = []any{map[string]any{"path": "big.go", "chunk": float64(1), "chunks": float64(2)}}
	two.result["details"].(map[string]any)["packetCoverage"].(map[string]any)["chunkedPaths"] = []any{map[string]any{"path": "big.go", "chunk": float64(2), "chunks": float64(2)}}
	merged, err := mergeLensParts("reasoning", []lensPart{one, two})
	if err != nil {
		t.Fatal(err)
	}
	pc := merged["details"].(map[string]any)["packetCoverage"].(map[string]any)
	if pc["examined"] != uint64(2) || merged["complete"] != true {
		t.Fatalf("chunk union not complete: %#v", merged)
	}
}

func TestMergeLensPartsRejectsCoverageAndLensIdentityDrift(t *testing.T) {
	one, two := unionPart(1, 2, "one"), unionPart(2, 2, "two")
	one.result["coverage"].(map[string]any)["denominator_digest"] = "sha256:one"
	two.result["coverage"].(map[string]any)["denominator_digest"] = "sha256:two"
	if _, err := mergeLensParts("reasoning", []lensPart{one, two}); err == nil {
		t.Fatal("denominator drift accepted")
	}
	one, two = unionPart(1, 2, "one"), unionPart(2, 2, "two")
	one.result["details"].(map[string]any)["lensIds"] = []any{"scope-a"}
	two.result["details"].(map[string]any)["lensIds"] = []any{"scope-b"}
	if _, err := mergeLensParts("reasoning", []lensPart{one, two}); err == nil {
		t.Fatal("lens identity drift accepted")
	}
}

func TestMergeLensPartsCannotInventSampleOrDropForeignGap(t *testing.T) {
	part := unionPart(1, 1, "one")
	pc := part.result["details"].(map[string]any)["packetCoverage"].(map[string]any)
	pc["coverageMode"] = "risk-sampled"
	pc["reviewExpected"] = 2
	pc["declaredUnsampled"] = 0
	part.result["coverage_gaps"] = []any{"reasoning-part-scope:other:part 1/1"}
	got, err := mergeLensParts("reasoning", []lensPart{part})
	if err != nil || got["complete"] != false || got["coverage"].(map[string]any)["examined"] != uint64(1) || !contains(stringSlice(got["coverage_gaps"]), "reasoning-part-scope:other:part 1/1") {
		t.Fatalf("sample gap lost: %v %v", got, err)
	}
}
