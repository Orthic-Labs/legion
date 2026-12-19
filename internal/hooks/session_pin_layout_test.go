package hooks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionPinTellsTheLayoutOfAReleaseByItsVersionNotByWhatBinHolds(t *testing.T) {
	cases := []struct {
		name, version string
		programs      []string
		want          string // the program started, "" when the release is not started
		lead          int
	}{
		{"1.0.10 with an lg-hook left in bin", "1.0.10", []string{"legion", "lg-hook"}, "legion", 1},
		{"1.1.0 with an lg-hook left in bin", "1.1.0", []string{"legion", "lg-hook"}, "legion", 1},
		{"1.0.10-rc.1 with an lg-hook left in bin", "1.0.10-rc.1", []string{"legion", "lg-hook"}, "legion", 1},
		{"1.0.9 with its lg-hook", "1.0.9", []string{"legion", "lg-hook"}, "lg-hook", 0},
		{"1.0.9 whose lg-hook is gone is not handed to a legion without the subcommand", "1.0.9", []string{"legion"}, "", 0},
		{"0.0.0 of one program", "0.0.0", []string{"legion"}, "legion", 1},
		{"0.9.0 with its lg-hook", "0.9.0", []string{"legion", "lg-hook"}, "lg-hook", 0},
		{"an unreadable version of one program", "one.two", []string{"legion"}, "legion", 1},
		{"an unreadable version with an lg-hook", "one.two", []string{"legion", "lg-hook"}, "lg-hook", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			exe := pinProgramSlot(t, root, "current", "1.0.10", "cccc", "assets-10", "legion")
			bin := filepath.Dir(pinProgramSlot(t, root, "previous", c.version, "bbbb", "assets-9", c.programs[0]))
			for _, program := range c.programs[1:] {
				if err := os.WriteFile(filepath.Join(bin, program), []byte("program"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			program, lead, found := sessionPinProgram(filepath.Dir(bin), exe, c.version)
			if c.want == "" {
				if found {
					t.Fatalf("started %s %v", program, lead)
				}
				return
			}
			if !found || filepath.Base(program) != c.want || len(lead) != c.lead || (c.lead == 1 && lead[0] != "hook") {
				t.Fatalf("program %s lead %v found %v; want %s with %d lead", program, lead, found, c.want, c.lead)
			}
		})
	}
}
