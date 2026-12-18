package gatetools

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Library manifest constants (skill-library/tools/manifest.py).
var (
	LibDomains    = []string{"core", "engineering", "design", "writing", "research", "marketing", "operations"}
	LibTiers      = []string{"always", "domain", "paths", "user-only", "alias"}
	libTopKeys    = []string{"name", "description", "disable-model-invocation", "paths", "allowed-tools", "argument-hint", "context", "agent", "metadata"}
	libLegionKeys = []string{"domain", "tier", "triggers", "roles", "alias_of", "version", "effects", "host_requirements", "phone_capable"}
	libLibraryKey = []string{"version", "effects", "host_requirements", "phone_capable"}
	// LibAliases maps an alias command to its library skill.
	LibAliases = map[string]string{"debugger": "debug", "dispatch": "build", "tasklist": "plan", "delivery": "commit", "gotchas": "learn"}
	// LibCommands are the ten agent commands.
	LibCommands = []string{"alchemist", "oracle", "council", "watchdog", "wake", "debugger", "dispatch", "tasklist", "delivery", "gotchas"}
	// LibRoleNames are the ten roster roles.
	LibRoleNames = []string{"legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle", "council", "sentry", "arcane", "guard"}
	// LibVisibilities are the accepted package visibilities.
	LibVisibilities = []string{"unconfirmed", "public", "private"}
	libCodeExt      = []string{".js", ".mjs", ".cjs", ".ts", ".py", ".sh", ".ps1", ".cmd"}
	libSkipNames    = []string{".DS_Store", "Thumbs.db"}
	libSkipDirs     = []string{"__pycache__"}
	libSkipExt      = []string{".pyc"}
)

const (
	libSkillBodyLimit = 6144
	libDefaultVersion = "1.0.1"
)

