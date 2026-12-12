package audit

import (
	"errors"
	"testing"
)

var shellSelected = []string{"a.sh", "dir/b.bash"}

func TestParseShellReportResolved(t *testing.T) {
	out := `[{"file":"./a.sh","line":3,"code":2086,"level":"info","message":"quote"},
{"file":"dir/b.bash","line":1,"column":2,"code":1000,"message":"m"}]`
	r, err := ParseShellReport([]byte(out), shellSelected)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Records) != 2 || len(r.Unresolved()) != 0 {
		t.Fatalf("records %+v", r.Records)
	}
	got := r.Records[0]
	if got.Path != "a.sh" || got.Line != 3 || got.Rule != "SC2086" || got.Level != "info" || got.Message != "quote" {
		t.Fatalf("record %+v", got)
	}
	if r.Records[1].Level != "" || !r.Records[1].Resolved {
		t.Fatalf("missing level must stay resolved: %+v", r.Records[1])
	}
}

func TestParseShellReportEmpty(t *testing.T) {
	for _, in := range []string{`[]`, " [ ] \n"} {
		r, err := ParseShellReport([]byte(in), shellSelected)
		if err != nil || len(r.Records) != 0 {
			t.Fatalf("%q: %+v %v", in, r, err)
		}
	}
}

func TestParseShellReportUnresolved(t *testing.T) {
	cases := map[string]string{
		`{"line":1,"code":1,"message":"m"}`:                             ShellReasonNoFile,
		`{"file":"a.sh","code":1,"message":"m"}`:                        ShellReasonNoLine,
		`{"file":"a.sh","line":0,"code":1,"message":"m"}`:               ShellReasonNoLine,
		`{"file":"a.sh","line":1.0,"code":1,"message":"m"}`:             ShellReasonNoLine,
		`{"file":"a.sh","line":1,"message":"m"}`:                        ShellReasonNoCode,
		`{"file":"a.sh","line":1,"code":"1","message":"m"}`:             ShellReasonNoCode,
		`{"file":"a.sh","line":1,"code":1}`:                             ShellReasonNoMessage,
		`{"file":"a.sh","line":1,"code":1,"message":""}`:                ShellReasonNoMessage,
		`{"file":"","line":1,"code":1,"message":"m"}`:                   ShellReasonNoFile,
		`{"file":"dir/a:b.sh","line":1,"code":1,"message":"m"}`:         ShellReasonUnsafePath,
		`{"file":"../a.sh","line":1,"code":1,"message":"m"}`:            ShellReasonUnsafePath,
		`{"file":"/etc/a.sh","line":1,"code":1,"message":"m"}`:          ShellReasonUnsafePath,
		`{"file":"C:/a.sh","line":1,"code":1,"message":"m"}`:            ShellReasonUnsafePath,
		`{"file":"dir\\b.bash","line":1,"code":1,"message":"m"}`:        "",
		`{"file":".//a.sh","line":1,"code":1,"message":"m"}`:            ShellReasonUnsafePath,
		`{"file":"dir/./b.bash","line":1,"code":1,"message":"m"}`:       ShellReasonUnsafePath,
		`{"file":"other.sh","line":1,"code":1,"message":"m"}`:           ShellReasonUnselected,
		`{"file":"a.sh","line":1,"code":1,"message":"m","extra":[1,2]}`: "",
		`"text"`: ShellReasonNoFile,
		`null`:   ShellReasonNoFile,
		`[1]`:    ShellReasonNoFile,
		`{}`:     ShellReasonNoFile,
	}
	for item, reason := range cases {
		r, err := ParseShellReport([]byte("["+item+"]"), shellSelected)
		if err != nil || len(r.Records) != 1 {
			t.Fatalf("%s: %+v %v", item, r, err)
		}
		rec := r.Records[0]
		if rec.Reason != reason || rec.Resolved != (reason == "") || string(rec.Raw) != item {
			t.Fatalf("%s: %+v", item, rec)
		}
		if reason != "" && rec.Path != "" && reason != ShellReasonNoLine && reason != ShellReasonNoCode && reason != ShellReasonNoMessage {
			t.Fatalf("%s: unresolved record carries path %q", item, rec.Path)
		}
	}
}

func TestParseShellReportRejectsShape(t *testing.T) {
	for _, in := range []string{"[\"\xff\"]", `["\udc00"]`, ``, `null`, `{}`, `{"comments":[]}`, `"x"`, `1`, `[`, `[{}`, `[] []`, `[]x`} {
		if _, err := ParseShellReport([]byte(in), shellSelected); !errors.Is(err, ErrShellReport) {
			t.Fatalf("%q: %v", in, err)
		}
	}
}
