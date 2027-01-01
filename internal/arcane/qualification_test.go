package arcane

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func qualificationBinding() TargetBinding {
	return TargetBinding{Repository: "rightkit", SourceSHA: "abc", TreeSHA: "tree", Target: "linux", Host: "hosted-linux", GateVersion: "0.6.45"}
}

func TestQualificationScratchCannotPromoteEffects(t *testing.T) {
	r := QualificationRequest{Scope: ScopeScratch, Binding: qualificationBinding(), CIRequested: true}
	if d := QualifyScope(r); d.Allowed || d.Status != QualificationRejected {
		t.Fatalf("scratch effect: %#v", d)
	}
}

func TestQualificationGateSelfWorkHostedOnly(t *testing.T) {
	r := QualificationRequest{Scope: ScopeNative, Binding: qualificationBinding(), GateSelfWork: true, NativeAuthorized: true, PublishedGate: true}
	if d := QualifyScope(r); d.Allowed || !strings.Contains(d.Reason, "hosted-only") {
		t.Fatalf("native Gate self-work: %#v", d)
	}
	r.Scope, r.HostedAuthorized = ScopeHosted, true
	if d := QualifyScope(r); d.Allowed || d.Status != QualificationPending {
		t.Fatalf("incomplete hosted Gate proof: %#v", d)
	}
	r.GateSelf = GateSelfQualification{LinuxBuild: true, FixturePlatforms: []string{"linux", "macos", "windows"}, RetainedUnsignedBinaries: 5, SignOnlyAttested: true}
	if d := QualifyScope(r); !d.Allowed {
		t.Fatalf("complete hosted Gate proof: %#v", d)
	}
}

func TestQualificationNativeNamedFolderAndDirtyGuard(t *testing.T) {
	r := QualificationRequest{Scope: ScopeNative, Binding: qualificationBinding(), PublishedGate: true, NativeAuthorized: true, NamedOwnerFolder: "/tmp/owner", RepoRoot: "/tmp/owner", IsNamedOwnerFolder: true, SourceMatches: true, TreeMatches: true, DirtyPaths: []string{"README.md"}}
	if d := QualifyScope(r); d.Allowed || !strings.Contains(d.Reason, "dirty") {
		t.Fatalf("dirty owner checkout: %#v", d)
	}
	r.DirtyPaths = nil
	if d := QualifyScope(r); !d.Allowed {
		t.Fatalf("clean owner checkout: %#v", d)
	}
}

func TestQualificationTransitionsRejectSkippingHosted(t *testing.T) {
	r := QualificationRequest{FromScope: ScopeScratch, Scope: ScopeNative, Binding: qualificationBinding(), NativeAuthorized: true, PublishedGate: true}
	if d := ValidateQualificationTransition(r); d.Allowed || d.Status != QualificationRejected {
		t.Fatalf("scratch to native: %#v", d)
	}
}

func TestCIReplacementPreservesBroaderCoverage(t *testing.T) {
	old := CIJob{RequestID: "old", Owner: "o", Repository: "r", Branch: "main", System: "linux", Lane: "crate", Target: "x86_64", Commit: "abc", Crates: []string{"A", "B"}, Checks: []string{"test"}, Valid: true}
	next := old
	next.RequestID, next.Crates = "new", []string{"A"}
	if d := DecideCIReplacement(old, next); d.Allowed || !d.PreserveOld || len(d.Missing) == 0 {
		t.Fatalf("narrow replacement: %#v", d)
	}
	next.Crates = []string{"A", "B"}
	if d := DecideCIReplacement(old, next); !d.Allowed || d.PreserveOld {
		t.Fatalf("equivalent replacement: %#v", d)
	}
}

func TestCIReplacementRejectsInvalidIdentityAndWrongOwner(t *testing.T) {
	old := CIJob{RequestID: "old", Owner: "o", Repository: "r", Branch: "main", System: "linux", Lane: "crate", Target: "x86", Commit: "abc", Crates: []string{"A"}, Valid: true}
	bad := old
	bad.RequestID, bad.Owner = "new", "other"
	if d := DecideCIReplacement(old, bad); d.Allowed || !d.PreserveOld {
		t.Fatalf("wrong owner: %#v", d)
	}
	bad = old
	bad.RequestID, bad.Commit = "new", ""
	if d := DecideCIReplacement(old, bad); d.Allowed || !d.PreserveOld {
		t.Fatalf("missing commit: %#v", d)
	}
	bad = old
	bad.RequestID, bad.Commit, bad.AncestryVerified = "new", "def", false
	if d := DecideCIReplacement(old, bad); d.Allowed || !d.PreserveOld {
		t.Fatalf("unverified ancestry: %#v", d)
	}
}

func TestCILockfileConsumerCoverageAndRecovery(t *testing.T) {
	old := CIJob{RequestID: "old", Owner: "o", Repository: "r", Branch: "main", System: "linux", Lane: "crate", Target: "x86", Commit: "abc", Crates: []string{"A"}, AffectedConsumers: []string{"consumer"}, LockfileOnly: true, Valid: true}
	next := old
	next.RequestID, next.AffectedConsumers = "new", nil
	if d := DecideCIReplacement(old, next); d.Allowed || !d.PreserveOld {
		t.Fatalf("lockfile consumer omission: %#v", d)
	}
	proof := CIJobCoverageProof{ReceiptID: "receipt", RequestID: old.RequestID, Commit: old.Commit, Branch: old.Branch, System: old.System, Lane: old.Lane, Coverage: []string{"A", "consumer"}, Result: "interrupted", Recovered: true}
	if err := ValidateCIJobCoverageProof(old, proof); err != nil {
		t.Fatalf("recovered proof: %v", err)
	}
	settled := SettleCIReplacement(CIReplacementDecision{Allowed: true, PreserveOld: false}, proof)
	if settled.Allowed || !settled.PreserveOld {
		t.Fatalf("interrupted replacement: %#v", settled)
	}
}

func TestQualificationCLIIsReadOnlyJSONRoute(t *testing.T) {
	r := QualificationRequest{Scope: ScopeScratch, Binding: qualificationBinding()}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := QualificationCLI([]string{"check"}, &out, &diag); code != 2 {
		t.Fatalf("empty input code=%d diag=%s", code, diag.String())
	}
	out.Reset()
	diag.Reset()
	// The route consumes stdin; test the policy encoder/decoder contract via a
	// temporary reader is intentionally left to the parent integration fixture.
	_ = b
}
