package host

import (
	"path/filepath"
	"runtime"
	"testing"
)

func projectionInput(root string) ClientProjectionInput {
	exe := "legion"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	install := filepath.Join(root, "product")
	return ClientProjectionInput{ClientID: "claude-code", Projection: "native-plugin", SourceRoot: filepath.Join(install, "current", "assets"), TargetRoot: filepath.Join(root, "client"), StateRoot: filepath.Join(root, "state"), Executable: filepath.Join(install, "current", "bin", exe), InstallRoot: install, Generation: "g1", ExecutableRegistration: true, SkillIDs: []string{}}
}

func TestValidateProjectionInputInstalledStableBinding(t *testing.T) {
	if err := ValidateProjectionInput(projectionInput(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	bad := projectionInput(t.TempDir())
	bad.SourceRoot = filepath.Join(bad.InstallRoot, "current", "repo", "assets")
	if err := ValidateProjectionInput(bad); err == nil {
		t.Fatal("expected source checkout rejection")
	}
}

func TestValidateProjectionInputOrigins(t *testing.T) {
	in := projectionInput(t.TempDir())
	in.Origin = ProjectionOriginDevelopment
	in.Executable = ""
	in.InstallRoot = ""
	in.SourceRoot = filepath.Join(t.TempDir(), "src")
	in.StateRoot = filepath.Join(t.TempDir(), "state")
	in.TargetRoot = filepath.Join(in.StateRoot, "target")
	if err := ValidateProjectionInput(in); err != nil {
		t.Fatal(err)
	}
	in.Origin = "unknown"
	if err := ValidateProjectionInput(in); err == nil {
		t.Fatal("expected origin rejection")
	}
}

func TestDevelopmentProjectionRejectsGlobalRoots(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	native := filepath.Join(dir, "native")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LEGION_STATE_ROOT", native)
	in := projectionInput(dir)
	in.Origin = "development"
	in.InstallRoot = ""
	in.Executable = ""
	in.TargetRoot = filepath.Join(home, ".claude")
	if ValidateProjectionInput(in) == nil {
		t.Fatal("global target accepted")
	}
	in.StateRoot = filepath.Join(native, "nested")
	in.TargetRoot = filepath.Join(in.StateRoot, "test")
	if ValidateProjectionInput(in) == nil {
		t.Fatal("native state accepted")
	}
}
