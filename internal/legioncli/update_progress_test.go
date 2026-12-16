package legioncli

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdateProgressLineMatchesTheInstallers(t *testing.T) {
	cases := []struct {
		got, total int64
		spent      time.Duration
		want       string
	}{
		{0, 20 << 20, 0, "Downloading Legion 1.0.5: 0.0 of 20.0 MB"},
		{5 << 20, 20 << 20, 2 * time.Second, "Downloading Legion 1.0.5: 5.0 of 20.0 MB, 2.5 MB/s, about 6 s left"},
		{1 << 20, 100 << 20, 1500 * time.Millisecond, "Downloading Legion 1.0.5: 1.0 of 100.0 MB, 1.0 MB/s, about 1 min 39 s left"},
		{3 << 20, 0, 3 * time.Second, "Downloading Legion 1.0.5: 3.0 MB, 1.0 MB/s"},
	}
	for _, c := range cases {
		if got := updateProgressLine("Legion 1.0.5", c.got, c.total, c.spent); got != c.want {
			t.Fatalf("got %q, want %q", got, c.want)
		}
	}
}

func TestUpdateProgressRedrawsOnceASecondOnOneLine(t *testing.T) {
	clock := time.Unix(1000, 0)
	now := func() time.Time { return clock }
	var shown strings.Builder
	progress := newUpdateProgress(&shown, "Legion 1.0.5", 4<<20, now, false)
	progress.Write(make([]byte, 1<<20))
	clock = clock.Add(time.Second)
	progress.Write(make([]byte, 1<<20))
	progress.Write(make([]byte, 1<<20))
	clock = clock.Add(time.Second)
	progress.Write(make([]byte, 1<<20))
	progress.finish(true)
	want := "\033[?25l\r\033[KDownloading Legion 1.0.5: 0.0 of 4.0 MB" +
		"\r\033[KDownloading Legion 1.0.5: 2.0 of 4.0 MB, 2.0 MB/s, about 1 s left" +
		"\r\033[KDownloading Legion 1.0.5: 4.0 of 4.0 MB, 2.0 MB/s" +
		"\r\033[KDownloaded Legion 1.0.5: 4.0 MB in 2 s\n\033[?25h"
	if shown.String() != want {
		t.Fatalf("shown %q\nwant  %q", shown.String(), want)
	}
	if strings.Count(shown.String(), "\n") != 1 {
		t.Fatal("the progress took more than one line")
	}
}

func TestUpdateProgressPadsInsteadOfEscapesOnWindows(t *testing.T) {
	clock := time.Unix(1000, 0)
	var shown strings.Builder
	progress := newUpdateProgress(&shown, "Legion 1.0.5", 0, func() time.Time { return clock }, true)
	progress.Write(make([]byte, 3<<20))
	clock = clock.Add(time.Second)
	progress.Write(make([]byte, 1))
	progress.finish(false)
	if strings.Contains(shown.String(), "\033") {
		t.Fatalf("the plain progress wrote an escape: %q", shown.String())
	}
	lines := strings.Split(shown.String(), "\r")
	last := lines[len(lines)-2]
	if strings.TrimSpace(last) != "" || len(last) < len("Downloading Legion 1.0.5: 3.0 MB, 3.0 MB/s") {
		t.Fatalf("a failed download did not blank its line: %q", shown.String())
	}
}

func TestUpdateDownloadShowsProgressAndStillChecksTheSum(t *testing.T) {
	body := []byte(strings.Repeat("legion", 50000))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer server.Close()
	digest := sha256.Sum256(body)
	archive := updateRecordArchive{File: "legion-1.0.5-test.tar.xz", SHA256: hex.EncodeToString(digest[:]), Bytes: int64(len(body))}
	var shown strings.Builder
	progress := newUpdateProgress(&shown, "Legion 1.0.5", archive.Bytes, time.Now, false)
	file, err := updateDownload(updateSource{base: server.URL}, archive, t.TempDir(), progress)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); len(got) != len(body) || filepath.Base(file) != archive.File {
		t.Fatalf("the download wrote %d bytes to %s", len(got), file)
	}
	if !strings.Contains(shown.String(), "Downloaded Legion 1.0.5: 0.3 MB in ") || !strings.HasSuffix(shown.String(), "\033[?25h") {
		t.Fatalf("the download showed %q", shown.String())
	}
	archive.SHA256 = strings.Repeat("0", 64)
	shown.Reset()
	progress = newUpdateProgress(&shown, "Legion 1.0.5", archive.Bytes, time.Now, false)
	if _, err := updateDownload(updateSource{base: server.URL}, archive, t.TempDir(), progress); err == nil {
		t.Fatal("a download with the wrong SHA-256 was kept")
	}
}

func TestUpdateProgressIsShownOnlyOnATerminal(t *testing.T) {
	t.Setenv("LEGION_PROGRESS", "")
	var buffer strings.Builder
	if updateProgressOut(&buffer) != nil {
		t.Fatal("progress was shown on a buffer")
	}
	file, err := os.CreateTemp(t.TempDir(), "err")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if updateProgressOut(file) != nil {
		t.Fatal("progress was shown on a file")
	}
}
