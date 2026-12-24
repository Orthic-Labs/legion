package legioncli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

const piHost = "pi"

var (
	piLegionHeader = regexp.MustCompile(`(?m)^metadata:[ \t]*\n  legion:[ \t]*\n(?:    .*\n)*?    domain: \S+`)
	piRetiredCall  = regexp.MustCompile("(?m)(?:^|[\\s`(])lg-(?:squeeze|verify|risk|hunks)\\b")
)

// piSkillCopiesStep retires the skill copies an earlier Legion wrote into Pi's
// own skill folder as legion-<name>. Pi now loads the skills from the plugin, and
// an old copy stands beside them with instructions that no longer hold. Only a
// folder with Legion's own frontmatter counts, and only when it differs from the
// release or calls a retired program. It is moved to ~/.legion/replaced, never
// deleted: the owner may have edited it. A user's own legion-* skill stays.
func piSkillCopiesStep(home, current string, confirm bool) plugininstall.HostStep {
	dir := filepath.Join(home, ".pi", "agent", "skills")
	step := plugininstall.HostStep{Host: piHost, Kind: "edit", File: dir, Status: "skipped"}
	stale, err := piStaleCopies(dir, filepath.Join(current, "plugin", "skills"))
	if err != nil {
		step.Status, step.Detail = "tolerated", "old Legion skill copies not checked: "+err.Error()
		return step
	}
	if len(stale) == 0 {
		step.Detail = "no old Legion skill copies"
		return step
	}
	kept := filepath.Join(home, ".legion", "replaced", "pi-skills-"+time.Now().UTC().Format("20060102T150405.000000000Z"))
	step.Detail = fmt.Sprintf("move %d old Legion skill copies to %s: %s", len(stale), kept, strings.Join(stale, ", "))
	if !confirm {
		step.Status = "planned"
		return step
	}
	if err := os.MkdirAll(kept, 0o700); err != nil {
		step.Status, step.Detail = "tolerated", "old Legion skill copies left in place: "+err.Error()
		return step
	}
	for i, name := range stale {
		if err := os.Rename(filepath.Join(dir, name), filepath.Join(kept, name)); err != nil {
			step.Status, step.Detail = "tolerated", fmt.Sprintf("moved %d of %d old Legion skill copies to %s: %v", i, len(stale), kept, err)
			return step
		}
	}
	step.Status = "ok"
	return step
}

func piStaleCopies(dir, shipped string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		id, ok := strings.CutPrefix(e.Name(), "legion-")
		if !ok || id == "" || !e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name(), "SKILL.md"))
		if err != nil {
			continue
		}
		front, body, ok := piSplitSkill(string(raw))
		if !ok || !piLegionHeader.MatchString(front) || !strings.Contains(front, "\nname: legion-"+id+"\n") {
			continue
		}
		release, err := os.ReadFile(filepath.Join(shipped, id, "SKILL.md"))
		if err == nil {
			_, current, _ := piSplitSkill(string(release))
			if current == body && !piRetiredCall.MatchString(body) {
				continue
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		out = append(out, e.Name())
	}
	return out, nil
}

// piSplitSkill separates the frontmatter, with the newlines around it, from the body.
func piSplitSkill(text string) (front, body string, ok bool) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", text, false
	}
	end := strings.Index(text[3:], "\n---")
	if end < 0 {
		return "", text, false
	}
	return text[3 : 3+end+1], strings.TrimSpace(text[3+end+4:]), true
}
