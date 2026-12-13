package identity

import "testing"

func TestDeclareUsesLegionIdentity(t *testing.T) {
	i := Current()
	if i.StateEnvVar != "LEGION_STATE_ROOT" || i.VendorDir != "Orthic Labs" || i.AppDir != "Legion" || i.XDGDir != "legion" {
		t.Fatalf("state identity = %#v", i)
	}
	if i.KeyEnvVar != "ARCANE_KEY_DIR" || i.KeyInitCommand != "legion keys init" {
		t.Fatalf("key identity = %#v", i)
	}
	if i.HandoffProgram != "legion" || i.ReportTitle != "Legion Report" || i.ReportInformationURI != "https://github.com/Orthic-Labs/legion" {
		t.Fatalf("host identity = %#v", i)
	}
	i.KeyHomeRelativeDir[0] = "changed"
	if Current().KeyHomeRelativeDir[0] != ".codex" {
		t.Fatal("Current returned mutable internal slice")
	}
}
