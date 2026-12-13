// Package foundation is the Go port of tools/foundation/foundation.py: the
// atom-report validator and analytics exporter behind lg-foundation. The
// Python is the reference; this package keeps its subcommands, arguments,
// exit codes, stdout and stderr text, and the files it writes.
package foundation

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

// reportError is the Python ReportError family (ReadError, TableError,
// ManifestError and SnapshotError all derive from it).
type reportError struct {
	msg string
}

func (e *reportError) Error() string { return e.msg }

func newReportError(format string, args ...any) *reportError {
	return &reportError{msg: fmt.Sprintf(format, args...)}
}

// isPySpace is str.isspace for one code point: Unicode White_Space plus the
// four ASCII separators U+001C to U+001F that Python also counts.
func isPySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// pyStrip is str.strip().
func pyStrip(s string) string { return strings.TrimFunc(s, isPySpace) }

// pyLstrip is str.lstrip().
func pyLstrip(s string) string { return strings.TrimLeftFunc(s, isPySpace) }

// pyRstrip is str.rstrip().
func pyRstrip(s string) string { return strings.TrimRightFunc(s, isPySpace) }

// osError renders an OSError the way io_message does.
func osError(strerror string, code int) string {
	return fmt.Sprintf("%s (os error %d)", strerror, code)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// ioMessage is io_message: strerror and the OS error number, in the wording
// Python's C runtime uses for the common cases.
func ioMessage(err error) string {
	var errno syscall.Errno
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return osError("No such file or directory", 2)
	case errors.Is(err, fs.ErrPermission):
		return osError("Permission denied", 13)
	case errors.Is(err, fs.ErrExist):
		return osError("File exists", 17)
	case errors.Is(err, syscall.ENOTDIR):
		return osError("Not a directory", 20)
	case errors.Is(err, syscall.EISDIR):
		return osError("Is a directory", 21)
	case errors.As(err, &errno):
		return osError(capitalize(errno.Error()), int(errno))
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	return err.Error()
}

// directoryMessage is what open() reports for a directory: EACCES on Windows
// and EISDIR elsewhere.
func directoryMessage() string {
	if runtime.GOOS == "windows" {
		return osError("Permission denied", 13)
	}
	return osError("Is a directory", 21)
}

// readBytes is read_bytes.
func readBytes(path string) ([]byte, error) {
	info, statErr := os.Stat(path)
	if statErr == nil && info.IsDir() {
		return nil, newReportError("%s", directoryMessage())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, newReportError("%s", ioMessage(err))
	}
	return data, nil
}

// readText is read_text: the whole file as strict UTF-8.
func readText(path string) (string, error) {
	data, err := readBytes(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", newReportError("stream did not contain valid UTF-8")
	}
	return string(data), nil
}

// debugStr is debug_str: a Rust-style Debug rendering of a string.
func debugStr(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, ch := range value {
		switch {
		case ch == '\t':
			b.WriteString(`\t`)
		case ch == '\r':
			b.WriteString(`\r`)
		case ch == '\n':
			b.WriteString(`\n`)
		case ch == '\\':
			b.WriteString(`\\`)
		case ch == '"':
			b.WriteString(`\"`)
		case ch == 0:
			b.WriteString(`\0`)
		case unicode.Is(unicode.Mn, ch) || unicode.Is(unicode.Me, ch) || !unicode.IsPrint(ch):
			fmt.Fprintf(&b, `\u{%x}`, ch)
		default:
			b.WriteRune(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// pyTuple is py_tuple: a tuple of strings as Python would repr it for these
// messages (no quote escaping).
func pyTuple(items []string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = "'" + item + "'"
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// firstRunes returns at most n code points of s.
func firstRunes(s string, n int) string {
	count := 0
	for i := range s {
		if count == n {
			return s[:i]
		}
		count++
	}
	return s
}

// tupleKey encodes a tuple of strings as an unambiguous map key.
func tupleKey(parts []string) string {
	var b strings.Builder
	for _, p := range parts {
		fmt.Fprintf(&b, "%d:%s;", len(p), p)
	}
	return b.String()
}

// tupleSet is a Python set of string tuples.
type tupleSet struct {
	items map[string][]string
}

func newTupleSet() *tupleSet { return &tupleSet{items: map[string][]string{}} }

func (s *tupleSet) add(parts ...string) {
	s.items[tupleKey(parts)] = slices.Clone(parts)
}

func (s *tupleSet) has(parts ...string) bool {
	_, ok := s.items[tupleKey(parts)]
	return ok
}

func (s *tupleSet) len() int { return len(s.items) }

// sorted returns the tuples in Python's tuple ordering.
func (s *tupleSet) sorted() [][]string {
	return sortedTuples(s.items)
}

// minus is the sorted set difference s - other.
func (s *tupleSet) minus(other *tupleSet) [][]string {
	rest := map[string][]string{}
	for k, v := range s.items {
		if _, ok := other.items[k]; !ok {
			rest[k] = v
		}
	}
	return sortedTuples(rest)
}

func sortedTuples(m map[string][]string) [][]string {
	out := make([][]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return slices.Compare(out[i], out[j]) < 0 })
	return out
}

// sortedKeys returns the keys of a string-keyed map in sorted order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// issues collects validation messages in order.
type issues struct {
	list []string
}

func (is *issues) add(format string, args ...any) {
	is.list = append(is.list, fmt.Sprintf(format, args...))
}

// realPath is os.path.realpath without strict: every existing component is
// resolved through symbolic links and junctions, and the rest is appended
// lexically.
func realPath(p string) string {
	abs := p
	if !filepath.IsAbs(p) {
		if cwd, err := os.Getwd(); err == nil {
			abs = cwd + string(filepath.Separator) + p
		}
	}
	vol := filepath.VolumeName(abs)
	rest := abs[len(vol):]
	sep := string(filepath.Separator)
	resolved := vol + sep
	missing := false
	for _, comp := range strings.FieldsFunc(rest, func(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(uint8(r)) }) {
		switch comp {
		case ".":
			continue
		case "..":
			if parent := filepath.Dir(resolved); parent != resolved {
				resolved = parent
			}
			continue
		}
		next := filepath.Join(resolved, comp)
		if !missing {
			if _, err := os.Lstat(next); err == nil {
				if target, err := filepath.EvalSymlinks(next); err == nil {
					resolved = target
					continue
				}
			} else {
				missing = true
			}
		}
		resolved = next
	}
	return filepath.Clean(resolved)
}

// pathWithin is path_within on two resolved paths.
func pathWithin(candidate, root string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// joinRoot is join_root: root and a repository-relative path joined with "/".
func joinRoot(root, relative string) string {
	base := root
	if runtime.GOOS == "windows" {
		base = strings.ReplaceAll(root, `\`, "/")
	}
	return strings.TrimRight(base, "/") + "/" + relative
}

// normcase is os.path.normcase.
func normcase(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(strings.ReplaceAll(p, "/", `\`))
	}
	return p
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

// boundaryAt is the regex \b at byte offset i of s, Unicode-aware like
// Python's str patterns.
func boundaryAt(s string, i int) bool {
	before, after := false, false
	if i > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		before = isWordRune(r)
	}
	if i < len(s) {
		r, _ := utf8.DecodeRuneInString(s[i:])
		after = isWordRune(r)
	}
	return before != after
}

// wordAt reports whether any occurrence of one of the lowercase ASCII phrases
// in s sits on word boundaries (\b phrase \b).
func wordAt(s string, phrases ...string) bool {
	for _, phrase := range phrases {
		for from := 0; from <= len(s); {
			idx := strings.Index(s[from:], phrase)
			if idx < 0 {
				break
			}
			idx += from
			if boundaryAt(s, idx) && boundaryAt(s, idx+len(phrase)) {
				return true
			}
			from = idx + 1
		}
	}
	return false
}

// comparisonProse is the second alternative of LEDGER_PROSE:
// \b(?:versus|compared (?:to|with))\s+(?:another|other|repository|repo)\b.
func comparisonProse(s string) bool {
	for _, connector := range []string{"versus", "compared to", "compared with"} {
		for from := 0; from <= len(s); {
			idx := strings.Index(s[from:], connector)
			if idx < 0 {
				break
			}
			idx += from
			from = idx + 1
			if !boundaryAt(s, idx) {
				continue
			}
			tail := s[idx+len(connector):]
			trimmed := pyLstrip(tail)
			if len(trimmed) == len(tail) {
				continue
			}
			for _, target := range []string{"another", "other", "repository", "repo"} {
				if strings.HasPrefix(trimmed, target) && boundaryAt(trimmed, len(target)) {
					return true
				}
			}
		}
	}
	return false
}

// ledgerProse is LEDGER_PROSE.search on lowercased text.
func ledgerProse(s string) bool {
	return wordAt(s, "best observed", "winner", "outperform", "outperforms", "outperformed", "outperforming", "better than") ||
		comparisonProse(s) || strings.Contains(s, "★")
}

// winnerProse is WINNER_PROSE.search on lowercased text.
func winnerProse(s string) bool {
	return wordAt(s, "best observed", "winner", "outperform", "outperforms", "outperformed", "outperforming") ||
		strings.Contains(s, "★")
}

// committedPromotion is COMMITTED_PROMOTION.search.
func committedPromotion(s string) bool {
	for _, tail := range []string{"promote", "yes", "committed"} {
		if strings.Contains(s, "promotion="+tail) {
			return true
		}
	}
	return false
}

// isStableID is STABLE_ID.fullmatch.
func isStableID(v string) bool {
	if v == "" {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		alnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 {
			if !alnum {
				return false
			}
			continue
		}
		if !alnum && c != '.' && c != '_' && c != ':' && c != '-' {
			return false
		}
	}
	return true
}
