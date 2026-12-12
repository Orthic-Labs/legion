package audit

import (
	"fmt"
	"maps"
	"path"
	"slices"
)

type GoWorkspaceUse struct {
	Workspace string
	Uses      []string
}

type GoWorkspaceMembership struct {
	Workspace string
	Modules   []string
}

type GoWorkspaceReport struct {
	Workspaces []GoWorkspaceMembership
	Standalone []string
}

func ReconcileGoWorkspaces(frozen []string, observed []GoWorkspaceUse, modules []string) (GoWorkspaceReport, error) {
	mods, err := goWorkspaceSet(modules, "go.mod", "module")
	if err != nil {
		return GoWorkspaceReport{}, err
	}
	works, err := goWorkspaceSet(frozen, "go.work", "workspace")
	if err != nil {
		return GoWorkspaceReport{}, err
	}
	members := make(map[string][]string, len(works))
	for i, o := range observed {
		if _, ok := works[o.Workspace]; !ok {
			return GoWorkspaceReport{}, fmt.Errorf("audit: observed workspace %d %q: unknown", i, o.Workspace)
		}
		if _, dup := members[o.Workspace]; dup {
			return GoWorkspaceReport{}, fmt.Errorf("audit: observed workspace %d %q: duplicate", i, o.Workspace)
		}
		list, err := goWorkspaceUses(o, mods)
		if err != nil {
			return GoWorkspaceReport{}, err
		}
		members[o.Workspace] = list
	}
	report := GoWorkspaceReport{
		Workspaces: make([]GoWorkspaceMembership, 0, len(works)),
		Standalone: make([]string, 0),
	}
	used := make(map[string]struct{}, len(mods))
	for _, w := range slices.Sorted(maps.Keys(works)) {
		list, ok := members[w]
		if !ok {
			return GoWorkspaceReport{}, fmt.Errorf("audit: workspace %q: missing observed uses", w)
		}
		for _, m := range list {
			used[m] = struct{}{}
		}
		report.Workspaces = append(report.Workspaces, GoWorkspaceMembership{Workspace: w, Modules: list})
	}
	for _, m := range slices.Sorted(maps.Keys(mods)) {
		if _, ok := used[m]; !ok {
			report.Standalone = append(report.Standalone, m)
		}
	}
	return report, nil
}

func goWorkspaceUses(o GoWorkspaceUse, mods map[string]struct{}) ([]string, error) {
	if len(o.Uses) == 0 {
		return nil, fmt.Errorf("audit: workspace %q: no uses", o.Workspace)
	}
	seen := make(map[string]struct{}, len(o.Uses))
	for i, u := range o.Uses {
		if err := goWorkspacePath(u, "go.mod"); err != nil {
			return nil, fmt.Errorf("audit: workspace %q use %d %q: %w", o.Workspace, i, u, err)
		}
		if _, dup := seen[u]; dup {
			return nil, fmt.Errorf("audit: workspace %q use %d %q: duplicate", o.Workspace, i, u)
		}
		if _, ok := mods[u]; !ok {
			return nil, fmt.Errorf("audit: workspace %q use %d %q: unresolved module", o.Workspace, i, u)
		}
		seen[u] = struct{}{}
	}
	return slices.Sorted(maps.Keys(seen)), nil
}

func goWorkspaceSet(paths []string, base, kind string) (map[string]struct{}, error) {
	set := make(map[string]struct{}, len(paths))
	for i, p := range paths {
		if err := goWorkspacePath(p, base); err != nil {
			return nil, fmt.Errorf("audit: %s %d %q: %w", kind, i, p, err)
		}
		if _, dup := set[p]; dup {
			return nil, fmt.Errorf("audit: %s %d %q: duplicate", kind, i, p)
		}
		set[p] = struct{}{}
	}
	return set, nil
}

func goWorkspacePath(p, base string) error {
	if err := validate(p); err != nil {
		return err
	}
	if path.Base(p) != base {
		return fmt.Errorf("not a %s path", base)
	}
	return nil
}
