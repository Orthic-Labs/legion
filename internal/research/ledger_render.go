package research

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// renderLedger mirrors RightKit's ledger::render while keeping input rows
// immutable. A rendered brief is only produced after the ledger passes checks.
func renderLedger(evidence, claims []map[string]any, title string) (string, error) {
	checked := CheckLedger(evidence, claims)
	if checked["overall_ok"] != true {
		return "", errors.New("ledger contains blocking violations")
	}
	for _, claim := range claims {
		ctype, _ := claim["claim_type"].(string)
		if !validLedgerClaimTypes[ctype] {
			return "", fmt.Errorf("unknown claim_type: %q", ctype)
		}
		text, _ := claim["text"].(string)
		if strings.TrimSpace(text) == "" {
			return "", errors.New("missing claim text")
		}
		confidence, _ := claim["confidence"].(string)
		if confidence == "" {
			confidence = "low"
		} else if confidence != "low" && confidence != "medium" && confidence != "high" {
			return "", errors.New("invalid confidence")
		}
		status, _ := claim["status"].(string)
		if status == "" {
			status = "supported"
		}
		if !validLedgerStatuses[status] {
			return "", errors.New("invalid status")
		}
		asOf, _ := claim["as_of"].(string)
		if asOf == "" {
			asOf, _ = claim["as_of_date"].(string)
		}
		if _, err := time.Parse("2006-01-02", asOf); err != nil {
			return "", errors.New("missing or invalid as_of date")
		}
	}
	if title == "" {
		title = "Research brief"
	}
	known := make(map[string]bool, len(evidence))
	for _, row := range evidence {
		if id, _ := row["id"].(string); id != "" {
			known[id] = true
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n_as of %s_\n\n## Findings\n\n", title, time.Now().UTC().Format("2006-01-02"))
	for _, claim := range claims {
		id, _ := claim["id"].(string)
		if id == "" {
			continue
		}
		ctype, _ := claim["claim_type"].(string)
		prefix := "[" + strings.ToUpper(ctype) + "]"
		switch ctype {
		case "observation":
			prefix = "[OBS]"
		case "inference":
			prefix = "[INF]"
		case "recommendation":
			prefix = "[REC]"
		}
		refs, _ := claim["source_ids"].([]any)
		if refs == nil {
			if raw, ok := claim["source_ids"].([]string); ok {
				refs = make([]any, len(raw))
				for i := range raw {
					refs[i] = raw[i]
				}
			}
		}
		var cites strings.Builder
		for _, ref := range refs {
			sid, _ := ref.(string)
			if known[sid] {
				fmt.Fprintf(&cites, "[+%s]", sid)
			}
		}
		text, _ := claim["text"].(string)
		confidence, _ := claim["confidence"].(string)
		if confidence == "" {
			confidence = "low"
		}
		status, _ := claim["status"].(string)
		if status == "" {
			status = "supported"
		}
		fmt.Fprintf(&b, "- %s %s %s [confidence: %s] [status: %s]\n", prefix, text, cites.String(), confidence, status)
	}
	b.WriteString("\n## Sources\n\n")
	for _, row := range evidence {
		id, _ := row["id"].(string)
		title, _ := row["title"].(string)
		url, _ := row["url"].(string)
		if title == "" {
			title = url
		}
		publisher, _ := row["publisher"].(string)
		retrieved, _ := row["retrieved_at"].(string)
		locator, _ := row["locator"].(string)
		suggested, _ := row["suggested_by"].(string)
		cluster, _ := row["independence_cluster"].(string)
		if cluster == "" {
			cluster = ""
		}
		disclosure := ""
		if truthyValue(row["body_is_not_from_source"]) {
			sub, _ := row["body_substitution"].(string)
			if sub == "" {
				sub = "disclosed replacement"
			}
			disclosure = " — substituted body: " + sub
		}
		if url == "" {
			url = "local"
		}
		fmt.Fprintf(&b, "- [%s] %s — %s — %s — retrieved %s%s\n", id, title, publisher, url, retrieved, disclosure)
		fmt.Fprintf(&b, "  - locator: %s; suggested_by: %s; cluster: %s\n", locator, suggested, cluster)
	}
	return b.String(), nil
}

var validLedgerClaimTypes = map[string]bool{
	"price": true, "feature": true, "legal": true, "case-law": true,
	"benchmark": true, "comparative": true, "causal": true, "prevalence": true,
	"observation": true, "inference": true, "recommendation": true, "effect-size": true,
	"adverse-event": true, "interaction": true, "dosing": true, "regulatory": true,
	"guideline": true, "mechanistic": true,
}

var validLedgerStatuses = map[string]bool{
	"supported": true, "contested": true, "unresolved": true, "superseded": true,
}

func truthyValue(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return strings.TrimSpace(v) != ""
	default:
		return value != nil
	}
}

func atomicLedgerWrite(path, text string, inputs ...string) error {
	for _, input := range inputs {
		if sameLedgerPath(path, input) {
			return fmt.Errorf("--out must not alias input %s", input)
		}
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".ledger-render-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.WriteString(text)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func sameLedgerPath(left, right string) bool {
	if right == "" {
		return false
	}
	abs := func(path string) string {
		value, err := filepath.Abs(path)
		if err == nil {
			path = value
		}
		if value, err := filepath.EvalSymlinks(path); err == nil {
			path = value
		}
		return filepath.Clean(path)
	}
	if abs(left) == abs(right) {
		return true
	}
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	return leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo)
}
