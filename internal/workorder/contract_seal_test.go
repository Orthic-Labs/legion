package workorder

import (
	"encoding/json"
	"testing"
)

func TestContractSealGraphIdentity(t *testing.T) {
	marshal := func(v any) []byte {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	fixture := func(expected, body string) (Plan, Evidence) {
		p, e := example()
		p.Orders = p.Orders[:1]
		p.Requirements = []string{"interface"}
		o := &p.Orders[0]
		o.PinnedReads = []string{"contract.json", "test/contract_test.go"}
		o.Acceptance = append(o.Acceptance, Check{ID: "behavior", Kind: "go-test", Command: "go-test test/contract_test.go TestExact", Target: p.Target})
		source := []byte("package contract\nimport \"testing\"\nfunc TestExact(t *testing.T) {" + body + "}\n")
		approval := marshal(ContractApproval{Schema: "legion.contract.approved.v1", Target: p.Target, Requirements: []ContractRequirement{{ID: "interface", Source: "PRODUCT.md#interface", State: "current", Layer: "software", Cases: []ContractCase{{ID: "C1", Kind: "positive", Expected: expected}}}}})
		planRaw, err := contractBase(p)
		if err != nil {
			t.Fatal(err)
		}
		trace := marshal(ContractTrace{Schema: "legion.contract.trace.v1", ApprovalSHA: rawContractSHA(approval), PlanSHA: rawContractSHA(planRaw), Bindings: []ContractBinding{{Requirement: "interface", Case: "C1", Order: o.ID, Check: "behavior", Expected: expected, TestFile: "test/contract_test.go", TestSHA: rawContractSHA(source), TestID: "TestExact"}}})
		p.Contract = &ContractSeal{ApprovalPath: "contract.json", ApprovalSHA: rawContractSHA(approval), Approval: approval, Trace: trace, Tests: map[string][]byte{"test/contract_test.go": source}}
		return p, e
	}
	p, e := fixture("expected", "")
	g, err := Freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Ready) != 0 || g.Held["api"] == "" {
		t.Fatal("unqualified contract graph admitted")
	}
	if _, err = DecodeGraph(marshal(g)); err != nil {
		t.Fatal(err)
	}
	p2, _ := fixture("new approved expected", "")
	g2, err := Freeze(p2, e)
	if err != nil || g.Digest == g2.Digest {
		t.Fatalf("changed oracle left identity unchanged: %v", err)
	}
	p3, _ := fixture("expected", "t.Fatal(\"wrong\")")
	g3, err := Freeze(p3, e)
	if err != nil || g.Digest == g3.Digest {
		t.Fatalf("changed test left identity unchanged: %v", err)
	}
	g.Plan = p2
	if _, err = DecodeGraph(marshal(g)); err == nil {
		t.Fatal("tampered old graph accepted")
	}
	p, e = fixture("expected", "")
	p.Orders[0].PinnedReads = []string{"contract.json"}
	if _, err = Freeze(p, e); err == nil {
		t.Fatal("out-of-scope test accepted")
	}
	p, e = fixture("expected", "")
	p.Orders[0].Acceptance[1].Command = "go-test test/contract_test.go TestOther"
	if _, err = Freeze(p, e); err == nil {
		t.Fatal("changed selector accepted")
	}
	p, e = fixture("expected", "")
	g, err = Freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	next := e
	next.Commit = "c" + next.Commit[1:]
	for _, path := range []string{"contract.json", "test/contract_test.go"} {
		result, err := Revalidate(g, next, []string{path})
		if err != nil || len(result.Held) != 1 {
			t.Fatalf("stale path not held %s: %+v %v", path, result, err)
		}
	}
}
