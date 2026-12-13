package devcli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const skillExportKind = "legion-skill-export"
const skillExportManifestKind = "legion-skill-export-manifest"

var skippedExportDirs = map[string]bool{"evals": true, "agents": true, "node_modules": true}
var budgetKeys = []string{"PRIMARY_DELIVERABLE", "SPECIALIST_REFS_MAX", "CHILD_AGENTS_MAX", "EXTERNAL_REQUESTS_MAX", "MAY_ADD_TASKS", "MAY_CALL_SKILLS", "REQUIRED_READS", "PRECEDENCE", "TERMINAL"}
var sixPartHeadings = []string{"## What it is for", "## When to use", "## Inputs it needs", "## Steps", "## What needs the user's yes", "## How to validate the result"}

type SkillExportConfig struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Kind          string               `json:"kind"`
	Description   string               `json:"description"`
	Hosts         map[string]SkillHost `json:"hosts"`
}
type SkillHost struct {
	DefaultOut          string             `json:"defaultOut"`
	PluginName          string             `json:"pluginName"`
	PluginDescription   string             `json:"pluginDescription"`
	Skills              []SkillExportEntry `json:"skills"`
	ProgramAlternatives []SkillAlternative `json:"programAlternatives"`
}
type SkillExportEntry struct {
	ID    string `json:"id"`
	Ready bool   `json:"ready"`
}
type SkillAlternative struct {
	Call        string `json:"call"`
	Replacement string `json:"replacement"`
}

func LoadSkillExportConfig(root string) (SkillExportConfig, error) {
	b, e := os.ReadFile(filepath.Join(root, "src", "registry", "skill-export.json"))
	if e != nil {
		return SkillExportConfig{}, e
	}
	var c SkillExportConfig
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&c); e != nil {
		return c, e
	}
	return c, ValidateSkillExportConfig(c)
}
func ValidateSkillExportConfig(c SkillExportConfig) error {
	if c.SchemaVersion != 1 {
		return fmt.Errorf("skill export: schemaVersion must be 1")
	}
	if c.Kind != skillExportKind {
		return fmt.Errorf("skill export: kind must be %q", skillExportKind)
	}
	if len(c.Hosts) == 0 {
		return fmt.Errorf("skill export: hosts must not be empty")
	}
	for host, h := range c.Hosts {
		if host == "" || h.DefaultOut == "" || h.PluginName == "" || h.PluginDescription == "" {
			return fmt.Errorf("skill export: host %q has missing required field", host)
		}
		seen := map[string]bool{}
		for _, s := range h.Skills {
			if s.ID == "" || seen[s.ID] {
				return fmt.Errorf("skill export: host %q repeats or omits skill", host)
			}
			seen[s.ID] = true
		}
		for _, a := range h.ProgramAlternatives {
			if a.Call == "" || a.Replacement == "" {
				return fmt.Errorf("skill export: host %q has incomplete program alternative", host)
			}
		}
	}
	return nil
}
func SerializeSkillExportConfig(c SkillExportConfig) ([]byte, error) {
	if e := ValidateSkillExportConfig(c); e != nil {
		return nil, e
	}
	return json.MarshalIndent(c, "", "  ")
}
func SkillExportHosts(c SkillExportConfig) []string {
	r := []string{}
	for x := range c.Hosts {
		r = append(r, x)
	}
	sort.Strings(r)
	return r
}

type exportUnit struct{ name, prefix, virtual, entry, description, exclude string }
type exportContext struct {
	root, host string
	units      []exportUnit
	cfg        SkillHost
	slash      map[string]bool
}
type exportTree map[string][]byte

