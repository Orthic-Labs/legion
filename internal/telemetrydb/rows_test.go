package telemetrydb

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
	"github.com/bogusyogi/rightkit/rundb/parity"
	"github.com/bogusyogi/rightkit/rundb/parity/paritytest"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// known are homes whose records name devices, as records of other machines do.
type known struct {
	Homes
	names map[string]string
}

func (k known) deviceOf(origin string) string { return k.names[origin] }

// Another reader of the journal, such as Membrane's, runs the same cases.
func TestEveryReaderMustGiveTheseRows(t *testing.T) {
	paritytest.Run(t, func(t *testing.T, devices map[string]string) paritytest.Reader {
		journals, folder, kept := t.TempDir(), filepath.Join(t.TempDir(), "store"), t.TempDir()
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		put := func(from string) error { // its files take the place of the store's
			return errors.Join(os.RemoveAll(folder), os.CopyFS(folder, os.DirFS(from)))
		}
		return paritytest.Reader{
			Journal: telemetry.Journal(journals).Dir,
			Read: func() ([]parity.Row, error) {
				return read(t.Context(), openFrom(filepath.Join(folder, "telemetry.db"), known{Homes{journals}, devices}, map[string]bool{"here": true}, &Took{}))
			},
			Keep: func() (func() error, error) {
				as := filepath.Join(kept, rundb.NewID())
				return func() error { return put(as) }, os.CopyFS(as, os.DirFS(folder))
			},
			Forget: func() error { return put(t.TempDir()) },
		}
	})
}

func TestTwoDevicesGiveTheSameRowsInEitherOrder(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	folder := t.TempDir()
	mac, dell := filepath.Join(folder, "mac"), filepath.Join(folder, "dell")
	for device, all := range map[string][]rundb.Record{
		mac:  {recordOf("m1", "a", telemetry.Started, at, ""), recordOf("m1", "a", telemetry.Finished, at, rundb.Fail), recordOf("m2", "b", telemetry.Started, at, "")},
		dell: {recordOf("d1", "c", telemetry.Started, at, ""), recordOf("d1", "c", telemetry.Finished, at.Add(time.Minute), rundb.Pass)},
	} {
		home := t.TempDir()
		put(t, home, all...)
		ask1(t, home, 0, "export", device, "--sync")
	}
	here, err := ExportRows(t.Context(), filepath.Join(folder, "one"), []string{mac, dell})
	if err != nil {
		t.Fatal(err)
	}
	there, err := ExportRows(t.Context(), filepath.Join(folder, "two"), []string{dell, mac})
	if diff := parity.Compare(here, there); err != nil || len(diff) > 0 || len(here) != 4 {
		t.Errorf("%v %v %+v", err, diff, here)
	}
	for _, r := range here {
		if r.Row == parity.Problem && (r.Device != "mac" || r.PassedAt != "") {
			t.Errorf("the pass on the Dell changed the problem of the Mac: %+v", r)
		}
	}
	if err := os.WriteFile(filepath.Join(dell, rundb.ExportRecords), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ExportRows(t.Context(), filepath.Join(folder, "three"), []string{dell}); err == nil {
		t.Error("an export that lost its records is read")
	}
}
