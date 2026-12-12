package audit

import "testing"

func TestParsePythonCompileParityFixtures(t *testing.T) {
	expected := []string{"pkg/a.py", "pkg/b.py"}
	raw := []byte(`{"path":"pkg/a.py","line":7,"message":"invalid syntax"}
{"done":2,"files":["pkg/b.py","pkg/a.py"]}
`)
	r, err := ParsePythonCompile(raw, expected)
	if err != nil || len(r.Findings) != 1 {
		t.Fatalf("report=%+v err=%v", r, err)
	}
	f := r.Findings[0]
	if f.Rule != "py-compile:syntax-error" || f.Severity != "error" || f.Path != "pkg/a.py" || f.Line != 7 || f.Message != "invalid syntax" {
		t.Fatalf("finding=%+v", f)
	}
}

func TestParsePythonCompileRejectsDuplicatesMalformedAndIncomplete(t *testing.T) {
	expected := []string{"a.py"}
	cases := []struct {
		name string
		raw  string
	}{
		{"duplicate-diagnostic", `{"path":"a.py","line":1,"message":"x"}
{"path":"a.py","line":2,"message":"y"}
{"done":1,"files":["a.py"]}`},
		{"duplicate-completion-file", `{"done":1,"files":["a.py","a.py"]}`},
		{"malformed-record", `{"path":"a.py","line":"1","message":"x"}
{"done":1,"files":["a.py"]}`},
		{"incomplete", `{"path":"a.py","line":1,"message":"x"}`},
		{"after-completion", `{"done":1,"files":["a.py"]}
{"path":"a.py","line":1,"message":"x"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParsePythonCompile([]byte(tc.raw), expected); err == nil {
				t.Fatal("accepted invalid compile output")
			}
		})
	}
}

func TestParsePythonCompileRejectsScopeMismatchAndDuplicateKeys(t *testing.T) {
	if _, err := ParsePythonCompile([]byte(`{"done":1,"files":["a.py"]}`), []string{"a.py", "b.py"}); err == nil {
		t.Fatal("accepted incomplete scope")
	}
	if _, err := ParsePythonCompile([]byte(`{"done":1,"files":["a.py"]}`), []string{"a.py", "a.py"}); err == nil {
		t.Fatal("accepted duplicate expected path")
	}
	if _, err := ParsePythonCompile([]byte("{\"path\":\"a.py\",\"path\":\"a.py\",\"line\":1,\"message\":\"x\"}\n{\"done\":1,\"files\":[\"a.py\"]}"), []string{"a.py"}); err == nil {
		t.Fatal("accepted duplicate JSON field")
	}
}