func fm(t, key string) (string, bool) {
	if !strings.HasPrefix(t, "---\n") {
		return "", false
	}
	i := strings.Index(t, "\n---")
	if i < 0 {
		return "", false
	}
	lines := strings.Split(t[4:i], "\n")
	for n, l := range lines {
		if strings.HasPrefix(l, key+":") {
			value := strings.TrimSpace(strings.TrimPrefix(l, key+":"))
			if strings.HasPrefix(value, ">") || strings.HasPrefix(value, "|") {
				parts := make([]string, 0)
				for _, next := range lines[n+1:] {
					if strings.TrimSpace(next) == "" {
						continue
					}
					if strings.TrimLeftFunc(next, unicode.IsSpace) == next {
						break
					}
					parts = append(parts, strings.TrimSpace(next))
				}
				if strings.HasPrefix(value, ">") {
					return strings.Join(parts, " "), true
				}
				return strings.Join(parts, "\n"), true
			}
			if len(value) >= 2 && value[0] == value[len(value)-1] {
				switch value[0] {
				case '"':
					return strings.ReplaceAll(value[1:len(value)-1], "\\\"", "\""), true
				case '\'':
					return value[1 : len(value)-1], true
				}
			}
			return value, true
		}
	}
	return "", false
}
func fmList(t, key string) []string {
	i := strings.Index(t, "\n---")
	if i < 0 {
		i = len(t)
	}
	ls := strings.Split(t[:i], "\n")
	at := -1
	for n, l := range ls {
		if strings.HasPrefix(l, key+":") {
			at = n
			break
		}
	}
	if at < 0 {
		return nil
	}
	r := []string{}
	for _, l := range ls[at+1:] {
		x := strings.TrimSpace(l)
		if strings.HasPrefix(x, "- ") {
			r = append(r, strings.Trim(strings.TrimSpace(x[2:]), "\"'"))
		} else if x != "" {
			break
		}
	}
	return r
}
func readET(root, rel string) (string, error) {
	if !fs.ValidPath(rel) || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", fmt.Errorf("invalid skill source %q", rel)
	}
	repo, e := os.OpenRoot(root)
	if e != nil {
		return "", e
	}
	defer repo.Close()
	info, e := repo.Lstat(filepath.FromSlash(rel))
	if e != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("invalid skill source %q", rel)
	}
	b, e := fs.ReadFile(repo.FS(), rel)
	return strings.ReplaceAll(string(b), "\r\n", "\n"), e
}
func collectUnits(root, id string) ([]exportUnit, error) {
	manifest, e := os.ReadFile(filepath.Join(root, "skill-library", "library", "manifest.json"))
	if e != nil {
		return nil, e
	}
	var doc struct {
		Skills []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		} `json:"skills"`
	}
	if e = json.Unmarshal(manifest, &doc); e != nil {
		return nil, e
	}
	base := ""
	for _, item := range doc.Skills {
		if item.ID == id {
			base = strings.TrimPrefix(item.Path, "library/")
			break
		}
	}
	if base == "" || !fs.ValidPath(base) || strings.ContainsAny(base, "\\\\:") || !filepath.IsLocal(filepath.FromSlash(base)) {
		return nil, fmt.Errorf("skill-library/library/manifest.json: no skill %q", id)
	}
	entry := "skill-library/library/" + base + "/SKILL.md"
	t, e := readET(root, entry)
	if e != nil {
		return nil, e
	}
	d, ok := fm(t, "description")
	if !ok {
		return nil, fmt.Errorf("%s: missing description", entry)
	}
	virtual := "skills/" + id + "/"
	prefix := "skill-library/library/" + base + "/"
	u := []exportUnit{{id, prefix, virtual, entry, d, prefix + "specialists/"}}
	es, e := os.ReadDir(filepath.Join(root, filepath.FromSlash(prefix), "specialists"))
	if os.IsNotExist(e) {
		return u, nil
	}
	if e != nil {
		return nil, e
	}
	for _, x := range es {
		if !x.IsDir() {
			continue
		}
		g := fmt.Sprintf("%sspecialists/%s/GUIDE.md", prefix, x.Name())
		gt, e := readET(root, g)
		if e != nil {
			return nil, e
		}
		n, _ := fm(gt, "name")
		if n == "" {
			n = id + "-" + x.Name()
		}
		dd, ok := fm(gt, "description")
		if !ok {
			return nil, fmt.Errorf("%s: missing description", g)
		}
		u = append(u, exportUnit{n, fmt.Sprintf("%sspecialists/%s/", prefix, x.Name()), virtual + "specialists/" + x.Name() + "/", g, dd, ""})
	}
	return u, nil
}
func (u exportUnit) owns(p string) bool {
	if !strings.HasPrefix(p, u.prefix) || !strings.HasSuffix(p, ".md") || u.exclude != "" && strings.HasPrefix(p, u.exclude) {
		return false
	}
	for _, x := range strings.Split(p, "/") {
		if skippedExportDirs[x] {
			return false
		}
	}
	return true
}
func dest(u exportUnit, p string) string {
	if p == u.entry {
		return "SKILL.md"
	}
	return strings.TrimPrefix(p, u.prefix)
}
func norm(s string) (string, bool) {
	var p []string
	for _, x := range strings.Split(strings.ReplaceAll(s, "\\", "/"), "/") {
		if x == "" || x == "." {
			continue
		}
		if x == ".." {
			if len(p) == 0 {
				return "", false
			}
			p = p[:len(p)-1]
		} else {
			p = append(p, x)
		}
	}
	return strings.Join(p, "/"), true
}
func (c exportContext) resolve(cur, path string) (string, string, bool) {
	d := filepath.ToSlash(filepath.Dir(cur))
	cs := []string{d + "/" + path, path}
	for _, u := range c.units {
		if strings.HasPrefix(cur, u.prefix) {
			cs = append([]string{u.prefix + path}, cs...)
			break
		}
	}
	for _, x := range cs {
		n, ok := norm(x)
		if !ok {
			continue
		}
		actual := n
		for _, u := range c.units {
			if strings.HasPrefix(n, u.virtual) {
				actual = u.prefix + strings.TrimPrefix(n, u.virtual)
				break
			}
		}
		if strings.HasPrefix(n, "skills/_shared/") {
			actual = "skill-library/library/_shared/" + strings.TrimPrefix(n, "skills/_shared/")
		}
		if _, e := os.Stat(filepath.Join(c.root, filepath.FromSlash(actual))); e != nil {
			continue
		}
		for _, u := range c.units {
			if u.owns(actual) {
				return u.name, dest(u, actual), true
			}
		}
		if strings.HasPrefix(actual, "skill-library/library/_shared/") {
			return "shared", strings.TrimPrefix(actual, "skill-library/library/_shared/"), true
		}
		return "outside", filepath.Base(n), true
	}
	return "", "", false
}
func rel(from, fp, to, tp string) string {
	origin := filepath.Dir(filepath.Join(from, filepath.FromSlash(fp)))
	path, err := filepath.Rel(origin, filepath.Join(to, filepath.FromSlash(tp)))
	if err != nil {
		return ""
	}
	return filepath.ToSlash(path)
}

