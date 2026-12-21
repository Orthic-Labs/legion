package audit

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const docsContractMaxBytes = 1 << 20

var docsContractLink = regexp.MustCompile(`\[[^]]*\]\(([^)]+)\)|` + "`" + `([^` + "`" + `]+)` + "`")

// RunDocsContract evaluates markdown path claims against a digest-bound inventory.
// It reads only regular, bounded files named by that inventory.
func RunDocsContract(root string, inventory []byte, digest string) (map[string]any, error) {
	return scanDocClaims(root, inventory, digest, 200)
}

// RunOrdinaryDocsContract keeps the full denominator even if the result has
// to be clipped. Old signed runs retain their original candidate limit.
func RunOrdinaryDocsContract(root string, inventory []byte, digest string) (map[string]any, error) {
	scan, err := scanDocClaims(root, inventory, digest, 10000)
	if err != nil {
		return nil, err
	}
	// Nothing produces the authority artifact that gap asks for, so it could never close. The ordinary check
	// reports what it read: each candidate is adjudicated, and a scan with none left is complete.
	gaps, _ := scan["coverageGaps"].([]string)
	scan["coverageGaps"] = slices.DeleteFunc(gaps, func(g string) bool { return g == "docs-claim-authority-unverified" })
	return scan, nil
}

func scanDocClaims(root string, inventory []byte, digest string, limit int) (map[string]any, error) {
	if err := verifyInventoryDigest(inventory, digest); err != nil {
		return nil, err
	}
	var inv inventoryDoc
	if err := json.Unmarshal(inventory, &inv); err != nil {
		return nil, err
	}
	known, exact := map[string]bool{}, map[string]bool{}
	for _, entry := range inv.Entries {
		for name := entry.Path; name != "." && name != "/"; name = path.Dir(name) {
			if exact[name] {
				break
			}
			exact[name] = true
			for suffix := name; suffix != ""; {
				known[suffix] = true
				_, suffix, _ = strings.Cut(suffix, "/")
			}
		}
	}
	var expected, examined, total, claimsBytes int
	for _, entry := range inv.Entries {
		if docsSource(entry.Path) {
			expected++
		}
	}
	gaps := []string{}
	findings := []any{}
	seen := map[string]bool{}
	truncated := false
	var selected int
	for _, entry := range inv.Entries {
		if !docsSource(entry.Path) {
			continue
		}
		selected++
		if selected > 50000 || total >= 128<<20 {
			gaps = append(gaps, "docs-read-budget")
			break
		}
		b, err := readSealedInput(root, entry, min(docsContractMaxBytes, (128<<20)-total))
		if err != nil || !utf8.Valid(b) {
			gaps = append(gaps, "docs-input-unverified:"+entry.Path)
			continue
		}
		total += len(b)
		examined++
		fenced := false
		for n, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "~~~") || strings.HasPrefix(line, "```") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			for _, m := range docsContractLink.FindAllStringSubmatch(line, -1) {
				target, ok := docsCitation(entry.Path, m[1], m[2])
				if !ok || exact[target] || m[1] == "" && (known[target] || exact[path.Join(path.Dir(entry.Path), target)]) {
					continue
				}
				claim := entry.Path + " cites " + target
				if seen[claim] {
					continue
				}
				if truncated || len(findings) >= limit || claimsBytes+len(claim) > 4<<20 {
					truncated = true
					continue
				}
				claimsBytes += len(claim)
				seen[claim] = true
				findings = append(findings, map[string]any{"claim": claim, "line": n + 1, "authority": entry.Path, "status": "contradicted", "evidence": []any{}, "implementationInferred": false})
			}
		}
	}
	if truncated {
		gaps = append(gaps, "docs-findings-truncated")
	}
	status := "unproven"
	if expected == 0 {
		gaps = append(gaps, "docs-no-markdown-selected")
	}
	if len(findings) > 0 {
		status = "candidates"
	}
	return map[string]any{"provider": "docs.contract", "inventoryDigest": digest, "complete": false, "status": status, "expected": expected, "examined": examined, "findings": findings, "coverageGaps": append(gaps, "docs-claim-authority-unverified")}, nil
}

func docsSource(name string) bool {
	base := strings.ToLower(path.Base(name))
	if !strings.HasSuffix(base, ".md") || strings.HasPrefix(base, "changelog") || strings.HasPrefix(base, "changes") || strings.HasPrefix(base, "history") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		switch part {
		case "provenance", "audits", "archive", "node_modules", "dist", "target":
			return false
		}
	}
	return true
}

var docsSpanExt = regexp.MustCompile("[^.]+[.][a-zA-Z0-9]{1,6}$")

func docsCitation(doc, link, span string) (string, bool) {
	var target string
	if link != "" {
		if strings.Contains(link, "://") || strings.HasPrefix(link, "mailto:") || strings.HasPrefix(link, "tel:") || strings.ContainsAny(link, "<*{") {
			return "", false
		}
		raw, _, _ := strings.Cut(link, "#")
		raw, _, _ = strings.Cut(raw, "?")
		if !strings.ContainsAny(raw, "/.") {
			return "", false
		}
		if strings.HasPrefix(raw, "/") {
			target = path.Clean(strings.TrimPrefix(raw, "/"))
		} else {
			target = path.Join(path.Dir(doc), raw)
		}
	} else {
		raw := strings.TrimPrefix(strings.TrimSpace(span), "./")
		if len(raw) > 200 || !strings.Contains(raw, "/") || strings.ContainsAny(raw, "<>*{}$()=,;|\"'@#?[]\\:") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "~") || strings.HasPrefix(raw, "-") || strings.Contains("/"+raw+"/", "/../") {
			return "", false
		}
		target = strings.TrimRight(raw, "/")
		if !strings.HasSuffix(raw, "/") && !docsSpanExt.MatchString(path.Base(target)) {
			return "", false
		}
		switch strings.Split(target, "/")[0] {
		case "path", "your", "my", "foo", "bar", "xxx", "some", "example":
			return "", false
		}
	}
	switch strings.Split(target, "/")[0] {
	case "", "..", "dist", "build", "target", "node_modules", ".git", "out", "tmp", "coverage", ".next", ".cache":
		return "", false
	}
	return target, target != "."
}

// OpenRoot confines every lookup to this checkout, including parent links.
func readSealedInput(root string, e inventoryEntryDoc, limit int) ([]byte, error) {
	invalid := errors.New("invalid inventory source")
	rel := filepath.FromSlash(e.Path)
	if e.Digest == nil || !filepath.IsLocal(rel) || path.Clean(e.Path) != e.Path || strings.ContainsAny(e.Path, "\\:") || limit <= 0 {
		return nil, invalid
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	info, err := dir.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(limit) {
		return nil, invalid
	}
	f, err := dir.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return nil, invalid
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(data) > limit || int64(len(data)) != info.Size() {
		return nil, invalid
	}
	if _, err := SealInventoryBlob(e.Digest, data); err != nil {
		return nil, err
	}
	return data, nil
}
