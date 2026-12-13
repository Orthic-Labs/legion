package lgtask

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

func parentDir(p string) string { return filepath.Dir(p) }

func joinPath(parts ...string) string { return filepath.Join(parts...) }

func sortStrings(s []string) { sort.Strings(s) }

// splitLines is str.splitlines for the separators that matter: \n, \r\n, \r.
func splitLines(text string) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// readText reads a file as UTF-8 text with invalid bytes replaced.
func readText(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.ToValidUTF8(string(raw), "�"), nil
}

// writeFileAtomic writes via path+".tmp" and renames over path.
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

func shortID() string {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%04x", time.Now().UnixNano()&0xffff)
	}
	return hex.EncodeToString(b[:])
}

// taskID is "t<UTC timestamp>-<4 hex>", like lg-task's _task_id.
func taskID(now time.Time) string {
	return "t" + now.UTC().Format("20060102150405") + "-" + shortID()
}

func localStamp(unix int64, layout string) string {
	return time.Unix(unix, 0).Local().Format(layout)
}

func orNone(s string) string {
	if s == "" {
		return "None"
	}
	return s
}

// pyJSON prints v like json.dumps(v, sort_keys=True).
func sortedJSON(v any) string { return state.PyJSON(v, state.SortedStyle) }
