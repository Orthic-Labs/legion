package devcli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type portabilityAllowlist struct {
	SchemaVersion int               `json:"schemaVersion"`
	Rules         []portabilityRule `json:"rules"`
}
type portabilityRule struct {
	Path        string         `json:"path"`
	Class       string         `json:"class"`
	Reason      string         `json:"reason"`
	Patterns    []string       `json:"patterns"`
	Occurrences map[string]int `json:"occurrences"`
}

var portabilityPatterns = map[string]*regexp.Regexp{
	"developer-workspace": regexp.MustCompile(`(?i)D:[/\\]Clau` + `de|/Volumes/D/[Cc]lau` + `de`),
	"developer-home":      regexp.MustCompile(`(?i)C:[/\\]Users[/\\](?:Adri` + `an|AD` + `RDS)|/Users/(?:Adri` + `an|adri` + `an|AD` + `RDS)`),
	"developer-username":  regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])AD` + `RDS(?:$|[^A-Za-z0-9])`),
}

func checkPortability(root string, out, errOut io.Writer) int {
	var allow portabilityAllowlist
	b, err := os.ReadFile(filepath.Join(root, "src/config/portability-allowlist.json"))
	if err != nil || json.Unmarshal(b, &allow) != nil || allow.SchemaVersion != 1 || allow.Rules == nil {
		fmt.Fprintln(errOut, "src/config/portability-allowlist.json: invalid portability allowlist")
		return 1
	}
	files, err := trackedPortabilityFiles(root)
	if err != nil {
		fmt.Fprintf(errOut, "portability: %v\n", err)
		return 1
	}
	set := map[string]bool{}
	for _, f := range files {
		set[f] = true
	}
	issues := 0
	for _, rule := range allow.Rules {
		if !set[rule.Path] || strings.TrimSpace(rule.Class) == "" || strings.TrimSpace(rule.Reason) == "" || len(rule.Patterns) == 0 {
			fmt.Fprintf(errOut, "%s: invalid portability allowlist rule\n", rule.Path)
			issues++
			continue
		}
		content, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(rule.Path)))
		if e != nil {
			fmt.Fprintf(errOut, "%s: unreadable: %v\n", rule.Path, e)
			issues++
			continue
		}
		for _, id := range rule.Patterns {
			re, ok := portabilityPatterns[id]
			expected, has := rule.Occurrences[id]
			if !ok || !has || expected < 1 {
				fmt.Fprintf(errOut, "%s: invalid portability pattern %s\n", rule.Path, id)
				issues++
				continue
			}
			if got := len(re.FindAll(content, -1)); got != expected {
				fmt.Fprintf(errOut, "%s: allowlisted occurrence count differs: expected %d, found %d [%s]\n", rule.Path, expected, got, id)
				issues++
			}
		}
	}
	for _, path := range files {
		content, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if e != nil {
			continue
		}
		for id, re := range portabilityPatterns {
			if n := len(re.FindAll(content, -1)); n > 0 {
				allowed := false
				for _, r := range allow.Rules {
					if r.Path == path {
						for _, p := range r.Patterns {
							if p == id {
								allowed = true
							}
						}
					}
				}
				if !allowed {
					fmt.Fprintf(errOut, "%s: unclassified developer-local value (%d occurrences) [%s]\n", path, n, id)
					issues++
				}
			}
		}
	}
	if issues != 0 {
		return 1
	}
	fmt.Fprintf(out, "portability: PASS (%d tracked files)\n", len(files))
	return 0
}

func trackedPortabilityFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "-C", root, "ls-files", "-z")
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	parts := strings.Split(string(raw), "\x00")
	files := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}
