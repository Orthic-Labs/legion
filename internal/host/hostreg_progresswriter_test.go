package host

import (
	"os"
	"testing"
)

func TestProgressIsWrittenOnlyToATerminalOrWhenAsked(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	unset := func(string) string { return "" }
	asked := func(name string) string {
		if name == "LEGION_PROGRESS" {
			return "1"
		}
		return ""
	}
	if got := ProgressWriter(unset, write); got != nil {
		t.Fatal("progress was written to a pipe nobody asked it for; an updater of 1.0.1 reads that pipe as JSON")
	}
	if got := ProgressWriter(asked, write); got == nil {
		t.Fatal("LEGION_PROGRESS=1 did not turn progress on")
	}
}
