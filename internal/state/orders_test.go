package state

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"modernc.org/sqlite"
)

func openTestUser(t *testing.T) *Store {
	t.Helper()
	st, err := CreateOrOpenUser(context.Background(), &sqlite.Driver{}, HostPlatform(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := EnsureOrderScope(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name   string
		prompt string
		want   Classification
	}{
		{"plain question", "how do I run the tests?", Classification{Typed: true}},
		{"standing order", "From now on, run the formatter before commits.", Classification{Typed: true, Order: "From now on, run the formatter before commits."}},
		{"slash order", "/order never push on friday", Classification{Typed: true, Order: "never push on friday"}},
		{"never mind is not an order", "never mind that", Classification{Typed: true}},
		{"question with opener", "always? really?", Classification{Typed: true}},
		{"quoted opener", "> always do x\nthanks", Classification{Typed: true}},
		{"fenced opener", "```\nalways do x\n```\nok", Classification{Typed: true}},
		{"drop one", "drop order 3", Classification{Typed: true, Drop: []int64{3}}},
		{"drop many", "Drop standing orders #4, 5 and 6", Classification{Typed: true, Drop: []int64{4, 5, 6}}},
		{"system reminder is not typed", "<system-reminder>never do x</system-reminder>", Classification{}},
		{"pulse chat is not typed", "[Pulse Chat from x] always do y", Classification{}},
		{"embedded block stripped", "plain words\n<system-reminder>never x</system-reminder>", Classification{Typed: true}},
		{"blank", "   ", Classification{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.prompt)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Classify(%q) = %#v, want %#v", tc.prompt, got, tc.want)
			}
		})
	}
}

