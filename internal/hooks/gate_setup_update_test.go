package hooks

import (
	"strings"
	"testing"
)

// legion setup and legion update remove or replace Legion and its host
// registration. Only the owner runs the forms that do, in every spelling the
// tool rules cover.
func TestGateDeniesSetupAndUpdateThatRemoveOrReplaceLegion(t *testing.T) {
	proj := t.TempDir()
	for _, command := range []string{
		"legion setup uninstall",
		"legion setup remove --client claude-code",
		"legion setup uninstall --confirm",
		"legion setup install --confirm",
		"legion setup refresh --confirm",
		"legion setup repair --confirm",
		"legion setup repair --rollback --confirm",
		"legion setup refresh -confirm",
		"legion setup refresh --confirm=true",
		"legion setup --json uninstall",
		"legion setup uninstall --json",
		"legion --json setup uninstall",
		"legion update --rollback",
		"legion update --rollback --confirm",
		"legion update --rollback --discard",
		"legion update --from /tmp/release",
		"legion update --from=/tmp/release --confirm",
		"legion update -from /tmp/release",
		"legion update --confirm",
		"legion update --release v1.0.10 --confirm",
		"legion update --json --confirm",
		"legion UPDATE --confirm",
		`legion "setup" "uninstall"`,
		"./bin/legion update --confirm",
		"~/.local/bin/legion.exe setup uninstall",
		`"C:\Legion\current\bin\legion.exe" update --rollback`,
		`"/Users/me/Library/Application Support/Orthic Labs/Legion/current/bin/legion" setup remove`,
		"cd repo && legion update --confirm",
		"true; legion setup uninstall",
		"FOO=1 legion update --rollback",
		"env FOO=1 legion setup uninstall",
		"nohup legion update --confirm",
		`sh -c "legion update --confirm"`,
		`bash -c 'cd x && legion setup remove'`,
		"echo $(legion update --rollback)",
	} {
		hgExpectGate(t, proj, command, "deny", "loosen")
	}
	for _, command := range []string{
		"legion setup",
		"legion setup status",
		"legion setup check",
		"legion setup status --client claude-code --json",
		"legion setup preview --action repair --client claude-code --claude-config c.json --plugin-root p",
		"legion setup capabilities",
		"legion setup install",
		"legion setup refresh",
		"legion setup repair",
		"legion --json setup status",
		"legion update",
		"legion update --check",
		"legion update --check --background",
		"legion update --release v1.0.10",
		"legion update --channel development --root /opt/legion",
		"legion update --json",
	} {
		if got := hgLoosen(ParseShellEntries(command)); got != "" {
			t.Errorf("%q only reads or plans but was held to the owner: %q", command, got)
		}
	}
}

func TestGateLooseningReasonNamesSetupAndUpdate(t *testing.T) {
	proj := t.TempDir()
	for command, want := range map[string]string{
		"legion setup uninstall":         "legion setup uninstall",
		"/x/bin/legion setup remove":     "legion setup remove",
		"legion setup refresh --confirm": "legion setup --confirm",
		"legion update --rollback":       "legion update --rollback",
		"legion update --from /x":        "legion update --from",
		"legion --json update --confirm": "legion update --confirm",
	} {
		got := hgGateRun(t, proj, command, nil)
		if got.Decision != "deny" || got.Code != "loosen" || !strings.Contains(got.Reason, want) {
			t.Errorf("%q: decision=%q code=%v reason=%q, want a denial naming %q", command, got.Decision, got.Code, got.Reason, want)
		}
	}
}

// legion guard lane off lifts the lane restriction and is owner-only, as
// careful off and plan off are.
func TestGateDeniesLaneOffAndAllowsReadingTheLane(t *testing.T) {
	proj := t.TempDir()
	for _, command := range []string{
		"legion guard lane off",
		"lg-guard lane off",
		"/x/bin/legion guard lane off",
		"legion --json guard lane off",
		"legion GUARD LANE OFF",
		`sh -c "legion guard lane off"`,
		"~/.local/bin/legion.exe guard lane off",
		"python tools/lg-guard.py lane off",
	} {
		hgExpectGate(t, proj, command, "deny", "loosen")
	}
	got := hgGateRun(t, proj, "legion guard lane off", nil)
	if !strings.Contains(got.Reason, "legion guard lane off") {
		t.Errorf("reason %q does not name the command", got.Reason)
	}
	for _, command := range []string{"legion guard lane", "lg-guard lane"} {
		hgExpectGate(t, proj, command, "", "")
	}
}

// A tool run from source is the same program as the installed one, so the same
// rules hold it. The rule is read through hgLoosen: the gate around it also
// applies the build rules, which are not what is under test.
func TestGateHoldsSourceRunOfLegionToTheSameRules(t *testing.T) {
	deny := map[string]string{
		"go run ./cmd/legion guard approve abc12345":                                   "legion guard approve",
		"go run ./cmd/legion/ guard unfreeze":                                          "legion guard unfreeze",
		"go run cmd/legion guard lane off":                                             "legion guard lane off",
		"go run ./cmd/legion/main.go task close --force":                               "legion task close --force",
		"go run github.com/Orthic-Labs/legion/cmd/legion guard approve abc12345":       "legion guard approve",
		"go run github.com/Orthic-Labs/legion/cmd/legion@latest guard approve abc1234": "legion guard approve",
		"go run -tags dev ./cmd/legion guard careful off":                              "legion guard careful off",
		"go run -mod=vendor ./cmd/legion task off":                                     "legion task off",
		"go -C /repo run ./cmd/legion guard approve abc12345":                          "legion guard approve",
		"go.exe run ./cmd/legion guard approve abc12345":                               "legion guard approve",
		`go run ".\cmd\legion" guard approve abc12345`:                                 "legion guard approve",
		"cd cmd/legion && go run . guard unfreeze":                                     "legion guard unfreeze",
		"go run ./cmd/legion --json guard approve abc12345":                            "legion guard approve",
		"go run ./cmd/legion install uninstall":                                        "legion install uninstall",
		"go run ./cmd/legion setup uninstall":                                          "legion setup uninstall",
		"go run ./cmd/legion update --rollback":                                        "legion update --rollback",
		"go run ./cmd/legion update --confirm":                                         "legion update --confirm",
		"FOO=1 go run ./cmd/legion guard approve abc12345":                             "legion guard approve",
		`sh -c "go run ./cmd/legion guard approve abc12345"`:                           "legion guard approve",
		"echo $(go run ./cmd/legion guard approve abc12345)":                           "legion guard approve",
		"GO111MODULE=on go run -ldflags=-s ./cmd/legion guard reset-failures all":      "legion guard reset-failures",
	}
	for command, want := range deny {
		if got := hgLoosen(ParseShellEntries(command)); !strings.Contains(got, want) || strings.HasPrefix(got, "lg-") {
			t.Errorf("%q: hgLoosen = %q, want it to name %q", command, got, want)
		}
	}
	for _, command := range []string{
		"go run ./cmd/legion guard status",
		"go run ./cmd/legion guard config show",
		"go run ./cmd/legion task show",
		"go run ./cmd/legion update --check",
		"go run ./cmd/legion setup status",
		"go run ./cmd/legion-dev guard approve abc12345",
		"go run ./cmd/xtask guard approve abc12345",
		"go run ./tools/gen guard approve abc12345",
		"go build ./cmd/legion",
		"go doc guard approve",
	} {
		if got := hgLoosen(ParseShellEntries(command)); got != "" {
			t.Errorf("%q is no owner-only call but was held: %q", command, got)
		}
	}
}
