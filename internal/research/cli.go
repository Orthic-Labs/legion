package research

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

const usageLine = "usage: legion research --query QUERY [--domain D] [--sensitivity S] [--route-json FILE] [--source-record FILE ...] [--step STEP]"

// listFlag collects a repeatable flag; each value may also be a comma-separated list.
type listFlag struct{ values *[]string }

func (l listFlag) String() string { return "" }
func (l listFlag) Set(v string) error {
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			*l.values = append(*l.values, p)
		}
	}
	return nil
}

// RunCLI exits 0 only when the result status is ok, 2 for partial, unproven, unavailable or failed,
// 3 for internal I/O errors and 4 for malformed flags, JSON or usage.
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
	f.StringVar(&o.Provider, "provider", "", "route provider")
	f.IntVar(&o.MaxHits, "max-hits", 0, "most source records to accept")
	f.IntVar(&o.MinIndependent, "min-independent-providers", 0, "independent origins required")
	f.BoolVar(&o.AllowSelfDeclared, "allow-self-declared-independence", false, "count URL-less records as origins")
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
	f.Var(listFlag{&o.SourceRecords}, "source-record", "host source record; repeat the flag or pass a comma-separated list")
	if x := f.Parse(args); x != nil {
		if errors.Is(x, flag.ErrHelp) {
			fmt.Fprintln(out, usageLine)
			return 0
		}
		fmt.Fprintln(errOut, usageLine)
		return 4
	}
	if f.NArg() != 0 {
		fmt.Fprintln(errOut, usageLine)
		return 4
	}
	set := map[string]bool{}
	f.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	for _, name := range []string{"max-hits", "min-independent-providers"} {
		if set[name] && (name == "max-hits" && o.MaxHits < 1 || name == "min-independent-providers" && o.MinIndependent < 1) {
			fmt.Fprintln(errOut, "--"+name+" must be a positive integer")
			return 4
		}
	}
	v, e := Run(o)
	if v != nil {
		if err := json.NewEncoder(out).Encode(v); err != nil {
			fmt.Fprintln(errOut, err)
			return 3
		}
	}
	if e != nil {
		fmt.Fprintln(errOut, e.Message)
		return e.Code
	}
	if status, _ := v["status"].(string); v != nil && status != "ok" {
		return 2
	}
	return 0
}
