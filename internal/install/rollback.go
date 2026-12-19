package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FormatEntry renders one history line.
func FormatEntry(e Entry) string {
	return fmt.Sprintf("%s  %s  %s  %s  v%s  %s", e.ID, time.Unix(e.At, 0).UTC().Format("2006-01-02 15:04:05"), e.Kind, e.Label, e.Version, e.Root)
}

// undoActions reverses one entry: git changes first (their hook directory is
// then not restored file by file), then files and directories newest first.
func (e *Env) undoActions(entry Entry) error {
	var skip []string
	for _, a := range entry.Actions {
		if a.Op != "git" {
			continue
		}
		if err := e.GitRollback(a.Repo, true); err != nil {
			e.errorln("legion install: git rollback skipped: %v", err)
			continue
		}
		if top, err := e.repoTop(a.Repo); err == nil {
			if dir, err := e.hooksDir(top); err == nil {
				skip = append(skip, slash(dir)+"/")
			}
		}
	}
	for i := len(entry.Actions) - 1; i >= 0; i-- {
		a := entry.Actions[i]
		if a.Op == "git" {
			continue
		}
		skipped := false
		for _, prefix := range skip {
			if strings.HasPrefix(slash(a.Path), prefix) {
				skipped = true
			}
		}
		if skipped {
			continue
		}
		path := filepath.FromSlash(a.Path)
		held := ""
		if a.Backup != nil {
			held = filepath.Join(e.installDir(), "backups", entry.ID, *a.Backup)
		}
		switch a.Op {
		case "file":
			if held != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					return err
				}
				data, err := os.ReadFile(held)
				if err != nil {
					return fmt.Errorf("backup %s is missing: %w", held, err)
				}
				if a.PriorMode != nil {
					if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
						os.Chmod(path, os.FileMode(*a.PriorMode)|0o200)
					}
				}
				if err := os.WriteFile(path, data, 0o644); err != nil {
					return err
				}
				if a.PriorMode != nil {
					os.Chmod(path, os.FileMode(*a.PriorMode))
				}
			} else if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
				if err := os.Remove(path); err != nil {
					return err
				}
			}
		case "dir":
			if info, err := os.Lstat(path); err == nil && info.IsDir() {
				if err := os.RemoveAll(path); err != nil {
					return err
				}
			}
			if held != "" {
				if _, err := os.Stat(held); err == nil {
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						return err
					}
					if err := os.Rename(held, path); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// Rollback lists the history or reverses one install (the newest, or id).
func (e *Env) Rollback(list bool, id string) int {
	st, err := e.LoadState()
	if err != nil {
		e.errorln("legion install: %v", err)
		return 1
	}
	if list {
		for _, entry := range st.History {
			e.println("%s", FormatEntry(entry))
		}
		if len(st.History) == 0 {
			e.println("no recorded installs")
		}
		return 0
	}
	if len(st.History) == 0 {
		e.errorln("legion install: nothing to roll back")
		return 1
	}
	index := len(st.History) - 1
	if id != "" {
		index = -1
		for i, entry := range st.History {
			if entry.ID == id {
				index = i
				break
			}
		}
		if index < 0 {
			e.errorln("legion install: no install with id %s", id)
			return 1
		}
	}
	entry := st.History[index]
	e.println("rolling back: %s", FormatEntry(entry))
	if err := e.undoActions(entry); err != nil {
		e.errorln("legion install: rollback stopped, history kept: %v", err)
		return 1
	}
	if entry.Kind == "claude" {
		e.println("run `legion setup refresh --client claude-code` to register the installed plugin again")
	}
	st.History = append(st.History[:index], st.History[index+1:]...)
	if err := e.SaveState(st); err != nil {
		e.errorln("legion install: %v", err)
		return 1
	}
	os.RemoveAll(filepath.Join(e.installDir(), "backups", entry.ID))
	return 0
}
