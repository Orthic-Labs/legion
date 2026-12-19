package hookcli

import (
	"path/filepath"
	"testing"
)

const (
	goModBefore = "module example.test/app\n\ngo 1.24\n\nrequire (\n\tgithub.com/spf13/cobra v1.8.0\n\tgolang.org/x/sync v0.7.0\n)\n"
	goModAfter  = "module example.test/app\n\ngo 1.24\n\nrequire (\n\tgithub.com/google/uuid v1.6.0\n\tgithub.com/spf13/cobra v1.8.0\n\tgolang.org/x/sync v0.7.0\n)\n"
	uuidLine    = "legion ground: github.com/google/uuid v1.6.0 (go.mod)"
)

func (j *journey) manifestTool(event, tool string, input map[string]any) string {
	input["file_path"] = filepath.Join(j.project, "go.mod")
	payload := map[string]any{"tool_name": tool, "tool_input": input}
	if event == "post_tool" {
		payload["tool_response"] = map[string]any{"filePath": "go.mod"}
	}
	return j.hook(event, payload)
}

func TestGroundingSeesAFirstManifestEdit(t *testing.T) {
	edit := map[string]any{"old_string": "\tgithub.com/spf13/cobra v1.8.0\n", "new_string": "\tgithub.com/google/uuid v1.6.0\n\tgithub.com/spf13/cobra v1.8.0\n"}
	copyOf := func(m map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range m {
			out[k] = v
		}
		return out
	}
	for _, host := range []string{"claude", "codex"} {
		t.Run(host+" with the edit seen before it is made", func(t *testing.T) {
			j := newJourney(t, host)
			j.manifestTool("pre_tool", "Edit", copyOf(edit))
			j.write("go.mod", goModAfter)
			out := j.manifestTool("post_tool", "Edit", copyOf(edit))
			has(t, "the added dependency is grounded on the first manifest edit of the session", out, uuidLine)
			lacks(t, "and a dependency the edit did not touch is not", out, "spf13/cobra v1.8.0 (go.mod)", "golang.org/x/sync")
			has(t, "the row names the trigger", joinNotes(j), `"trigger":"manifest","package":"github.com/google/uuid","version":"v1.6.0"`)
		})
		t.Run(host+" with only the event after the edit", func(t *testing.T) {
			j := newJourney(t, host)
			j.write("go.mod", goModAfter)
			out := j.manifestTool("post_tool", "Edit", copyOf(edit))
			has(t, "the change is derived from the edit itself", out, uuidLine)
			lacks(t, "and nothing else is grounded", out, "spf13/cobra v1.8.0 (go.mod)", "golang.org/x/sync")
		})
		t.Run(host+" with a whole-file write and nothing cached", func(t *testing.T) {
			j := newJourney(t, host)
			j.write("go.mod", goModAfter)
			out := j.manifestTool("post_tool", "Write", map[string]any{"content": goModAfter})
			has(t, "the change is derived from the committed manifest", out, uuidLine)
			lacks(t, "and nothing else is grounded", out, "spf13/cobra v1.8.0 (go.mod)", "golang.org/x/sync")
		})
		t.Run(host+" with a manifest edit that changes no dependency", func(t *testing.T) {
			j := newJourney(t, host)
			same := map[string]any{"old_string": "go 1.24\n", "new_string": "go 1.25\n"}
			j.write("go.mod", "module example.test/app\n\ngo 1.25\n\nrequire (\n\tgithub.com/spf13/cobra v1.8.0\n\tgolang.org/x/sync v0.7.0\n)\n")
			lacks(t, "no line is added", j.manifestTool("post_tool", "Edit", same), "legion ground:")
		})
	}
}

func TestGroundingReadsTheInstalledPackageWhenItSpeaks(t *testing.T) {
	j := newJourney(t, "claude")
	j.write("package.json", `{"dependencies": {"left-pad": "^1.3.0", "zod": "^3.22.0"}}`)
	j.write("package-lock.json", `{"packages": {"node_modules/left-pad": {"version": "1.3.0"}, "node_modules/zod": {"version": "3.22.4"}}}`)
	j.write("node_modules/left-pad/package.json", `{"name": "left-pad", "version": "1.3.0"}`)
	j.write("node_modules/zod/package.json", `{"name": "zod", "version": "3.22.4"}`)
	first := j.hook("prompt", map[string]any{"prompt": "Upgrade zod to the latest release"})
	has(t, "the first line builds and stores the index", first, "legion ground: zod 3.22.4 (package-lock.json); installed source")
	lacks(t, "the installed copy matches the lockfile", first, "installed 3.")
	j.write("node_modules/left-pad/package.json", `{"name": "left-pad", "version": "1.4.0"}`)
	second := j.hook("prompt", map[string]any{"prompt": "Upgrade left-pad to the latest release"})
	has(t, "a package reinstalled with no lockfile change is read again, not taken from the stored index", second,
		"legion ground: left-pad lockfile 1.3.0 (package-lock.json), installed 1.4.0; installed source")
}

func joinNotes(j *journey) string {
	out := ""
	for _, n := range j.notes() {
		out += n + "\n"
	}
	return out
}
