package lgtask

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Codex runs a plugin's hooks only while the user trusts their current
// definition. After a release changes it, Codex skips every Legion hook and says
// so only in its own hooks screen, so the plugin still looks installed.

const codexHookKey = "legion@legion:"

func doctorCodexHooks(rep *doctorReport) {
	dir := os.Getenv("CODEX_HOME")
	if home, err := os.UserHomeDir(); dir == "" && err == nil {
		dir = filepath.Join(home, ".codex")
	}
	config, err := os.ReadFile(filepath.Join(dir, "config.toml"))
	if err != nil || !strings.Contains(string(config), `[plugins."legion@legion"]`) {
		return
	}
	codex, err := exec.LookPath("codex")
	if err != nil {
		rep.add("info", "codex", "codex is not on PATH; whether it trusts Legion's hooks was not checked")
		return
	}
	reply, err := codexHooks(codex)
	if err != nil {
		rep.add("info", "codex", "whether Codex trusts Legion's hooks was not checked: "+err.Error())
		return
	}
	level, text := codexHookTrust(reply)
	rep.add(level, "codex", text)
}

// codexHooks asks Codex's own app server for its hooks. It changes nothing.
func codexHooks(codex string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, codex, "app-server")
	cmd.WaitDelay = time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()
	cwd, _ := os.Getwd()
	list, _ := json.Marshal(map[string]any{"id": 2, "method": "hooks/list", "params": map[string]any{"cwds": []string{cwd}}})
	if _, err := io.WriteString(in, `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"legion-doctor","version":"1"},"capabilities":{"experimentalApi":true}}}`+"\n"+
		`{"method":"initialized"}`+"\n"+string(list)+"\n"); err != nil {
		return nil, err
	}
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 16<<20)
	for lines.Scan() {
		var reply struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
		}
		if json.Unmarshal(lines.Bytes(), &reply) != nil || reply.ID != 2 {
			continue
		}
		if reply.Result == nil {
			return nil, fmt.Errorf("this Codex does not list its hooks")
		}
		return reply.Result, nil
	}
	return nil, fmt.Errorf("Codex did not answer")
}

// codexHookTrust reads the answer to hooks/list.
func codexHookTrust(reply []byte) (level, text string) {
	var result struct {
		Data []struct {
			Hooks []struct {
				Key    string `json:"key"`
				Status string `json:"trustStatus"`
			} `json:"hooks"`
		} `json:"data"`
	}
	if json.Unmarshal(reply, &result) != nil {
		return "info", "Codex's list of hooks could not be read"
	}
	total, off := 0, 0
	for _, folder := range result.Data {
		for _, hook := range folder.Hooks {
			if !strings.HasPrefix(hook.Key, codexHookKey) {
				continue
			}
			total++
			if hook.Status != "trusted" && hook.Status != "managed" {
				off++
			}
		}
	}
	switch {
	case total == 0:
		return "warn", "Codex lists no Legion hooks; run legion setup repair --client codex --confirm"
	case off > 0:
		return "warn", fmt.Sprintf("Codex skips %d of %d Legion hooks until you trust them: open /hooks in Codex and trust Legion", off, total)
	}
	return "ok", fmt.Sprintf("Codex trusts all %d Legion hooks", total)
}
