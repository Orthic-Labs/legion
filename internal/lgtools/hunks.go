package lgtools

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

const hunksUsage = `legion hunks                  hunks of the working tree vs the merge-base with the default branch (review scope)
legion hunks --worktree       unstaged and untracked changes (commit scope)
legion hunks --staged         staged changes
legion hunks --base REF       vs merge-base with REF
legion hunks --show h3 h7     print the full text of selected hunks (from the last listing)
legion hunks --jsonl          one JSON object per hunk {id,file,add,del,text}
legion hunks --stage h1 h4    stage exactly these hunks (after a --worktree listing)
`

// hunkCache is the .legion/state/hunks.json listing that --show and --stage read.
type hunkCache struct {
	Mode  string         `json:"mode"`
	Base  *string        `json:"base"`
	Hunks []repoctx.Hunk `json:"hunks"`
}

func hunkObject(h repoctx.Hunk) repoctx.Object {
	return repoctx.Object{
		{Key: "id", Value: h.ID},
		{Key: "file", Value: h.File},
		{Key: "header", Value: h.Header},
		{Key: "file_header", Value: h.FileHeader},
		{Key: "new_file", Value: h.NewFile},
		{Key: "add", Value: h.Add},
		{Key: "del", Value: h.Del},
		{Key: "text", Value: h.Text},
	}
}

// hunkNum is the number in an id such as "h12" (int(id[1:])).
func hunkNum(id string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(id, "h"))
	return n
}

// pyStrList formats strings the way Python's repr of a list of str does.
func pyStrList(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = "'" + s + "'"
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// RunHunks is bin/lg-hunks: list, show and stage diff hunks by id.
func RunHunks(args []string, stdout, stderr io.Writer) int {
	if hasFlag(args, "--help") || hasFlag(args, "-h") {
		fmt.Fprint(stdout, hunksUsage)
		return 0
	}
	proj, err := repoctx.ProjectRoot()
	if err != nil {
		return fail(stderr, "lg-hunks", err.Error())
	}
	stateDir, err := repoctx.LegionDir(proj, "state")
	if err != nil {
		return fail(stderr, "lg-hunks", err.Error())
	}
	cache := filepath.Join(stateDir, "hunks.json")

	if hasFlag(args, "--show") || hasFlag(args, "--stage") {
		flag := "--stage"
		if hasFlag(args, "--show") {
			flag = "--show"
		}
		ids := flagValues(args, flag)
		var saved hunkCache
		data, readErr := os.ReadFile(cache)
		if readErr != nil || json.Unmarshal(data, &saved) != nil {
			return fail(stderr, "lg-hunks", "no cached listing; run legion hunks first")
		}
		by := map[string]repoctx.Hunk{}
		for _, h := range saved.Hunks {
			by[h.ID] = h
		}
		var missing []string
		for _, id := range ids {
			if _, ok := by[id]; !ok {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			return fail(stderr, "lg-hunks", "unknown ids "+pyStrList(missing))
		}
		if flag == "--show" {
			for _, id := range ids {
				h := by[id]
				fmt.Fprintf(stdout, "### %s %s (+%d -%d)\n%s\n\n", id, h.File, h.Add, h.Del, h.Text)
			}
			return 0
		}
		if saved.Mode != "worktree" {
			return fail(stderr, "lg-hunks", "--stage needs a --worktree listing (run: legion hunks --worktree)")
		}
		var patch, whole []string
		files := map[string][]repoctx.Hunk{}
		var fileOrder []string
		for _, id := range ids {
			h := by[id]
			if _, ok := files[h.File]; !ok {
				fileOrder = append(fileOrder, h.File)
			}
			files[h.File] = append(files[h.File], h)
		}
		for _, path := range fileOrder {
			hs := files[path]
			if hs[0].NewFile {
				whole = append(whole, path)
				continue
			}
			patch = append(patch, hs[0].FileHeader)
			sorted := append([]repoctx.Hunk(nil), hs...)
			sort.SliceStable(sorted, func(a, b int) bool { return hunkNum(sorted[a].ID) < hunkNum(sorted[b].ID) })
			for _, h := range sorted {
				patch = append(patch, h.Text)
			}
		}
		if len(patch) > 0 {
			body := strings.Join(patch, "\n") + "\n"
			_, errOut, code := repoctx.GitWithInput(proj, []byte(body), "apply", "--cached", "--recount", "-")
			if code != 0 {
				return fail(stderr, "lg-hunks", "git apply failed (worktree changed? re-run legion hunks --worktree)\n"+repoctx.RunePrefix(errOut, 800))
			}
		}
		for _, path := range whole {
			repoctx.GitWithInput(proj, nil, "add", "--", path)
		}
		staged := strings.TrimSpace(repoctx.Git(proj, 5*time.Second, "diff", "--cached", "--shortstat"))
		fmt.Fprintf(stdout, "staged %d hunk(s) across %d file(s): %s\n", len(ids), len(files), staged)
		return 0
	}

	mode := "base"
	if hasFlag(args, "--staged") {
		mode = "staged"
	} else if hasFlag(args, "--worktree") {
		mode = "worktree"
	}
	base, hasBase, err := strFlag(args, "--base")
	if err != nil {
		return fail(stderr, "lg-hunks", err.Error())
	}
	hunks := repoctx.ParseHunks(repoctx.DiffText(mode, base, proj))

	var baseJSON any
	if hasBase {
		baseJSON = base
	}
	hunkObjs := []any{}
	for _, h := range hunks {
		hunkObjs = append(hunkObjs, hunkObject(h))
	}
	payload := repoctx.PyJSON(repoctx.Object{
		{Key: "mode", Value: mode},
		{Key: "base", Value: baseJSON},
		{Key: "hunks", Value: hunkObjs},
	})
	if err := os.WriteFile(cache, repoctx.WriteText(payload), 0o644); err != nil {
		return fail(stderr, "lg-hunks", err.Error())
	}

	if hasFlag(args, "--jsonl") {
		for _, h := range hunks {
			fmt.Fprintln(stdout, repoctx.PyJSON(repoctx.Object{
				{Key: "id", Value: h.ID},
				{Key: "file", Value: h.File},
				{Key: "add", Value: h.Add},
				{Key: "del", Value: h.Del},
				{Key: "text", Value: h.Text},
			}))
		}
		return 0
	}
	if len(hunks) == 0 {
		fmt.Fprintf(stdout, "lg-hunks: no changes (%s)\n", mode)
		return 0
	}
	fileSet := map[string]bool{}
	adds, dels := 0, 0
	for _, h := range hunks {
		fileSet[h.File] = true
		adds += h.Add
		dels += h.Del
	}
	fmt.Fprintf(stdout, "%d hunks, %d files, +%d -%d (%s)\n", len(hunks), len(fileSet), adds, dels, mode)
	for _, h := range hunks {
		fmt.Fprintf(stdout, "%s\t%s\t+%d -%d\t%s\n", h.ID, h.File, h.Add, h.Del, repoctx.FirstChange(h))
	}
	return 0
}
