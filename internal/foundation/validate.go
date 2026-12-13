package foundation

import (
	"os"
	"regexp"
	"strconv"
	"strings"
)

// options are the parsed validate-atom-report options after parsing. Pointer
// and nil fields stand for Python's None.
type options struct {
	expectedRows     *uint64
	maxRepeat        uint64
	manifest         *manifest
	repository       *string
	canon            *string
	ledgers          []string
	requireRevisions bool
}

// evidencePair is EVIDENCE_PAIR; the class below is Python's \s.
var evidencePair = regexp.MustCompile("(?:^|;[\\t-\\r\\x{1c}-\\x{20}\\x{85}\\p{Z}]*)([^:;]+):[\\t-\\r\\x{1c}-\\x{20}\\x{85}\\p{Z}]*`([^`]+)`")

func evidencePairs(cell string) []citation {
	var out []citation
	for _, m := range evidencePair.FindAllStringSubmatch(cell, -1) {
		out = append(out, citation{repo: pyStrip(m[1]), cited: m[2]})
	}
	return out
}

func manifestRoot(opts *options, repo string) (string, bool) {
	if opts.manifest == nil {
		return "", false
	}
	root, ok := opts.manifest.repoRoots[repo]
	return root, ok
}

func manifestProduct(opts *options) string {
	if opts.manifest != nil {
		return opts.manifest.product
	}
	return "Current product"
}

func expectedRowsIssue(is *issues, opts *options, count int) {
	if opts.expectedRows != nil && uint64(count) != *opts.expectedRows {
		is.add("expected %d rows, found %d", *opts.expectedRows, count)
	}
}

// repeatErrors is repeat_errors: values repeated more than max times in the
// named columns. ordered selects sorted value order, else first-seen order.
func repeatErrors(is *issues, rows []row, index map[string]int, columns []string, maxRepeat uint64, ordered bool) {
	for _, name := range columns {
		at, ok := index[name]
		if !ok {
			continue
		}
		counts := map[string]uint64{}
		var values []string
		for _, r := range rows {
			value := pyStrip(r.cells[at])
			if _, seen := counts[value]; !seen {
				values = append(values, value)
			}
			counts[value]++
		}
		if ordered {
			values = sortedKeys(counts)
		}
		for _, value := range values {
			if value == "" || containsString(placeholderValues, strings.ToLower(value)) {
				continue
			}
			if count := counts[value]; count > maxRepeat {
				sample := strings.ReplaceAll(firstRunes(value, 100), "\n", " ")
				is.add("column `%s` repeats %d times: %s", name, count, debugStr(sample))
			}
		}
	}
}

