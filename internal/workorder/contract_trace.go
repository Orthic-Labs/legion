package workorder

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ContractApproval is an independent, explicitly approved architecture artifact.
// The caller pins its exact bytes; a candidate cannot authorize its own expectations.
type ContractApproval struct {
	Schema       string                `json:"schema"`
	Target       string                `json:"target"`
	Requirements []ContractRequirement `json:"requirements"`
}

type ContractRequirement struct {
	ID     string         `json:"id"`
	Source string         `json:"source"`
	State  string         `json:"state"`
	Layer  string         `json:"layer"`
	Cases  []ContractCase `json:"cases"`
}

type ContractCase struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Expected string `json:"expected"`
}

type ContractTrace struct {
	Schema      string            `json:"schema"`
	ApprovalSHA string            `json:"approval_sha256"`
	PlanSHA     string            `json:"plan_sha256"`
	Bindings    []ContractBinding `json:"bindings"`
}

type ContractBinding struct {
	Requirement string `json:"requirement"`
	Case        string `json:"case"`
	Order       string `json:"order"`
	Check       string `json:"check"`
	Expected    string `json:"expected"`
	TestFile    string `json:"test_file"`
	TestSHA     string `json:"test_sha256"`
	TestID      string `json:"test_id"`
}

type ContractResult struct {
	Schema        string `json:"schema"`
	ApprovalSHA   string `json:"approval_sha256"`
	PlanSHA       string `json:"plan_sha256"`
	TraceSHA      string `json:"trace_sha256"`
	SoftwareCases int    `json:"software_cases"`
	Status        string `json:"status"`
}

func rawContractSHA(raw []byte) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
}

// Strict input disallows duplicate (including case-variant) keys, unknown fields,
// trailing values, and excessive nesting. json.Decoder alone accepts duplicate keys.
func contractJSON(raw []byte, value any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	var scan func(int) error
	scan = func(depth int) error {
		if depth > 64 {
			return fmt.Errorf("contract JSON nesting exceeds limit")
		}
		t, err := d.Token()
		if err != nil {
			return err
		}
		switch t {
		case json.Delim('{'):
			keys := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return err
				}
				s, ok := k.(string)
				if !ok {
					return fmt.Errorf("invalid object key")
				}
				s = strings.ToLower(s)
				if keys[s] {
					return fmt.Errorf("duplicate object key %s", s)
				}
				keys[s] = true
				if err := scan(depth + 1); err != nil {
					return err
				}
			}
			_, err = d.Token()
		case json.Delim('['):
			for d.More() {
				if err := scan(depth + 1); err != nil {
					return err
				}
			}
			_, err = d.Token()
		}
		return err
	}
	if err := scan(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing contract JSON")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(value)
}