var (
	libVersionRE = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

	libReleaseVersionRE = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9a-z-]+(\.[0-9a-z-]+)*)?$`)
	libKebabRE          = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	libNameRE           = regexp.MustCompile(`^[a-z0-9-]+$`)
	libToolRE           = regexp.MustCompile(`^([A-Z][A-Za-z0-9_]*(\(.*\))?|mcp__[A-Za-z0-9_-]+__[A-Za-z0-9_*-]+)$`)
	libIntRE            = regexp.MustCompile(`^-?[0-9]+$`)
	libKeyLineRE        = regexp.MustCompile(`^([A-Za-z0-9_-]+):(?:\s+(.*))?$`)
)

// LibFlavor selects the differences between skill-library/tools/manifest.py
// and tools/library/manifest.py.
type LibFlavor struct {
	LGTools         []string
	ReleaseVersion  func(root string) string
	Visibility      func(root string) string
	FixedVisibility string
}

func libPackageSettings(root string) map[string]any {
	text, err := ReadText(filepath.Join(root, "package.json"))
	if err != nil {
		return map[string]any{}
	}
	v, err := ParseJSON(text)
	if err != nil {
		return map[string]any{}
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func libVersionFromJSON(root, rel string) string {
	text, err := ReadText(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return libDefaultVersion
	}
	v, err := ParseJSON(text)
	if err != nil {
		return libDefaultVersion
	}
	if m, ok := v.(map[string]any); ok {
		if s, ok := m["version"].(string); ok && libReleaseVersionRE.MatchString(s) {
			return s
		}
	}
	return libDefaultVersion
}

// LibFlavorSkillLibrary is skill-library/tools/manifest.py.
var LibFlavorSkillLibrary = &LibFlavor{
	LGTools: []string{
		"lg-brand-identity", "lg-ci", "lg-conflicts", "lg-council", "lg-ctx", "lg-decide", "lg-designer", "lg-doctor",
		"lg-files", "lg-foundation", "lg-guard", "lg-handoff", "lg-hotspots", "lg-hunks", "lg-install", "lg-mobile-build",
		"lg-orders", "lg-qa", "lg-risk", "lg-route", "lg-seo", "lg-squeeze", "lg-stats", "lg-task", "lg-verify",
	},
	ReleaseVersion: func(root string) string {
		if s, ok := libPackageSettings(root)["version"].(string); ok && libReleaseVersionRE.MatchString(s) {
			return s
		}
		return libDefaultVersion
	},
	Visibility: func(root string) string {
		if s, ok := libPackageSettings(root)["visibility"].(string); ok && libContains(LibVisibilities, s) {
			return s
		}
		return "unconfirmed"
	},
}

// LibFlavorTools is tools/library/manifest.py, the loader generate.py uses.
var LibFlavorTools = &LibFlavor{
	LGTools: []string{
		"lg-verify", "lg-task", "lg-install", "lg-guard", "lg-orders", "lg-decide", "lg-doctor",
		"lg-designer", "lg-qa", "lg-council", "lg-foundation", "lg-brand-identity", "lg-seo", "lg-mobile-build", "lg-route",
	},
	ReleaseVersion:  func(root string) string { return libVersionFromJSON(root, "release/version.json") },
	FixedVisibility: "public",
}

func libContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func libHasSuffix(s string, suffixes []string) bool {
	for _, x := range suffixes {
		if strings.HasSuffix(s, x) {
			return true
		}
	}
	return false
}

// pyExt is os.path.splitext(name)[1].
func pyExt(name string) string {
	base := name
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	trimmed := strings.TrimLeft(base, ".")
	i := strings.LastIndex(trimmed, ".")
	if i < 0 {
		return ""
	}
	return trimmed[i:]
}

// LibSplitFlow splits a flow list on top-level commas.
func LibSplitFlow(text string) []string {
	var items []string
	var cur strings.Builder
	depth := 0
	var quote rune
	for _, ch := range text {
		switch {
		case quote != 0:
			cur.WriteRune(ch)
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
			cur.WriteRune(ch)
		case ch == '[':
			depth++
			cur.WriteRune(ch)
		case ch == ']':
			depth--
			cur.WriteRune(ch)
		case ch == ',' && depth == 0:
			items = append(items, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteRune(ch)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		items = append(items, strings.TrimSpace(cur.String()))
	}
	return items
}

// LibParseScalar parses one frontmatter scalar.
func LibParseScalar(v string) (any, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "null" || v == "~" {
		return nil, nil
	}
	if v == "true" {
		return true, nil
	}
	if v == "false" {
		return false, nil
	}
	if libIntRE.MatchString(v) {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, err
		}
		return n, nil
	}
	switch v[0] {
	case '"':
		var s string
		if err := json.Unmarshal([]byte(v), &s); err != nil {
			return nil, err
		}
		return s, nil
	case '\'':
		if len(v) < 2 || !strings.HasSuffix(v, "'") {
			return nil, errors.New("unterminated quote: " + v)
		}
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'"), nil
	case '[':
		if !strings.HasSuffix(v, "]") {
			return nil, errors.New("unterminated list: " + v)
		}
		items := []any{}
		for _, x := range LibSplitFlow(v[1 : len(v)-1]) {
			item, err := LibParseScalar(x)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	}
	if strings.Contains(v, ": ") || strings.Contains(v, " #") || strings.HasSuffix(v, ":") {
		return nil, errors.New("unquoted scalar needs quotes: " + v)
	}
	return v, nil
}

type libStackItem struct {
	indent int
	node   map[string]any
}

// LibParseYAML parses the restricted frontmatter YAML the library uses.
func LibParseYAML(text string) (map[string]any, error) {
	root := map[string]any{}
	stack := []libStackItem{{-1, root}}
	for _, raw := range strings.Split(text, "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if strings.Contains(raw, "\t") {
			return nil, errors.New("tab in frontmatter")
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		m := libKeyLineRE.FindStringSubmatch(strings.TrimSpace(raw))
		if m == nil {
			return nil, errors.New("bad frontmatter line: " + strings.TrimSpace(raw))
		}
		for stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1].node
		key, rest := m[1], m[2]
		if _, dup := parent[key]; dup {
			return nil, errors.New("duplicate key " + key)
		}
		if strings.TrimSpace(rest) == "" {
			child := map[string]any{}
			parent[key] = child
			stack = append(stack, libStackItem{indent, child})
		} else {
			val, err := LibParseScalar(rest)
			if err != nil {
				return nil, err
			}
			parent[key] = val
		}
	}
	return root, nil
}

// LibNormalize turns CRLF into LF for text data, as manifest.normalize does.
func LibNormalize(data []byte) []byte {
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	for _, b := range head {
		if b == 0 {
			return data
		}
	}
	return []byte(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

// LibFile is one entry of a skill's file list.
type LibFile struct {
	Path   string
	Sha256 string
	Size   int
	Role   string
}

// LibFilesDigest is files_digest: sorted by path, NUL, hash, line feed.
func LibFilesDigest(files []LibFile) string {
	sorted := append([]LibFile{}, files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	var sb strings.Builder
	for _, f := range sorted {
		sb.WriteString(f.Path + "\x00" + f.Sha256 + "\n")
	}
	return SHA256Text(sb.String())
}

func libListFiles(folder string, errs *[]string, label string) [][2]string {
	var out [][2]string
	var walk func(dir string)
	walk = func(dir string) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		sort.Slice(ents, func(i, j int) bool { return ents[i].Name() < ents[j].Name() })
		for _, e := range ents {
			full := filepath.Join(dir, e.Name())
			rel := RelSlash(folder, full)
			info, err := os.Lstat(full)
			if err != nil {
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 {
				*errs = append(*errs, fmt.Sprintf("C02-R15 %s: symbolic link %s", label, rel))
				continue
			}
			if info.IsDir() {
				if !libContains(libSkipDirs, e.Name()) {
					walk(full)
				}
				continue
			}
			if libContains(libSkipNames, e.Name()) || libHasSuffix(e.Name(), libSkipExt) {
				continue
			}
			out = append(out, [2]string{rel, full})
		}
	}
	walk(folder)
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// LibViolation is a (rule, message) pair from check_skill.
type LibViolation struct{ Rule, Msg string }

func libIsStrList(v any) bool { return IsStrList(v) }

func libStrs(v any) []string {
	l, _ := v.([]any)
	out := make([]string, 0, len(l))
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// LibCheckSkill validates a SKILL.md against C02-R01 to C02-R15.
func LibCheckSkill(text, folder, kind string, knownTools map[string]bool) ([]LibViolation, map[string]any) {
	var v []LibViolation
	add := func(rule, msg string) { v = append(v, LibViolation{rule, msg}) }
	front, body := SplitFrontmatter(text)
	if strings.TrimSpace(front) == "" {
		add("C02-R02", "no frontmatter")
		return v, nil
	}
	fm, err := LibParseYAML(front)
	if err != nil {
		add("C02-R02", "frontmatter does not parse: "+err.Error())
		return v, nil
	}
	nameV, hasName := fm["name"]
	name, nameIsStr := nameV.(string)
	if !nameIsStr || name != folder || !libNameRE.MatchString(name) {
		if !hasName {
			nameV = nil
		}
		add("C02-R01", fmt.Sprintf("name %s is not folder %s in [a-z0-9-]", PyRepr(nameV), PyRepr(folder)))
	}
	desc, descIsStr := fm["description"].(string)
	var legion map[string]any
	if meta, ok := fm["metadata"].(map[string]any); ok {
		legion, _ = meta["legion"].(map[string]any)
	}
	if !descIsStr || desc == "" {
		add("C02-R02", "description missing")
	}
	if legion == nil {
		add("C02-R02", "metadata.legion missing")
		legion = map[string]any{}
	}
	for _, key := range []string{"domain", "tier"} {
		if _, ok := legion[key]; !ok {
			add("C02-R02", "metadata.legion."+key+" missing")
		}
	}
	for _, key := range sortedKeys(fm) {
		if !libContains(libTopKeys, key) {
			add("C02-R03", "top-level key "+key)
		}
	}
	typed := []struct {
		key string
		ok  func(any) bool
	}{
		{"disable-model-invocation", func(x any) bool { _, ok := x.(bool); return ok }},
		{"paths", libIsStrList},
		{"allowed-tools", libIsStrList},
		{"argument-hint", func(x any) bool { _, ok := x.(string); return ok }},
		{"context", func(x any) bool { _, ok := x.(string); return ok }},
		{"agent", func(x any) bool { _, ok := x.(string); return ok }},
	}
	for _, t := range typed {
		if val, ok := fm[t.key]; ok && !t.ok(val) {
			add("C02-R03", t.key+" has the wrong type")
		}
	}
	if libIsStrList(fm["allowed-tools"]) {
		for _, tool := range libStrs(fm["allowed-tools"]) {
			if strings.HasPrefix(tool, "lg-") {
				if !knownTools[tool] {
					add("C02-R03", "allowed-tools "+tool+" is not an lg tool")
				}
			} else if !libToolRE.MatchString(tool) {
				add("C02-R03", "allowed-tools "+tool+" is not a tool name")
			}
		}
	}
	for _, key := range sortedKeys(legion) {
		if !libContains(libLegionKeys, key) {
			add("C02-R04", "metadata.legion."+key)
		}
	}
	if d, ok := legion["domain"]; ok {
		if ds, isStr := d.(string); !isStr || !libContains(LibDomains, ds) {
			add("C02-R04", "domain "+PyRepr(d))
		}
	}
	tier, _ := legion["tier"].(string)
	if t, ok := legion["tier"]; ok {
		if ts, isStr := t.(string); !isStr || !libContains(LibTiers, ts) {
			add("C02-R04", "tier "+PyRepr(t))
		}
	}
	if t, ok := legion["triggers"]; ok && !libIsStrList(t) {
		add("C02-R04", "triggers")
	}
	if r, ok := legion["roles"]; ok {
		bad := !libIsStrList(r)
		if !bad {
			for _, x := range libStrs(r) {
				if !libContains(LibRoleNames, x) {
					bad = true
				}
			}
		}
		if bad {
			add("C02-R04", "roles")
		}
	}
	aliasV, hasAlias := legion["alias_of"]
	aliasOf, aliasIsStr := aliasV.(string)
	if hasAlias {
		if _, ok := aliasV.(string); !ok {
			add("C02-R04", "alias_of")
		}
	}
	if descIsStr {
		limit := 140
		if tier == "always" {
			limit = 200
		}
		if n := utf8.RuneCountInString(desc); n > limit {
			add("C02-R05", fmt.Sprintf("description %d characters, limit %d", n, limit))
		}
	}
	if size := len(body); size > libSkillBodyLimit {
		add("C02-R06", fmt.Sprintf("body %d bytes, limit %d", size, libSkillBodyLimit))
	}
	dmi, _ := fm["disable-model-invocation"].(bool)
	if tier == "alias" {
		if !dmi {
			add("C02-R07", "alias without disable-model-invocation")
		}
		wantAlias, knownAlias := LibAliases[name]
		if !nameIsStr || !hasAlias || aliasV == nil || !aliasIsStr || !knownAlias || wantAlias != aliasOf {
			add("C02-R07", fmt.Sprintf("alias %s of %s is not in the alias set", PyRepr(fm["name"]), PyRepr(aliasV)))
		} else if strings.TrimSpace(body) != "Alias of `legion:"+aliasOf+"`. Load that skill." {
			add("C02-R07", "alias body is not the one line")
		}
	} else if hasAlias && aliasV != nil {
		add("C02-R07", "alias_of on a tier that is not alias")
	}
	paths := fm["paths"]
	if tier == "paths" {
		if l, ok := paths.([]any); !ok || len(l) == 0 {
			add("C02-R08", "tier paths without a paths list")
		}
	}
	if libIsStrList(paths) {
		for _, p := range libStrs(paths) {
			if strings.HasPrefix(p, "/") {
				add("C02-R08", "path "+p+" has a leading slash")
			}
		}
	}
	if tier == "user-only" && !dmi {
		add("C02-R09", "user-only without disable-model-invocation")
	}
	if kind == "library" {
		for _, key := range libLibraryKey {
			if _, ok := legion[key]; !ok {
				add("C02-R12", "metadata.legion."+key+" missing")
			}
		}
		if ver, ok := legion["version"]; ok {
			if vs, isStr := ver.(string); !isStr || !libVersionRE.MatchString(vs) {
				add("C02-R12", "version is not MAJOR.MINOR.PATCH")
			}
		}
		for _, key := range []string{"effects", "host_requirements"} {
			vals, ok := legion[key]
			if !ok {
				continue
			}
			good := libIsStrList(vals)
			if good {
				for _, x := range libStrs(vals) {
					if !libKebabRE.MatchString(x) {
						good = false
					}
				}
			}
			if !good {
				add("C02-R12", key+" is not a list of lowercase hyphenated strings")
			}
		}
		if pc, ok := legion["phone_capable"]; ok {
			if _, isBool := pc.(bool); !isBool {
				add("C02-R12", "phone_capable is not a boolean")
			}
		}
		if pc, _ := legion["phone_capable"].(bool); pc {
			procExec := libIsStrList(legion["effects"]) && libContains(libStrs(legion["effects"]), "process-exec")
			if procExec || Truthy(legion["host_requirements"]) {
				add("C02-R14", "phone_capable with process-exec or a host requirement")
			}
		}
	} else {
		for _, key := range libLibraryKey {
			if _, ok := legion[key]; ok {
				add("C02-R13", "agent command carries metadata.legion."+key)
			}
		}
	}
	return v, fm
}

func libFileMaps(files []LibFile, withRole bool) []any {
	out := make([]any, 0, len(files))
	for _, f := range files {
		if withRole {
			out = append(out, NewOMap("role", f.Role, "path", f.Path, "sha256", f.Sha256, "size", f.Size))
		} else {
			out = append(out, NewOMap("path", f.Path, "sha256", f.Sha256, "size", f.Size))
		}
	}
	return out
}

func libEntry(fm map[string]any, domain, folder string, files []LibFile) *OMap {
	meta, _ := fm["metadata"].(map[string]any)
	lg, _ := meta["legion"].(map[string]any)
	orList := func(m map[string]any, k string) any {
		if v, ok := m[k]; ok {
			return v
		}
		return []any{}
	}
	dmi := any(false)
	if v, ok := fm["disable-model-invocation"]; ok {
		dmi = v
	}
	return NewOMap(
		"id", fm["name"],
		"version", lg["version"],
		"path", "library/"+domain+"/"+folder,
		"digest", LibFilesDigest(files),
		"domain", lg["domain"],
		"tier", lg["tier"],
		"description", fm["description"],
		"paths", orList(fm, "paths"),
		"triggers", orList(lg, "triggers"),
		"roles", orList(lg, "roles"),
		"disable_model_invocation", dmi,
		"effects", lg["effects"],
		"host_requirements", lg["host_requirements"],
		"phone_capable", lg["phone_capable"],
		"files", libFileMaps(files, false),
	)
}

// LibKnownTools lists the lg tools a skill may name in allowed-tools.
func LibKnownTools(root string, f *LibFlavor) map[string]bool {
	tools := map[string]bool{}
	for _, t := range f.LGTools {
		tools[t] = true
	}
	if ents, err := os.ReadDir(filepath.Join(root, "bin")); err == nil {
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), "lg-") {
				tools[e.Name()] = true
			}
		}
	}
	return tools
}

func libIsSymlink(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&os.ModeSymlink != 0
}

func libReadText(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return string(LibNormalize(b)), nil
}

func libScanLibrary(root string, f *LibFlavor, errs *[]string, warnings *[]string) ([]*OMap, map[string]string) {
	lib := filepath.Join(root, "library")
	var entries []*OMap
	names := map[string]string{}
	if !isDir(lib) {
		*errs = append(*errs, "C02-R10 library/ does not exist")
		return entries, names
	}
	known := LibKnownTools(root, f)
	for _, item := range sortedDir(lib) {
		itemName := item.Name()
		full := filepath.Join(lib, itemName)
		if libIsSymlink(full) {
			*errs = append(*errs, "C02-R15 library/"+itemName+" is a symbolic link")
			continue
		}
		if isFile(full) {
			if libContains(libCodeExt, pyExt(itemName)) {
				*errs = append(*errs, "C02-R15 library/"+itemName+" is an executable file")
			}
			continue
		}
		if itemName == "_shared" {
			for _, pair := range libListFiles(full, errs, "library/_shared") {
				rel := pair[0]
				if libContains(libCodeExt, pyExt(rel)) && !(strings.HasPrefix(rel, "assets/") || strings.Contains(rel, "/assets/")) {
					*errs = append(*errs, "C02-R15 library/_shared holds the executable file "+rel)
				}
			}
			continue
		}
		if !libContains(LibDomains, itemName) {
			*errs = append(*errs, "C02-R10 library/"+itemName+" is not a domain folder")
			continue
		}
		for _, subEnt := range sortedDir(full) {
			sub := subEnt.Name()
			folder := filepath.Join(full, sub)
			label := "library/" + itemName + "/" + sub
			if libIsSymlink(folder) {
				*errs = append(*errs, "C02-R15 "+label+" is a symbolic link")
				continue
			}
			if !isDir(folder) {
				if libContains(libCodeExt, pyExt(sub)) {
					*errs = append(*errs, "C02-R15 "+label+" is an executable file")
				}
				continue
			}
			skillPath := filepath.Join(folder, "SKILL.md")
			if !isFile(skillPath) {
				*errs = append(*errs, "C02-R10 "+label+" has no SKILL.md")
				continue
			}
			var files []LibFile
			hasRights := false
			for _, pair := range libListFiles(folder, errs, label) {
				data, err := os.ReadFile(pair[1])
				if err != nil {
					continue
				}
				data = LibNormalize(data)
				files = append(files, LibFile{Path: pair[0], Sha256: SHA256Hex(data), Size: len(data)})
				if pair[0] == "RIGHTS.json" {
					hasRights = true
				}
				if libContains(libCodeExt, pyExt(pair[0])) && !(strings.HasPrefix(pair[0], "assets/") || strings.Contains(pair[0], "/assets/")) {
					*errs = append(*errs, fmt.Sprintf("C02-R15 %s holds the executable file %s", label, pair[0]))
				}
			}
			text, err := libReadText(skillPath)
			if err != nil {
				*errs = append(*errs, "C02-R02 "+label+": "+err.Error())
				continue
			}
			problems, fm := LibCheckSkill(text, sub, "library", known)
			for _, p := range problems {
				*errs = append(*errs, fmt.Sprintf("%s %s: %s", p.Rule, label, p.Msg))
			}
			if fm == nil || len(problems) > 0 {
				continue
			}
			meta, _ := fm["metadata"].(map[string]any)
			lg, _ := meta["legion"].(map[string]any)
			if lg["domain"] != any(itemName) {
				*errs = append(*errs, fmt.Sprintf("C02-R10 %s: domain %s is not the folder domain %s", label, PyRepr(lg["domain"]), PyRepr(itemName)))
				continue
			}
			skillName, _ := fm["name"].(string)
			if prev, dup := names[skillName]; dup {
				*errs = append(*errs, fmt.Sprintf("C02-R01 %s: name %s is also used by %s", label, skillName, prev))
				continue
			}
			names[skillName] = label
			if hasRights {
				*warnings = append(*warnings, skillName)
			}
			entries = append(entries, libEntry(fm, itemName, sub, files))
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Str("id") < entries[j].Str("id") })
	return entries, names
}

// LibScanCommands checks the agent commands under skills/.
func LibScanCommands(root string, f *LibFlavor, errs *[]string, names map[string]string) {
	base := filepath.Join(root, "skills")
	if !isDir(base) {
		return
	}
	known := LibKnownTools(root, f)
	for _, ent := range sortedDir(base) {
		sub := ent.Name()
		folder := filepath.Join(base, sub)
		skillPath := filepath.Join(folder, "SKILL.md")
		if libIsSymlink(folder) {
			*errs = append(*errs, "C02-R15 skills/"+sub+" is a symbolic link")
			continue
		}
		if !isFile(skillPath) {
			continue
		}
		label := "skills/" + sub
		if !libContains(LibCommands, sub) {
			*errs = append(*errs, "C02-R13 "+label+" is not an agent command")
			continue
		}
		text, err := libReadText(skillPath)
		if err != nil {
			*errs = append(*errs, "C02-R02 "+label+": "+err.Error())
			continue
		}
		problems, fm := LibCheckSkill(text, sub, "command", known)
		for _, p := range problems {
			*errs = append(*errs, fmt.Sprintf("%s %s: %s", p.Rule, label, p.Msg))
		}
		if fm != nil {
			if skillName, ok := fm["name"].(string); ok {
				if prev, dup := names[skillName]; dup {
					*errs = append(*errs, fmt.Sprintf("C02-R01 %s: name %s is also used by %s", label, skillName, prev))
				} else {
					names[skillName] = label
				}
			}
		}
	}
}

// uniqueSorted returns the sorted set of strings.
func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// LibOptions are the overrides of build_manifest.
type LibOptions struct{ Version, SourceCommit, Visibility string }

// LibBuildManifest builds the library manifest of root.
func LibBuildManifest(root string, f *LibFlavor, opt LibOptions) (*OMap, []string, []string) {
	var errs, warnings []string
	entries, names := libScanLibrary(root, f, &errs, &warnings)
	LibScanCommands(root, f, &errs, names)
	if len(errs) > 0 {
		return nil, nil, uniqueSorted(errs)
	}
	version := opt.Version
	if version == "" {
		version = f.ReleaseVersion(root)
	}
	var source any
	if opt.SourceCommit != "" {
		source = opt.SourceCommit
	}
	pkg := NewOMap("kind", "skill-library", "name", "legion-skills", "version", version, "source_commit", source)
	if f.Visibility != nil {
		vis := opt.Visibility
		if vis == "" {
			vis = f.Visibility(root)
		}
		pkg.Set("visibility", vis)
	} else {
		pkg.Set("visibility", f.FixedVisibility)
	}
	pkg.Set("stand_in", "membrane-library-format")
	list := make([]any, len(entries))
	for i, e := range entries {
		list[i] = e
	}
	manifest := NewOMap(
		"schema", 1,
		"package", pkg,
		"compat", NewOMap("manifest_schema", 1, "min_host_schema", nil),
		"skills", list,
	)
	sort.Strings(warnings)
	return manifest, warnings, nil
}

// LibRender renders a manifest as manifest.render does.
func LibRender(m any) []byte { return []byte(DumpIndent(m, 2) + "\n") }

// SkillManifest is `legion-dev skill-manifest`, the port of
// skill-library/tools/manifest.py.
func SkillManifest(repo string, args []string, out, errOut io.Writer) int {
	root := filepath.Join(repo, "skill-library")
	outPath := ""
	check := false
	var opt LibOptions
	for i := 0; i < len(args); i++ {
		flag := args[i]
		value := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		ok := true
		switch flag {
		case "--root":
			var v string
			v, ok = value()
			if ok {
				root, _ = filepath.Abs(v)
			}
		case "--out":
			outPath, ok = value()
		case "--check":
			check = true
		case "--version":
			opt.Version, ok = value()
		case "--source-commit":
			opt.SourceCommit, ok = value()
		case "--visibility":
			opt.Visibility, ok = value()
			if ok && !libContains(LibVisibilities, opt.Visibility) {
				fmt.Fprintf(errOut, "skill-manifest: invalid --visibility %q\n", opt.Visibility)
				return 2
			}
		default:
			fmt.Fprintf(errOut, "skill-manifest: unrecognized arguments: %s\n", flag)
			return 2
		}
		if !ok {
			fmt.Fprintf(errOut, "skill-manifest: %s expects an argument\n", flag)
			return 2
		}
	}
	if outPath == "" {
		outPath = filepath.Join(root, "library", "manifest.json")
	}
	manifest, warnings, errs := LibBuildManifest(root, LibFlavorSkillLibrary, opt)
	if len(errs) > 0 {
		for _, line := range errs {
			fmt.Fprintln(errOut, line)
		}
		fmt.Fprintf(errOut, "%d library error(s)\n", len(errs))
		return 1
	}
	data := LibRender(manifest)
	if len(warnings) > 0 {
		fmt.Fprintf(errOut, "rights not confirmed (C02-R16): %s\n", strings.Join(warnings, ", "))
	}
	count := 0
	if l, ok := manifest.vals["skills"].([]any); ok {
		count = len(l)
	}
	if check {
		current, err := os.ReadFile(outPath)
		if err != nil || string(current) != string(data) {
			fmt.Fprintf(errOut, "library manifest is out of date: %s\n", Slash(outPath))
			return 1
		}
		fmt.Fprintf(out, "library manifest ok (%d skills)\n", count)
		return 0
	}
	if err := writeFileAtomic(outPath, data); err != nil {
		fmt.Fprintf(errOut, "skill-manifest: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "wrote %s (%d skills)\n", Slash(outPath), count)
	return 0
}

// writeFileAtomic writes data through a temporary file and renames it.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
