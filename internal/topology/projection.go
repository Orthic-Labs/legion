package topology

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type M = map[string]any

func obj(v any) M      { m, _ := v.(M); return m }
func str(v any) string { s, _ := v.(string); return s }
func arr(v any) []any {
	switch a := v.(type) {
	case []any:
		return a
	case []string:
		return stringsToAny(a)
	default:
		return []any{}
	}
}
func keys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func hexHash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func compact(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return []byte("null")
	}
	raw := bytes.TrimSuffix(b.Bytes(), []byte("\n"))
	if !bytes.Contains(raw, []byte("\\u202")) {
		return raw
	}
	out := make([]byte, 0, len(raw))
	for len(raw) > 0 {
		if raw[0] == '\\' && len(raw) >= 2 {
			switch {
			case bytes.HasPrefix(raw, []byte("\\u2028")):
				out = append(out, "\u2028"...)
				raw = raw[6:]
			case bytes.HasPrefix(raw, []byte("\\u2029")):
				out = append(out, "\u2029"...)
				raw = raw[6:]
			default:
				out = append(out, raw[:2]...)
				raw = raw[2:]
			}
		} else {
			out = append(out, raw[0])
			raw = raw[1:]
		}
	}
	return out
}

func canonical(v any) any {
	switch x := v.(type) {
	case string:
		return strings.ReplaceAll(x, "\\", "/")
	case M:
		out := make(M, len(x))
		for k, y := range x {
			out[k] = canonical(y)
		}
		return out
	case []string, []any:
		values := arr(x)
		out := make([]any, len(values))
		for i, y := range values {
			out[i] = canonical(y)
		}
		return out
	}
	return v
}
func digest(v any) string { return "sha256:" + hexHash(compact(canonical(v))) }

func orderedKeys(raw []byte) []string {
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	var result []string
	seen := map[string]bool{}
	for d.More() {
		k, err := d.Token()
		var value json.RawMessage
		if err != nil || d.Decode(&value) != nil {
			return nil
		}
		key := str(k)
		if !seen[key] {
			seen[key] = true
			result = append(result, key)
		}
	}
	return result
}

func dependencyNames(projection M) []string {
	if order, ok := projection["dependencyNames"].([]string); ok {
		return order
	}
	return keys(obj(projection["dependencies"]))
}

func project(root string) (M, error) {
	dir, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("repository root is not a directory: %s", root)
	}
	files := []string{}
	err = filepath.WalkDir(dir, func(path string, e fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == dir {
			return nil
		}
		switch e.Name() {
		case ".git", ".audit", "node_modules":
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if e.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files = append(files, strings.ReplaceAll(rel, "\\", "/"))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	deps := M{}
	names := []string{}
	entries, manifests := []any{}, []any{}
	if i := sort.SearchStrings(files, "package.json"); i < len(files) && files[i] == "package.json" {
		b, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			return nil, err
		}
		var fields map[string]json.RawMessage
		var manifest M
		if json.Unmarshal(b, &fields) != nil || json.Unmarshal(b, &manifest) != nil || manifest == nil {
			manifest = M{}
			fields = nil
		}
		for _, field := range []string{"dependencies", "devDependencies"} {
			for _, name := range orderedKeys(fields[field]) {
				if _, ok := deps[name]; !ok {
					names = append(names, name)
				}
				deps[name] = obj(manifest[field])[name]
			}
		}
		switch bins := manifest["bin"].(type) {
		case string:
			entries = append(entries, bins)
		case M:
			for _, name := range orderedKeys(fields["bin"]) {
				entries = append(entries, bins[name])
			}
		}
		manifest["path"] = "package.json"
		manifests = append(manifests, manifest)
	}
	return M{
		"files":           stringsToAny(files),
		"dependencies":    deps,
		"dependencyNames": names,
		"entrypoints":     entries,
		"manifests":       manifests,
		"buildOutputs":    []any{},
	}, nil
}
