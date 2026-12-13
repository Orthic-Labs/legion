package audit

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

var manifestPepName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*`)

// inventoryDependencies returns shallow, sorted, unique dependency names from
// a recognised manifest. Malformed or non-UTF-8 input produces an empty list.
func inventoryDependencies(fileName string, data []byte) []string {
	text := string(data)
	if !utf8.Valid(data) {
		return []string{}
	}
	names := map[string]bool{}
	key := func(s string) {
		s = strings.Trim(strings.TrimSpace(s), "\"'")
		s = strings.TrimSpace(s)
		if validDependencyKey(s) {
			names[s] = true
		}
	}
	coordinate := func(group, artifact string) {
		if validDependencyKey(group) && validDependencyKey(artifact) {
			names[group+":"+artifact] = true
		}
	}
	switch fileName {
	case "package.json":
		var v map[string]json.RawMessage
		if json.Unmarshal(data, &v) == nil {
			for _, table := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
				var deps map[string]json.RawMessage
				if json.Unmarshal(v[table], &deps) != nil {
					continue
				}
				for name := range deps {
					names[name] = true
				}
			}
		}
	case "Cargo.toml":
		cargoManifestNames(text, key)
	case "pyproject.toml":
		pyprojectManifestNames(text, key)
	case "go.mod":
		goModManifestNames(text, func(name string) { names[name] = true })
	case "Package.swift":
		for _, m := range regexp.MustCompile(`url:\s*"([^"]+)"`).FindAllStringSubmatch(text, -1) {
			name := strings.TrimRight(m[1], "/")
			name = name[strings.LastIndex(name, "/")+1:]
			for strings.HasSuffix(name, ".git") {
				name = strings.TrimSuffix(name, ".git")
			}
			if name != "" {
				names[name] = true
			}
		}
		for _, m := range regexp.MustCompile(`\.product\(\s*name:\s*"([^"]+)"`).FindAllStringSubmatch(text, -1) {
			names[m[1]] = true
		}
	case "pom.xml":
		for _, m := range regexp.MustCompile(`(?s)<(?:dependency|parent)>(.*?)</(?:dependency|parent)>`).FindAllStringSubmatch(text, -1) {
			g := regexp.MustCompile(`<groupId>\s*([^<\s]+)\s*</groupId>`).FindStringSubmatch(m[1])
			a := regexp.MustCompile(`<artifactId>\s*([^<\s]+)\s*</artifactId>`).FindStringSubmatch(m[1])
			if len(g) > 1 && len(a) > 1 {
				coordinate(g[1], a[1])
			}
		}
	case "build.gradle", "build.gradle.kts":
		for _, m := range regexp.MustCompile(`(?m)^\s*(?:implementation|api|compile|compileOnly|runtimeOnly|testImplementation)\s*\(?\s*["']([^"':\s]+):([^"':\s]+)`).FindAllStringSubmatch(text, -1) {
			coordinate(m[1], m[2])
		}
		for _, m := range regexp.MustCompile(`(?m)(?:\bid\s*\(?\s*|apply\s+plugin:\s*)["']([^"'\s]+)["']`).FindAllStringSubmatch(text, -1) {
			key(m[1])
		}
	case "Gemfile":
		for _, m := range regexp.MustCompile(`(?m)^\s*gem\s*\(?\s*["']([^"']+)["']`).FindAllStringSubmatch(text, -1) {
			key(m[1])
		}
	case "mix.exs":
		for _, m := range regexp.MustCompile(`\{\s*:([A-Za-z][A-Za-z0-9_]*)\s*,`).FindAllStringSubmatch(text, -1) {
			key(m[1])
		}
	case "pubspec.yaml":
		pubspecManifestNames(text, key)
	case "requirements.txt":
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
			if line != "" && !strings.HasPrefix(line, "-") && !strings.Contains(line, "://") {
				m := manifestPepName.FindString(line)
				key(m)
			}
		}
	}
	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func validDependencyKey(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c == '-' || c == '_' || c == '.' || c == '/' || c == '@' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return false
		}
	}
	return true
}
func cargoManifestNames(text string, add func(string)) {
	in := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			h := strings.Trim(line, "[] ")
			in = false
			for _, k := range []string{"dependencies", "dev-dependencies", "build-dependencies"} {
				if h == k || strings.HasSuffix(h, "."+k) {
					in = true
				}
				if strings.HasPrefix(h, k+".") {
					add(strings.TrimPrefix(h, k+"."))
				} else if _, rest, ok := strings.Cut(h, "."+k+"."); ok {
					add(rest)
				}
			}
			continue
		}
		if in && !strings.HasPrefix(line, "#") {
			if p := strings.Index(line, "="); p >= 0 {
				add(strings.Split(strings.TrimSpace(line[:p]), ".")[0])
			}
		}
	}
}
func goModManifestNames(text string, add func(string)) {
	block := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "//", 2)[0])
		if block {
			if line == ")" {
				block = false
			} else if f := strings.Fields(line); len(f) > 0 {
				add(f[0])
			}
			continue
		}
		if strings.HasPrefix(line, "require") {
			r := strings.TrimSpace(strings.TrimPrefix(line, "require"))
			if strings.HasPrefix(r, "(") {
				block = true
			} else if f := strings.Fields(r); len(f) > 0 {
				add(f[0])
			}
		}
	}
}
func pyprojectManifestNames(text string, add func(string)) {
	section, collecting := "", false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && !collecting {
			section = strings.Trim(line, "[] ")
			continue
		}
		array := section == "project.optional-dependencies" || section == "dependency-groups"
		starts := section == "project" && !collecting && strings.TrimSpace(strings.SplitN(line, "=", 2)[0]) == "dependencies" && strings.Contains(line, "=")
		if starts || collecting || array {
			body := line
			if starts {
				body = strings.SplitN(line, "=", 2)[1]
			}
			if !strings.Contains(body, "include-group") {
				var quote rune
				begin := 0
				for i, c := range body {
					if quote == 0 {
						if c == '"' || c == 39 {
							quote = c
							begin = i + 1
						}
						continue
					}
					if c == quote {
						add(manifestPepName.FindString(strings.TrimSpace(body[begin:i])))
						quote = 0
					}
				}
			}
			if starts || collecting {
				collecting = !strings.HasSuffix(strings.TrimRight(strings.TrimSpace(body), ","), "]")
			}
		} else if strings.HasPrefix(section, "tool.poetry") && strings.HasSuffix(section, "dependencies") {
			if p := strings.Index(line, "="); p >= 0 {
				if name := strings.TrimSpace(strings.Trim(strings.TrimSpace(line[:p]), "\"'")); name != "python" {
					add(name)
				}
			}
		}
	}
}
func pubspecManifestNames(text string, add func(string)) {
	in := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if !strings.HasPrefix(line, " ") && strings.TrimSpace(line) != "" {
			in = strings.TrimSpace(line) == "dependencies:"
			continue
		}
		if in && strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			if p := strings.Index(line, ":"); p >= 2 {
				add(strings.TrimSpace(line[2:p]))
			}
		}
	}
}
