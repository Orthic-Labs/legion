package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Only layered config files may select managed mode. Hook payloads cannot.
func liveManagedMode(home, project string) bool {
	type level struct {
		Source      string
		VerdictFile string `json:"verdict_file"`
	}
	var cfg struct {
		Ladder struct {
			Mode       string
			R0, R2, R3 level
		}
	}
	for _, root := range []string{home, project} {
		data, err := os.ReadFile(filepath.Join(root, ".legion", "config.json"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || json.Unmarshal(data, &cfg) != nil {
			return false
		}
	}
	l := cfg.Ladder
	return l.Mode == "managed" && l.R0.Source == "verdict" && l.R0.VerdictFile != "" && l.R2.Source == "receipt" && l.R3.Source == "receipt"
}
