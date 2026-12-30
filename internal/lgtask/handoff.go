package lgtask

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// lg-handoff, ported from bin/lg-handoff and checks.handoff_facts /
// checks.write_handoff.

const handoffUsage = `legion handoff SLUG < narrative.md   write .legion/handoff/<date>-<slug>.md from facts plus your narrative
legion handoff --latest              print the newest handoff
legion handoff --list                list the newest ten
`

var handoffHeadings = []string{
	"Goal", "Standing orders (the user's own, dated and quoted)", "Done", "In progress", "Decisions (and why)", "Dead ends (do not retry)",
	"Next steps (ordered, each with what proves it)", "Open questions",
}

func handoffTemplate() string {
	parts := make([]string, len(handoffHeadings))
	for i, h := range handoffHeadings {
		parts[i] = "## " + h
	}
	return strings.Join(parts, "\n") + "\n"
}

var slugRe = regexp.MustCompile(`[^a-z0-9-]+`)

type baseBrancher interface{ BaseBranch(proj string) string }

func (e *Env) baseBranch(proj string) string {
	if b, ok := e.ladderEnv().(baseBrancher); ok {
		return b.BaseBranch(proj)
	}
	return "HEAD"
}

func firstLines(text string, n int) []string {
	lines := splitLines(text)
	if len(lines) > n {
		lines = lines[:n]
	}
	return lines
}

// guardValue reads one row of the guards table of an existing repo store.
func (e *Env) guardValue(proj, key string) string {
	st := e.existingRepo(proj)
	if st == nil {
		return ""
	}
	defer st.Close()
	row, err := st.One(e.ctx(), "SELECT value FROM guards WHERE key = ?", key)
	if err != nil || row == nil {
		return ""
	}
	return row.Str("value")
}

// evidenceStatusText ports checks.evidence_view + checks.status_text for the
// active task: the highest valid pass and the required rungs not run.
func (e *Env) evidenceStatusText(proj string, cfg map[string]any) (life, status string) {
	lenv := e.ladderEnv()
	tree := lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
	st := e.openExistingLifecycle(proj)
	var task *lifecycle.Task
	passed := map[string]bool{}
	if st != nil {
		defer st.Close()
		if t, err := st.ActiveTask(); err == nil && t != nil {
			task = t
			life, _ = st.StateOf(t.ID)
			if rec, lerr := evidence.Latest(st, t.ID, ""); lerr == nil && rec != nil {
				cur := evidence.CurrentValues(lenv, proj, cfg, t, tree)
				if len(evidence.InvalidReasons(*rec, cur, 0)) == 0 {
					for name, r := range rec.Rungs {
						if r.Result == "pass" {
							passed[name] = true
						}
					}
				}
			}
		}
	}
	plan := evidence.BuildPlan(lenv, proj, cfg, task, "completion", tree, nil)
	return life, handoffStatusText(passed, plan.Required)
}

func handoffStatusText(passed map[string]bool, required []string) string {
	highest := -1
	for i, name := range ladder.Rungs {
		if passed[name] {
			highest = i
		}
	}
	var missing []string
	for _, name := range ladder.Rungs {
		if contains(required, name) && !passed[name] {
			missing = append(missing, name)
		}
	}
	return ladder.StatusText(highest, missing)
}

func (e *Env) handoffFacts(proj string, cfg map[string]any) string {
	lenv := e.ladderEnv()
	base := e.baseBranch(proj)
	mb := strings.TrimSpace(lenv.Git(proj, "merge-base", base, "HEAD"))
	if mb == "" {
		mb = base
	}
	commits := strings.TrimSpace(lenv.Git(proj, "log", "--oneline", "--no-decorate", mb+"..HEAD"))
	dirty := strings.TrimSpace(lenv.Git(proj, "status", "--porcelain"))
	life, status := e.evidenceStatusText(proj, cfg)
	plan := e.guardValue(proj, "plan")
	lines := []string{
		fmt.Sprintf("- branch: `%s` (base `%s`)", lenv.CurrentBranch(proj), base),
	}
	if plan != "" {
		lines = append(lines, fmt.Sprintf("- plan: `%s`", plan))
	} else {
		lines = append(lines, "- plan: none")
	}
	lines = append(lines, "- lifecycle: "+orNoneWord(life), "- evidence: "+status)
	list := func(label, text string, max int) string {
		items := firstLines(text, max)
		if text == "" || len(items) == 0 {
			return label + " none"
		}
		parts := make([]string, len(items))
		for i, it := range items {
			parts[i] = "  - " + it
		}
		return label + "\n" + strings.Join(parts, "\n")
	}
	lines = append(lines, list("- commits on branch:", commits, 20), list("- uncommitted:", dirty, 25))
	return strings.Join(lines, "\n")
}

