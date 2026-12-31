// Package arcanehistory defines the read-only boundary between Legion's local
// observation journal and Membrane's imported history. It deliberately has no
// network client, database writer, or permission to change the live journal.
//
// Local runtime state remains owned by Legion. A caller gets a portable,
// privacy-filtered batch and a cursor, then hands that batch to the authorized
// Membrane/Prana importer. Sync receipts describe that hand-off and never say
// that a remote copy exists unless the caller supplies that acknowledgement.
package arcanehistory

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
)

const Schema = "legion.arcane.history.v1"

// Cursor identifies a position in a particular journal snapshot. It is safe
// to persist and send to an importer. A changed file is detected by Digest.
type Cursor struct {
	Source     string `json:"source"`
	Generation string `json:"generation"`
	File       string `json:"file"`
	Line       int64  `json:"line"`
	Digest     string `json:"digest"`
}

// Event is the only event shape exposed by this package. Data is retained only
// when it is already typed telemetry data. Raw prompts, command lines, output
// bodies, credentials and absolute paths never enter an exported batch.
type Event struct {
	ID             string         `json:"id"`
	Kind           string         `json:"kind"`
	Producer       string         `json:"producer,omitempty"`
	ProducerVer    string         `json:"producer_version,omitempty"`
	Origin         string         `json:"origin_id,omitempty"`
	ParentRun      string         `json:"parent_run_id,omitempty"`
	RunID          string         `json:"run_id,omitempty"`
	Session        string         `json:"session_id,omitempty"`
	SourceSeq      *int64         `json:"source_seq,omitempty"`
	At             string         `json:"at,omitempty"`
	DurationMS     *float64       `json:"duration_ms,omitempty"`
	Outcome        string         `json:"outcome,omitempty"`
	Evidence       string         `json:"evidence"`
	Repo           string         `json:"repo,omitempty"`
	Commit         string         `json:"commit,omitempty"`
	Tree           string         `json:"tree,omitempty"`
	Harness        string         `json:"harness,omitempty"`
	HarnessVersion string         `json:"harness_version,omitempty"`
	Model          string         `json:"model,omitempty"`
	Turn           string         `json:"turn,omitempty"`
	ToolCall       string         `json:"tool_call_id,omitempty"`
	Attempt        string         `json:"attempt,omitempty"`
	GateRun        string         `json:"gate_run_id,omitempty"`
	Data           map[string]any `json:"data,omitempty"`
}

// Batch is an immutable hand-off. Ledger imports Batch.Events and can record
// its own import receipt. Legion never treats that receipt as live state.
type Batch struct {
	Schema     string  `json:"schema"`
	Source     string  `json:"source"`
	Generation string  `json:"generation"`
	Events     []Event `json:"events"`
	From       *Cursor `json:"from,omitempty"`
	To         Cursor  `json:"to"`
	Digest     string  `json:"digest"`
}

type ReceiptState string

const (
	Prepared  ReceiptState = "prepared"
	Imported  ReceiptState = "imported"
	Uploaded  ReceiptState = "uploaded"
	Saved     ReceiptState = "saved"
	Committed ReceiptState = "committed"
	Unknown   ReceiptState = "unknown"
)

// Receipt records one boundary acknowledgement. A prepared receipt means only
// that local export succeeded. Imported/committed must be returned by the
// authorized consumer and are never inferred from a transport response.
type Receipt struct {
	ReceiptID  string       `json:"receipt_id"`
	Schema     string       `json:"schema"`
	Batch      string       `json:"batch"`
	Source     string       `json:"source"`
	Generation string       `json:"generation"`
	Digest     string       `json:"digest"`
	State      ReceiptState `json:"state"`
	At         string       `json:"at"`
	Consumer   string       `json:"consumer,omitempty"`
	Error      string       `json:"error,omitempty"`
}

// Policy restricts the kinds and fields that may leave Legion. Empty Kinds
// means all rundb records. Data is omitted unless IncludeData is true, and
// even then only SafeDataKeys are copied.
type Policy struct {
	Kinds         []string
	IncludeData   bool
	SafeDataKeys  []string
	IncludeModels bool
}

