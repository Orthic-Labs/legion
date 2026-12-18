package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/Orthic-Labs/legion/internal/state"
)

var (
	ciTargetSlugRx = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+){1,2}$`)
	ciTargetShaRx  = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
)

type liveCITargetInfo struct{ slug, sha, repoKey, dedupeKey string }

func ciTargetField(arg string) (string, bool) {
	for _, prefix := range []string{"--field=", "--raw-field="} {
		if strings.HasPrefix(arg, prefix) {
			return strings.TrimPrefix(arg, prefix), true
		}
	}
	if strings.HasPrefix(arg, "-f") || strings.HasPrefix(arg, "-F") {
		if rest := arg[2:]; rest != "" {
			return rest, true
		}
	}
	return "", false
}

// liveCITarget reads the repository and commit a hosted workflow dispatch
// names: gh workflow run ... --repo <slug> -f expected_sha=<sha>. Both must be
// present; a dispatch that names only one has no target and is keyed to the
// checkout as before. The intent and the dedup key then belong to that
// repository and commit, not to the checkout the command runs in.
func liveCITarget(kind string, entries []ShellEntry) (liveCITargetInfo, bool) {
	if kind != "ci" {
		return liveCITargetInfo{}, false
	}
	for _, e := range entries {
		if e.Exe != "gh" || len(e.Argv) < 2 || e.Argv[0] != "workflow" || e.Argv[1] != "run" {
			continue
		}
		var slug, sha string
		args := e.Argv[2:]
		for i := 0; i < len(args); i++ {
			a := args[i]
			switch {
			case a == "--repo" || a == "-R":
				if i+1 < len(args) {
					slug = args[i+1]
					i++
				}
			case strings.HasPrefix(a, "--repo="):
				slug = strings.TrimPrefix(a, "--repo=")
			case a == "-f" || a == "-F" || a == "--field" || a == "--raw-field":
				if i+1 < len(args) {
					if v, ok := strings.CutPrefix(args[i+1], "expected_sha="); ok {
						sha = v
					}
					i++
				}
			default:
				if v, ok := ciTargetField(a); ok {
					if w, ok := strings.CutPrefix(v, "expected_sha="); ok {
						sha = w
					}
				}
			}
		}
		if !ciTargetSlugRx.MatchString(slug) || !ciTargetShaRx.MatchString(sha) {
			continue
		}
		slug, sha = strings.ToLower(slug), strings.ToLower(sha)
		sum := sha256.Sum256([]byte("ci\x00" + slug + "\x00" + sha))
		return liveCITargetInfo{slug: slug, sha: sha, repoKey: state.SlugKey(slug), dedupeKey: hex.EncodeToString(sum[:])}, true
	}
	return liveCITargetInfo{}, false
}
