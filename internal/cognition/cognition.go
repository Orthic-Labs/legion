package cognition

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxFileBytes = 4 << 20
	maxManifests = 64
	maxText      = 1 << 20
)

type Dep struct {
	Name      string `json:"name"`
	Alias     string `json:"alias,omitempty"`
	Ecosystem string `json:"eco"`
	Version   string `json:"version"`
	From      string `json:"from"`
	Source    string `json:"source"`
	Installed string `json:"installed"`
}

type Index struct {
	Key  string `json:"key"`
	Deps []Dep  `json:"deps"`
}

type Env struct{ Home, GoModCache, GoPath, CargoHome string }

func EnvFromOS() Env {
	home, _ := os.UserHomeDir()
	return Env{
		Home:       home,
		GoModCache: os.Getenv("GOMODCACHE"),
		GoPath:     os.Getenv("GOPATH"),
		CargoHome:  os.Getenv("CARGO_HOME"),
	}
}

var rootManifests = []string{"go.mod", "go.sum", "Cargo.toml", "Cargo.lock", "package.json", "package-lock.json", "pnpm-lock.yaml"}

func IsManifest(rel string) bool {
	rel = strings.ReplaceAll(rel, "\\", "/")
	base := path.Base(rel)
	for _, m := range rootManifests {
		if base == m {
			return true
		}
	}
	return false
}

func IndexKey(root string) string {
	var parts []string
	add := func(rel string) {
		st, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || !st.Mode().IsRegular() {
			return
		}
		parts = append(parts, fmt.Sprintf("%s:%d:%d", rel, st.Size(), st.ModTime().UnixNano()))
	}
	for _, rel := range rootManifests {
		add(rel)
	}
	members := 0
	for _, parent := range []string{"", "crates"} {
		entries, err := os.ReadDir(filepath.Join(root, parent))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if members >= maxManifests {
				break
			}
			name := e.Name()
			if !e.IsDir() || name == "node_modules" || name == "target" || strings.HasPrefix(name, ".") {
				continue
			}
			rel := path.Join(parent, name, "Cargo.toml")
			before := len(parts)
			add(rel)
			if len(parts) > before {
				members++
			}
		}
	}
	return strings.Join(parts, "|")
}

func BuildIndex(root string, env Env) Index {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	var deps []Dep
	deps = append(deps, goDeps(root, env)...)
	deps = append(deps, cargoDeps(root, env)...)
	deps = append(deps, npmDeps(root)...)
	sort.SliceStable(deps, func(i, j int) bool {
		if deps[i].Ecosystem != deps[j].Ecosystem {
			return deps[i].Ecosystem < deps[j].Ecosystem
		}
		return deps[i].Name < deps[j].Name
	})
	return Index{Key: IndexKey(root), Deps: deps}
}

func readCapped(p string) ([]byte, bool) {
	f, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxFileBytes {
		return nil, false
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil || len(b) > maxFileBytes {
		return nil, false
	}
	return b, true
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func escapeGlob(p string) string {
	if filepath.Separator == '\\' {
		return p
	}
	r := strings.NewReplacer("\\", "\\\\", "*", "\\*", "?", "\\?", "[", "\\[")
	return r.Replace(p)
}
