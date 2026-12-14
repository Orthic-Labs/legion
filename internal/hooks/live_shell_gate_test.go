package hooks

import (
	"context"
	"testing"
)

func shellEnvelope(command string) Envelope {
	return Envelope{Tool: &Tool{Kind: "shell", Command: &command}}
}

func TestLiveShellGateAllowsClassAAndGoVet(t *testing.T) {
	for _, command := range []string{"rightkit-host-gate --to check", "go vet ./..."} {
		got, err := liveShellGate(context.Background(), nil, shellEnvelope(command))
		if err != nil || got.Decision != "" {
			t.Fatalf("%q: got %+v, err %v", command, got, err)
		}
	}
}

func TestLiveShellGateRefusesCatastrophicCommand(t *testing.T) {
	got, err := liveShellGate(context.Background(), nil, shellEnvelope("rm -rf /"))
	if err != nil || got.Decision != "deny" || got.Code != "destructive" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func liveLegionOwner() map[string]any {
	cfg := DefaultHookConfig()
	hgSetPath(cfg, "gate.raw_build_owner", "legion")
	return cfg
}

func TestLiveShellGateRunsGoDirectly(t *testing.T) {
	for _, command := range []string{"go build ./...", "go test ./...", "go test --c ./...", "go test -o out ./...", "go -C other test ./...", "go.exe build ./...", "go install ./..."} {
		got, err := liveShellGateCfg(context.Background(), nil, shellEnvelope(command), liveLegionOwner())
		if err != nil || got.Decision != "" {
			t.Fatalf("%q: got %+v, err %v", command, got, err)
		}
	}
}

func TestLiveShellGateDoesNotLetGoHideARustBuild(t *testing.T) {
	for _, command := range []string{"go vet ./... && cargo build", "go test ./... ; cargo test", "rightkit-host-gate --to check && cargo build", "sh -c 'go build ./... && cargo check'"} {
		got, err := liveShellGateCfg(context.Background(), nil, shellEnvelope(command), liveLegionOwner())
		if err != nil || got.Decision != "deny" || got.Code != "build_admission" {
			t.Fatalf("%q: got %+v, err %v", command, got, err)
		}
	}
}

func TestLiveShellGateRefusesGoThroughAnotherProgram(t *testing.T) {
	for _, command := range []string{"go test -exec ./wrap ./...", "go build -toolexec=./wrap ./..."} {
		got, err := liveShellGateCfg(context.Background(), nil, shellEnvelope(command), liveLegionOwner())
		if err != nil || got.Decision != "deny" || got.Code != "build_admission" {
			t.Fatalf("%q: got %+v, err %v", command, got, err)
		}
	}
}
