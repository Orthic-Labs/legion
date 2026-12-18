// Command lg-route is the Go port of bin/lg-route: the router decision for one prompt.
package main

import (
	"context"
	"database/sql"
	"os"

	"github.com/Orthic-Labs/legion/internal/hooks"
	"github.com/Orthic-Labs/legion/internal/lgtools"
	"github.com/Orthic-Labs/legion/internal/route"
	"github.com/Orthic-Labs/legion/internal/state"
	"modernc.org/sqlite"
)

func main() {
	ctx := context.Background()
	home, _ := os.UserHomeDir()
	var stores []*state.Store
	open := func(proj string) *state.Store {
		if home == "" || proj == "" {
			return nil
		}
		st, err := state.OpenRepo(ctx, &sqlite.Driver{}, home, proj)
		if err != nil {
			return nil
		}
		stores = append(stores, st)
		return st
	}
	deps := lgtools.RouteDeps{
		Classify: func(proj, prompt string) (route.Route, error) {
			var db *sql.DB
			if st := open(proj); st != nil {
				db = st.DB
			}
			return hooks.RouteForProject(ctx, db, home, proj, prompt)
		},
		Record: func(proj string, data map[string]any) bool {
			st := open(proj)
			return st != nil && st.AppendEvent(ctx, "route", data, "", "", "")
		},
	}
	code := lgtools.RunRouteWith(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, deps)
	for _, st := range stores {
		st.Close()
	}
	os.Exit(code)
}
