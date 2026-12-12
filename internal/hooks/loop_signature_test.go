package hooks

import (
	"reflect"
	"strings"
	"testing"
)

func TestGoFailureSignaturesFixtures(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{
			name: "fail, assertion and package",
			in:   "=== RUN   TestA\n--- FAIL: TestA (0.01s)\n    a_test.go:12: got 5 want 7 at 0xdeadbeef\nFAIL\nFAIL\texample.com/pkg\t0.012s\n",
			want: []string{
				"go-fail TestA",
				"go-assert a_test.go: got # want # at #",
				"go-package example.com/pkg",
			},
		},
		{
			name: "subtest digits kept, path basename, tmp and hash masked",
			in: "    --- FAIL: TestB/sub_1 (0.00s)\n" +
				"        pkg\\Foo_test.go:7:3: expected /tmp/x123/out.txt but 1.5\n" +
				"        c_test.go:3: commit abcdef1234 mismatch\n",
			want: []string{
				"go-fail TestB/sub_1",
				"go-assert foo_test.go: expected <tmp> but #",
				"go-assert c_test.go: commit # mismatch",
			},
		},
		{
			name: "package fallback only, build failed and cached, ok skipped",
			in:   "FAIL\texample.com/build [build failed]\nok  \texample.com/ok\t0.1s\nFAIL\texample.com/slow\t(cached)\n",
			want: []string{"go-package example.com/build", "go-package example.com/slow"},
		},
		{
			name: "ansi stripped",
			in:   "\x1b[31m--- FAIL: TestC (1.20s)\x1b[0m\n",
			want: []string{"go-fail TestC"},
		},
		{name: "assertion alone is not Go evidence", in: "    a_test.go:1: x\n", want: nil},
		{name: "non-go error", in: "error: boom\n", want: nil},
		{name: "empty", in: "", want: nil},
		{
			name: "evidence capped at 20000 chars, package scan uses full text",
			in:   strings.Repeat("x", 20000) + "\n--- FAIL: TestLate (0.1s)\nFAIL\texample.com/late\t0.1s\n",
			want: []string{"go-package example.com/late"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := GoFailureSignatures(c.in); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %#v want %#v", got, c.want)
			}
		})
	}
}
