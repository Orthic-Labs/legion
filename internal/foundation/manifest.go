package foundation

import (
	"strings"
)

// manifest is the source-root manifest passed with --manifest.
type manifest struct {
	product             string
	repoRoots           map[string]string
	scopeRepos          map[string][]string
	repoTargets         map[string]map[string][]string
	repoRevisions       map[string]string
	productRootDeclared bool
}

func validCommitID(commit string) bool {
	if len(commit) != 40 && len(commit) != 64 {
		return false
	}
	for i := 0; i < len(commit); i++ {
		c := commit[i]
		if !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func parseRevisionMap(value any) (map[string]string, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, newReportError("REVISION_UNPROVEN: repo_revisions must be an object")
	}
	parsed := map[string]string{}
	for _, repo := range sortedKeys(object) {
		revision, ok := object[repo].(string)
		if !ok || pyStrip(revision) == "" {
			return nil, newReportError("REVISION_UNPROVEN: repo_revisions.%s must be a non-empty commit ID string", repo)
		}
		parsed[repo] = revision
	}
	return parsed, nil
}

func (m *manifest) platformsNonEmpty(repo, scope string) bool {
	platforms := m.repoTargets[repo][scope]
	if len(platforms) == 0 {
		return false
	}
	for _, p := range platforms {
		if pyStrip(p) == "" {
			return false
		}
	}
	return true
}

func (m *manifest) finish(currentProductRoot *string) (*manifest, error) {
	declared := currentProductRoot != nil
	if declared {
		m.repoRoots[m.product] = *currentProductRoot
		m.productRootDeclared = true
	}
	for _, repo := range sortedKeys(m.repoRevisions) {
		revision := m.repoRevisions[repo]
		if _, ok := m.repoRoots[repo]; !ok {
			return nil, newReportError("REVISION_UNPROVEN: repo_revisions references unknown repository `%s`", repo)
		}
		if !validCommitID(revision) {
			return nil, newReportError("REVISION_UNPROVEN: repo_revisions has invalid full commit ID for `%s`", repo)
		}
	}
	for _, scope := range sortedKeys(m.scopeRepos) {
		for _, repo := range m.scopeRepos[scope] {
			if _, ok := m.repoRoots[repo]; !ok {
				return nil, newReportError("scope `%s` references unknown repository `%s`", scope, repo)
			}
			if !m.platformsNonEmpty(repo, scope) {
				return nil, newReportError("repo_targets lacks non-empty `%s` / `%s` platform list", repo, scope)
			}
		}
		if declared && !m.platformsNonEmpty(m.product, scope) {
			return nil, newReportError("repo_targets lacks non-empty `%s` / `%s` platform list", m.product, scope)
		}
	}
	return m, nil
}

// loadManifest is load_manifest.
func loadManifest(path string) (*manifest, error) {
	text, err := readText(path)
	if err != nil {
		return nil, newReportError("invalid manifest: %s", err.Error())
	}
	value, err := parseJSON(text)
	if err != nil {
		return nil, newReportError("invalid manifest: %s", err.Error())
	}
	document, _ := value.(map[string]any)
	if document == nil {
		document = map[string]any{}
	}
	repoRoots := map[string]string{}
	if roots, ok := document["repo_roots"].(map[string]any); ok {
		for k, v := range roots {
			if s, ok := v.(string); ok {
				repoRoots[k] = s
			}
		}
	}
	scopeRepos := map[string][]string{}
	if scopes, ok := document["scope_repos"].(map[string]any); ok {
		for scope, repos := range scopes {
			if list, ok := repos.([]any); ok {
				names := []string{}
				for _, r := range list {
					if s, ok := r.(string); ok {
						names = append(names, s)
					}
				}
				scopeRepos[scope] = names
			}
		}
	}
	repoRevisions := map[string]string{}
	if raw, ok := document["repo_revisions"]; ok {
		repoRevisions, err = parseRevisionMap(raw)
		if err != nil {
			return nil, err
		}
	}
	for _, key := range []string{"repo_roots", "scope_repos", "repo_targets"} {
		if _, ok := document[key]; !ok {
			return nil, newReportError("invalid manifest: '%s'", key)
		}
	}
	targets, ok := document["repo_targets"].(map[string]any)
	if !ok {
		return nil, newReportError("invalid manifest: repo_targets must be an object")
	}
	repoTargets := map[string]map[string][]string{}
	for repo, perScope := range targets {
		entry := map[string][]string{}
		if scopes, ok := perScope.(map[string]any); ok {
			for scope, platforms := range scopes {
				names := []string{}
				if list, ok := platforms.([]any); ok {
					for _, p := range list {
						s, _ := p.(string)
						names = append(names, s)
					}
				}
				entry[scope] = names
			}
		}
		repoTargets[repo] = entry
	}
	product := "Current product"
	if s, ok := document["product"].(string); ok {
		product = strings.TrimFunc(s, isPySpace)
	}
	var productRoot *string
	if s, ok := document["current_product_root"].(string); ok && s != "" {
		productRoot = &s
	}
	m := &manifest{
		product:       product,
		repoRoots:     repoRoots,
		scopeRepos:    scopeRepos,
		repoTargets:   repoTargets,
		repoRevisions: repoRevisions,
	}
	return m.finish(productRoot)
}
