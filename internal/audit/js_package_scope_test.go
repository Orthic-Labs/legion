package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func jsPackageScopeDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestAggregateJSPackageFactsFromInventoryFixture(t *testing.T) {
	manifest := []byte(`{"dependencies":{"react":"^18"}}`)
	lock := []byte(`{"packages":{"node_modules/react":{"version":"18.3.1"}}}`)
	manifestDigest, lockDigest := jsPackageScopeDigest(manifest), jsPackageScopeDigest(lock)
	es := jsSelSorted(
		inventoryEntryDoc{Path: "app/package.json", Digest: &manifestDigest},
		inventoryEntryDoc{Path: "app/a.tsx", Digest: ptrString(jsSelSeal)},
		inventoryEntryDoc{Path: "package.json", Digest: ptrString(jsSelSeal)},
		inventoryEntryDoc{Path: "package-lock.json", Digest: &lockDigest},
	)
	raw, inventoryDigest := jsSelInventory(t, es)
	_, facts, err := AggregateJSPackageFactsFromInventory(raw, inventoryDigest, map[string][]byte{
		"app/package.json": manifest, "package-lock.json": lock,
		"extraneous/package.json": manifest,
	})
	if err != nil || len(facts) != 2 {
		t.Fatalf("facts=%+v err=%v", facts, err)
	}
	var app JSPackageFacts
	for _, fact := range facts {
		if fact.Dir == "app" {
			app = fact
		}
	}
	if len(app.Frameworks) != 1 || !app.Frameworks[0].VersionProven || app.Frameworks[0].LockedVersion != "18.3.1" {
		t.Fatalf("app facts=%+v", app)
	}
}

func TestAggregateJSPackageFactsFromInventoryRejectsTamperedMetadata(t *testing.T) {
	manifest := []byte(`{"dependencies":{"react":"^18"}}`)
	digest := jsPackageScopeDigest(manifest)
	es := jsSelSorted(
		inventoryEntryDoc{Path: "app/package.json", Digest: &digest},
		inventoryEntryDoc{Path: "app/a.tsx", Digest: ptrString(jsSelSeal)},
	)
	raw, inventoryDigest := jsSelInventory(t, es)
	_, facts, err := AggregateJSPackageFactsFromInventory(raw, inventoryDigest, map[string][]byte{
		"app/package.json": []byte(`{"dependencies":{"react":"^19"}}`),
	})
	if err != nil || len(facts) != 1 || len(facts[0].Frameworks) != 0 {
		t.Fatalf("tampered metadata promoted: facts=%+v err=%v", facts, err)
	}
	if !strings.Contains(strings.Join(facts[0].Gaps, "\n"), "manifest-unreadable") {
		t.Fatalf("tampered metadata gap missing: %+v", facts[0])
	}
}

func ptrString(s string) *string { return &s }

func TestJSInventoryKeepsGapsAndUnreadableNearestLock(t *testing.T) {
	manifest := []byte(`{"dependencies":{"react":"18"}}`)
	lock := []byte("react@18.3.0:")
	raw, digest := jsSelInventory(t, jsSelSorted(
		inventoryEntryDoc{Path: "app/package.json", Digest: ptrString(jsPackageScopeDigest(manifest))},
		inventoryEntryDoc{Path: "app/pnpm-lock.yaml"},
		inventoryEntryDoc{Path: "pnpm-lock.yaml", Digest: ptrString(jsPackageScopeDigest(lock))},
		inventoryEntryDoc{Path: "unowned.ts", Digest: ptrString(jsSelSeal)},
		inventoryEntryDoc{Path: "dist/a.ts", Digest: ptrString(jsSelSeal)},
	))
	sel, facts, err := AggregateJSPackageFactsFromInventory(raw, digest, map[string][]byte{"app/package.json": manifest, "pnpm-lock.yaml": lock})
	if err != nil || sel.InventoryDigest != digest || !sel.DigestVerified || len(sel.Unowned) != 1 || len(sel.Excluded) != 1 || len(sel.Gaps) == 0 || len(facts) != 1 || len(facts[0].Frameworks) != 1 {
		t.Fatalf("lost selection: %+v %+v %v", sel, facts, err)
	}
	f := facts[0].Frameworks[0]
	if f.Lockfile != "app/pnpm-lock.yaml" || f.VersionProven || len(f.Gaps) == 0 {
		t.Fatalf("promoted unknown lock: %+v", f)
	}
}
