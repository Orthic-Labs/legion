package host

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDecodeProjectionLedgerAndCompareFiles(t *testing.T) {
	content := []byte("owned")
	ledger := ProjectionLedger{
		SchemaVersion: ProjectionLedgerSchemaVersion,
		Owner:         ProjectionLedgerOwner, ClientID: "codex", Projection: "full",
		Origin: "installed", Generation: "7", TargetRoot: "C:/target",
		Files: map[string]string{"skills/a.md": DigestBytes(content)},
	}
	raw, err := json.Marshal(ledger)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeProjectionLedger(raw)
	if err != nil {
		t.Fatal(err)
	}
	got := decoded.CompareFiles(map[string][]byte{
		"skills/a.md": content, "foreign.txt": []byte("foreign"),
	})
	if len(got.Owned) != 1 || len(got.Unowned) != 1 || len(got.Drift) != 0 || len(got.Missing) != 0 {
		t.Fatalf("unexpected comparison: %+v", got)
	}
}

func TestDecodeProjectionLedgerFailsClosed(t *testing.T) {
	for _, raw := range []string{
		`{"schemaVersion":1,"owner":"legion-client-projection-v1","clientId":"c","projection":"p","generation":"g","targetRoot":"t","files":{},"extra":true}`,
		`{"schemaVersion":1,"owner":"legion-client-projection-v1","clientId":"c","projection":"p","generation":"g","targetRoot":"t","files":{"../escape":"sha256:0000000000000000000000000000000000000000000000000000000000000000"}}`,
	} {
		if _, err := DecodeProjectionLedger([]byte(raw)); err == nil {
			t.Fatalf("accepted invalid ledger: %s", raw)
		}
	}
}

func TestProjectionLedgerRejectsAmbiguousAuthority(t *testing.T) {
	raw := `{"schemaVersion":1,"owner":"legion-client-projection-v1","clientId":"pi","projection":"skills-only","generation":"g","targetRoot":"/skills","createdRoot":false,"files":{}}`
	ledger, err := DecodeProjectionLedger([]byte(raw))
	if err != nil || ledger.Origin != "installed" {
		t.Fatal(ledger, err)
	}
	for _, bad := range []string{strings.Replace(raw, `"createdRoot":`, `"origin":"","createdRoot":`, 1), strings.Replace(raw, `"owner":`, `"owner":"other","owner":`, 1), strings.Replace(raw, "clientId", "ClientId", 1), strings.Replace(raw, "false", "null", 1), strings.Replace(raw, `"createdRoot":false,`, "", 1), strings.Replace(raw, `"files":{}`, `"files":{"a":"1","a":"2"}`, 1)} {
		if _, err := DecodeProjectionLedger([]byte(bad)); err == nil {
			t.Fatal("accepted ambiguous ledger")
		}
	}
}