// testFile supplies a bounded, explicitly scoped source snapshot, never executable
// commands. Proven here: declaration identity and frozen expectation mapping only.
func ValidateContractTrace(approvalRaw, traceRaw, planRaw []byte, approvalSHA string, testFile func(string) ([]byte, error)) (ContractResult, error) {
	fail := func(s string, args ...any) (ContractResult, error) { return ContractResult{}, fmt.Errorf(s, args...) }
	if approvalSHA != rawContractSHA(approvalRaw) {
		return fail("independent approval hash mismatch")
	}
	var approval ContractApproval
	var trace ContractTrace
	var plan Plan
	for _, item := range []struct {
		raw []byte
		dst any
	}{{approvalRaw, &approval}, {traceRaw, &trace}, {planRaw, &plan}} {
		if err := contractJSON(item.raw, item.dst); err != nil {
			return ContractResult{}, err
		}
	}
	if approval.Schema != "legion.contract.approved.v1" || trace.Schema != "legion.contract.trace.v1" || trace.ApprovalSHA != approvalSHA || trace.PlanSHA != rawContractSHA(planRaw) || !identifier.MatchString(approval.Target) || approval.Target != plan.Target {
		return fail("contract authority, plan identity or target mismatch")
	}
	requirements := map[string]ContractRequirement{}
	for _, r := range approval.Requirements {
		if !identifier.MatchString(r.ID) || strings.TrimSpace(r.Source) == "" || requirements[r.ID].ID != "" || (r.State != "current" && r.State != "pending" && r.State != "superseded") || (r.Layer != "software" && r.Layer != "qa" && r.Layer != "integrity") {
			return fail("invalid or duplicate approved requirement %q", r.ID)
		}
		seen := map[string]bool{}
		for _, c := range r.Cases {
			if !identifier.MatchString(c.ID) || seen[c.ID] || strings.TrimSpace(c.Expected) == "" || (c.Kind != "positive" && c.Kind != "negative" && c.Kind != "boundary") {
				return fail("invalid or duplicate case %s/%s", r.ID, c.ID)
			}
			seen[c.ID] = true
		}
		if r.Layer == "software" && r.State == "current" && len(r.Cases) == 0 {
			return fail("current software requirement %s has no approved cases", r.ID)
		}
		requirements[r.ID] = r
	}
	scoped := map[string]ContractRequirement{}
	for _, id := range plan.Requirements {
		r, ok := requirements[id]
		if !ok || r.State != "current" || scoped[id].ID != "" {
			return fail("unknown, inactive or duplicate scoped requirement %s", id)
		}
		scoped[id] = r
	}
	if len(scoped) == 0 {
		return fail("empty requirement scope")
	}
	orders := map[string]Order{}
	covered := map[string]bool{}
	for _, o := range plan.Orders {
		if !identifier.MatchString(o.ID) || orders[o.ID].ID != "" {
			return fail("invalid or duplicate order ID %s", o.ID)
		}
		orders[o.ID] = o
		seen := map[string]bool{}
		for _, id := range o.Requirements {
			if scoped[id].ID == "" || seen[id] {
				return fail("unknown or duplicate requirement %s in %s", id, o.ID)
			}
			seen[id] = true
			covered[id] = true
		}
		checks := map[string]bool{}
		for _, c := range o.Acceptance {
			if !identifier.MatchString(c.ID) || checks[c.ID] {
				return fail("invalid or duplicate acceptance check %s/%s", o.ID, c.ID)
			}
			checks[c.ID] = true
		}
	}
	for _, id := range plan.Requirements {
		if !covered[id] {
			return fail("requirement %s absent from orders", id)
		}
	}

	bound := map[string]bool{}
	usedTests := map[string]bool{}
	usedChecks := map[string]bool{}
	for _, b := range trace.Bindings {
		r := scoped[b.Requirement]
		if r.ID == "" || r.Layer != "software" {
			return fail("unknown or non-software binding %s", b.Requirement)
		}
		var expected string
		for _, c := range r.Cases {
			if c.ID == b.Case {
				expected = c.Expected
			}
		}
		k := b.Requirement + "\x00" + b.Case
		if expected == "" || b.Expected != expected || bound[k] {
			return fail("unknown, mismatched or duplicate binding %s/%s", b.Requirement, b.Case)
		}
		o := orders[b.Order]
		if o.ID == "" || !containsContract(o.Requirements, b.Requirement) {
			return fail("binding not in its order scope %s", b.Order)
		}
		var check Check
		for _, c := range o.Acceptance {
			if c.ID == b.Check {
				check = c
			}
		}
		if check.Command != "go-test "+b.TestFile+" "+b.TestID || check.ID == "" || check.Manual || requiresExternalProof(check) || check.Kind != "go-test" || strings.TrimSpace(check.Command) == "" || check.Target != o.Target {
			return fail("binding requires a software behavior check, not integrity or QA: %s/%s", b.Order, b.Check)
		}
		if strings.Contains(b.TestID, "/") {
			return fail("v1 cannot bind a required subtest %q: hold until separately named Go test evidence is available", b.TestID)
		}
		if !exact(b.TestFile) || !strings.HasSuffix(b.TestFile, "_test.go") || testFile == nil {
			return fail("invalid Go test identity %q", b.TestID)
		}
		testKey := b.TestFile + "\x00" + b.TestID
		if usedTests[testKey] {
			return fail("duplicate test binding %s", b.TestID)
		}
		raw, err := testFile(b.TestFile)
		if err != nil {
			return ContractResult{}, err
		}
		if rawContractSHA(raw) != b.TestSHA || !declaresContractTest(raw, b.TestID) {
			return fail("missing or changed Go test %s/%s", b.TestFile, b.TestID)
		}
		bound[k] = true
		usedTests[testKey] = true
		usedChecks[b.Order+"\x00"+b.Check] = true
	}
	for _, id := range plan.Requirements {
		r := scoped[id]
		if r.Layer == "software" {
			for _, c := range r.Cases {
				if !bound[id+"\x00"+c.ID] {
					return fail("unbound software case %s/%s", id, c.ID)
				}
			}
		}
	}
	for _, o := range plan.Orders {
		for _, c := range o.Acceptance {
			if !c.Manual && !requiresExternalProof(c) && c.Kind != "sha256" && !usedChecks[o.ID+"\x00"+c.ID] {
				return fail("unbound software check %s/%s", o.ID, c.ID)
			}
		}
	}
	return ContractResult{"legion.contract.trace.result.v1", approvalSHA, trace.PlanSHA, rawContractSHA(traceRaw), len(bound), "trace-verified-not-executed"}, nil
}

func containsContract(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func declaresContractTest(raw []byte, name string) bool {
	// Match cmd/go's isTest, including bare Test and non-ASCII suffixes.
	suffix, ok := strings.CutPrefix(name, "Test")
	first, _ := utf8.DecodeRuneInString(suffix)
	if !ok || unicode.IsLower(first) {
		return false
	}
	f, err := parser.ParseFile(token.NewFileSet(), "test.go", raw, 0)
	if err != nil {
		return false
	}
	aliases := map[string]bool{}
	for _, i := range f.Imports {
		if i.Path.Value == `"testing"` {
			alias := "testing"
			if i.Name != nil {
				alias = i.Name.Name
			}
			aliases[alias] = true
		}
	}
	count := 0
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != name || fn.Recv != nil || fn.Type.Results != nil || fn.Type.TypeParams != nil || fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
			continue
		}
		param := fn.Type.Params.List[0]
		if len(param.Names) > 1 {
			continue
		}
		ptr, ok := param.Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		sel, ok := ptr.X.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "T" {
			continue
		}
		pkg, ok := sel.X.(*ast.Ident)
		if ok && aliases[pkg.Name] {
			count++
		}
	}
	return count == 1
}

func runContractCheck(args []string, out io.Writer) error {
	var inputs [3][]byte
	for i := range inputs {
		raw, err := os.ReadFile(args[i+1])
		if err != nil {
			return err
		}
		inputs[i] = raw
	}
	root, err := os.OpenRoot(args[5])
	if err != nil {
		return err
	}
	defer root.Close()
	result, err := ValidateContractTrace(inputs[0], inputs[1], inputs[2], args[4], func(path string) ([]byte, error) {
		f, err := root.Open(filepath.FromSlash(path))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > 16<<20 {
			return nil, fmt.Errorf("test source is not a bounded regular file")
		}
		return io.ReadAll(io.LimitReader(f, (16<<20)+1))
	})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}