func validateStageEvidence(is *issues, line int, repo, cited, root string) {
	relative, _, _ := strings.Cut(cited, "#")
	normalized := strings.ReplaceAll(relative, `\`, "/")
	candidate := realPath(joinRoot(root, normalized))
	if !pathWithin(candidate, realPath(root)) {
		is.add("line %d: evidence path escapes `%s` root: %s", line, repo, relative)
		return
	}
	if !isRegularFile(candidate) {
		is.add("line %d: missing evidence file for `%s`: %s", line, repo, relative)
	}
}

// isRegularFile is os.path.isfile.
func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// validate is validate: the inventory, stage2, stage3 and final checks.
func validate(rows []row, header []string, mode string, opts *options) []string {
	is := &issues{}
	index := headerIndex(header)
	expectedRowsIssue(is, opts, len(rows))
	scopeName := "Platform"
	if _, ok := index["Scope"]; ok {
		scopeName = "Scope"
	}
	seen := map[string]int{}
	recommendationName := ""
	if _, ok := index["Best combined"]; ok {
		recommendationName = "Best combined"
	} else if _, ok := index["Recommended implementation"]; ok {
		recommendationName = "Recommended implementation"
	}
	stageHeader := mode == "stage2" || mode == "stage3"
	var stageManifest *manifest
	if opts.manifest != nil && len(opts.manifest.scopeRepos) > 0 {
		stageManifest = opts.manifest
	}

	for _, r := range rows {
		line, cells := r.line, r.cells
		key := tupleKey([]string{cells[index[scopeName]], cells[index["Domain"]], cells[index["Atom"]]})
		if first, ok := seen[key]; ok {
			is.add("line %d: duplicate atom tuple; first at line %d", line, first)
		} else {
			seen[key] = line
		}

		evidence := strings.ReplaceAll(strings.ToLower(cells[index["Source evidence"]]), `\`, "/")
		for _, token := range forbiddenEvidence {
			if strings.Contains(evidence, token) {
				is.add("line %d: forbidden evidence path `%s`", line, token)
			}
		}

		joined := strings.ToLower(strings.Join(cells, " "))
		for _, phrase := range boilerplate {
			if strings.Contains(joined, phrase) {
				is.add("line %d: prohibited boilerplate `%s`", line, phrase)
			}
		}

		atomRaw := cells[index["Atom"]]
		atomKey := strings.ToLower(pyStrip(atomRaw))
		groups, hasGroups := semanticSignatures[atomKey]
		if recommendationName != "" && hasGroups {
			body := strings.ToLower(pyStrip(cells[index[recommendationName]]))
			prefix := atomKey + ":"
			if strings.HasPrefix(body, prefix) {
				body = pyStrip(body[len(prefix):])
			}
			body = strings.ReplaceAll(body, atomKey, "")
			var missing []string
			for _, group := range groups {
				found := false
				for _, token := range group {
					if strings.Contains(body, token) {
						found = true
						break
					}
				}
				if !found {
					missing = append(missing, strings.Join(group, "/"))
				}
			}
			if len(missing) > 0 {
				is.add("line %d: `%s` recommendation lacks semantic signature: %s", line, atomRaw, strings.Join(missing, " + "))
			}
		}

		if stageHeader && stageManifest != nil {
			scope := cells[index["Scope"]]
			expectedRepos, ok := stageManifest.scopeRepos[scope]
			if !ok {
				is.add("line %d: scope `%s` missing from manifest", line, scope)
				continue
			}
			entries := strings.Split(cells[index["Repository mechanisms"]], "<br>")
			for _, repo := range expectedRepos {
				var matches []string
				for _, entry := range entries {
					if strings.HasPrefix(entry, repo+":") {
						matches = append(matches, entry)
					}
				}
				if len(matches) != 1 {
					is.add("line %d: expected exactly one `%s:` mechanism entry, found %d", line, repo, len(matches))
					continue
				}
				entry := matches[0]
				if strings.Contains(entry, ": Observed ") {
					if len(extractBackticked(entry)) == 0 {
						is.add("line %d: `%s` Observed entry lacks backticked production path/symbol", line, repo)
					}
					if !strings.Contains(cells[index["Source evidence"]], repo) {
						is.add("line %d: `%s` Observed entry missing source-evidence entry", line, repo)
					}
				}
			}
			for _, c := range extractEvidenceCitations(cells[index["Source evidence"]]) {
				root, ok := stageManifest.repoRoots[c.repo]
				if !ok {
					is.add("line %d: evidence repository `%s` missing from manifest roots", line, c.repo)
					continue
				}
				validateStageEvidence(is, line, c.repo, c.cited, root)
			}
		}
	}

	repeatErrors(is, rows, index, stageRepeatColumns, opts.maxRepeat, false)
	return is.list
}

// validateCitation is validate_citation: one backticked path#symbol.
func validateCitation(is *issues, line int, repo, cited, root string) {
	rawRelative, symbol := cited, ""
	if before, after, found := strings.Cut(cited, "#"); found {
		rawRelative, symbol = before, pyStrip(after)
	}
	if symbol == "" {
		is.add("line %d: evidence for `%s` lacks path#symbol: %s", line, repo, cited)
	}
	relative := strings.ReplaceAll(rawRelative, `\`, "/")
	lowered := strings.ToLower(relative)
	for _, token := range historicalForbiddenPathTokens {
		if strings.Contains(lowered, token) {
			is.add("line %d: forbidden evidence path for `%s`: %s", line, repo, relative)
			break
		}
	}
	for _, suffix := range historicalForbiddenSuffixes {
		if strings.HasSuffix(lowered, suffix) {
			is.add("line %d: prose evidence is forbidden for `%s`: %s", line, repo, relative)
			break
		}
	}
	candidate := realPath(joinRoot(root, relative))
	if !pathWithin(candidate, realPath(root)) {
		is.add("line %d: evidence path escapes `%s` root: %s", line, repo, relative)
		return
	}
	if !isRegularFile(candidate) {
		is.add("line %d: missing evidence file for `%s`: %s", line, repo, relative)
		return
	}
	if symbol == "" {
		return
	}
	content, err := readText(candidate)
	if err != nil {
		is.add("line %d: unreadable evidence file for `%s`: %s", line, repo, err.Error())
		return
	}
	if !strings.Contains(content, symbol) {
		is.add("line %d: symbol `%s` not found for `%s` in %s", line, symbol, repo, relative)
	}
}

func requireCitations(is *issues, line int, repo, root, cellText, label string) {
	found := extractBackticked(cellText)
	if len(found) == 0 {
		is.add("line %d: `%s` %s lacks backticked path#symbol", line, repo, label)
		return
	}
	for _, cited := range found {
		validateCitation(is, line, repo, cited, root)
	}
}

func formatUint(v uint64) string { return strconv.FormatUint(v, 10) }
