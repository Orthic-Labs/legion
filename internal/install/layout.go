package install

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// OneProgramFrom is the first release that ships one program, legion, with every
// tool a subcommand of it. Releases before it ship lg-guard, lg-decide and
// lg-hook beside a legion that has none of those subcommands.
const OneProgramFrom = "1.0.10"

// releaseParts reads a release version (an optional leading v, a pre-release or
// build suffix) as major, minor and patch. ok is false when it is not three
// numbers.
func releaseParts(version string) (n [3]int, ok bool) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if i := strings.IndexAny(version, "-+"); i >= 0 {
		version = version[:i]
	}
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return n, false
	}
	for i, p := range parts {
		if p == "" || len(p) > 9 || strings.Trim(p, "0123456789") != "" {
			return n, false
		}
		for _, c := range p {
			n[i] = n[i]*10 + int(c-'0')
		}
	}
	return n, true
}

// ReleaseLayout reports whether a release version is known and whether it is
// older than OneProgramFrom. An unreadable version is not known.
func ReleaseLayout(version string) (known, older bool) {
	n, ok := releaseParts(version)
	if !ok {
		return false, false
	}
	return true, n[0] < 1 || (n[0] == 1 && n[1] == 0 && n[2] < 10)
}

// readReleaseVersion reads share/legion/release.json of the release in root.
func readReleaseVersion(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, "share", "legion", "release.json"))
	if err != nil {
		return ""
	}
	var doc struct {
		Version string `json:"releaseVersion"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	return doc.Version
}

// ProgramsOfEarlierLayout reports whether the release in root is one that ships
// the separate lg-* programs, so that its checks are the lg-guard, lg-decide and
// lg-hook programs and not subcommands of legion (marker is the program the
// caller is after: lg-guard for the git hooks, lg-hook for the hook launcher).
// The release identity decides:
//
//   - 1.0.10 and later is one program, whatever an overlay or an old tree left in
//     bin, so a stray lg-* file never sends a check to an old program;
//   - 1.0.0 to 1.0.9 is the earlier layout even when the program is gone, so that
//     a check whose program is missing is reported as missing, not handed to a
//     legion that has no such subcommand and would refuse every commit;
//   - 0.x and a version that cannot be read are decided by the file, as the
//     earliest releases and development builds are told apart: the program is
//     there or it is not.
//
// The sh in the git hooks (gitShimHead) and in core/hooks/legion-hook is this function.
func ProgramsOfEarlierLayout(root, marker string) bool {
	version := readReleaseVersion(root)
	if n, ok := releaseParts(version); ok {
		if _, older := ReleaseLayout(version); !older {
			return false
		}
		if n[0] >= 1 {
			return true
		}
	}
	for _, name := range []string{marker, marker + ".exe"} {
		if info, err := os.Stat(filepath.Join(root, "bin", name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}
