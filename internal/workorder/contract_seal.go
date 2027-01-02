package workorder

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// ContractSeal is immutable planning input, not approval or execution authority.
// Approval and test bytes must be verified against pinned regular Git blobs by
// CheckFiles at the inspected revision. The trace is embedded, not fetched.
type ContractSeal struct {
	ApprovalPath string            `json:"approval_path"`
	ApprovalSHA  string            `json:"approval_sha256"`
	Approval     []byte            `json:"approval"`
	Trace        []byte            `json:"trace"`
	Tests        map[string][]byte `json:"tests"`
}

func contractBase(p Plan) ([]byte, error) {
	p.Contract = nil
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var copy Plan
	if err = json.Unmarshal(raw, &copy); err != nil {
		return nil, err
	}
	slices.Sort(copy.Requirements)
	slices.SortFunc(copy.Orders, func(a, b Order) int { return strings.Compare(a.ID, b.ID) })
	for i := range copy.Orders {
		o := &copy.Orders[i]
		slices.Sort(o.Requirements)
		for _, paths := range [][]string{o.Source, o.Writes, o.Reads, o.PinnedReads} {
			slices.Sort(paths)
		}
		slices.SortFunc(o.After, func(a, b Edge) int { return strings.Compare(a.Order, b.Order) })
	}
	return json.Marshal(copy)
}

func validateContractSeal(p Plan) error {
	s := p.Contract
	if s == nil {
		return nil
	}
	if !exact(s.ApprovalPath) || !strings.HasSuffix(s.ApprovalPath, ".json") {
		return fmt.Errorf("contract approval must name an exact JSON file")
	}
	var trace ContractTrace
	if err := contractJSON(s.Trace, &trace); err != nil {
		return err
	}
	base, err := contractBase(p)
	if err != nil {
		return err
	}
	for _, o := range p.Orders {
		if !slices.Contains(o.PinnedReads, s.ApprovalPath) {
			return fmt.Errorf("contract approval %s not pinned in %s", s.ApprovalPath, o.ID)
		}
		for _, w := range append(slices.Clone(o.Writes), o.AllowedFiles...) {
			if strings.EqualFold(w, s.ApprovalPath) || slices.ContainsFunc(o.PinnedReads, func(x string) bool { return strings.EqualFold(w, x) }) {
				return fmt.Errorf("contract inputs must not be writable: %s", w)
			}
		}
	}
	used := map[string]bool{}
	for _, b := range trace.Bindings {
		for _, o := range p.Orders {
			if o.ID != b.Order {
				continue
			}
			if !slices.Contains(o.PinnedReads, b.TestFile) {
				return fmt.Errorf("test %s not pinned in %s", b.TestFile, o.ID)
			}
			for _, writer := range p.Orders {
				if slices.ContainsFunc(append(slices.Clone(writer.Writes), writer.AllowedFiles...), func(w string) bool { return strings.EqualFold(w, b.TestFile) }) {
					return fmt.Errorf("contract test is writable: %s", b.TestFile)
				}
			}
		}
		used[b.TestFile] = true
	}
	if len(used) != len(s.Tests) {
		return fmt.Errorf("unexpected or missing sealed test source")
	}
	_, err = ValidateContractTrace(s.Approval, s.Trace, base, s.ApprovalSHA, func(path string) ([]byte, error) {
		raw, ok := s.Tests[path]
		if !ok {
			return nil, fmt.Errorf("missing sealed test %s", path)
		}
		return raw, nil
	})
	return err
}

// Check exact bytes from the inspected Git revision, not a freely selected
// directory, working copy, or mutable artifact.
func checkContractBlobs(root, commit string, s *ContractSeal) error {
	if s == nil {
		return nil
	}
	check := func(path string, want []byte) error {
		if !sourcePattern.MatchString(commit) || !exact(path) {
			return fmt.Errorf("invalid contract blob scope")
		}
		entry, err := command(root, "git", "ls-tree", commit, "--", path)
		if err != nil || !strings.HasPrefix(string(entry), "100") {
			return fmt.Errorf("contract scope is not a regular Git blob: %s", path)
		}
		raw, err := command(root, "git", "show", commit+":"+path)
		if err != nil || !bytes.Equal(raw, want) {
			return fmt.Errorf("contract blob changed or missing at %s", path)
		}
		return nil
	}
	if err := check(s.ApprovalPath, s.Approval); err != nil {
		return err
	}
	paths := make([]string, 0, len(s.Tests))
	for path := range s.Tests {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		if err := check(path, s.Tests[path]); err != nil {
			return err
		}
	}
	return nil
}
