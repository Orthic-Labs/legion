package hooks

import (
	"context"
	"strings"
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

func TestLiveShellGateRequiresAdmissionForGoBuild(t *testing.T) {
	got, err := liveShellGate(context.Background(), nil, shellEnvelope("go build ./..."))
	if err != nil || got.Decision != "deny" || got.Code != "build_admission" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestLiveShellGateRequiresClassAForGoTest(t *testing.T) {
	got, err := liveShellGate(context.Background(), nil, shellEnvelope("go test ./..."))
	if err != nil || got.Decision != "deny" || got.Code != "build_admission" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestLiveShellGateDoesNotLetClassAHideBuild(t *testing.T) {
	got, err := liveShellGate(context.Background(), nil, shellEnvelope("go vet ./... && go build ./..."))
	if err != nil || got.Decision != "deny" || got.Code != "build_admission" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestLiveShellGateRejectsGoTestOutputAndDirectoryFlags(t *testing.T) {
	for _, command := range []string{"go test --c ./...", "go test -o out ./...", "go test -C other ./...", "go -C other test ./...", "go.exe build ./...", "go install ./..."} {
		got, err := liveShellGate(context.Background(), nil, shellEnvelope(command))
		if err != nil || got.Decision != "deny" || got.Code != "build_admission" {
			t.Fatalf("%q: got %+v, err %v", command, got, err)
		}
	}
}

func TestLiveVerdictBindsTreeAndAllScans(t *testing.T) {
	good := `{"schema":"rightkit.class-a-verdict/1","producer":"simple-gate","commit":"a","tree":"b","repoKey":"c","workspace":".","status":"pass","scanCount":1,"scans":[{"id":"go-vet","status":"pass"}]}`
	if !matchesLiveVerdict([]byte(good), "a", "b", "c") {
		t.Fatal("matching evidence refused")
	}
	for _, change := range [][2]string{{`"a"`, `"old"`}, {`"b"`, `"other"`}, {`"c"`, `"foreign"`}, {"go-vet", "other"}, {"pass", "fail"}, {"Count\":1", "Count\":2"}} {
		if matchesLiveVerdict([]byte(strings.ReplaceAll(good, change[0], change[1])), "a", "b", "c") {
			t.Fatalf("accepted %v", change)
		}
	}
}
