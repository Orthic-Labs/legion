package lgtask

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/state"
)

// lg-orders, ported from core/hooks/orders.py (cli). Orders are scoped to the
// session and repository they were captured in (issue #181); list shows the
// scope of every order.

const ordersProg = "lg-orders"

const ordersUsage = "legion orders list [--all] [--here] [--session ID] | show N | audit | drop N [N ...]\n"

func orderIDs(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("#%d", id)
	}
	return strings.Join(parts, ", ")
}

func (e *Env) ordersList(all []state.Order, everything bool, filter func(state.Order) bool) int {
	live := state.LiveOrders(all)
	shown := live
	if everything {
		shown = all
	}
	var kept []state.Order
	for _, o := range shown {
		if filter == nil || filter(o) {
			kept = append(kept, o)
		}
	}
	if len(kept) == 0 {
		e.outln("no standing orders")
		return 0
	}
	dropped := map[int64]int64{}
	for _, o := range all {
		for _, id := range o.Drops {
			dropped[id] = o.ID
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].ID > kept[j].ID })
	lines := make([]string, 0, len(kept))
	for _, o := range kept {
		scope := o.ScopeLabel()
		switch {
		case o.IsDrop():
			lines = append(lines, fmt.Sprintf("#%d (%s): [drop of %s] %s", o.ID, scope, orderIDs(o.Drops), o.Text))
		case dropped[o.ID] != 0:
			lines = append(lines, fmt.Sprintf("#%d (%s): [dropped by #%d] %s", o.ID, scope, dropped[o.ID], o.Text))
		default:
			lines = append(lines, fmt.Sprintf("#%d (%s): %s", o.ID, scope, o.Text))
		}
	}
	e.outln(strings.Join(lines, "\n"))
	total := 0
	for _, o := range live {
		total += len(o.Text)
	}
	if total > state.DefaultOrderBudget {
		e.out("Standing orders are %d bytes, over the %d byte budget; consolidate them.\n", total, state.DefaultOrderBudget)
	}
	return 0
}

func (e *Env) ordersShow(all []state.Order, number int64) int {
	var row *state.Order
	for i := range all {
		if all[i].ID == number {
			row = &all[i]
		}
	}
	if row == nil {
		fmt.Fprintf(e.Stderr, "no order #%d\n", number)
		return 3
	}
	status := "dropped"
	for _, o := range state.LiveOrders(all) {
		if o.ID == number {
			status = "live"
		}
	}
	if row.IsDrop() {
		status = "drop record"
	}
	e.out("#%d (%s) %s at %s\n", row.ID, status, row.ScopeLabel(), localStamp(row.T, "2006-01-02 15:04:05"))
	e.outln(row.Text)
	return 0
}

func (e *Env) ordersAudit(all []state.Order) int {
	type finding struct {
		o   state.Order
		why string
	}
	var found []finding
	for _, o := range state.LiveOrders(all) {
		if strings.HasPrefix(o.Text, "/order ") {
			continue
		}
		verdict := state.Classify(o.Text)
		switch {
		case !verdict.Typed:
			found = append(found, finding{o, "not typed words"})
		case verdict.Order == "":
			found = append(found, finding{o, "no order under the current rules"})
		}
	}
	if len(found) == 0 {
		e.outln("every live order is a typed order under the current rules")
		return 0
	}
	for _, f := range found {
		text := strings.ReplaceAll(state.TruncateRunes(f.o.Text, 160), "\n", " ")
		e.out("#%d (%s, %s): %s: %s\n", f.o.ID, localStamp(f.o.T, "2006-01-02 15:04"), f.o.ScopeLabel(), f.why, text)
	}
	e.outln("Only the owner drops an order: say 'drop order N' in a chat.")
	return 1
}

// RunOrders runs lg-orders and returns its exit status.
func RunOrders(env *Env, args []string) int {
	rest := append([]string(nil), args...)
	everything, here := false, false
	sessionFilter := ""
	for i := 0; i < len(rest); {
		switch {
		case rest[i] == "--all":
			everything = true
			rest = append(rest[:i], rest[i+1:]...)
		case rest[i] == "--here":
			here = true
			rest = append(rest[:i], rest[i+1:]...)
		case rest[i] == "--session" && i+1 < len(rest):
			sessionFilter = rest[i+1]
			rest = append(rest[:i], rest[i+2:]...)
		default:
			i++
		}
	}
	verb := "list"
	if len(rest) > 0 {
		verb = rest[0]
		rest = rest[1:]
	}
	if verb == "-h" || verb == "--help" || verb == "help" {
		fmt.Fprint(env.Stdout, ordersUsage)
		return 0
	}
	var ids []int64
	if verb == "drop" {
		if !env.terminal() {
			fmt.Fprintln(env.Stderr, "legion orders drop runs from your own terminal; say 'drop order N' in a chat instead.")
			return 2
		}
		for _, raw := range rest {
			n, err := strconv.ParseInt(strings.TrimLeft(raw, "#"), 10, 64)
			if err != nil {
				ids = nil
				break
			}
			ids = append(ids, n)
		}
		if len(ids) == 0 {
			fmt.Fprintln(env.Stderr, "drop takes order numbers")
			return 2
		}
	}
	st, err := state.OpenUser(env.ctx(), env.Driver, env.Home)
	if err != nil {
		env.errf(ordersProg, "%s", err)
		return 1
	}
	defer st.Close()
	if err := state.EnsureOrderScope(env.ctx(), st); err != nil {
		env.errf(ordersProg, "%s", err)
		return 1
	}
	all, err := state.ListOrders(env.ctx(), st)
	if err != nil {
		env.errf(ordersProg, "%s", err)
		return 1
	}
	switch verb {
	case "list":
		var filter func(state.Order) bool
		if here {
			sess := env.session()
			proj := env.Project()
			repo := state.RepoScopeKey(proj, state.GitCommonDir(proj))
			filter = func(o state.Order) bool { return state.InScope(o, sess, repo) }
		} else if sessionFilter != "" {
			filter = func(o state.Order) bool { return o.Session == sessionFilter }
		}
		return env.ordersList(all, everything, filter)
	case "audit":
		return env.ordersAudit(all)
	case "show":
		if len(rest) == 0 {
			fmt.Fprintln(env.Stderr, "show takes an order number")
			return 2
		}
		n, convErr := strconv.ParseInt(strings.TrimLeft(rest[0], "#"), 10, 64)
		if convErr != nil {
			fmt.Fprintln(env.Stderr, "show takes an order number")
			return 2
		}
		return env.ordersShow(all, n)
	case "drop":
		if missing := state.DropMissing(all, ids, "", "", true); len(missing) > 0 {
			labels := make([]string, len(missing))
			for i, id := range missing {
				labels[i] = fmt.Sprintf("#%d", id)
			}
			fmt.Fprintln(env.Stderr, "not live: "+strings.Join(labels, ", "))
			return 3
		}
		if _, err := state.InsertOrder(env.ctx(), st, state.OrdersCLIWriter, state.Order{
			T: env.now().Unix(), Session: state.OwnerSession, Text: state.DropText(ids), Drops: ids,
		}); err != nil {
			env.errf(ordersProg, "%s", err)
			return 1
		}
		labels := make([]string, len(ids))
		for i, id := range ids {
			labels[i] = fmt.Sprintf("#%d", id)
		}
		env.outln("dropped " + strings.Join(labels, ", "))
		return 0
	}
	fmt.Fprintf(env.Stderr, "unknown verb %s; try legion orders help\n", verb)
	return 2
}
