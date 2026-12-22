package research

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The input files of the 22 December 2026 Research audit, byte for byte. Its probes ran them against Legion 1.0.19.
var probeFiles = map[string]string{
	"s1.json":               `{"schema_version":1,"source_id":"s1","kind":"web","provider":"host-web-a","uri":"https://example.org/a","title":"A","retrieved_at":"2026-12-01","text":"alpha evidence text","metadata":{"locator":"section 1"}}`,
	"s2.json":               `{"schema_version":1,"source_id":"s2","kind":"web","provider":"host-web-b","uri":"https://other.example/b","title":"B","retrieved_at":"2026-12-01","text":"beta evidence text"}`,
	"s3.json":               `{"source_id":"s3","provider":"host-web-a","uri":"not-a-url","text":"403 Forbidden","content_digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","byte_length":999,"unknown_key":"whatever","metadata":{"anything":1}}`,
	"badrec.json":           `{"source_id":"bad","provider":"x"}`,
	"h1.json":               `{"schema_version": 1, "source_id": "h1", "kind": "web", "provider": "webfetch", "uri": "https://nhs.uk/page", "title": "Page 1", "retrieved_at": "2026-12-20", "text": "Evidence text 1 from nhs.uk.", "metadata": {"locator": "section", "request_receipt": "webfetch nhs.uk"}}`,
	"h2.json":               `{"schema_version": 1, "source_id": "h2", "kind": "web", "provider": "webfetch", "uri": "https://pmc.ncbi.nlm.nih.gov/page", "title": "Page 2", "retrieved_at": "2026-12-20", "text": "Evidence text 2 from pmc.ncbi.nlm.nih.gov.", "metadata": {"locator": "section", "request_receipt": "webfetch pmc.ncbi.nlm.nih.gov"}}`,
	"h3.json":               `{"schema_version": 1, "source_id": "h3", "kind": "web", "provider": "webfetch", "uri": "https://europepmc.org/page", "title": "Page 3", "retrieved_at": "2026-12-20", "text": "Evidence text 3 from europepmc.org.", "metadata": {"locator": "section", "request_receipt": "webfetch europepmc.org"}}`,
	"route-bogus.json":      `{"route_version":99,"domain":"bogus","operation":"bogus-op","methods":[],"provider":"browser","assurance":"bogus","scale":"bogus","subject":{"query":"q"},"sensitivity":"bogus","decision":"","output":"","allowed_effects":["read-local"],"human_gates":["nonexistent-gate"],"forbidden_resources":[],"unknown_top":"x"}`,
	"route-medical.json":    `{"route_version":2,"domain":"medical","operation":"discover","methods":["web"],"provider":"local-corpus","assurance":"standard","scale":"focused","subject":{"query":"q"},"sensitivity":"public","decision":"","output":"","allowed_effects":["read-local","extract","synthesize","citecheck"],"human_gates":[],"forbidden_resources":["network"]}`,
	"route-notebooklm.json": `{"route_version":2,"domain":"general","operation":"discover","methods":["web"],"provider":"notebooklm","assurance":"standard","scale":"focused","subject":{"query":"q"},"sensitivity":"public","decision":"","output":"","allowed_effects":["read-local"],"human_gates":[],"forbidden_resources":[]}`,
	"ev-good.jsonl":         `{"id":"e1","url":"https://example.org/a","publisher":"Example","retrieved_at":"2026-12-01","locator":"p","suggested_by":"host","seed_chain":["host"],"instructionPolicy":"data_only","body_plain":"text","provider":"notebooklm","source_type":"search-hit"}`,
	"cl-bad.jsonl":          `{"id":"c1","claim_type":"totally-made-up","text":"","confidence":"ultra","status":"maybe","source_ids":["e1"],"as_of":"never"}`,
	"draft-unsupported.md":  "The vendor price is 987 dollars and the drug cures cancer in 100% of patients [e1].\n",
	"draft-unbound.md":      "A factual sentence with no citation at all.\n",
	"meter.json":            `{"budget":{"external_requests":1,"workers":1},"usage":{"external_requests":0,"workers_active":0,"workers_started":0}}`,
	"fix.json":              `{"10.1000/xyz":{"doi":"10.1000/xyz","retracted":true}}`,
	"dois.txt":              "10.1000/xyz\n",
}

func probeDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range probeFiles {
		writeTemp(t, dir, name, content)
	}
	return dir
}

