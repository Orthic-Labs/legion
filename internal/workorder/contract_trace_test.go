package workorder

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestContractGoDiscovery(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"Test", true}, {"TestExact", true}, {"TestÉchange", true}, {"Test_1", true},
		{"Testéchange", false}, {"Testlower", false}, {"NotATest", false},
	} {
		raw := []byte("package contract\nimport \"testing\"\nfunc " + tc.name + "(t *testing.T) {}\n")
		if got := declaresContractTest(raw, tc.name); got != tc.want {
			t.Errorf("%s discoverable = %t, want %t", tc.name, got, tc.want)
		}
	}
}

func TestContractTracePinnedBehavior(t *testing.T) {
	source := []byte("package contract\nimport \"testing\"\nfunc TestExact(t *testing.T) {}\n")
	approval := ContractApproval{Schema: "legion.contract.approved.v1", Target: "app", Requirements: []ContractRequirement{
		{ID: "R1", Source: "PRODUCT.md#R1", State: "current", Layer: "software", Cases: []ContractCase{{ID: "C1", Kind: "positive", Expected: "return exact result"}}},
		{ID: "R2", Source: "PRODUCT.md#R2", State: "pending", Layer: "software", Cases: []ContractCase{{ID: "C2", Kind: "negative", Expected: "refuse"}}},
		{ID: "R3", Source: "PRODUCT.md#R3", State: "current", Layer: "qa", Cases: []ContractCase{{ID: "C3", Kind: "positive", Expected: "open view"}}},
	}}
	plan := Plan{Target: "app", Requirements: []string{"R1", "R3"}, Orders: []Order{{ID: "O1", Target: "app", Requirements: []string{"R1", "R3"}, Acceptance: []Check{{ID: "A1", Kind: "go-test", Command: "go-test test/contract_test.go TestExact", Target: "app"}, {ID: "Q1", Kind: "qa", Manual: true, Target: "app"}}}}}
	marshal := func(v any) []byte {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	ar := marshal(approval)
	pr := marshal(plan)
	trace := ContractTrace{Schema: "legion.contract.trace.v1", ApprovalSHA: rawContractSHA(ar), PlanSHA: rawContractSHA(pr), Bindings: []ContractBinding{{Requirement: "R1", Case: "C1", Order: "O1", Check: "A1", Expected: "return exact result", TestFile: "test/contract_test.go", TestSHA: rawContractSHA(source), TestID: "TestExact"}}}
	read := func(p string) ([]byte, error) { return source, nil }
	check := func(a ContractApproval, p Plan, x ContractTrace, expected string) {
		t.Helper()
		aa, pp := marshal(a), marshal(p)
		x.ApprovalSHA = rawContractSHA(aa)
		x.PlanSHA = rawContractSHA(pp)
		r, e := ValidateContractTrace(aa, marshal(x), pp, rawContractSHA(aa), read)
		if expected == "" {
			if e != nil || r.Status != "trace-verified-not-executed" || r.SoftwareCases != 1 {
				t.Fatalf("valid trace: %+v %v", r, e)
			}
		} else if e == nil || !strings.Contains(e.Error(), expected) {
			t.Fatalf("wanted %s got %v", expected, e)
		}
	}
	check(approval, plan, trace, "")
	child := trace
	child.Bindings = append([]ContractBinding(nil), trace.Bindings...)
	child.Bindings[0].TestID = "TestExact/required"
	childPlan := plan
	childPlan.Orders = append([]Order(nil), plan.Orders...)
	childPlan.Orders[0].Acceptance = append([]Check(nil), plan.Orders[0].Acceptance...)
	childPlan.Orders[0].Acceptance[0].Command += "/required"
	check(approval, childPlan, child, "subtest")
	duplicate := approval
	duplicate.Requirements = append(append([]ContractRequirement(nil), approval.Requirements...), approval.Requirements[0])
	check(duplicate, plan, trace, "duplicate approved requirement")
	obsolete := approval
	obsolete.Requirements = append([]ContractRequirement(nil), approval.Requirements...)
	obsolete.Requirements[0].State = "superseded"
	check(obsolete, plan, trace, "inactive")
	if _, e := ValidateContractTrace(ar, marshal(trace), append(append([]byte(nil), pr...), ' '), rawContractSHA(ar), read); e == nil {
		t.Fatal("changed draft accepted")
	}
	mutate := func(change func(*ContractTrace), expected string) {
		x := trace
		x.Bindings = append([]ContractBinding(nil), trace.Bindings...)
		change(&x)
		check(approval, plan, x, expected)
	}
	mutate(func(x *ContractTrace) { x.Bindings = nil }, "unbound software case")
	mutate(func(x *ContractTrace) { x.Bindings[0].Expected = "actual code output" }, "mismatched")
	mutate(func(x *ContractTrace) { x.Bindings = append(x.Bindings, x.Bindings[0]) }, "duplicate")
	mutate(func(x *ContractTrace) { x.Bindings[0].Requirement = "R3" }, "non-software")
	mutate(func(x *ContractTrace) { x.Bindings[0].Requirement = "UNKNOWN" }, "unknown")
	mutate(func(x *ContractTrace) { x.Bindings[0].TestID = "TestDoesNotExist" }, "not integrity")
	mutate(func(x *ContractTrace) { x.Bindings[0].TestSHA = "sha256:stale" }, "missing or changed")
	mutate(func(x *ContractTrace) { x.Bindings[0].TestFile = "../contract_test.go" }, "not integrity")
	p := plan
	p.Requirements = []string{"R2"}
	check(approval, p, trace, "inactive")
	p = plan
	p.Orders = append([]Order(nil), plan.Orders...)
	p.Orders[0].Acceptance = append([]Check(nil), p.Orders[0].Acceptance...)
	p.Orders[0].Acceptance[0].Kind = "sha256"
	check(approval, p, trace, "not integrity")
	if _, e := ValidateContractTrace(ar, marshal(trace), pr, "sha256:wrong", read); e == nil {
		t.Fatal("self-authorized approval accepted")
	}
	bad := []byte(strings.Replace(string(ar), `"target":"app"`, `"target":"app","TARGET":"different"`, 1))
	if _, e := ValidateContractTrace(bad, marshal(trace), pr, rawContractSHA(bad), read); e == nil || !strings.Contains(e.Error(), "duplicate") {
		t.Fatalf("duplicate JSON: %v", e)
	}
}
