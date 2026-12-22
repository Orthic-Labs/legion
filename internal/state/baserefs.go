package state

import "strings"

// BaseRefs lists the branches a change may be measured against, best first: the
// one origin/HEAD names, then the usual names that exist. git answers for all
// of them in one call, because a hook pays for every program it starts. git
// runs git and returns its output, or "" on failure.
func BaseRefs(git func(args ...string) string) []string {
	usual := []string{"refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/main", "refs/heads/master"}
	const head = "refs/remotes/origin/HEAD"
	args := append([]string{"for-each-ref", "--format=%(refname) %(symref)", head}, usual...)
	found := map[string]string{}
	for _, line := range strings.Split(git(args...), "\n") {
		name, target, _ := strings.Cut(strings.TrimSpace(line), " ")
		found[name] = target
	}
	short := func(ref string) string {
		return strings.TrimPrefix(strings.TrimPrefix(ref, "refs/remotes/"), "refs/heads/")
	}
	var refs []string
	if target := found[head]; target != "" {
		refs = append(refs, short(target))
	}
	for _, ref := range usual {
		if _, ok := found[ref]; ok && ref != found[head] {
			refs = append(refs, short(ref))
		}
	}
	return refs
}
