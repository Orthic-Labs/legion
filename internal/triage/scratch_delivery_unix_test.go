//go:build !windows

package triage

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func scratchFixtureScript(t *testing.T, child string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	worker := filepath.Join(dir, "worker")
	workerBody := "#!/bin/sh\nset -eu\np=$(mktemp)\ncat > \"$p\"\nif grep -q 'Ticket P:' \"$p\"; then echo parent > a; else echo " + child + " > b; fi\nrm -f \"$p\"\necho '{\"type\":\"result\",\"result\":\"fixture\"}'\n"
	if err := os.WriteFile(worker, []byte(workerBody), 0o755); err != nil {
		t.Fatal(err)
	}
	combined := filepath.Join(dir, "combined")
	combinedBody := "#!/bin/sh\nset -eu\nif grep -q '\"prior\": null' \"$LEGION_TRIAGE_COMBINED_REQUEST_FILE\"; then exit 0; fi\ngrep -q '\"orderId\": \"P\"' \"$LEGION_TRIAGE_COMBINED_REQUEST_FILE\"\ngrep -q good b\n"
	if err := os.WriteFile(combined, []byte(combinedBody), 0o755); err != nil {
		t.Fatal(err)
	}
	return worker, combined
}

func scratchDeliveryFixture(t *testing.T, child string) (ReconcileReport, *Store, string) {
	t.Helper()
	repo, runDir := deliveryRepo(t), t.TempDir()
	base, err := git(context.Background(), repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := git(context.Background(), repo, "rev-parse", base+"^{tree}")
	if err != nil {
		t.Fatal(err)
	}
	worker, combined := scratchFixtureScript(t, child)
	issues := []IssueSummary{
		{Repo: "example/scratch", Number: 1, Title: "P", Body: `{"id":"P","number":1,"title":"parent","brief":"parent","files":["a"],"check":"test -f a"}`},
		{Repo: "example/scratch", Number: 2, Title: "C", Body: `{"id":"C","number":2,"title":"child","brief":"child","files":["b"],"check":"test -f b"}`},
	}
	state := FileFakeState{Repo: "example/scratch", Issues: issues, States: map[int]string{1: "OPEN", 2: "OPEN"}}
	providerPath := filepath.Join(t.TempDir(), "provider.json")
	if err := WriteFileFakeState(providerPath, state); err != nil {
		t.Fatal(err)
	}
	depsPath := filepath.Join(t.TempDir(), "deps.json")
	if err := os.WriteFile(depsPath, []byte(`{"2":[1]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := RunScratchDelivery(context.Background(), ScratchDeliverySpec{
		ScratchOnly: true, RunID: "scratch-run", PlanRevision: 1, OrderRevision: 1,
		Repo: "example/scratch", RepoDir: repo, Base: base, ExpectedTree: tree, RunDir: runDir,
		Provider: &FileFakeProvider{Path: providerPath}, DependencySpec: depsPath, ClaudeBin: worker,
		Model: "fixture", Budget: "0", CombinedCheck: combined, BatchSize: 1, Concurrency: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(runDir)
	if err != nil {
		t.Fatal(err)
	}
	return rep, store, runDir
}

func TestRunScratchDeliveryIntegratesParentThenReleasesChildOnExactTip(t *testing.T) {
	rep, store, runDir := scratchDeliveryFixture(t, "good")
	defer store.Close()
	if !rep.Complete || rep.AcceptedCount != 2 || rep.BlockedCount != 0 {
		t.Fatalf("scratch run did not complete both integrated orders: %+v", rep)
	}
	items, err := store.ListItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Disposition != DispImplemented || item.EvidenceURL == "" {
			t.Fatalf("order was not independently integrated: %+v", item)
		}
	}
	files, err := loadScratchIntegrationReceipts(runDir)
	if err != nil || len(files) != 2 {
		t.Fatalf("want two durable integration receipts: %v %v", files, err)
	}
}

func TestRunScratchDeliveryRejectsPlantedRegressionAtCombinedJudge(t *testing.T) {
	rep, store, runDir := scratchDeliveryFixture(t, "bad")
	proofs, err := loadScratchIntegrationReceipts(runDir)
	if err != nil || len(proofs) != 2 {
		t.Fatalf("missing combined receipts: %+v %v", proofs, err)
	}
	for _, proof := range proofs {
		if proof.OrderID == "C" && (proof.JudgeState != JudgeFail || len(proof.Prior) != 1) {
			t.Fatalf("wrong failure: %+v", proof)
		}
	}
	defer store.Close()
	if rep.Complete {
		t.Fatalf("planted regression was accepted: %+v", rep)
	}
	items, err := store.ListItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.IssueNumber == 2 && item.Disposition == DispImplemented {
			t.Fatalf("regressed child was released: %+v", item)
		}
	}
}
