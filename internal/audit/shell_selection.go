package audit

import (
	"errors"
	"sort"
)

var ErrShellSelection = errors.New("invalid ShellCheck selection evidence")

// CompareShellSelection returns only verified base-side exclusions. Remaining
// inputs can still be unreadable, so their applicability stays unknown.
func CompareShellSelection(plan ShellPlan, obs ShellObservation) ([]string, error) {
	if !obs.BoundTo(plan) || plan.baseDigests == nil || len(plan.baseDigests) != len(obs.SelectionLedger) {
		return nil, ErrShellSelection
	}
	excluded := make([]string, 0, len(obs.SelectionLedger))
	seen := map[string]bool{}
	for _, raw := range obs.SelectionLedger {
		if ValidateEvidenceJSON(raw) != nil {
			return nil, ErrShellSelection
		}
		row, err := pwObject(raw, []string{"path", "sourceSide", "sourceDigest", "disposition", "reason"})
		if err != nil {
			return nil, ErrShellSelection
		}
		path, _ := pwString(row["path"])
		digest, _ := pwString(row["sourceDigest"])
		side, _ := pwString(row["sourceSide"])
		disposition, _ := pwString(row["disposition"])
		reason, _ := pwString(row["reason"])
		if seen[path] || digest == "" || plan.baseDigests[path] != digest || side != "base" || disposition != "not-applicable" || reason != "deleted-source-has-no-selected-tool-input" {
			return nil, ErrShellSelection
		}
		seen[path] = true
		excluded = append(excluded, path)
	}
	sort.Strings(excluded)
	return excluded, nil
}
