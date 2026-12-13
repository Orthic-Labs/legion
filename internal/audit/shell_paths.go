package audit

import (
	"encoding/json"
	"errors"
	"strings"
)

// ShellPathEvidence is the scanner's path-level evidence from details.analysis.
type ShellPathEvidence struct {
	Applicable    []string
	Examined      []string
	SourceDigests map[string]string
}

var ErrShellPathEvidence = errors.New("invalid persisted shell path evidence")

// ParseShellPathEvidence decodes the scanner-owned path evidence. Older
// reports may omit all three fields; that is not evidence, but is not invalid.
func ParseShellPathEvidence(details json.RawMessage) (ShellPathEvidence, bool, error) {
	var out ShellPathEvidence
	if ValidateEvidenceJSON(details) != nil {
		return out, false, ErrShellPathEvidence
	}
	root, ok := shellObject(details)
	if !ok {
		return out, false, ErrShellPathEvidence
	}
	analysisRaw, present := root["analysis"]
	if !present {
		return out, false, nil
	}
	analysis, ok := shellObject(analysisRaw)
	if !ok {
		return out, false, ErrShellPathEvidence
	}
	keys := []string{"applicablePaths", "examinedPaths", "sourceDigests"}
	presentCount := 0
	for key := range analysis {
		valid := false
		for _, allowed := range keys {
			if key == allowed {
				valid = true
				break
			}
			if strings.EqualFold(key, allowed) {
				return out, false, ErrShellPathEvidence
			}
		}
		if valid {
			presentCount++
		}
	}
	if presentCount == 0 {
		return out, false, nil
	}
	if presentCount != len(keys) {
		return out, false, ErrShellPathEvidence
	}

	var err error
	if out.Applicable, err = shellEvidencePaths(analysis["applicablePaths"]); err != nil {
		return out, false, ErrShellPathEvidence
	}
	if out.Examined, err = shellEvidencePaths(analysis["examinedPaths"]); err != nil {
		return out, false, ErrShellPathEvidence
	}
	digests, ok := shellObject(analysis["sourceDigests"])
	if !ok {
		return out, false, ErrShellPathEvidence
	}
	out.SourceDigests = make(map[string]string, len(digests))
	for path, raw := range digests {
		if !validGapPath(path) {
			return ShellPathEvidence{}, false, ErrShellPathEvidence
		}
		digest, err := pwString(raw)
		if err != nil || !shellReceiptDigest(digest) {
			return ShellPathEvidence{}, false, ErrShellPathEvidence
		}
		out.SourceDigests[path] = digest
	}
	return out, true, nil
}

func shellEvidencePaths(raw json.RawMessage) ([]string, error) {
	paths, err := pwStringArray(raw)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		if !validGapPath(path) {
			return nil, ErrShellPathEvidence
		}
		if _, exists := seen[path]; exists {
			return nil, ErrShellPathEvidence
		}
		seen[path] = struct{}{}
	}
	return paths, nil
}
