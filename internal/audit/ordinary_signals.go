package audit

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// These narrow rules preserve the six offline detectors in 1f680820. They
// augment the owning scanner. In particular, they never close its coverage gap.
var (
	credentialAssignment = regexp.MustCompile(`(?i)\b(?:aws_?access_?key_?id|aws_?secret_?(?:access_?)?key|api_?key|secret_?key|token)\b['"]?\s*[:=]\s*['"](?:AKIA[A-Z0-9_]{10,}|sk-[a-z0-9]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY-----)`)
	terminalStatement    = regexp.MustCompile(`^(?:return|throw)\b[^;]*;\s*(?://.*)?$`)
	jsNamedBody          = regexp.MustCompile(`^(?:(?:export|default|async)\s+)*function\s+([\w$]+)\s*\([^)]*\)\s*(?::[^{]+)?\{\s*$`)
	literalMismatch      = regexp.MustCompile("^(?:export\\s+)?(?:const|let|var)\\s+[\\w$]+\\s*:\\s*(?:number\\s*=\\s*(?:\"[^\"]*\"|'[^']*'|`[^`]*`)|string\\s*=\\s*-?[0-9]+(?:\\.[0-9]+)?)\\s*;")
	retryClaim           = regexp.MustCompile(`(?i)\bretr(?:y|ies|ied|ying)\b[^\n.]{0,90}?\bup to\s+\*{0,2}([0-9]+)\*{0,2}\s+times\b`)
	retryValue           = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?(?:const|let|var)[ \t]+MAX_RETRIES[ \t]*=[ \t]*([0-9]+)\b`)
	pinnedNodeVersion    = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

func offlineFinding(check, rule, severity, file string, line int, why string) ToolFinding {
	f := newToolFinding("legion", rule, severity, file, line, why)
	f.Check = check
	return f
}

func literalRules(f repoFile) []ToolFinding {
	var found []ToolFinding
	type fn struct {
		name         string
		line, indent int
		body         []string
	}
	var current *fn
	bodies := map[string]fn{}
	returned := -1
	previous := ""
	for i, line := range repoSplitLines(f.text) {
		t := strings.TrimSpace(line)
		if t == "" || repoCommentLine(t) {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if credentialAssignment.MatchString(t) {
			found = append(found, offlineFinding("security.credentials", "credential-assignment", "high", f.path, i+1, "Credential-shaped literal assigned directly in source. Value withheld."))
		}
		if literalMismatch.MatchString(t) {
			found = append(found, offlineFinding("legacy.quality.types", "literal-type-mismatch", "medium", f.path, i+1, "The literal has a different primitive type from its annotation."))
		}
		if returned == indent && !strings.HasPrefix(t, "}") && !strings.HasPrefix(t, "case ") && !strings.HasPrefix(t, "default:") && !jsNamedBody.MatchString(t) {
			found = append(found, offlineFinding("legacy.quality.dead-code", "unreachable-statement", "medium", f.path, i+1, "Statement follows an unconditional return or throw in this block."))
		}
		returned = -1
		if terminalStatement.MatchString(t) && !strings.HasSuffix(previous, ")") && previous != "else" {
			returned = indent
		}
		previous = t
		if current == nil {
			if parts := jsNamedBody.FindStringSubmatch(t); parts != nil {
				current = &fn{name: parts[1], line: i + 1, indent: indent}
			}
			continue
		}
		if indent == current.indent && (t == "}" || t == "};") {
			if len(current.body) >= 4 {
				body := strings.Join(current.body, "\n")
				if first, ok := bodies[body]; ok && first.name != current.name {
					found = append(found, offlineFinding("legacy.quality.duplication", "duplicate-function-body", "low", f.path, first.line, fmt.Sprintf("%s and %s at line %d have identical bodies.", first.name, current.name, current.line)))
				} else {
					bodies[body] = *current
				}
			}
			current = nil
		} else {
			current.body = append(current.body, t)
		}
	}
	return found
}

func pinnedDependencyRules(f repoFile) []ToolFinding {
	var pkg struct{ Dependencies, DevDependencies map[string]string }
	if json.Unmarshal([]byte(f.text), &pkg) != nil {
		return nil
	}
	// Historical offline policy, never a substitute for current database checks.
	var found []ToolFinding
	for _, rule := range []struct {
		name    string
		minimum [3]int
	}{{"lodash", [3]int{4, 17, 21}}, {"minimist", [3]int{1, 2, 6}}} {
		for _, deps := range []map[string]string{pkg.Dependencies, pkg.DevDependencies} {
			version := deps[rule.name]
			if !pinnedNodeVersion.MatchString(version) {
				continue
			}
			for j, part := range strings.Split(version, ".") {
				v, err := strconv.Atoi(part)
				if err != nil || v > rule.minimum[j] {
					break
				}
				if v == rule.minimum[j] {
					continue
				}
				needle := regexp.MustCompile(`"` + rule.name + `"\s*:\s*"` + regexp.QuoteMeta(version) + `"`)
				if offset := needle.FindStringIndex(f.text); offset != nil {
					found = append(found, offlineFinding("legacy.security.node-dependencies", "dependency-below-policy", "high", f.path, repoLineOf(f.text, offset[0]), rule.name+" "+version+" is below the offline dependency policy floor. Check the current advisory report."))
				}
				break
			}
		}
	}
	return found
}

func scanOfflineSignals(in toolPlanInput) []ToolFinding {
	type limit struct {
		file, value string
		line        int
	}
	code, docs := map[string][]limit{}, map[string][]limit{}
	var found []ToolFinding
	for _, f := range in.repoTexts(func(p string) bool {
		return path.Base(p) == "package.json" || strings.EqualFold(path.Base(p), "README.md") || repoSet("js", "ts", "mts", "cts", "mjs", "cjs", "tsx", "jsx")[repoExt(p)]
	}) {
		dir := path.Dir(f.path)
		switch {
		case path.Base(f.path) == "package.json":
			found = append(found, pinnedDependencyRules(f)...)
		case strings.EqualFold(path.Base(f.path), "README.md"):
			for _, loc := range retryClaim.FindAllStringSubmatchIndex(f.text, -1) {
				docs[dir] = append(docs[dir], limit{f.path, f.text[loc[2]:loc[3]], repoLineOf(f.text, loc[2])})
			}
		default:
			found = append(found, literalRules(f)...)
			for _, loc := range retryValue.FindAllStringSubmatchIndex(f.text, -1) {
				code[dir] = append(code[dir], limit{f.path, f.text[loc[2]:loc[3]], repoLineOf(f.text, loc[2])})
			}
		}
	}
	for dir, claims := range docs {
		if len(code[dir]) != 1 || len(claims) != 1 {
			continue
		}
		c, d := code[dir][0], claims[0]
		if c.value != d.value {
			found = append(found, offlineFinding("docs.contract", "retry-limit-drift", "medium", c.file, c.line,
				fmt.Sprintf("MAX_RETRIES is %s. %s:%d documents %s retries.", c.value, d.file, d.line, d.value)))
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].ID < found[j].ID })
	return uniqueFindingIDs(found)
}

// AppendOfflineSignals attaches findings to existing rows without promoting
// an incomplete scanner, gate result or candidate review to CHECKED.
func AppendOfflineSignals(root string, files FrozenFiles, rows []CheckRow, findings []ToolFinding) []ToolFinding {
	in := toolPlanInput{Root: root, Has: map[string]bool{}, digests: map[string]string{}, unread: map[string]string{}}
	for _, f := range files.Files {
		if !f.readable() && f.Path != gitleaksIgnoreFile {
			continue
		}
		in.Paths = append(in.Paths, f.Path)
		in.Has[f.Path] = true
		in.digests[f.Path] = f.Digest
	}
	known := acknowledgedSecrets(in)
	hits := slices.DeleteFunc(scanOfflineSignals(in), func(f ToolFinding) bool {
		return f.Check == "security.credentials" && known[f.Location]
	})
	count := map[string]int{}
	for i, f := range hits {
		hits[i] = capTestFinding(f)
		count[f.Check]++
	}
	for i, r := range rows {
		if count[r.ID] == 0 {
			continue
		}
		rows[i].Findings += count[r.ID]
		if r.Status == CheckNA {
			rows[i].Status = CheckGap
			rows[i].Reason = "A source rule found a matching input outside the primary scanner's scope."
			rows[i].Gaps = []string{"scanner-input-excluded:" + r.ID}
			rows[i].Rerun = "legion audit " + FolderToken
		}
	}
	return append(findings, hits...)
}
