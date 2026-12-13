package audit

import (
	"errors"
	"sort"
	"strings"
)

var ErrShellGaps = errors.New("invalid persisted shell coverage gaps")

// ShellGapSummary records only coverage gaps that can be established from the
// persisted scanner evidence. Unexamined is an internal path list; callers must
// not treat it as proof that a scanner ran or that any other path is covered.
type ShellGapSummary struct {
	Unexamined             []string
	Unresolved             int
	Known                  map[string]int
	Unexpected, Duplicates []string
}

var knownShellGapKinds = map[string]struct{}{
	"scanner-unexpected-file-record":         {},
	"scanner-duplicate-file-record":          {},
	"scanner-file-record-missing":            {},
	"scanner-unsupported":                    {},
	"scanner-output-schema-invalid":          {},
	"scanner-candidate-domain-unresolved":    {},
	"scanner-candidate-anchor-unresolved":    {},
	"scanner-parser-failed":                  {},
	"scanner-evidence-invalid":               {},
	"scanner-input-unreadable":               {},
	"scanner-input-changed-since-inventory":  {},
	"scanner-inline-config-directive":        {},
	"scanner-config-unwritable":              {},
	"scanner-run-cap":                        {},
	"scanner-deadline-exhausted":             {},
	"scanner-argument-cap":                   {},
	"scanner-run-unavailable":                {},
	"scanner-total-output-cap":               {},
	"scanner-output-invalid":                 {},
	"scanner-nonzero-without-candidates":     {},
	"scanner-exit-report-mismatch":           {},
	"scanner-input-changed-during-execution": {},
}

// CompareShellGaps classifies persisted coverageGaps without inferring
// coverage. Only scanner-input-unexamined entries naming a selected,
// repository-relative path are returned as Unexamined. Unknown kinds remain
// explicit in Unresolved.
func CompareShellGaps(obs ShellObservation, selected []string) (ShellGapSummary, error) {
	wanted := selectedSet(selected)
	if len(wanted) != len(selected) {
		return ShellGapSummary{}, ErrShellGaps
	}
	for _, path := range selected {
		if !validGapPath(path) {
			return ShellGapSummary{}, ErrShellGaps
		}
	}
	out := ShellGapSummary{Known: map[string]int{}}
	seen := map[string]bool{}
	for _, raw := range obs.CoverageGaps {
		if ValidateEvidenceJSON(raw) != nil {
			return ShellGapSummary{}, ErrShellGaps
		}
		fields, ok := shellObject(raw)
		if !ok {
			return ShellGapSummary{}, ErrShellGaps
		}
		kind, err := pwID(fields["kind"])
		if err != nil {
			return ShellGapSummary{}, ErrShellGaps
		}
		if _, known := knownShellGapKinds[kind]; !known && kind != "scanner-input-unexamined" {
			// An untrusted kind can contain arbitrary text. Never forward it.
			out.Unresolved++
		} else {
			out.Known[kind]++
		}
		pathRaw, hasPath := fields["path"]
		if hasPath || kind == "scanner-input-unexamined" || kind == "scanner-input-unreadable" || kind == "scanner-input-changed-since-inventory" || kind == "scanner-input-changed-during-execution" {
			path, err := pwString(pathRaw)
			if err != nil || !validGapPath(path) {
				return ShellGapSummary{}, ErrShellGaps
			}
			if !wanted[path] {
				out.Unexpected = append(out.Unexpected, path)
			} else if kind == "scanner-input-unexamined" {
				if seen[path] {
					out.Duplicates = append(out.Duplicates, path)
				} else {
					seen[path] = true
					out.Unexamined = append(out.Unexamined, path)
				}
			}
		}
		if list, ok := fields["paths"]; ok {
			paths, err := pwStringArray(list)
			if err != nil || len(paths) == 0 {
				return ShellGapSummary{}, ErrShellGaps
			}
			inRow := map[string]bool{}
			for _, p := range paths {
				if !validGapPath(p) {
					return ShellGapSummary{}, ErrShellGaps
				}
				if !wanted[p] {
					out.Unexpected = append(out.Unexpected, p)
				}
				if inRow[p] {
					out.Duplicates = append(out.Duplicates, p)
				}
				inRow[p] = true
			}
		}
	}
	sort.Strings(out.Unexamined)
	sort.Strings(out.Unexpected)
	sort.Strings(out.Duplicates)
	return out, nil
}

func validGapPath(p string) bool { return shellCheckPath(p) == nil && !strings.Contains(p, ":") }
