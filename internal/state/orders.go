package state

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Standing orders, ported from core/hooks/orders.py with one deliberate
// change (issue #181): an order is scoped to the session, and the repository,
// it was captured in. The Python store was user-wide and injected every live
// order into every chat; here VisibleOrders and DeliverOrders only ever return
// orders of the asking session (and repository), and ListOrders keeps the
// scope so `lg-orders list` can show it.

const (
	// OrdersWriter is the writer the prompt hook uses for orders.
	OrdersWriter = "orders"
	// OrdersCLIWriter is the writer lg-orders uses.
	OrdersCLIWriter = "lg-orders"
	// OrderMax is the longest stored order, in characters.
	OrderMax = 2000
	// OwnerSession is the session lg-orders writes drop records under: the
	// owner's terminal, which may drop any live order.
	OwnerSession = "lg-orders"
	// DefaultOrderBudget is the default delivered-bytes budget.
	DefaultOrderBudget = 4096

	HeaderStart  = "Adrian's standing orders, his own words recorded by the hook, each holding until he drops it:"
	HeaderPrompt = "New standing orders Adrian typed in another chat, his own words; follow them from now on:"
)

// Order is one row of the user store's orders table.
type Order struct {
	ID      int64
	T       int64
	Session string
	// Repo is the repository key the order was captured in; "" marks an order
	// written before scoping existed (it is still bound to its session).
	Repo  string
	Text  string
	Drops []int64
}

// IsDrop reports whether the row is a drop record rather than an order.
func (o Order) IsDrop() bool { return len(o.Drops) > 0 }

// ScopeLabel renders the scope for lg-orders list.
func (o Order) ScopeLabel() string {
	repo := o.Repo
	if repo == "" {
		repo = "any"
	}
	return "session " + o.Session + ", repo " + repo
}

// TruncateRunes cuts text to at most n characters, like Python's text[:n].
func TruncateRunes(text string, n int) string {
	if n < 0 {
		n = 0
	}
	count := 0
	for i := range text {
		if count == n {
			return text[:i]
		}
		count++
	}
	return text
}

// EnsureOrderScope adds the repo column to orders when it is missing. It is
// idempotent and safe when two processes race to add the column.
func EnsureOrderScope(ctx context.Context, st *Store) error {
	if st == nil || st.Newer {
		return nil
	}
	rows, err := st.Rows(ctx, "PRAGMA table_info(orders)")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.Str("name") == "repo" {
			return nil
		}
	}
	if _, err := st.DB.ExecContext(ctx, "ALTER TABLE orders ADD COLUMN repo TEXT NOT NULL DEFAULT ''"); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return nil
		}
		return err
	}
	return nil
}

