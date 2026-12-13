package runtime

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type journalRecord struct {
	Kind, ID, State string
	At              time.Time
}
type Journal struct {
	mu   sync.Mutex
	path string
}

func NewJournal(path string) *Journal { return &Journal{path: path} }
func (j *Journal) Path() string       { return j.path }
func (j *Journal) Append(kind, id string, state ...string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(j.path), 0755); err != nil {
		return err
	}
	st := ""
	if len(state) > 0 {
		st = state[0]
	}
	f, err := os.OpenFile(j.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(journalRecord{Kind: kind, ID: id, State: st, At: time.Now().UTC()})
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}
func (j *Journal) Completed() (map[string]bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := map[string]bool{}
	f, err := os.Open(j.path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) == 0 && readErr == io.EOF {
			break
		}
		complete := readErr == nil
		line = bytes.TrimSuffix(line, []byte{'\n'})
		var r journalRecord
		if err := json.Unmarshal(line, &r); err != nil {
			// A process can die after writing part of its final record. Since
			// every acknowledged record is newline terminated, ignore only that
			// final unterminated fragment; malformed complete records are fatal.
			if !complete && readErr == io.EOF {
				break
			}
			return nil, err
		}
		if r.Kind == "terminal" {
			if r.State == "complete" {
				out[r.ID] = true
			} else {
				delete(out, r.ID)
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return nil, readErr
		}
	}
	return out, nil
}

// CompletedWork is a named compatibility form for restart recovery callers.
func (j *Journal) CompletedWork() (map[string]bool, error) { return j.Completed() }
