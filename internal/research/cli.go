package research

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
)

func RunCLI(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("legion research", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	o := Options{}
	f.StringVar(&o.Query, "query", "", "route query")
	f.StringVar(&o.RouteJSON, "route-json", "", "route JSON")
	f.StringVar(&o.Step, "step", "", "research step")
	f.StringVar(&o.Evidence, "evidence", "", "evidence JSONL")
	f.StringVar(&o.Claims, "claims", "", "claims JSONL")
	f.StringVar(&o.Draft, "draft", "", "markdown draft")
	f.StringVar(&o.Out, "out", "", "output path")
	f.StringVar(&o.Title, "title", "Research brief", "brief title")
	f.StringVar(&o.Domain, "domain", "", "route domain")
	f.StringVar(&o.Sensitivity, "sensitivity", "", "route sensitivity")
	f.StringVar(&o.Effect, "effect", "", "meter effect")
	f.StringVar(&o.MeterState, "meter-state", "", "meter state")
	f.StringVar(&o.WorkerEvent, "worker-event", "", "worker lifecycle")
	f.StringVar(&o.RunID, "run-id", "", "run identifier")
	f.StringVar(&o.KeyFile, "key-file", "", "raw HMAC key file")
	f.StringVar(&o.Receipt, "receipt", "", "patch receipt JSON")
	f.StringVar(&o.Diff, "diff", "", "single-file unified diff")
	f.StringVar(&o.DOIs, "dois", "", "DOI list")
	f.StringVar(&o.Disclosed, "disclosed", "", "disclosed DOI list")
	f.BoolVar(&o.AllowUnknown, "allow-unknown", false, "allow unknown retraction status")
	f.StringVar(&o.RetractionFixture, "retraction-fixture", "", "offline retraction fixture JSON")
	f.BoolVar(&o.Offline, "offline", false, "disable network")
	f.Uint64Var(&o.Units, "units", 1, "meter units")
	var records string
	f.StringVar(&records, "source-record", "", "host source records, comma-separated")
	if x := f.Parse(args); x != nil || f.NArg() != 0 {
		fmt.Fprintln(errOut, "usage: legion research --query QUERY [--source-record FILE,...] [--step STEP]")
		return 2
	}
	if records != "" {
		for _, p := range strings.Split(records, ",") {
			if strings.TrimSpace(p) != "" {
				o.SourceRecords = append(o.SourceRecords, strings.TrimSpace(p))
			}
		}
	}
	v, e := Run(o)
	if v != nil {
		if err := json.NewEncoder(out).Encode(v); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	if e != nil {
		fmt.Fprintln(errOut, e.Message)
		return e.Code
	}
	return 0
}
