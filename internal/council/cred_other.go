//go:build !windows

package council

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// osCredential is read_macos_credential on macOS: the generic password of the
// login keychain, read with the security tool within 20 seconds. Other systems
// have no credential store and return "".
func osCredential(name string) string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "security", "find-generic-password", "-s", name, "-w").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(out), "�"))
}
