package audit

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// targetToken checks GOOS/GOARCH syntax only. Whether a target can run on this
// host is reported through Check "unsupported", and no target catalog is kept
// here, so a well-formed but unfamiliar value is accepted.
func targetToken(name, v string) string {
	if v == "" {
		return "missing GOOS or GOARCH"
	}
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return fmt.Sprintf("malformed %s %q", name, v)
		}
	}
	return ""
}

type GoVariant struct {
	Module string
	GOOS   string
	GOARCH string
	Tags   []string
	CGO    bool
	Check  string
}

type goKey struct {
	module string
	goos   string
	goarch string
	tags   string
	cgo    bool
	check  string
}

func goChecks(c string) bool {
	switch c {
	case "build", "vet", "test", "race", "unsupported":
		return true
	}
	return false
}

func (v GoVariant) key() (goKey, string) {
	tags := make([]string, 0, len(v.Tags))
	seen := make(map[string]struct{}, len(v.Tags))
	bad := ""
	for _, t := range v.Tags {
		if t == "" || strings.ContainsRune(t, ',') || strings.IndexFunc(t, unicode.IsSpace) >= 0 {
			bad = "invalid tag"
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		tags = append(tags, t)
	}
	sort.Strings(tags)
	k := goKey{v.Module, v.GOOS, v.GOARCH, strings.Join(tags, ","), v.CGO, v.Check}
	switch {
	case targetToken("GOOS", v.GOOS) != "":
		bad = targetToken("GOOS", v.GOOS)
	case targetToken("GOARCH", v.GOARCH) != "":
		bad = targetToken("GOARCH", v.GOARCH)
	case !goChecks(v.Check):
		bad = fmt.Sprintf("unknown check %q", v.Check)
	}
	return k, bad
}

func (k goKey) String() string {
	return fmt.Sprintf("%s %s/%s tags=%s cgo=%t", k.check, k.goos, k.goarch, k.tags, k.cgo)
}
