package devcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/bogusyogi/rightkit/rundb/parity"

	"github.com/Orthic-Labs/legion/internal/telemetrydb"
)

// telemetryParity writes what Legion's reader holds, one row a line, and compares
// two such files: Legion's and another reader's, or those of two machines.
//
//	telemetry-rows --live HOME          the database of a home
//	telemetry-rows --membrane HOME...   read legion-events --with-legacy from stdin
//	telemetry-rows --check-membrane OLD HOME...  compare the same events without printing them
//	telemetry-rows EXPORT...            exports read one after the other; each folder is a device
//	telemetry-compare FIRST SECOND      exit 1 and the differences when they do not agree
func telemetryParity(args []string, out, errOut io.Writer) int {
	code, err := 0, error(nil)
	switch {
	case args[0] == "telemetry-rows" && len(args) >= 4 && args[1] == "--check-membrane":
		err = telemetrydb.CheckMembrane(context.Background(), args[2], args[3:], os.Stdin, out)
	case args[0] == "telemetry-rows" && len(args) >= 3 && args[1] == "--membrane":
		var rows []parity.Row
		if rows, err = telemetrydb.MembraneRows(context.Background(), args[2:], os.Stdin); err == nil {
			err = parity.Write(out, rows)
		}
	case args[0] == "telemetry-rows" && len(args) == 3 && args[1] == "--live":
		var rows []parity.Row
		if rows, err = telemetrydb.LiveRows(context.Background(), args[2]); err == nil {
			err = parity.Write(out, rows)
		}
	case args[0] == "telemetry-rows" && len(args) > 1:
		err = exportRows(args[1:], out)
	case args[0] == "telemetry-compare" && len(args) == 3:
		code, err = compareRows(args[1], args[2], out)
	default:
		usage(errOut)
		return 2
	}
	if err != nil {
		fmt.Fprintln(errOut, "legion-dev:", err)
		return 2
	}
	return code
}

func exportRows(folders []string, out io.Writer) (err error) {
	work, err := os.MkdirTemp("", "legion-rows-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	rows, err := telemetrydb.ExportRows(context.Background(), filepath.Join(work, "db"), folders)
	if err != nil {
		return err
	}
	return parity.Write(out, rows)
}

const shownDifferences = 40

func compareRows(first, second string, out io.Writer) (int, error) {
	var sides [2][]parity.Row
	for i, path := range []string{first, second} {
		f, err := os.Open(path)
		if err != nil {
			return 2, err
		}
		sides[i], err = parity.Read(f)
		if err = errors.Join(err, f.Close()); err != nil {
			return 2, fmt.Errorf("%s: %w", path, err)
		}
	}
	if len(sides[0]) == 0 {
		return 2, errors.New("there is nothing to compare")
	}
	diff := parity.Compare(sides[0], sides[1])
	if len(diff) == 0 {
		fmt.Fprintf(out, "The same %d rows:\n", len(sides[0]))
		for _, line := range parity.Totals(sides[0]) {
			fmt.Fprintln(out, " ", line)
		}
		return 0, nil
	}
	fmt.Fprintf(out, "%d and %d rows, %d differences:\n", len(sides[0]), len(sides[1]), len(diff))
	for _, line := range diff[:min(len(diff), shownDifferences)] {
		fmt.Fprintln(out, " ", line)
	}
	return 1, nil
}
