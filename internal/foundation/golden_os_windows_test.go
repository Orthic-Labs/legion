//go:build windows

package foundation

// Every golden was captured on Windows, so all of them run here.
func goldenRunsOnThisOS(string) bool { return true }