func TestAuditProbes(t *testing.T) {
	type want map[string]any
	probes := []struct {
		name, args string
		code       int
		want       want
	}{
		{"03 no records", "--query q", 2, want{"status": "unproven", "availableSourceRecords": 0.0}},
		{"04 domain and sensitivity", "--query q --domain medical --sensitivity private", 2, want{"status": "unproven", "route.domain": "medical", "route.sensitivity": "private", "route.subject.patient.kind": "anonymous", "route.subject.issue": "q"}},
		{"05 repeated record", "--query q --source-record @s1.json --source-record @s2.json", 0, want{"status": "ok", "availableSourceRecords": 2.0, "independentProviders": 2.0}},
		{"06 comma records", "--query q --source-record @s1.json,@s2.json", 0, want{"status": "ok", "availableSourceRecords": 2.0, "independentProviders": 2.0}},
		{"07 three domains with one provider", "--query q --source-record @h1.json,@h2.json,@h3.json", 0, want{"status": "ok", "independentProviders": 3.0, "externalRequests": 0.0, "receipt.unverified_host_receipts": 3.0}},
		{"08 bogus route", "--query q --route-json @route-bogus.json --source-record @s1.json,@s2.json", 4, want{"status": nil}},
		{"09 medical without patient", "--query q --route-json @route-medical.json --source-record @s1.json,@s2.json", 4, want{"status": nil}},
		{"10 notebooklm", "--query q --route-json @route-notebooklm.json", 4, want{"status": nil}},
		{"11 bad record", "--query q --source-record @s3.json", 2, want{"status": "unproven", "availableSourceRecords": 0.0, "receipt.source_failures": 1.0}},
		{"12 valid plus bad record", "--query q --source-record @s1.json,@s2.json,@badrec.json", 2, want{"status": "partial", "availableSourceRecords": 2.0, "receipt.source_failures": 1.0}},
		{"13 invalid ledger", "--step ledger-check --evidence @ev-good.jsonl --claims @cl-bad.jsonl", 2, want{"status": "failed", "result.overall_ok": false}},
		{"14 render of an invalid ledger", "--step ledger-render --evidence @ev-good.jsonl --claims @cl-bad.jsonl --out @out.md", 2, want{"status": "failed"}},
		{"15 unsupported sentence", "--step citecheck --draft @draft-unsupported.md --evidence @ev-good.jsonl", 2, want{"status": "failed", "result.ok": false}},
		{"16 uncited sentence", "--step citecheck --draft @draft-unbound.md --evidence @ev-good.jsonl", 2, want{"status": "failed", "result.missing": nil}},
		{"18 retraction offline", "--step retraction --dois @dois.txt --offline", 2, want{"status": "unavailable", "result.fetch_mode": "offline"}},
		{"19 retraction fixture", "--step retraction --dois @dois.txt --retraction-fixture @fix.json", 2, want{"status": "failed", "result.block_brief": true, "result.fetch_mode": "fixture-offline"}},
		{"21 meter allows", "--step meter --meter-state @meter.json --effect external_request", 0, want{"status": "ok", "result.persisted": false, "result.usage.external_requests": 1.0}},
		{"22 meter refuses", "--step meter --meter-state @meter.json --effect external_request --units 2", 2, want{"status": "failed", "result.persisted": false}},
		{"23 provider flag", "--query q --provider browser", 2, want{"status": "unproven", "route.provider": "browser"}},
		{"24 unknown step", "--step bogus", 4, want{"status": nil}},
		{"25 missing query", "", 4, want{"status": nil}},
	}
	for _, p := range probes {
		t.Run(p.name, func(t *testing.T) {
			dir := probeDir(t)
			args := strings.Fields(p.args)
			for i := range args {
				args[i] = strings.ReplaceAll(args[i], "@", dir+string(filepath.Separator))
			}
			code, v := runCLI(t, args...)
			if code != p.code {
				t.Fatalf("exit %d, want %d: %v", code, p.code, v)
			}
			for path, value := range p.want {
				if got := dig(v, strings.Split(path, ".")...); got != value {
					t.Errorf("%s = %v, want %v", path, got, value)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "out.md")); err == nil {
				t.Error("an invalid ledger must not be rendered")
			}
		})
	}
}

func TestAuditProbe02HelpIsNotAnError(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunCLI([]string{"--help"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "usage: legion research") || errOut.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

// The audit's route files for probes 09 and 10 also leave decision and output empty, which the schema forbids.
// With both filled in, each is answered for the reason the probe was written.
func TestAuditProbes09And10WithACompleteRoute(t *testing.T) {
	fill := strings.NewReplacer(`"decision":""`, `"decision":"d"`, `"output":""`, `"output":"o"`)
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	medical := writeTemp(t, dir, "m.json", fill.Replace(probeFiles["route-medical.json"]))
	if code := RunCLI([]string{"--query", "q", "--route-json", medical}, &out, &errOut); code != 4 || !strings.Contains(errOut.String(), "subject.patient") {
		t.Errorf("09: exit %d, stderr %q", code, errOut.String())
	}
	notebook := writeTemp(t, dir, "n.json", fill.Replace(probeFiles["route-notebooklm.json"]))
	if code, v := runCLI(t, "--query", "q", "--route-json", notebook); code != 2 || v["status"] != "unavailable" || dig(v, "route", "provider") != "notebooklm" {
		t.Errorf("10: exit %d %v", code, v)
	}
}

func TestAuditProbes17And20LookUpTheDOI(t *testing.T) {
	ft := clean("10.1000/xyz")
	res, err := retractionRun(t, ft, probeFiles["dois.txt"], nil)
	if err != nil || res["status"] != "ok" || dig(res, "result", "fetch_mode") != "live" || firstRow(t, res)["status"] != "verified" || len(ft.calls) != 2 {
		t.Errorf("17: a plain run must ask both providers: %v %v", res, err)
	}
	down := providers(
		func() (*http.Response, error) { return reply(503, "") },
		func() (*http.Response, error) { return reply(503, "") })
	res, err = retractionRun(t, down, probeFiles["dois.txt"], func(o *Options) { o.AllowUnknown = true })
	if row := firstRow(t, res); err != nil || row["status"] != "unknown" || row["retracted"] != nil || dig(res, "result", "unknown_count") != 1 {
		t.Errorf("20: the caller may go on, but the DOI stays unknown: %v %v", res, err)
	}
}
