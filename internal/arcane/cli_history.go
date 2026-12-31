package arcane

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/arcanehistory"
)

const historyUsage = `legion delivery-history snapshot --home DIR --generation ID [--out FILE] [--from FILE]
legion delivery-history export --home DIR --generation ID --folder DIR
legion delivery-history parity EXPECTED.json ACTUAL.json
legion delivery-history import BATCH.json --ledger FILE
legion delivery-history replay BATCH.json --ledger FILE`

// RunHistoryCLI provides local history operations on disposable state. It does not
// contact Membrane or a remote service; export writes only the requested local
// rundb folder.
func RunHistoryCLI(args []string, out, diag io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, historyUsage)
		return 0
	}
	var err error
	switch args[0] {
	case "snapshot":
		err = historySnapshot(args[1:], out)
	case "export":
		err = historyExport(args[1:], out)
	case "parity":
		err = historyParity(args[1:], out)
	case "replay":
		err = historyReplay(args[1:], out)
	case "import":
		err = historyReplay(args[1:], out)
	default:
		err = errors.New(historyUsage)
	}
	if err != nil {
		fmt.Fprintln(diag, "history:", err)
		return 1
	}
	return 0
}

func historySnapshot(args []string, out io.Writer) error {
	f := flag.NewFlagSet("history snapshot", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	home, generation, destination, fromFile, kinds, safeKeys := "", "", "", "", "", ""
	includeData, includeModels := false, false
	f.StringVar(&home, "home", "", "Legion home")
	f.StringVar(&generation, "generation", "", "source generation")
	f.StringVar(&destination, "out", "", "batch JSON output")
	f.StringVar(&fromFile, "from", "", "cursor JSON input")
	f.StringVar(&kinds, "kinds", "", "comma-separated event kinds")
	f.StringVar(&safeKeys, "safe-key", "", "comma-separated safe data keys")
	f.BoolVar(&includeData, "include-data", false, "include selected typed data")
	f.BoolVar(&includeModels, "include-models", false, "include model identifiers")
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return errors.New(historyUsage)
	}
	if home == "" || generation == "" {
		return errors.New(historyUsage)
	}
	from, err := readCursor(fromFile)
	if err != nil {
		return err
	}
	b, err := CaptureHistory(context.Background(), home, generation, from, historyPolicy(kinds, safeKeys, includeData, includeModels))
	if err != nil {
		return err
	}
	return writeJSON(destination, b, out)
}

func historyExport(args []string, out io.Writer) error {
	f := flag.NewFlagSet("history export", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	home, generation, folder, kinds, safeKeys := "", "", "", "", ""
	includeData, includeModels := false, false
	f.StringVar(&home, "home", "", "Legion home")
	f.StringVar(&generation, "generation", "", "source generation")
	f.StringVar(&folder, "folder", "", "new local export folder")
	f.StringVar(&kinds, "kinds", "", "comma-separated event kinds")
	f.StringVar(&safeKeys, "safe-key", "", "comma-separated safe data keys")
	f.BoolVar(&includeData, "include-data", false, "include selected typed data")
	f.BoolVar(&includeModels, "include-models", false, "include model identifiers")
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return errors.New(historyUsage)
	}
	if home == "" || generation == "" || folder == "" {
		return errors.New(historyUsage)
	}
	m, err := ExportHistory(context.Background(), home, filepath.Clean(folder), generation, nil, historyPolicy(kinds, safeKeys, includeData, includeModels))
	if err != nil {
		return err
	}
	return writeJSON("", m, out)
}

func historyParity(args []string, out io.Writer) error {
	if len(args) != 2 {
		return errors.New(historyUsage)
	}
	var expected, actual arcanehistory.Batch
	if err := readHistoryJSON(args[0], &expected); err != nil {
		return err
	}
	if err := readHistoryJSON(args[1], &actual); err != nil {
		return err
	}
	if err := expected.Check(); err != nil {
		return err
	}
	if err := actual.Check(); err != nil {
		return err
	}
	report := arcanehistory.CompareParity(expected, actual)
	if err := writeJSON("", report, out); err != nil {
		return err
	}
	if !report.Complete {
		return errors.New("history parity mismatch")
	}
	return nil
}

func historyReplay(args []string, out io.Writer) error {
	if len(args) < 1 {
		return errors.New(historyUsage)
	}
	f := flag.NewFlagSet("history replay", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	ledgerPath := ""
	f.StringVar(&ledgerPath, "ledger", "", "disposable local Ledger verification file")
	if err := f.Parse(args[1:]); err != nil || f.NArg() != 0 {
		return errors.New(historyUsage)
	}
	if ledgerPath == "" {
		return errors.New("history replay requires --ledger; this command is local verification only")
	}
	var batch arcanehistory.Batch
	if err := readHistoryJSON(args[0], &batch); err != nil {
		return err
	}
	ledger, err := arcanehistory.OpenLocalLedger(ledgerPath)
	if err != nil {
		return err
	}
	receipt, err := ledger.Import(context.Background(), batch)
	if err != nil {
		return err
	}
	ledger, err = arcanehistory.OpenLocalLedger(ledgerPath)
	if err != nil {
		return err
	}
	report, err := ledger.Parity(batch)
	if err != nil {
		return err
	}
	result := struct {
		LocalOnly bool                             `json:"local_only"`
		Receipt   arcanehistory.LocalImportReceipt `json:"receipt"`
		Parity    arcanehistory.Parity             `json:"parity"`
	}{true, receipt, report}
	if err := writeJSON("", result, out); err != nil {
		return err
	}
	if !report.Complete {
		return errors.New("local import parity mismatch")
	}
	return nil
}

func historyPolicy(kinds, safeKeys string, includeData, includeModels bool) arcanehistory.Policy {
	return arcanehistory.Policy{Kinds: splitCSV(kinds), SafeDataKeys: splitCSV(safeKeys), IncludeData: includeData, IncludeModels: includeModels}
}

func splitCSV(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func readCursor(path string) (*arcanehistory.Cursor, error) {
	if path == "" {
		return nil, nil
	}
	var cursor arcanehistory.Cursor
	if err := readHistoryJSON(path, &cursor); err != nil {
		return nil, err
	}
	return &cursor, nil
}

func readHistoryJSON(path string, value any) error {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(value); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("trailing history data")
	}
	return nil
}

func writeJSON(path string, value any, out io.Writer) error {
	if path == "" {
		return json.NewEncoder(out).Encode(value)
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Clean(path), append(raw, '\n'), 0o600)
}