var linkRE = regexp.MustCompile(`legion-skill://([A-Za-z0-9_][A-Za-z0-9_./-]*[A-Za-z0-9_])|\[([^\]\n]*)\]\(([^)\s]+)\)|` + "`" + `([^` + "`" + `\n]+)` + "`")

func paths(c exportContext, u exportUnit, src, dst, s string, errs *[]string) string {
	return linkRE.ReplaceAllStringFunc(s, func(raw string) string {
		tok := raw
		kind, label := "", ""
		if strings.HasPrefix(raw, "legion-skill://") {
			tok = "skills/" + strings.TrimPrefix(raw, "legion-skill://")
			kind = "ls"
		} else if strings.HasPrefix(raw, "[") {
			i := strings.Index(raw, "](")
			label = raw[1:i]
			tok = raw[i+2 : len(raw)-1]
			kind = "md"
		} else {
			tok = raw[1 : len(raw)-1]
			kind = "bt"
		}
		if strings.Contains(tok, "://") || strings.HasPrefix(tok, "#") {
			return raw
		}
		to, tp, ok := c.resolve(src, tok)
		if !ok {
			if kind == "ls" {
				*errs = append(*errs, fmt.Sprintf("%s/%s: %s does not resolve", u.name, dst, tok))
			}
			return raw
		}
		if to == "outside" {
			if label != "" {
				return label + " (" + tp + ")"
			}
			return tp
		}
		if to == "shared" {
			to = u.name
			tp = "_shared/" + tp
		}
		p := rel(u.name, dst, to, tp)
		if kind == "md" {
			return "[" + label + "](" + p + ")"
		}
		if kind == "bt" {
			return "`" + p + "`"
		}
		return p
	})
}
func slash(c exportContext, s string) string {
	r := regexp.MustCompile("(?m)(^|[\\s(`\\\"'])/([a-z][a-z0-9-]*)([A-Za-z0-9_/]*(?:\\.[A-Za-z0-9]+)?)")
	return r.ReplaceAllStringFunc(s, func(x string) string {
		m := r.FindStringSubmatch(x)
		if m[3] != "" || !c.slash[m[2]] {
			return x
		}
		if m[1] == "" || m[1] == "`" || m[1] == `"` || m[1] == `'` {
			return m[1] + m[2]
		}
		return m[1] + "the " + m[2] + " skill"
	})
}
func alt(c exportContext, s string) string {
	for _, a := range c.cfg.ProgramAlternatives {
		s = strings.ReplaceAll(s, a.Call, a.Replacement)
	}
	return s
}
func unsupported(c exportContext, label, s string) []string {
	var out []string
	re := regexp.MustCompile(`(?m)\blegion (?:script|run) [A-Za-z0-9_./-]+|\blegion_[a-z0-9_]+`)
	for _, call := range re.FindAllString(s, -1) {
		known := false
		for _, a := range c.cfg.ProgramAlternatives {
			if strings.HasPrefix(call, a.Call) {
				known = true
				break
			}
		}
		if !known {
			out = append(out, fmt.Sprintf("%s: unsupported program/tool call `%s`", label, call))
		}
	}
	return out
}
func budget(l string) bool {
	for _, k := range budgetKeys {
		if strings.HasPrefix(l, k+":") {
			return true
		}
	}
	return false
}
func entry(c exportContext, u exportUnit, errs *[]string) (string, error) {
	t, e := readET(c.root, u.entry)
	if e != nil {
		return "", e
	}
	i := strings.Index(t, "\n---")
	if i < 0 {
		return "", fmt.Errorf("%s: missing frontmatter", u.entry)
	}
	body := alt(c, slash(c, paths(c, u, u.entry, "SKILL.md", strings.TrimPrefix(t[i+4:], "\n"), errs)))
	*errs = append(*errs, unsupported(c, u.name+"/SKILL.md", body)...)
	title := u.name
	var keep []string
	primary, terminal, reads := "", "", ""
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "# ") {
			title = strings.TrimSpace(l[2:])
			continue
		}
		if budget(l) {
			p := strings.SplitN(l, ":", 2)
			switch p[0] {
			case "PRIMARY_DELIVERABLE":
				primary = strings.TrimSpace(p[1])
			case "TERMINAL":
				terminal = strings.TrimSpace(p[1])
			case "REQUIRED_READS":
				reads = strings.TrimSpace(p[1])
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(l), "## ") && strings.Contains(strings.ToLower(l), "approval") {
			continue
		}
		keep = append(keep, l)
	}
	purpose := u.description
	if p := strings.Index(purpose, ". "); p >= 0 {
		purpose = purpose[:p+1]
	}
	if primary != "" {
		purpose += " Deliverable: " + primary
	}
	inp := "- The request, the audience, and any facts or sources the user supplies. Ask for anything missing before starting."
	if reads != "" {
		inp += "\n- Read first: " + reads
	}
	val := "Re-read the result against the request, confirm every fact has a source or is marked as needed, and report anything you could not verify."
	if terminal != "" {
		val = "Check that: " + terminal + "\nThen " + val
	}
	return fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n\n# %s\n\n## What it is for\n\n%s\n\n## When to use\n\n%s\n\n## Inputs it needs\n\n%s\n\n## Steps\n\n%s\n\n## What needs the user's yes\n\nDo not send, post, publish, delete or spend without a clear yes.\n\n## How to validate the result\n\n%s\n", u.name, u.description, title, purpose, u.description, inp, strings.TrimSpace(strings.Join(keep, "\n")), val), nil
}
func buildExport(root, host string, sel []string, pending bool) (exportTree, SkillHost, error) {
	cfg, e := LoadSkillExportConfig(root)
	if e != nil {
		return nil, SkillHost{}, e
	}
	h, ok := cfg.Hosts[host]
	if !ok {
		return nil, h, fmt.Errorf("skill-export.json: no host `%s`", host)
	}
	ready := map[string]bool{}
	configured := map[string]bool{}
	for _, x := range h.Skills {
		configured[x.ID] = true
		ready[x.ID] = x.Ready
	}
	if len(sel) == 0 {
		for _, x := range h.Skills {
			if x.Ready || pending {
				sel = append(sel, x.ID)
			}
		}
	}
	if len(sel) == 0 {
		return nil, h, fmt.Errorf("no skill is ready to export for host `%s`", host)
	}
	c := exportContext{root: root, host: host, cfg: h, slash: map[string]bool{"goal": true, "council": true, "oracle": true, "sage": true, "alchemist": true}}
	for id := range configured {
		c.slash[id] = true
	}
	selectedNames := map[string]bool{}
	for _, id := range sel {
		if !configured[id] || (!ready[id] && !pending) {
			return nil, h, fmt.Errorf("%q is not exportable for host `%s`", id, host)
		}
		u, e := collectUnits(root, id)
		if e != nil {
			return nil, h, e
		}
		for _, unit := range u {
			name := strings.ToLower(unit.name)
			if selectedNames[name] || !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "/\\\\:") {
				return nil, h, fmt.Errorf("invalid or duplicate export unit: %q", unit.name)
			}
			selectedNames[name] = true
			c.slash[name] = true
		}
		c.units = append(c.units, u...)
	}
	tree := exportTree{}
	errs := []string{}
	for _, u := range c.units {
		en, e := entry(c, u, &errs)
		if e != nil {
			return nil, h, e
		}
		tree["skills/"+u.name+"/SKILL.md"] = []byte(en)
		e = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(u.prefix)), func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("%s: symlink is not allowed in skill source", p)
			}
			if d.IsDir() {
				if p != filepath.Join(root, filepath.FromSlash(u.prefix)) && skippedExportDirs[d.Name()] {
					return fs.SkipDir
				}
				return nil
			}
			r, _ := filepath.Rel(root, p)
			r = filepath.ToSlash(r)
			if !u.owns(r) || r == u.entry {
				return nil
			}
			t, e := readET(root, r)
			if e != nil {
				return e
			}
			out := alt(c, slash(c, paths(c, u, r, dest(u, r), t, &errs)))
			errs = append(errs, unsupported(c, u.name+"/"+dest(u, r), out)...)
			tree["skills/"+u.name+"/"+dest(u, r)] = []byte(out)
			return nil
		})
		if e != nil {
			return nil, h, e
		}
		e = filepath.WalkDir(filepath.Join(root, "skill-library", "library", "_shared"), func(p string, d fs.DirEntry, e error) error {
			if e != nil || d.IsDir() {
				return e
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("%s: symlink is not allowed in shared source", p)
			}
			if strings.HasSuffix(d.Name(), ".md") {
				t, readErr := os.ReadFile(p)
				if readErr != nil {
					return readErr
				}
				q := "_shared/" + d.Name()
				out := alt(c, slash(c, paths(c, u, "skill-library/library/_shared/"+d.Name(), q, string(t), &errs)))
				errs = append(errs, unsupported(c, u.name+"/"+q, out)...)
				tree["skills/"+u.name+"/"+q] = []byte(out)
			}
			return nil
		})
		if e != nil {
			return nil, h, e
		}
	}
	if len(errs) > 0 {
		return nil, h, fmt.Errorf("skill export: %s", strings.Join(errs, "; "))
	}
	for p, b := range tree {
		if strings.HasPrefix(p, "skills/") {
			tree["plugin/"+p] = append([]byte(nil), b...)
		}
	}
	v := map[string]any{}
	vb, e := os.ReadFile(filepath.Join(root, "release", "version.json"))
	if e != nil {
		return nil, h, e
	}
	if json.Unmarshal(vb, &v) != nil {
		return nil, h, fmt.Errorf("release/version.json: invalid JSON")
	}
	pl, _ := json.MarshalIndent(map[string]any{"name": h.PluginName, "version": v["version"], "description": h.PluginDescription, "skills": "./skills/"}, "", "  ")
	tree["plugin/.cursor-plugin/plugin.json"] = append(pl, '\n')
	m := map[string]any{"schemaVersion": 1, "kind": skillExportManifestKind, "host": host, "layouts": map[string]string{"skills": "skills/", "plugin": "plugin/"}}
	entries := []any{}
	for _, u := range c.units {
		var names []string
		for p := range tree {
			if strings.HasPrefix(p, "skills/"+u.name+"/") {
				names = append(names, strings.TrimPrefix(p, "skills/"+u.name+"/"))
			}
		}
		sort.Strings(names)
		hsh := sha256.New()
		for _, n := range names {
			hsh.Write([]byte(n))
			hsh.Write([]byte{0})
			hsh.Write([]byte(hashBytes(tree["skills/"+u.name+"/"+n])))
			hsh.Write([]byte("\n"))
		}
		entries = append(entries, map[string]any{"name": u.name, "source": u.entry, "files": len(names), "digest": "sha256:" + hex.EncodeToString(hsh.Sum(nil))})
	}
	m["skills"] = entries
	mb, _ := json.MarshalIndent(m, "", "  ")
	tree["manifest.json"] = append(mb, '\n')
	return tree, h, nil
}
func readExportTree(dir string) (exportTree, error) {
	o := exportTree{}
	root, e := filepath.Abs(dir)
	if e != nil {
		return nil, e
	}
	e = filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: symlink", p)
		}
		if d.IsDir() {
			return nil
		}
		r, _ := filepath.Rel(root, p)
		b, e := os.ReadFile(p)
		o[filepath.ToSlash(r)] = b
		return e
	})
	return o, e
}
func safeOut(out string) error {
	if s, e := os.Lstat(out); e == nil {
		if s.Mode()&os.ModeSymlink != 0 || !s.IsDir() {
			return fmt.Errorf("output is not a safe directory")
		}
		if m, e := os.ReadFile(filepath.Join(out, "manifest.json")); e == nil {
			var v map[string]any
			if json.Unmarshal(m, &v) == nil && v["kind"] == skillExportManifestKind {
				return nil
			}
		}
		if x, _ := os.ReadDir(out); len(x) > 0 {
			return fmt.Errorf("%s exists and is not a previous export; refusing to clear it", out)
		}
	}
	return nil
}
func ExportSkills(root, host, out string, sel []string, pending bool) error {
	t, h, e := buildExport(root, host, sel, pending)
	if e != nil {
		return e
	}
	if out == "" {
		out = filepath.Join(root, h.DefaultOut)
	}
	ra, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	oa, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(oa, ra); err == nil && filepath.IsLocal(rel) {
		return fmt.Errorf("output cannot contain repository root")
	}
	if err := safeOut(oa); err != nil {
		return err
	}
	if _, err := os.Lstat(oa); err == nil {
		entries, err := os.ReadDir(oa)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			// Preserve existing user files even if a directory has a copied manifest.
			if err = CheckSkillExport(root, host, oa, sel, pending); err != nil {
				return fmt.Errorf("existing export differs; choose an empty --out: %w", err)
			}
			return nil
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for name := range t {
		if !fs.ValidPath(name) || strings.Contains(name, "\\") || !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("unsafe generated export path %q", name)
		}
	}
	parent := filepath.Dir(oa)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".legion-export-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for name, data := range t {
		target := filepath.Join(stage, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	if err := CheckSkillExport(root, host, stage, sel, pending); err != nil {
		return err
	}
	if info, err := os.Lstat(oa); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe export destination")
		}
		// Remove only a still-empty destination. Never clear a populated tree.
		if err = os.Remove(oa); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(stage, oa)
}
func CheckSkillExport(root, host, out string, sel []string, pending bool) error {
	want, h, e := buildExport(root, host, sel, pending)
	if e != nil {
		return e
	}
	if out == "" {
		out = filepath.Join(root, h.DefaultOut)
	}
	got, e := readExportTree(out)
	if e != nil {
		if os.IsNotExist(e) {
			return fmt.Errorf("check-export: the generated %s export is missing at %s; run `legion-dev export-skills` to generate it, then check again", h.PluginName, out)
		}
		return fmt.Errorf("check-export: %w", e)
	}
	var p []string
	for x, b := range want {
		if g, ok := got[x]; !ok {
			p = append(p, x+": missing from the export (stale)")
		} else if !bytes.Equal(b, g) {
			p = append(p, x+": differs from the generated copy (edited or stale)")
		}
	}
	for x := range got {
		if _, ok := want[x]; !ok {
			p = append(p, x+": not part of the generated export")
		}
	}
	sort.Strings(p)
	if len(p) > 0 {
		return fmt.Errorf("check-export: %s", strings.Join(p, "; "))
	}
	return nil
}
func hashBytes(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
