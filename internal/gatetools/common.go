// Package gatetools ports Legion's Python gate and development tooling to Go.
package gatetools

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Tool is the shape every ported command shares: it runs in repo with the
// remaining arguments and returns a process exit code.
type Tool func(repo string, args []string, out, errOut io.Writer) int

// FindRepoRoot walks up from start until it finds a directory that holds
// .gate.toml (or legacy gate.json) and a contracts directory, and returns start when none does.
func FindRepoRoot(start string) string {
	abs, err := filepath.Abs(start)
	if err != nil {
		return start
	}
	dir := abs
	for {
		if (isFile(filepath.Join(dir, ".gate.toml")) || isFile(filepath.Join(dir, "gate.json"))) && isDir(filepath.Join(dir, "contracts")) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return abs
		}
		dir = parent
	}
}

// ExtractRepoFlag removes a leading-position-independent `--repo <dir>` pair
// from args and returns the repository root and the remaining arguments.
func ExtractRepoFlag(args []string) (string, []string) {
	rest := make([]string, 0, len(args))
	repo := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--repo" && i+1 < len(args) {
			repo = args[i+1]
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	if repo == "" {
		cwd, err := os.Getwd()
		if err != nil {
			cwd = "."
		}
		repo = FindRepoRoot(cwd)
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		abs = repo
	}
	return abs, rest
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// NormalizeNewlines mimics Python's universal-newline text mode.
func NormalizeNewlines(s string) string {
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// ReadText reads a UTF-8 file the way Python's open(..., encoding="utf-8") does.
func ReadText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return NormalizeNewlines(string(b)), nil
}

// ReadTextRaw reads a file without newline translation (Python newline="").
func ReadTextRaw(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// SHA256Hex returns the lowercase hex SHA-256 of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SHA256Text returns the hex SHA-256 of the UTF-8 bytes of s.
func SHA256Text(s string) string { return SHA256Hex([]byte(s)) }

// Slash converts OS separators to forward slashes.
func Slash(p string) string { return strings.ReplaceAll(p, "\\", "/") }

// RelSlash returns p relative to base with forward slashes.
func RelSlash(base, p string) string {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return Slash(p)
	}
	return filepath.ToSlash(rel)
}

// Git runs git in repo and returns stdout; a non-zero exit is an error.
func Git(repo string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return stdout.Bytes(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, msg)
		}
		return stdout.Bytes(), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

// SplitNUL splits NUL-terminated records and drops empty ones.
func SplitNUL(b []byte) []string {
	var out []string
	for _, p := range strings.Split(string(b), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// PlatformFolds reports whether paths compare case-insensitively on this host
// (the win32 and darwin behaviour of the Python store).
func PlatformFolds() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

var fnmatchCache sync.Map

// FnmatchCase reports whether name matches the shell pattern pat exactly as
// Python's fnmatch.fnmatchcase does: `*` crosses `/`, `?`, `[seq]`, `[!seq]`.
func FnmatchCase(name, pat string) bool {
	if v, ok := fnmatchCache.Load(pat); ok {
		return v.(*regexp.Regexp).MatchString(name)
	}
	re, err := regexp.Compile(fnmatchTranslate(pat))
	if err != nil {
		return false
	}
	fnmatchCache.Store(pat, re)
	return re.MatchString(name)
}

func fnmatchTranslate(pat string) string {
	runes := []rune(pat)
	n := len(runes)
	var sb strings.Builder
	sb.WriteString("^(?s:")
	for i := 0; i < n; {
		c := runes[i]
		i++
		switch c {
		case '*':
			sb.WriteString(".*")
		case '?':
			sb.WriteString(".")
		case '[':
			j := i
			if j < n && runes[j] == '!' {
				j++
			}
			if j < n && runes[j] == ']' {
				j++
			}
			for j < n && runes[j] != ']' {
				j++
			}
			if j >= n {
				sb.WriteString(`\[`)
				continue
			}
			stuff := string(runes[i:j])
			i = j + 1
			neg := false
			if strings.HasPrefix(stuff, "!") {
				neg = true
				stuff = stuff[1:]
			}
			stuff = strings.ReplaceAll(stuff, `\`, `\\`)
			stuff = strings.ReplaceAll(stuff, `[`, `\[`)
			if !neg && strings.HasPrefix(stuff, "^") {
				stuff = `\` + stuff
			}
			if neg {
				sb.WriteString("[^" + stuff + "]")
			} else {
				sb.WriteString("[" + stuff + "]")
			}
		default:
			sb.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	sb.WriteString(")$")
	return sb.String()
}

// GlobMatch is lg._glob_match: case-folded on win32 and darwin, and a pattern
// without a slash matches the final path segment only.
func GlobMatch(rel, pattern string) bool {
	if PlatformFolds() {
		rel, pattern = strings.ToLower(rel), strings.ToLower(pattern)
	}
	target := rel
	if !strings.Contains(pattern, "/") {
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			target = rel[i+1:]
		}
	}
	return FnmatchCase(target, pattern)
}

// PySplitSpace trims Python-style whitespace on the left.
func trimLeftSpace(s string) string { return strings.TrimLeftFunc(s, unicode.IsSpace) }

// sortedKeys returns the keys of a string-keyed map in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// errNotFound marks a missing file or section.
var errNotFound = errors.New("not found")

// walkFiles lists regular files under dir in lexical order, skipping the named
// directories. A missing dir yields nothing, like os.walk.
func walkFiles(dir string, skipDirs ...string) []string {
	var out []string
	skip := map[string]bool{}
	for _, s := range skipDirs {
		skip[s] = true
	}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && skip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		out = append(out, p)
		return nil
	})
	sort.Strings(out)
	return out
}

func runtimeGOOS() string { return runtime.GOOS }
