package legioncli

import "testing"

func TestHarvestDebtSuppressionsRecognizesRustTokens(t *testing.T) {
	got := harvestDebtSuppressions(`src\x.go`, "// eslint-disable no-any\n// noqa\nlet x = 1")
	if len(got) != 2 || got[0].Token != "eslint-disable" || got[1].Token != "noqa" {
		t.Fatalf("unexpected suppressions: %#v", got)
	}
	if got[0].Path != "src/x.go" || got[0].Line != 1 || got[0].Accepted {
		t.Fatalf("unexpected basic record: %#v", got[0])
	}
}

func TestHarvestDebtSuppressionsAcceptedMetadataRequiresAllFields(t *testing.T) {
	content := "// noqa audit-accept: owner=team reason=legacy expires=2030-02-03\n// nosec audit-accept: owner=team reason=legacy\n// NOSONAR audit-accept: owner=\"team alpha\" reason=\"kept\" expires=2030-02-03"
	got := harvestDebtSuppressions("x.py", content)
	if len(got) != 3 || !got[0].Accepted || got[1].Accepted || !got[2].Accepted {
		t.Fatalf("acceptance mismatch: %#v", got)
	}
	if got[2].Owner == nil || *got[2].Owner != "team alpha" || got[2].Reason == nil || *got[2].Reason != "kept" {
		t.Fatalf("quoted metadata lost: %#v", got[2])
	}
}

func TestHarvestDebtSuppressionsRejectsInvalidExpiry(t *testing.T) {
	got := harvestDebtSuppressions("x.rs", "#[allow(dead_code)] audit-accept: owner=team reason=ok expires=2030-99-99")
	if len(got) != 1 || got[0].Accepted || got[0].Expiry != nil {
		t.Fatalf("invalid expiry accepted: %#v", got)
	}
}

func TestDebtIdentityMatchesNulTerminatedRustParts(t *testing.T) {
	record, ok := debtMarker("x.go", "// TODO(dev): fix this", 4)
	if !ok || record.ID != "debt:14f53042126e511c" || record.Owner == nil || *record.Owner != "dev" || record.Reason == nil || *record.Reason != "fix this" {
		t.Fatalf("%+v", record)
	}
	rows := harvestDebtSuppressions("x.py", "# noqa")
	if len(rows) != 1 || rows[0].ID != "debt:674ddc93f465e992" {
		t.Fatalf("%+v", rows)
	}
}