func TestStripEmbedded(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"closed block", "a <task-notification x=1>junk</task-notification> b", "a  b"},
		{"unclosed block runs to end", "a <local-command-stdout>junk", "a "},
		{"tag needs word boundary", "a <task-notificationx>keep", "a <task-notificationx>keep"},
		{"pulse chat header drops rest", "keep\n[Pulse Chat x]\nrest", "keep\n"},
		{"plain", "nothing here", "nothing here"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := StripEmbedded(tc.in); got != tc.want {
				t.Fatalf("StripEmbedded(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestLiveOrdersAndDrops(t *testing.T) {
	all := []Order{
		{ID: 1, Session: "a", Text: "one"},
		{ID: 2, Session: "a", Text: "two"},
		{ID: 3, Session: "a", Text: "drop order 1", Drops: []int64{1}},
	}
	live := LiveOrders(all)
	if len(live) != 1 || live[0].ID != 2 {
		t.Fatalf("live = %#v, want only order 2", live)
	}
}

func TestDropRecordsApplyOnlyInTheirScope(t *testing.T) {
	orders := []Order{
		{ID: 1, Session: "a", Repo: "r1", Text: "one"},
		{ID: 2, Session: "b", Repo: "r1", Text: "two"},
		{ID: 3, Session: "a", Repo: "r2", Text: "three"},
	}
	ids := func(all []Order) []int64 {
		var out []int64
		for _, o := range LiveOrders(all) {
			out = append(out, o.ID)
		}
		return out
	}
	for _, tc := range []struct {
		name string
		drop Order
		want []int64
	}{
		{"another session's drop is ignored", Order{ID: 4, Session: "b", Repo: "r1", Drops: []int64{1}}, []int64{1, 2, 3}},
		{"the same session in another repository is ignored", Order{ID: 4, Session: "a", Repo: "r1", Drops: []int64{3}}, []int64{1, 2, 3}},
		{"the owning session and repository drops it", Order{ID: 4, Session: "a", Repo: "r1", Drops: []int64{1}}, []int64{2, 3}},
		{"the owner's terminal drops any order", Order{ID: 4, Session: OwnerSession, Drops: []int64{2, 3}}, []int64{1}},
		{"a record from before scoping keeps its effect", Order{ID: 4, Session: "b", Drops: []int64{1}}, []int64{2, 3}},
		{"a drop naming an unknown id changes nothing", Order{ID: 4, Session: "a", Repo: "r1", Drops: []int64{99}}, []int64{1, 2, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ids(append(append([]Order(nil), orders...), tc.drop))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("live = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOrdersAreScopedToTheirSession(t *testing.T) {
	ctx := context.Background()
	st := openTestUser(t)
	if _, err := InsertOrder(ctx, st, OrdersWriter, Order{T: 1, Session: "chat-a", Repo: "repo1", Text: "always run gofmt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := InsertOrder(ctx, st, OrdersWriter, Order{T: 2, Session: "chat-b", Repo: "repo1", Text: "never touch go.mod"}); err != nil {
		t.Fatal(err)
	}
	if _, err := InsertOrder(ctx, st, OrdersWriter, Order{T: 3, Session: "chat-a", Repo: "repo2", Text: "other repo rule"}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, session, repo string
		wantTexts           []string
	}{
		{"owner session and repo", "chat-a", "repo1", []string{"always run gofmt"}},
		{"second session never sees the first", "chat-b", "repo1", []string{"never touch go.mod"}},
		{"same session other repository", "chat-a", "repo2", []string{"other repo rule"}},
		{"unknown session sees nothing", "chat-c", "repo1", nil},
		{"right session wrong repository sees nothing", "chat-b", "repo2", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			text, err := DeliverOrders(ctx, st, tc.session, tc.repo, true, 0, 10)
			if err != nil {
				t.Fatal(err)
			}
			if len(tc.wantTexts) == 0 {
				if text != "" {
					t.Fatalf("session %s injected %q, want nothing", tc.session, text)
				}
				return
			}
			if !strings.HasPrefix(text, HeaderStart) {
				t.Fatalf("missing header in %q", text)
			}
			for _, want := range tc.wantTexts {
				if !strings.Contains(text, want) {
					t.Fatalf("%q does not hold %q", text, want)
				}
			}
			for _, other := range []string{"always run gofmt", "never touch go.mod", "other repo rule"} {
				found := false
				for _, want := range tc.wantTexts {
					found = found || want == other
				}
				if !found && strings.Contains(text, other) {
					t.Fatalf("session %s leaked order %q", tc.session, other)
				}
			}
		})
	}

	// After a prompt a second session is never shown the first one's orders.
	text, err := DeliverOrders(ctx, st, "chat-b", "repo1", false, 0, 11)
	if err != nil {
		t.Fatal(err)
	}
	if text != "" {
		t.Fatalf("prompt-time delivery crossed sessions: %q", text)
	}
}

func TestLegacyOrderWithoutRepoStaysBoundToItsSession(t *testing.T) {
	ctx := context.Background()
	st := openTestUser(t)
	if _, err := st.Exec(ctx, OrdersWriter, "INSERT INTO orders (t, session, text, drop_json) VALUES (?, ?, ?, ?)", 1, "old", "legacy rule", "[]"); err != nil {
		t.Fatal(err)
	}
	all, err := ListOrders(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(VisibleOrders(all, "old", "anyrepo")) != 1 {
		t.Fatal("legacy order should apply to its own session in any repository")
	}
	if len(VisibleOrders(all, "new", "anyrepo")) != 0 {
		t.Fatal("legacy order leaked into another session")
	}
	if all[0].ScopeLabel() != "session old, repo any" {
		t.Fatalf("scope label = %q", all[0].ScopeLabel())
	}
}

func TestDropMissing(t *testing.T) {
	all := []Order{
		{ID: 1, Session: "a", Repo: "r", Text: "x"},
		{ID: 2, Session: "b", Repo: "r", Text: "y"},
	}
	tests := []struct {
		name    string
		ids     []int64
		session string
		owner   bool
		want    []int64
	}{
		{"chat drops own order", []int64{1}, "a", false, nil},
		{"chat cannot drop another session's order", []int64{2}, "a", false, []int64{2}},
		{"owner drops any live order", []int64{1, 2}, "a", true, nil},
		{"unknown id is missing", []int64{9}, "a", true, []int64{9}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DropMissing(all, tc.ids, tc.session, "r", tc.owner)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("DropMissing = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInsertOrderTruncatesAndRefusesUnknownWriter(t *testing.T) {
	ctx := context.Background()
	st := openTestUser(t)
	long := strings.Repeat("é", OrderMax+50)
	if _, err := InsertOrder(ctx, st, OrdersWriter, Order{T: 1, Session: "s", Text: long}); err != nil {
		t.Fatal(err)
	}
	all, err := ListOrders(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if got := len([]rune(all[0].Text)); got != OrderMax {
		t.Fatalf("stored %d characters, want %d", got, OrderMax)
	}
	if _, err := InsertOrder(ctx, st, "pre_tool", Order{T: 2, Session: "s", Text: "x"}); err == nil {
		t.Fatal("a writer outside the allow-list wrote orders")
	}
}

func TestRenderOrdersOverBudget(t *testing.T) {
	text := RenderOrders("H", []Order{{ID: 1, Text: strings.Repeat("a", 10)}, {ID: 2, Text: "b"}}, 5)
	if !strings.HasPrefix(text, "H\n#2: b\n#1: aaaaaaaaaa") {
		t.Fatalf("render order wrong: %q", text)
	}
	if !strings.Contains(text, "Standing orders are 11 bytes, over the 5 byte budget; consolidate them.") {
		t.Fatalf("budget note missing: %q", text)
	}
}