func parseDropIDs(raw string) []int64 {
	if raw == "" {
		return nil
	}
	var values []any
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&values); err != nil {
		return nil
	}
	var ids []int64
	for _, v := range values {
		n, ok := v.(json.Number)
		if !ok {
			continue
		}
		id, err := n.Int64()
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// ListOrders returns every order and drop record, oldest first.
func ListOrders(ctx context.Context, st *Store) ([]Order, error) {
	rows, err := st.Rows(ctx, "SELECT id, t, session, repo, text, drop_json FROM orders ORDER BY id")
	if err != nil {
		rows, err = st.Rows(ctx, "SELECT id, t, session, '' AS repo, text, drop_json FROM orders ORDER BY id")
		if err != nil {
			return nil, err
		}
	}
	out := make([]Order, 0, len(rows))
	for _, r := range rows {
		out = append(out, Order{
			ID: r.Int("id"), T: r.Int("t"), Session: r.Str("session"), Repo: r.Str("repo"),
			Text: r.Str("text"), Drops: parseDropIDs(r.Str("drop_json")),
		})
	}
	return out, nil
}

// dropApplies reports whether drop record d removes order o. The owner's
// terminal drops any order, and a record written before scoping existed (no
// repository) keeps its user-wide effect. Any other drop removes only an order
// of its own session and repository, so a record another chat wrote, or one
// that reached the store some other way, cannot hide this session's order.
func dropApplies(d, o Order) bool {
	if d.Session == OwnerSession || d.Repo == "" {
		return true
	}
	return d.Session == o.Session && (o.Repo == "" || o.Repo == d.Repo)
}

// LiveOrders drops the drop records and every order a drop record that
// applies to it names.
func LiveOrders(all []Order) []Order {
	byID := map[int64]Order{}
	for _, o := range all {
		if !o.IsDrop() {
			byID[o.ID] = o
		}
	}
	dropped := map[int64]bool{}
	for _, d := range all {
		for _, id := range d.Drops {
			if o, ok := byID[id]; ok && dropApplies(d, o) {
				dropped[id] = true
			}
		}
	}
	var live []Order
	for _, o := range all {
		if !o.IsDrop() && !dropped[o.ID] {
			live = append(live, o)
		}
	}
	return live
}

// InScope reports whether o applies to the asking session and repository.
// Another session's order never applies, whatever its repository.
func InScope(o Order, session, repo string) bool {
	return o.Session == session && (o.Repo == "" || o.Repo == repo)
}

// VisibleOrders returns the live orders that apply to session and repo.
func VisibleOrders(all []Order, session, repo string) []Order {
	var out []Order
	for _, o := range LiveOrders(all) {
		if InScope(o, session, repo) {
			out = append(out, o)
		}
	}
	return out
}

// InsertOrder stores one order or, when o.Drops is set, one drop record.
func InsertOrder(ctx context.Context, st *Store, writer string, o Order) (int64, error) {
	drops := o.Drops
	if drops == nil {
		drops = []int64{}
	}
	encoded := PyJSON(drops, CompactStyle)
	text := TruncateRunes(o.Text, OrderMax)
	return st.Exec(ctx, writer,
		"INSERT INTO orders (t, session, repo, text, drop_json) VALUES (?, ?, ?, ?, ?)",
		o.T, o.Session, o.Repo, text, encoded)
}

// DropMissing returns the ids that are not live orders applying to
// (session, repo). With owner true every live order may be dropped, which is
// the lg-orders terminal path; a chat may drop only its own orders.
func DropMissing(all []Order, ids []int64, session, repo string, owner bool) []int64 {
	allowed := map[int64]bool{}
	for _, o := range LiveOrders(all) {
		if owner || InScope(o, session, repo) {
			allowed[o.ID] = true
		}
	}
	var missing []int64
	for _, id := range ids {
		if !allowed[id] {
			missing = append(missing, id)
		}
	}
	return missing
}

// DropText is the text of a drop record for ids.
func DropText(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("#%d", id)
	}
	word := "order"
	if len(ids) > 1 {
		word = "orders"
	}
	return "drop " + word + " " + strings.Join(parts, " and ")
}

// RenderOrders renders shown newest first under header, with the budget note.
func RenderOrders(header string, shown []Order, budget int) string {
	ordered := append([]Order(nil), shown...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].ID > ordered[j].ID })
	lines := []string{header}
	total := 0
	for _, o := range ordered {
		lines = append(lines, fmt.Sprintf("#%d: %s", o.ID, o.Text))
		total += len(o.Text)
	}
	if total > budget {
		lines = append(lines, fmt.Sprintf("Standing orders are %d bytes, over the %d byte budget; consolidate them.", total, budget))
	}
	return strings.Join(lines, "\n")
}

// DeliverOrders ports orders.deliver with scoping. It records the newest
// order id the session has seen and returns the text to inject, or "".
// On startup the session's own live orders are repeated; after a prompt only
// orders newer than the last seen one from another session would be shown,
// and the scope rule means there are none.
func DeliverOrders(ctx context.Context, st *Store, session, repo string, startup bool, budget int, now int64) (string, error) {
	if budget <= 0 {
		budget = DefaultOrderBudget
	}
	all, err := ListOrders(ctx, st)
	if err != nil || len(all) == 0 {
		return "", err
	}
	newest := all[len(all)-1].ID
	var seen int64
	seenRow, err := st.One(ctx, "SELECT last_id FROM orders_seen WHERE session = ?", session)
	if err != nil {
		return "", err
	}
	if seenRow != nil {
		seen = seenRow.Int("last_id")
	}
	if seenRow == nil || seen != newest {
		if _, err := st.Exec(ctx, OrdersWriter,
			"INSERT OR REPLACE INTO orders_seen (session, last_id, ts) VALUES (?, ?, ?)", session, newest, now); err != nil {
			return "", err
		}
	}
	var shown []Order
	for _, o := range VisibleOrders(all, session, repo) {
		if startup || (o.ID > seen && o.Session != session) {
			shown = append(shown, o)
		}
	}
	if len(shown) == 0 {
		return "", nil
	}
	header := HeaderPrompt
	if startup {
		header = HeaderStart
	}
	return RenderOrders(header, shown, budget), nil
}