func (p Policy) allows(kind string) bool {
	return len(p.Kinds) == 0 || slices.Contains(p.Kinds, kind)
}

func (p Policy) safeData(v json.RawMessage) map[string]any {
	if !p.IncludeData || len(p.SafeDataKeys) == 0 || len(v) == 0 {
		return nil
	}
	var all map[string]any
	if json.Unmarshal(v, &all) != nil {
		return nil
	}
	out := make(map[string]any)
	for _, k := range p.SafeDataKeys {
		if value, ok := all[k]; ok && safeValue(value) {
			out[k] = value
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func safeValue(v any) bool {
	switch v := v.(type) {
	case string:
		// Path-like and free-form text are not typed telemetry fields.
		return !strings.ContainsAny(v, "\\/\n\r\t") && len(v) <= 128
	case float64, bool, nil:
		return true
	case []any:
		if len(v) > 32 {
			return false
		}
		for _, value := range v {
			if !safeValue(value) {
				return false
			}
		}
		return true
	case map[string]any:
		if len(v) > 16 {
			return false
		}
		for k, value := range v {
			if len(k) > 64 || !safeValue(value) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func eventOf(r rundb.Record, p Policy) Event {
	e := Event{ID: r.EventID, Kind: r.Kind, Producer: r.Producer, ProducerVer: r.ProducerVersion, Origin: r.OriginID, ParentRun: r.ParentRunID, RunID: r.RunID, Session: r.SessionID, SourceSeq: r.SourceSeq, At: r.At, DurationMS: r.DurationMS, Outcome: r.Outcome, Evidence: r.Evidence, Repo: safeRepo(r.Repo), Commit: r.Commit, Tree: r.Tree, Harness: r.Harness, HarnessVersion: r.HarnessVersion, Turn: r.Turn, ToolCall: r.ToolCallID, Attempt: r.Attempt, GateRun: r.GateRunID}
	if p.IncludeModels {
		e.Model = r.Model
	}
	e.Data = p.safeData(r.Data)
	return e
}

func safeRepo(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// Existing records normally already carry rundb's stable remote/id name.
	// Do not reinterpret a remote such as host/org/repo as a local path.
	if !filepath.IsAbs(raw) && !(len(raw) > 1 && raw[1] == ':') && strings.ContainsAny(raw, "\\/") {
		return "repo-" + rundb.Digest(raw)
	}
	name := rundb.NameRepo(raw)
	if name == "" {
		return "repo-" + rundb.Digest(raw)
	}
	if strings.ContainsAny(name, "\\/\n\r\t") {
		return "repo-" + rundb.Digest(name)
	}
	return name
}

type line struct {
	file string
	n    int64
	r    rundb.Record
	raw  []byte
}

func readFile(j rundb.Journal, f rundb.JournalFile, from *Cursor, yield func(line) error) error {
	file, err := j.Open(f)
	if err != nil {
		return err
	}
	defer file.Close()
	s := bufio.NewScanner(file)
	s.Buffer(make([]byte, 4096), rundb.RecordLimit*2)
	var n int64
	for s.Scan() {
		n++
		if len(bytes.TrimSpace(s.Bytes())) == 0 {
			continue
		}
		if from != nil && f.Path == from.File && n <= from.Line {
			continue
		}
		r, err := rundb.Decode(s.Bytes())
		if err != nil {
			return fmt.Errorf("%s line %d: %w", f.Path, n, err)
		}
		if err := yield(line{file: f.Path, n: n, r: r, raw: append([]byte(nil), s.Bytes()...)}); err != nil {
			return err
		}
	}
	if err := s.Err(); err != nil {
		return err
	}
	return nil
}

func validateCursor(j rundb.Journal, files []rundb.JournalFile, from *Cursor) error {
	if from == nil {
		return nil
	}
	if from.Source != "" && from.Source != sourceID(j) {
		return errors.New("history cursor belongs to another source")
	}
	if from.File == "" || from.Line < 1 || from.Digest == "" {
		return errors.New("history cursor is incomplete")
	}
	for _, f := range files {
		if f.Path != from.File {
			continue
		}
		file, err := j.Open(f)
		if err != nil {
			return err
		}
		defer file.Close()
		s := bufio.NewScanner(file)
		s.Buffer(make([]byte, 4096), rundb.RecordLimit*2)
		var n int64
		for s.Scan() {
			n++
			if len(bytes.TrimSpace(s.Bytes())) == 0 {
				continue
			}
			if n != from.Line {
				continue
			}
			r, err := rundb.Decode(s.Bytes())
			if err != nil {
				return fmt.Errorf("%s line %d: %w", f.Path, n, err)
			}
			if digestRecord(r) != from.Digest {
				return errors.New("history cursor is stale")
			}
			return nil
		}
		if err := s.Err(); err != nil {
			return err
		}
		return errors.New("history cursor points past journal")
	}
	return errors.New("history cursor file is missing")
}

// sourceID is stable for one local journal but does not disclose its absolute
// filesystem location to an importer or receipt consumer.
func sourceID(j rundb.Journal) string { return "journal-" + rundb.Digest(filepath.Clean(j.Dir)) }

func digestRecord(r rundb.Record) string {
	b, _ := json.Marshal(r)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Read returns an ordered, cursor-aware sequence of observations. It reads
// existing journal files through RightKit's rundb API, never mutating them.
func Read(ctx context.Context, journal rundb.Journal, from *Cursor, p Policy) (iter.Seq2[Event, error], func() Cursor) {
	var to Cursor
	return func(yield func(Event, error) bool) {
		files, err := journal.Files()
		if err != nil {
			yield(Event{}, err)
			return
		}
		if err := validateCursor(journal, files, from); err != nil {
			yield(Event{}, err)
			return
		}
		for _, f := range files {
			if err := ctx.Err(); err != nil {
				yield(Event{}, err)
				return
			}
			err = readFile(journal, f, from, func(item line) error {
				// Advance source cursor for every valid source record, even when
				// policy filters its observation from the exported batch.
				to = Cursor{Source: sourceID(journal), File: item.file, Line: item.n, Digest: digestRecord(item.r)}
				if !p.allows(item.r.Kind) {
					return nil
				}
				if !yield(eventOf(item.r, p), nil) {
					return io.EOF
				}
				return nil
			})
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(Event{}, err)
				return
			}
		}
	}, func() Cursor { return to }
}

// Snapshot reads a bounded journal range into a portable batch. Generation is
// supplied by the caller so an importer can reject a replay against a changed
// source. No network or Ledger write occurs here.
func Snapshot(ctx context.Context, journal rundb.Journal, generation string, from *Cursor, p Policy) (Batch, error) {
	if strings.TrimSpace(generation) == "" {
		return Batch{}, errors.New("history generation is required")
	}
	if from != nil && from.Generation != "" && from.Generation != generation {
		return Batch{}, errors.New("history cursor belongs to another generation")
	}
	seq, cursor := Read(ctx, journal, from, p)
	events := make([]Event, 0)
	for event, err := range seq {
		if err != nil {
			return Batch{}, err
		}
		events = append(events, event)
	}
	to := cursor()
	to.Generation, to.Source = generation, sourceID(journal)
	var safeFrom *Cursor
	if from != nil {
		copy := *from
		copy.Source = sourceID(journal)
		copy.Generation = generation
		safeFrom = &copy
	}
	b := Batch{Schema: Schema, Source: sourceID(journal), Generation: generation, Events: events, From: safeFrom, To: to}
	raw, _ := json.Marshal(b)
	h := sha256.Sum256(raw)
	b.Digest = hex.EncodeToString(h[:])
	if err := b.Check(); err != nil {
		return Batch{}, err
	}
	return b, nil
}

func (b Batch) Check() error {
	if b.Schema != Schema || b.Source == "" || b.Generation == "" || b.Digest == "" {
		return errors.New("invalid history batch identity")
	}
	if b.To.Generation != b.Generation || b.To.Source != b.Source {
		return errors.New("history cursor does not match batch")
	}
	if b.Digest != b.digest() {
		return errors.New("history batch digest does not match contents")
	}
	seen := make(map[string]struct{}, len(b.Events))
	for _, e := range b.Events {
		if e.ID == "" || e.Kind == "" || e.Evidence == "" {
			return errors.New("history event lacks identity or evidence")
		}
		if _, ok := seen[e.ID]; ok {
			return fmt.Errorf("history batch repeats event %q", e.ID)
		}
		seen[e.ID] = struct{}{}
		if strings.ContainsAny(e.Repo, "\\/\n\r") || strings.ContainsAny(e.DataString(), "\\\n\r") {
			return errors.New("history event contains an unsafe value")
		}
	}
	return nil
}

func (b Batch) digest() string {
	copy := b
	copy.Digest = ""
	raw, _ := json.Marshal(copy)
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func (e Event) DataString() string {
	b, _ := json.Marshal(e.Data)
	return string(b)
}

// ExportRundb writes a RightKit rundb portable export using the same privacy
// policy as Snapshot. It is intentionally a local file operation: callers
// decide when an authorized importer may read the resulting folder.
func ExportRundb(ctx context.Context, journal rundb.Journal, folder, generation string, from *Cursor, p Policy) (rundb.Manifest, error) {
	if strings.TrimSpace(generation) == "" {
		return rundb.Manifest{}, errors.New("history generation is required")
	}
	if from != nil && from.Generation != "" && from.Generation != generation {
		return rundb.Manifest{}, errors.New("history cursor belongs to another generation")
	}
	seq := func(yield func(rundb.Record, error) bool) {
		files, err := journal.Files()
		if err != nil {
			yield(rundb.Record{}, err)
			return
		}
		if err := validateCursor(journal, files, from); err != nil {
			yield(rundb.Record{}, err)
			return
		}
		for _, f := range files {
			if err := ctx.Err(); err != nil {
				yield(rundb.Record{}, err)
				return
			}
			err := readFile(journal, f, from, func(item line) error {
				if !p.allows(item.r.Kind) {
					return nil
				}
				if !yield(portableRecord(item.r, p), nil) {
					return io.EOF
				}
				return nil
			})
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(rundb.Record{}, err)
				return
			}
		}
	}
	manifest := rundb.Manifest{
		Producer:        "legion-arcane-history",
		ProducerVersion: "1",
		MadeAt:          rundb.Stamp(time.Now()),
		Scope:           map[string]any{"source": sourceID(journal), "generation": generation},
	}
	return rundb.Export(folder, manifest, seq, func() []string { return nil })
}

func portableRecord(r rundb.Record, p Policy) rundb.Record {
	r.Repo = safeRepo(r.Repo)
	if !p.IncludeModels {
		r.Model = ""
	}
	r.Data = nil
	if data := p.safeData(rundb.Record(r).Data); data != nil {
		raw, _ := json.Marshal(data)
		r.Data = raw
	}
	return r
}

func (b Batch) Receipt(state ReceiptState, consumer, errText string) Receipt {
	return Receipt{ReceiptID: rundb.NewID(), Schema: Schema, Batch: b.Digest, Source: b.Source, Generation: b.Generation, Digest: b.Digest, State: state, At: rundb.Stamp(time.Now()), Consumer: consumer, Error: errText}
}

// Check validates a receipt without claiming that any remote state exists.
func (r Receipt) Check() error {
	if r.ReceiptID == "" || r.Schema != Schema || r.Batch == "" || r.Source == "" || r.Generation == "" || r.Digest == "" || r.At == "" {
		return errors.New("invalid history receipt identity")
	}
	if r.Batch != r.Digest {
		return errors.New("history receipt batch and digest differ")
	}
	switch r.State {
	case Prepared, Imported, Uploaded, Saved, Committed, Unknown:
	default:
		return errors.New("invalid history receipt state")
	}
	return nil
}

// ImportCursor advances only after a consumer accepts an event. It is scoped
// to one immutable batch and is therefore safe to retry after a failed import.
type ImportCursor struct {
	Batch string `json:"batch"`
	Index int    `json:"index"`
}

// Replay invokes sink in journal order. It has no persistence or network side
// effects; the caller owns the Ledger transaction and stores returned cursor.
func (b Batch) Replay(ctx context.Context, cursor ImportCursor, sink func(context.Context, Event) error) (ImportCursor, error) {
	if err := b.Check(); err != nil {
		return cursor, err
	}
	if cursor.Batch == "" {
		cursor.Batch = b.Digest
	}
	if cursor.Batch != b.Digest || cursor.Index < 0 || cursor.Index > len(b.Events) {
		return cursor, errors.New("history import cursor does not match batch")
	}
	if sink == nil {
		return cursor, errors.New("history import sink is required")
	}
	for cursor.Index < len(b.Events) {
		if err := ctx.Err(); err != nil {
			return cursor, err
		}
		if err := sink(ctx, b.Events[cursor.Index]); err != nil {
			return cursor, err
		}
		cursor.Index++
	}
	return cursor, nil
}

// Parity reports exact event identity and selected observation fields. A
// complete report is true only when neither side has missing, extra, or
// mismatched observations.
type Parity struct {
	Complete   bool     `json:"complete"`
	Missing    []string `json:"missing,omitempty"`
	Extra      []string `json:"extra,omitempty"`
	Mismatched []string `json:"mismatched,omitempty"`
	Duplicate  []string `json:"duplicate,omitempty"`
}

func CompareParity(expected, actual Batch) Parity {
	r := Parity{Complete: true}
	left, right := make(map[string]Event, len(expected.Events)), make(map[string]Event, len(actual.Events))
	for _, e := range expected.Events {
		if _, exists := left[e.ID]; exists {
			r.Duplicate = append(r.Duplicate, e.ID)
		}
		left[e.ID] = e
	}
	for _, e := range actual.Events {
		if _, exists := right[e.ID]; exists {
			r.Duplicate = append(r.Duplicate, e.ID)
		}
		right[e.ID] = e
	}
	for id, e := range left {
		got, ok := right[id]
		if !ok {
			r.Missing = append(r.Missing, id)
			continue
		}
		if !sameObservation(e, got) {
			r.Mismatched = append(r.Mismatched, id)
		}
	}
	for id := range right {
		if _, ok := left[id]; !ok {
			r.Extra = append(r.Extra, id)
		}
	}
	sort.Strings(r.Missing)
	sort.Strings(r.Extra)
	sort.Strings(r.Mismatched)
	sort.Strings(r.Duplicate)
	r.Complete = len(r.Missing) == 0 && len(r.Extra) == 0 && len(r.Mismatched) == 0 && len(r.Duplicate) == 0
	return r
}

func sameObservation(a, b Event) bool {
	return a.Kind == b.Kind && a.Producer == b.Producer && a.ProducerVer == b.ProducerVer && a.Origin == b.Origin && a.ParentRun == b.ParentRun && a.RunID == b.RunID && a.Session == b.Session && sameInt64(a.SourceSeq, b.SourceSeq) && a.At == b.At && sameFloat64(a.DurationMS, b.DurationMS) && a.Outcome == b.Outcome && a.Evidence == b.Evidence && a.Repo == b.Repo && a.Commit == b.Commit && a.Tree == b.Tree && a.Harness == b.Harness && a.HarnessVersion == b.HarnessVersion && a.Model == b.Model && a.Turn == b.Turn && a.ToolCall == b.ToolCall && a.Attempt == b.Attempt && a.GateRun == b.GateRun && a.DataString() == b.DataString()
}

func sameInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameFloat64(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
