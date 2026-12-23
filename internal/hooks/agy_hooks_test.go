package hooks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAgyArtifactDirectoryAllowedAndSymlinkEscapeDenied(t *testing.T) {
	project := t.TempDir()
	artifactDir := t.TempDir()
	outside := t.TempDir()

	insideFile := filepath.Join(artifactDir, "scratch", "note.md")
	payload, err := json.Marshal(map[string]any{
		"conversationId":        "conv-1",
		"workspacePaths":        []string{project},
		"artifactDirectoryPath": artifactDir,
		"toolCall": map[string]any{
			"name": "write_file",
			"args": map[string]any{"Path": insideFile, "Content": "ok"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	env, err := DecodeEnvelope(HostAgy, "pre_tool", payload)
	if err != nil {
		t.Fatal(err)
	}
	env.ProjectRoot = project
	if env.ArtifactDir != slash(artifactDir) {
		t.Fatalf("ArtifactDir = %q, want %q", env.ArtifactDir, slash(artifactDir))
	}
	paths, err := NormalizedEditPaths(env, project)
	if err != nil || len(paths) != 0 {
		t.Fatalf("NormalizedEditPaths = %v, %v", paths, err)
	}
	if !scratchOnlyEdit(env) {
		t.Fatal("artifact-only edit must count as allowed external edit")
	}
	res, err := liveEditGuardCfg(context.Background(), nil, env, DefaultHookConfig())
	if err != nil || res.Decision != "" {
		t.Fatalf("artifact write denied: %+v err=%v", res, err)
	}

	envExternal := env
	envExternal.Host = HostClaude
	resExternal, err := liveEditGuardCfg(context.Background(), nil, envExternal, DefaultHookConfig())
	if err != nil || resExternal.Decision != "" {
		t.Fatalf("ordinary external write must not be denied by Legion under L6: %+v err=%v", resExternal, err)
	}

	if runtime.GOOS == "windows" {
		return
	}
	if err := os.MkdirAll(filepath.Join(project, ".legion"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(artifactDir, "escape")
	if err := os.Symlink(filepath.Join(project, ".legion"), linkDir); err != nil {
		t.Fatal(err)
	}
	escapeFile := filepath.Join(linkDir, "config.json")
	escapePayload, _ := json.Marshal(map[string]any{
		"conversationId":        "conv-1",
		"workspacePaths":        []string{project},
		"artifactDirectoryPath": artifactDir,
		"toolCall": map[string]any{
			"name": "write_file",
			"args": map[string]any{"Path": escapeFile, "Content": "bad"},
		},
	})
	envEsc, err := DecodeEnvelope(HostAgy, "pre_tool", escapePayload)
	if err != nil {
		t.Fatal(err)
	}
	envEsc.ProjectRoot = project
	resEsc, err := liveEditGuardCfg(context.Background(), nil, envEsc, DefaultHookConfig())
	if err != nil || resEsc.Decision != "deny" {
		t.Fatalf("symlink from artifactDir into project .legion policy must be denied: %+v err=%v", resEsc, err)
	}
	_ = outside
}

func TestAgyInvocationNumControlsNewPrompt(t *testing.T) {
	payload0 := []byte(`{"conversationId":"c1","lastUserInput":"yes","invocationNum":0}`)
	env0, err := DecodeEnvelope(HostAgy, "pre_invocation", payload0)
	if err != nil || env0.InvocationNum == nil || *env0.InvocationNum != 0 {
		t.Fatalf("env0 = %+v err=%v", env0, err)
	}
	prior := InvocationState{Session: "c1", HasPrompt: true, Prompt: "yes"}
	if tr := TransitionInvocation(env0, prior); !tr.NewPrompt {
		t.Fatal("invocationNum=0 must be treated as a new turn even on repeated prompt text")
	}

	payload1 := []byte(`{"conversationId":"c1","lastUserInput":"different","invocationNum":1}`)
	env1, err := DecodeEnvelope(HostAgy, "pre_invocation", payload1)
	if err != nil || env1.InvocationNum == nil || *env1.InvocationNum != 1 {
		t.Fatalf("env1 = %+v err=%v", env1, err)
	}
	if tr := TransitionInvocation(env1, prior); tr.NewPrompt {
		t.Fatal("invocationNum>0 must not trigger a new turn")
	}
}

func TestSessionStartRule4MatchesWorkspaceAuthority(t *testing.T) {
	text := sessionStartText(t, Envelope{Host: HostAgy, ProjectRoot: t.TempDir()}, DefaultHookConfig())
	if !strings.Contains(text, "(4) Deliver the requested outcome in scope") {
		t.Fatalf("missing updated rule 4 in:\n%s", text)
	}
}
