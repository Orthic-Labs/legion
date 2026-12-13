package research

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
)

var doiPattern = regexp.MustCompile(`^10\.\d{4,9}/\S+$`)

func normDOI(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, prefix := range []string{
		"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/",
		"doi.org/", "dx.doi.org/",
	} {
		if strings.HasPrefix(s, prefix) {
			return strings.TrimPrefix(s, prefix)
		}
	}
	if strings.HasPrefix(s, "doi:") {
		return strings.TrimSpace(strings.TrimPrefix(s, "doi:"))
	}
	return s
}

func validDOI(doi string) bool { return doiPattern.MatchString(doi) }
func readLines(path string) ([]string, *Error) {
	if path == "" {
		return nil, usage("path is required")
	}
	b, e := read(path)
	if e != nil {
		return nil, usage(e.Error())
	}
	var out []string
	for _, s := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out, nil
}
func runRetraction(o Options) (map[string]any, *Error) {
	dois, e := readLines(o.DOIs)
	if e != nil {
		return nil, e
	}
	disclosed := []string{}
	if o.Disclosed != "" {
		disclosed, e = readLines(o.Disclosed)
		if e != nil {
			return nil, e
		}
	}
	ds := map[string]bool{}
	for _, d := range disclosed {
		if doi := normDOI(d); validDOI(doi) {
			ds[doi] = true
		}
	}
	fixture := map[string]any{}
	if o.RetractionFixture != "" {
		b, x := read(o.RetractionFixture)
		if x != nil {
			return nil, usage(x.Error())
		}
		var rawFixture map[string]any
		if x = json.Unmarshal(b, &rawFixture); x != nil {
			return nil, usage("invalid retraction fixture: " + x.Error())
		}
		for key, value := range rawFixture {
			doi := normDOI(key)
			if validDOI(doi) {
				if _, seen := fixture[doi]; seen {
					return nil, usage("duplicate retraction fixture DOI")
				}
				fixture[doi] = value
			}
		}
	}
	seen := map[string]bool{}
	rows := []any{}
	unknown := 0
	invalid := 0
	blocked := false
	for _, raw := range dois {
		raw = strings.TrimSpace(raw)
		doi := normDOI(raw)
		if raw == "" || seen[doi] {
			continue
		}
		seen[doi] = true
		row := map[string]any{"doi": doi}
		if !validDOI(doi) {
			invalid++
			row["status"] = "invalid"
			row["retracted"] = nil
			errorText := "invalid DOI"
			if doi == "" {
				errorText = "empty DOI"
			}
			row["errors"] = []string{errorText}
		} else if v, ok := fixture[doi]; ok {
			obj, ok := v.(map[string]any)
			if !ok {
				invalid++
				row["status"] = "invalid"
				row["retracted"] = nil
				row["errors"] = []string{"fixture entry is not an object"}
			} else {
				fixtureDOI, hasDOI := obj["doi"]
				if hasDOI {
					s, stringOK := fixtureDOI.(string)
					if !stringOK || normDOI(s) != doi {
						invalid++
						row["status"] = "invalid"
						row["retracted"] = nil
						row["errors"] = []string{"fixture DOI does not match requested DOI"}
						obj = nil
					}
				}
				if obj != nil {
					retracted, hasRetracted := obj["retracted"]
					if !hasRetracted {
						retracted, hasRetracted = obj["is_retracted"]
					}
					valueOK := hasRetracted
					if valueOK {
						_, valueOK = retracted.(bool)
					}
					if !valueOK {
						invalid++
						row["status"] = "invalid"
						row["retracted"] = nil
						row["errors"] = []string{"fixture retracted must be a boolean"}
					} else {
						for k, value := range obj {
							row[k] = value
						}
						row["doi"] = doi
						row["retracted"] = retracted
						row["status"] = "verified"
						row["sources"] = []string{"fixture"}
						h := sha256.Sum256(mustJSON(v))
						row["provenance"] = map[string]any{"kind": "fixture", "provider": "caller-supplied", "payload_sha256": hex.EncodeToString(h[:])}
					}
				}
			}
		} else {
			row["status"] = "unknown"
			row["retracted"] = nil
			row["errors"] = []string{"unavailable:network-step-not-run"}
			unknown++
		}
		retracted, _ := row["retracted"].(bool)
		dis := ds[doi]
		block := (retracted && !dis) || (!o.AllowUnknown && row["status"] == "unknown") || row["status"] == "invalid"
		row["disclosed"] = dis
		row["block"] = block
		if block {
			blocked = true
		}
		rows = append(rows, row)
	}
	result := map[string]any{"dois_checked": len(rows), "results": rows, "block_brief": blocked, "unknown_count": unknown, "invalid_count": invalid, "terminal_failure": false}
	status := "ok"
	code := (*Error)(nil)
	if unknown > 0 && !o.AllowUnknown {
		status = "unavailable"
		result["reason"] = "unavailable:network-step-not-run"
		code = &Error{2, "retraction verification unavailable"}
	} else if invalid > 0 || blocked {
		status = "failed"
		code = &Error{2, "invalid, retracted, or unknown DOI blocks brief"}
	}
	return envelope("retraction", status, result), code
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
