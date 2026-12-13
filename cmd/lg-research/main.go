package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/research"
	"io"
	"os"
	"strings"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
func run(args []string, out, errOut io.Writer) int {
	f := flag.NewFlagSet("lg-research", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	o := research.Options{}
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
	var records string
	f.StringVar(&records, "source-record", "", "host source records, comma-separated")
	if x := f.Parse(args); x != nil || f.NArg() != 0 {
		fmt.Fprintln(errOut, "usage: lg-research --query QUERY [--source-record FILE,...] [--step STEP]")
		return 2
	}
	if records != "" {
		for _, p := range strings.Split(records, ",") {
			if strings.TrimSpace(p) != "" {
				o.SourceRecords = append(o.SourceRecords, strings.TrimSpace(p))
			}
		}
	}
	v, e := research.Run(o)
	if v != nil {
		b, _ := json.Marshal(v)
		fmt.Fprintln(out, string(b))
	}
	if e != nil {
		fmt.Fprintln(errOut, e.Message)
		return e.Code
	}
	return 0
}
