package hooks

import "testing"

func TestPrePushBackupOnly(t *testing.T) {
	if !PrePushBackupOnly("refs/heads/main abc refs/heads/backup/save def\n") {
		t.Fatal("backup ref should grant exception")
	}
	for _, refs := range []string{"", "\n", "refs/heads/main abc refs/heads/backup/x def\n\n", "old refs/heads/main new", "refs/heads/main abc refs/heads/backup/save def extra", "refs/heads/main abc refs/heads/backup/ def"} {
		if PrePushBackupOnly(refs) {
			t.Errorf("malformed or missing record granted exception: %q", refs)
		}
	}
	if PrePushBackupOnly("refs/heads/main abc refs/heads/backup/save def\nrefs/heads/main abc refs/heads/topic def") {
		t.Fatal("mixed refs must not grant exception")
	}
	if !PrePushBackupOnly("refs/heads/main abc refs/heads/backup/säv e def\r\n") {
		t.Fatal("unicode ref name and trailing CR should be preserved")
	}
	for _, refs := range []string{
		"refs/heads/main\vabc refs/heads/backup/save def\n",
		"refs/heads/main abc refs/heads/backup/save\u2003def\n",
	} {
		if PrePushBackupOnly(refs) {
			t.Errorf("non-separator created a fourth field: %q", refs)
		}
	}
}

func TestMissingRuntimeActionFromRefs(t *testing.T) {
	refs := "refs/heads/main abc refs/heads/backup/save def\n"
	if got := MissingRuntimeActionFromRefs("pre-push", refs); got != RuntimeAllow {
		t.Fatalf("backup-only pre-push: got %q", got)
	}
	if got := MissingRuntimeActionFromRefs("pre-push", "bad"); got != RuntimeUnverified {
		t.Fatalf("malformed pre-push: got %q", got)
	}
}
