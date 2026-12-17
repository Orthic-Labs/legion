//go:build !windows

package foundation

// The OS-specific goldens were captured on Windows and are checked only there.
func goldenRunsOnThisOS(name string) bool { return !osSpecificGolden[name] }
