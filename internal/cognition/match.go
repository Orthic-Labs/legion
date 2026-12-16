package cognition

import (
	"path"
	"regexp"
	"strings"
)

var versionCue = regexp.MustCompile(`(?i)\bv?\d+\.\d+(?:\.\d+)?\b`)
var cueWord = regexp.MustCompile(`(?i)\b(?:upgrade|migrate|bump|deprecated|breaking|latest)\b`)

func isWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func hasToken(s, tok string) bool {
	if tok == "" {
		return false
	}
	from := 0
	for {
		i := strings.Index(s[from:], tok)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(tok)
		before := i == 0 || !(isWordByte(s[i-1]) || s[i-1] == '-')
		after := end >= len(s) || !(isWordByte(s[end]) || s[end] == '-')
		if after && end+1 < len(s) && s[end] == '.' && isWordByte(s[end+1]) {
			after = false
		}
		if before && after {
			return true
		}
		from = i + 1
	}
}

func nameTokens(d Dep) []string {
	toks := []string{d.Name}
	if d.Alias != "" {
		toks = append(toks, d.Alias)
	}
	if d.Ecosystem == "go" {
		if f := goFinal(d.Name); len(f) >= 4 {
			toks = append(toks, f)
		}
	}
	return toks
}

func HasCue(prompt string) bool {
	if len(prompt) > maxText {
		prompt = prompt[:maxText]
	}
	return versionCue.MatchString(prompt) || cueWord.MatchString(prompt)
}

func (ix Index) Named(prompt string) []Dep {
	if len(prompt) > maxText {
		prompt = prompt[:maxText]
	}
	if !HasCue(prompt) {
		return nil
	}
	low := strings.ToLower(prompt)
	var out []Dep
	for _, d := range ix.Deps {
		for _, t := range nameTokens(d) {
			if hasToken(low, strings.ToLower(t)) {
				out = append(out, d)
				break
			}
		}
	}
	return out
}

var goImportLine = regexp.MustCompile(`^\s*(?:import\s+)?(?:[A-Za-z_.]\w*\s+)?"([^"\s]+)"\s*(?://.*)?$`)
var rsUse = regexp.MustCompile(`(?m)^\s*(?:pub(?:\([^)]*\))?\s+)?use\s+(?:::)?([A-Za-z_]\w*)`)
var rsExtern = regexp.MustCompile(`(?m)^\s*extern\s+crate\s+([A-Za-z_]\w*)`)
var jsSpec = regexp.MustCompile(`(?:\bfrom\s*|\brequire\s*\(\s*|\bimport\s*\(\s*|\bimport\s+)['"]([^'"\n]+)['"]`)

func jsPkgName(spec string) string {
	if spec == "" || spec[0] == '.' || spec[0] == '/' || strings.HasPrefix(spec, "node:") {
		return ""
	}
	parts := strings.Split(spec, "/")
	if spec[0] == '@' {
		if len(parts) < 2 {
			return ""
		}
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

func (ix Index) Imported(rel, text string) []Dep {
	if len(text) > maxText {
		text = text[:maxText]
	}
	rel = strings.ReplaceAll(rel, "\\", "/")
	var out []Dep
	seen := map[int]bool{}
	add := func(i int) {
		if !seen[i] {
			seen[i] = true
			out = append(out, ix.Deps[i])
		}
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".go":
		for _, line := range strings.Split(text, "\n") {
			m := goImportLine.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			if i, ok := ix.goIndexByPath(m[1]); ok {
				add(i)
			}
		}
	case ".rs":
		for _, re := range []*regexp.Regexp{rsUse, rsExtern} {
			for _, m := range re.FindAllStringSubmatch(text, -1) {
				if i, ok := ix.crateIndex(m[1]); ok {
					add(i)
				}
			}
		}
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
		for _, m := range jsSpec.FindAllStringSubmatch(text, -1) {
			if i, ok := ix.npmIndex(jsPkgName(m[1])); ok {
				add(i)
			}
		}
	}
	return out
}

func (ix Index) goIndexByPath(p string) (int, bool) {
	best, bestLen := -1, 0
	for i, d := range ix.Deps {
		if d.Ecosystem != "go" {
			continue
		}
		if (p == d.Name || strings.HasPrefix(p, d.Name+"/")) && len(d.Name) > bestLen {
			best, bestLen = i, len(d.Name)
		}
	}
	return best, best >= 0
}

func (ix Index) goIndexByQualifier(q string) (int, bool) {
	found := -1
	for i, d := range ix.Deps {
		if d.Ecosystem != "go" {
			continue
		}
		for _, f := range goFinals(d.Name) {
			if f == q {
				if found >= 0 && found != i {
					return -1, false
				}
				found = i
				break
			}
		}
	}
	return found, found >= 0
}

func (ix Index) crateIndex(seg string) (int, bool) {
	if seg == "" {
		return -1, false
	}
	for i, d := range ix.Deps {
		if d.Ecosystem != "cargo" {
			continue
		}
		if strings.ReplaceAll(d.Name, "-", "_") == seg || (d.Alias != "" && strings.ReplaceAll(d.Alias, "-", "_") == seg) {
			return i, true
		}
	}
	return -1, false
}

func (ix Index) npmIndex(name string) (int, bool) {
	if name == "" {
		return -1, false
	}
	for i, d := range ix.Deps {
		if d.Ecosystem == "npm" && d.Name == name {
			return i, true
		}
	}
	return -1, false
}
