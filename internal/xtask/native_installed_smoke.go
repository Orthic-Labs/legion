package xtask

import (
	"fmt"
	"sort"
)

// NativeInstalledSmokeObservation is the side-effect-free result of running
// an installed candidate's probes. The real runner owns process isolation;
// this validator owns Rust's acceptance rules.
type NativeInstalledSmokeObservation struct {
	VersionExit           int
	SetupPreviewStatus    int
	SetupCheckStatus      int
	RepairStatus          int
	RepairFidelity        string
	RepairMissingSurfaces []string
	MinimizePasses        int
	MissingPolicyRejected bool
	MCPTools              []string
}

// ValidateNativeInstalledSmoke enforces native_installed_smoke's observable
// contract without launching a binary or changing an installed tree.
func ValidateNativeInstalledSmoke(o NativeInstalledSmokeObservation) error {
	if o.VersionExit != 0 {
		return fmt.Errorf("installed --version failed: %d", o.VersionExit)
	}
	if o.SetupPreviewStatus != 0 && o.SetupPreviewStatus != 1 && o.SetupPreviewStatus != 2 {
		return fmt.Errorf("setup preview status invalid: %d", o.SetupPreviewStatus)
	}
	if o.SetupCheckStatus != 0 && o.SetupCheckStatus != 1 && o.SetupCheckStatus != 2 {
		return fmt.Errorf("setup check status invalid: %d", o.SetupCheckStatus)
	}
	if o.RepairStatus != 0 && o.RepairStatus != 2 {
		return fmt.Errorf("setup repair status invalid: %d", o.RepairStatus)
	}
	if o.RepairFidelity != "Full" || len(o.RepairMissingSurfaces) != 0 {
		return fmt.Errorf("repair did not prove proofless structural activation")
	}
	if o.MinimizePasses != 3 {
		return fmt.Errorf("installed native Minimize probes incomplete: %d", o.MinimizePasses)
	}
	if !o.MissingPolicyRejected {
		return fmt.Errorf("installed Minimize accepted a missing policy")
	}
	want := []string{"legion_apple", "legion_m1_invoke", "legion_m1_status"}
	got := append([]string(nil), o.MCPTools...)
	sort.Strings(got)
	if len(got) != len(want) {
		return fmt.Errorf("MCP smoke canonical tool list mismatch: %v", o.MCPTools)
	}
	for i, name := range want {
		if got[i] != name {
			return fmt.Errorf("MCP smoke canonical tool list mismatch: %v", o.MCPTools)
		}
	}
	return nil
}
