package hooks

import "testing"

func TestPayloadCwdFollowsTheHostsReportedDirectory(t *testing.T) {
	for _, tc := range []struct {
		name, host, payload, claudeDir, legionDir, want string
	}{
		{"claude cwd with separators", HostClaude, `{"cwd":"C:\\x\\y"}`, "", "", "C:/x/y"},
		{"claude env fallback", HostClaude, `{}`, "/claude", "/legion", "/claude"},
		{"claude legion env fallback", HostClaude, `{}`, "", "/legion", "/legion"},
		{"claude nothing known", HostClaude, `{}`, "", "", ""},
		{"payload beats env", HostCodex, `{"cwd":"/payload"}`, "/claude", "", "/payload"},
		{"muse follows the generic rule", HostMuse, `{"cwd":"/m"}`, "", "", "/m"},
		{"agy workspace beats cwd", HostAgy, `{"workspacePaths":["C:\\ws"],"cwd":"C:\\plugin"}`, "", "", "C:/ws"},
		{"agy cwd", HostAgy, `{"cwd":"/plugin"}`, "", "", "/plugin"},
		{"agy env prefers legion", HostAgy, `{}`, "/claude", "/legion", "/legion"},
		{"agy env falls back to claude", HostAgy, `{}`, "/claude", "", "/claude"},
		{"malformed payload", HostClaude, `{not json`, "", "", ""},
	} {
		t.Setenv("CLAUDE_PROJECT_DIR", tc.claudeDir)
		t.Setenv("LEGION_PROJECT_DIR", tc.legionDir)
		if got := PayloadCwd(tc.host, []byte(tc.payload)); got != tc.want {
			t.Errorf("%s: PayloadCwd = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestMuseSessionComesFromTheEnvironmentWhenThePayloadHasNone(t *testing.T) {
	t.Setenv("MUSE_SESSION_ID", "muse-abc_1")
	env, err := DecodeEnvelope(HostMuse, "pre_tool", []byte(`{}`))
	if err != nil || env.Session != "muse-abc_1" {
		t.Fatalf("session = %q, %v", env.Session, err)
	}
	env, _ = DecodeEnvelope(HostMuse, "pre_tool", []byte(`{"session_id":"from-payload"}`))
	if env.Session != "from-payload" {
		t.Fatalf("the payload wins: %q", env.Session)
	}
	t.Setenv("MUSE_SESSION_ID", "")
	env, _ = DecodeEnvelope(HostMuse, "pre_tool", []byte(`{}`))
	if env.Session != "default" {
		t.Fatalf("no session anywhere: %q", env.Session)
	}
	t.Setenv("MUSE_SESSION_ID", "bad id/with:chars!")
	env, _ = DecodeEnvelope(HostCodex, "prompt", []byte(`{}`))
	if env.Session != "badidwithchars" {
		t.Fatalf("the id is sanitized like any session id: %q", env.Session)
	}
}
