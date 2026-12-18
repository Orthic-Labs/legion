package state

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Platform string

const (
	Windows Platform = "win32"
	Darwin  Platform = "darwin"
	Linux   Platform = "linux"
)

var (
	ErrNotAbsolute = errors.New("state: path is not absolute")
	ErrUnsupported = errors.New("state: path form is not supported")
	ErrInvalidPath = errors.New("state: path is not valid text")
	ErrNoCommonDir = errors.New("state: no git common directory")
)

func HostPlatform() Platform {
	switch runtime.GOOS {
	case "windows":
		return Windows
	case "darwin":
		return Darwin
	}
	return Linux
}

type location struct {
	root  string
	parts []string
}

func separator(p Platform) string {
	if p == Windows {
		return `\`
	}
	return "/"
}

func (l location) native(p Platform) string {
	return l.root + strings.Join(l.parts, separator(p))
}

func isLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func collapse(rest, sep string) []string {
	var parts []string
	for _, c := range strings.Split(rest, sep) {
		switch c {
		case "", ".":
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		default:
			parts = append(parts, c)
		}
	}
	return parts
}

func badWindowsComponent(c string) bool {
	if c == "" || c == "." || c == ".." {
		return false
	}
	if last := c[len(c)-1]; last == '.' || last == ' ' {
		return true
	}
	for _, r := range c {
		if r < 0x20 || strings.ContainsRune(`<>:"|?*`, r) {
			return true
		}
	}
	return false
}

func parsePosix(path string) (location, error) {
	if path[0] != '/' {
		return location{}, ErrNotAbsolute
	}
	lead := len(path) - len(strings.TrimLeft(path, "/"))
	root := "/"
	if lead == 2 {
		root = "//"
	}
	return location{root: root, parts: collapse(path[lead:], "/")}, nil
}

func parseWindows(path string) (location, error) {
	s := strings.ReplaceAll(path, "/", `\`)
	if strings.HasPrefix(s, `\\?\`) || strings.HasPrefix(s, `\\.\`) {
		return location{}, ErrUnsupported
	}
	var root, rest string
	switch {
	case len(s) >= 2 && isLetter(s[0]) && s[1] == ':':
		if len(s) < 3 || s[2] != '\\' {
			return location{}, ErrNotAbsolute
		}
		root, rest = s[:2]+`\`, s[3:]
	case strings.HasPrefix(s, `\\`):
		body := s[2:]
		i := strings.IndexByte(body, '\\')
		if i <= 0 {
			return location{}, ErrUnsupported
		}
		server, tail := body[:i], body[i+1:]
		share := tail
		if j := strings.IndexByte(tail, '\\'); j >= 0 {
			share, rest = tail[:j], tail[j+1:]
		}
		if share == "" || badWindowsComponent(server) || badWindowsComponent(share) {
			return location{}, ErrUnsupported
		}
		root = `\\` + server + `\` + share + `\`
	default:
		return location{}, ErrNotAbsolute
	}
	for _, c := range strings.Split(rest, `\`) {
		if badWindowsComponent(c) {
			return location{}, ErrUnsupported
		}
	}
	return location{root: root, parts: collapse(rest, `\`)}, nil
}

func parseLocation(p Platform, path string) (location, error) {
	if p != Windows && p != Darwin && p != Linux {
		return location{}, ErrUnsupported
	}
	if path == "" {
		return location{}, ErrNotAbsolute
	}
	if !utf8.ValidString(path) || strings.ContainsRune(path, 0) {
		return location{}, ErrInvalidPath
	}
	if p == Windows {
		return parseWindows(path)
	}
	return parsePosix(path)
}

const wordMidLetters = "'.:··՟״‘’․‧︓﹒﹕＇．："

func isCased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) ||
		unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

func isCaseIgnorable(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk) ||
		strings.ContainsRune(wordMidLetters, r)
}

func isFinalSigma(rs []rune, i int) bool {
	preceded := false
	for j := i - 1; j >= 0; j-- {
		if isCaseIgnorable(rs[j]) {
			continue
		}
		preceded = isCased(rs[j])
		break
	}
	if !preceded {
		return false
	}
	for j := i + 1; j < len(rs); j++ {
		if isCaseIgnorable(rs[j]) {
			continue
		}
		return !isCased(rs[j])
	}
	return true
}

func foldCase(text string) string {
	rs := []rune(text)
	var b strings.Builder
	for i, r := range rs {
		switch {
		case r == 0x130:
			b.WriteString("i̇")
		case r == 0x3A3 && isFinalSigma(rs, i):
			b.WriteRune(0x3C2)
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func NormalizedAbs(p Platform, path string) (string, error) {
	loc, err := parseLocation(p, path)
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(loc.native(p), `\`, "/")
	if p == Windows && len(text) >= 2 && text[1] == ':' && isLetter(text[0]) {
		text = string(text[0]|0x20) + text[1:]
	}
	text = strings.TrimRight(text, "/")
	if text == "" {
		text = "/"
	}
	if p == Windows || p == Darwin {
		return foldCase(text), nil
	}
	return text, nil
}

// SlugKey is the repo key of a hosted repository named by its slug
// (owner/name), so a request aimed at a repository other than the checkout is
// recorded against that repository.
func SlugKey(slug string) string {
	return digest16("github.com/" + strings.ToLower(strings.TrimSpace(slug)))
}

func digest16(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:16]
}

func endsWithSeparator(p Platform, s string) bool {
	if s == "" {
		return false
	}
	c := s[len(s)-1]
	return c == '/' || (p == Windows && c == '\\')
}

func joinPath(p Platform, base string, elems ...string) string {
	out := base
	for _, e := range elems {
		if !endsWithSeparator(p, out) {
			out += separator(p)
		}
		out += e
	}
	return out
}

func RepoKey(p Platform, commonDir string) (string, error) {
	if commonDir == "" {
		return "", ErrNoCommonDir
	}
	text, err := NormalizedAbs(p, commonDir)
	if err != nil {
		return "", err
	}
	return digest16(text), nil
}

func legionHome(p Platform, home string) (string, error) {
	if _, err := parseLocation(p, home); err != nil {
		return "", err
	}
	return joinPath(p, home, ".legion"), nil
}

func RepoDBPath(p Platform, home, project, commonDir string) (string, error) {
	if commonDir != "" {
		loc, err := parseLocation(p, commonDir)
		if err != nil {
			return "", err
		}
		return joinPath(p, loc.native(p), "legion", "state.db"), nil
	}
	text, err := NormalizedAbs(p, project)
	if err != nil {
		return "", err
	}
	base, err := legionHome(p, home)
	if err != nil {
		return "", err
	}
	return joinPath(p, base, "nogit", digest16(text), "state.db"), nil
}

func UserDBPath(p Platform, home string) (string, error) {
	base, err := legionHome(p, home)
	if err != nil {
		return "", err
	}
	return joinPath(p, base, "user.db"), nil
}