func (e *Env) writeHandoff(proj string, cfg map[string]any, slug, narrative string) (string, error) {
	dir, err := ladder.LegionDir(proj, "handoff")
	if err != nil {
		return "", err
	}
	slug = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(slug), "-"), "-")
	if r := []rune(slug); len(r) > 40 {
		slug = strings.Trim(string(r[:40]), "-")
		if slug == "" {
			slug = string(r[:40])
		}
	}
	if slug == "" {
		slug = "session"
	}
	name := fmt.Sprintf("%s-%s.md", e.now().Format("2006-01-02-1504"), slug)
	path := filepath.Join(dir, name)
	body := strings.TrimSpace(narrative)
	if body == "" {
		body = handoffTemplate()
	}
	text := fmt.Sprintf("# Handoff: %s\n\n## Facts (auto)\n%s\n\n%s\n", slug, e.handoffFacts(proj, cfg), body)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return "", err
	}
	rel, relErr := filepath.Rel(proj, path)
	if relErr != nil {
		rel = path
	}
	rel = filepath.ToSlash(rel)
	if st, oerr := state.OpenRepo(e.ctx(), e.Driver, e.Home, proj); oerr == nil {
		st.AppendEvent(e.ctx(), "handoff", map[string]any{"path": rel}, "", "", "")
		st.Close()
	}
	return rel, nil
}

// RunHandoff runs lg-handoff and returns its exit status.
func RunHandoff(env *Env, args []string) int {
	proj := env.Project()
	dir, err := ladder.LegionDir(proj, "handoff")
	if err != nil {
		fmt.Fprintf(env.Stderr, "lg-handoff: %s\n", err)
		return 1
	}
	var files []string
	if entries, rerr := os.ReadDir(dir); rerr == nil {
		for _, ent := range entries {
			if strings.HasSuffix(ent.Name(), ".md") {
				files = append(files, ent.Name())
			}
		}
	}
	sort.Strings(files)
	has := func(flag string) bool {
		for _, a := range args {
			if a == flag {
				return true
			}
		}
		return false
	}
	if has("--help") || has("-h") {
		fmt.Fprint(env.Stdout, handoffUsage)
		return 0
	}
	if has("--list") {
		if len(files) == 0 {
			env.outln("no handoffs")
		} else {
			tail := files
			if len(tail) > 10 {
				tail = tail[len(tail)-10:]
			}
			env.outln(strings.Join(tail, "\n"))
		}
		return 0
	}
	cfg, _ := env.LoadConfig(proj)
	if has("--latest") {
		if len(files) == 0 {
			env.outln("no handoffs")
			return 0
		}
		path := filepath.Join(dir, files[len(files)-1])
		rel, relErr := filepath.Rel(proj, path)
		if relErr != nil {
			rel = path
		}
		written := ""
		if info, serr := os.Stat(path); serr == nil {
			written = info.ModTime().Local().Format("Mon Jan _2 15:04:05 2006")
		}
		env.out("# %s (written %s)\n", filepath.ToSlash(rel), written)
		body, _ := readText(path)
		env.outln(body)
		env.outln("\n## Facts now\n" + env.handoffFacts(proj, cfg))
		return 0
	}
	narrative := ""
	if !env.stdinTerminal() && env.Stdin != nil {
		raw, _ := io.ReadAll(env.Stdin)
		narrative = strings.TrimSpace(string(raw))
	}
	slug := "session"
	if len(args) > 0 {
		slug = args[0]
	}
	rel, werr := env.writeHandoff(proj, cfg, slug, narrative)
	if werr != nil {
		fmt.Fprintf(env.Stderr, "lg-handoff: %s\n", werr)
		return 1
	}
	env.outln(rel)
	return 0
}
