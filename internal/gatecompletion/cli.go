package gatecompletion

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const cliUsage = `usage: legion gate-completion <bind|ingest|events|route|receipt|ack> --db PATH ...

  bind    --request ID --principal P --session S --host H --repository R --route ROUTE --target T --revision SHA --tree TREE --plan DIGEST --policy DIGEST --artifact ID --required-proof ID --authenticated
  ingest  --gate-home PATH --request ID
  events  --consumer CONSUMER [--limit N]
  route   --consumer pulse:SESSION --event EVENT_ID
  receipt --id RECEIPT_ID
  ack     --consumer CONSUMER --event EVENT_ID`

// RunCLI exposes only recovery and routing operations. It never fabricates a
// Gate result: route and receipt read the persisted, request-bound record.
func RunCLI(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "-h")) {
		fmt.Fprintln(out, cliUsage)
		return 0
	}
	sub := args[0]
	if sub == "--version" {
		fmt.Fprintln(out, gateCompletionSchema)
		return 0
	}
	f := flag.NewFlagSet("legion gate-completion "+sub, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	dbPath := ""
	consumer := ""
	eventID := ""
	receiptID := ""
	gateHome := ""
	requestID := ""
	principal, sessionID, host, repository, route, target := "", "", "", "", "", ""
	revision, tree, planDigest, policyDigest, artifactID, requiredProof := "", "", "", "", "", ""
	authenticated := false
	limit := 100
	f.StringVar(&dbPath, "db", "", "SQLite database containing Gate completion records")
	f.StringVar(&consumer, "consumer", "", "durable consumer identity")
	f.StringVar(&eventID, "event", "", "completion event identity")
	f.StringVar(&receiptID, "id", "", "receipt identity")
	f.StringVar(&gateHome, "gate-home", "", "Gate home containing events/completion and events/receipts")
	f.StringVar(&requestID, "request", "", "request identity")
	f.StringVar(&principal, "principal", "", "authenticated initiating principal")
	f.StringVar(&sessionID, "session", "", "authenticated initiating session")
	f.StringVar(&host, "host", "", "initiating host")
	f.StringVar(&repository, "repository", "", "bound repository")
	f.StringVar(&route, "route", "", "authorized Gate route")
	f.StringVar(&target, "target", "", "bound target")
	f.StringVar(&revision, "revision", "", "bound source revision")
	f.StringVar(&tree, "tree", "", "bound source tree")
	f.StringVar(&planDigest, "plan", "", "bound plan digest")
	f.StringVar(&policyDigest, "policy", "", "bound policy digest")
	f.StringVar(&artifactID, "artifact", "", "bound artifact identity")
	f.StringVar(&requiredProof, "required-proof", "", "required proof identity")
	f.BoolVar(&authenticated, "authenticated", false, "host has authenticated the originating request")
	f.IntVar(&limit, "limit", 100, "maximum events to return")
	if err := f.Parse(args[1:]); err != nil {
		fmt.Fprintln(errOut, cliUsage)
		return 2
	}
	if f.NArg() != 0 {
		fmt.Fprintln(errOut, cliUsage)
		return 2
	}
	if strings.TrimSpace(dbPath) == "" {
		fmt.Fprintln(errOut, "gate-completion: --db is required")
		return 2
	}
	if filepath.Clean(dbPath) != dbPath {
		dbPath = filepath.Clean(dbPath)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		fmt.Fprintln(errOut, "gate-completion:", err)
		return 1
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	s, err := NewStore(db)
	if err != nil {
		fmt.Fprintln(errOut, "gate-completion:", err)
		return 1
	}
	ctx := context.Background()
	var value any
	switch sub {
	case "bind":
		for name, v := range map[string]string{"request": requestID, "principal": principal, "session": sessionID, "host": host, "repository": repository, "route": route, "target": target, "revision": revision, "tree": tree, "plan": planDigest, "policy": policyDigest, "artifact": artifactID, "required-proof": requiredProof} {
			if err = requireCLIValue(name, v); err != nil {
				break
			}
		}
		if err == nil && !authenticated {
			err = errors.New("gate-completion: --authenticated is required for bind")
		}
		if err == nil {
			value, err = s.BindRequest(ctx, Request{RequestID: requestID, Origin: Origin{Principal: principal, SessionID: sessionID, Host: host, Authenticated: true}, Repository: repository, Route: route, Target: target, SourceRevision: revision, SourceTree: tree, PlanDigest: planDigest, PolicyDigest: policyDigest, ArtifactID: artifactID, RequiredProof: requiredProof})
		}
	case "ingest":
		if err = requireCLIValue("gate-home", gateHome); err == nil {
			err = requireCLIValue("request", requestID)
		}
		if err == nil {
			var receipt Receipt
			var event CompletionEvent
			receipt, event, err = s.IngestGateFiles(ctx, gateHome, requestID)
			if err == nil {
				value = map[string]any{"receipt": receipt, "event": event}
			}
		}
	case "events":
		if err := requireCLIValue("consumer", consumer); err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		value, err = s.Events(ctx, consumer, limit)
	case "route":
		if err = requireCLIValue("consumer", consumer); err == nil && !strings.HasPrefix(consumer, "pulse:") {
			err = errors.New("gate-completion: route consumer must be pulse:<session>")
		}
		if err == nil {
			err = requireCLIValue("event", eventID)
		}
		if err == nil {
			value, err = s.RouteInteractive(ctx, consumer, eventID)
		}
	case "receipt":
		if err = requireCLIValue("id", receiptID); err == nil {
			value, err = s.VerifiedReceipt(ctx, receiptID)
		}
	case "ack":
		if err = requireCLIValue("consumer", consumer); err == nil {
			err = requireCLIValue("event", eventID)
		}
		if err == nil {
			err = s.Ack(ctx, consumer, eventID)
			if err == nil {
				value = map[string]any{"acknowledged": true, "consumer": consumer, "event": eventID}
			}
		}
	default:
		fmt.Fprintln(errOut, cliUsage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(errOut, "gate-completion:", err)
		return 1
	}
	if err := json.NewEncoder(out).Encode(value); err != nil {
		fmt.Fprintln(errOut, "gate-completion:", err)
		return 1
	}
	return 0
}

func requireCLIValue(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("gate-completion: --%s is required", name)
	}
	return nil
}
