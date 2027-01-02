package labels

import (
	"os"
	"testing"
)

func TestPersistLabel(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, label := range []string{"inbox", "sent"} {
		if err := PersistLabel(label); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile("label.txt")
		if err != nil || string(got) != label {
			t.Fatalf("saved label = %q, %v; want %q", got, err, label)
		}
	}
}

func TestPersistLabelReportsWriteFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("label.txt", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := PersistLabel("inbox"); err == nil {
		t.Fatal("write to a directory reported success")
	}
}
