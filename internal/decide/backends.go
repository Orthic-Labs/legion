package decide

import (
	"strings"
)

// envReader reads the process environment through an injected lookup.
type envReader struct {
	lookup func(string) (string, bool)
}

// get is os.environ.get(name) with an empty string for an unset variable.
func (e envReader) get(name string) string {
	v, _ := e.lookup(name)
	return v
}

// getDefault is os.environ.get(name, def): def only when the variable is unset.
func (e envReader) getDefault(name, def string) string {
	if v, ok := e.lookup(name); ok {
		return v
	}
	return def
}

// key is _env_key: the first variable of names that is set and not empty,
// either directly or through the CLAUDE_PLUGIN_OPTION_ prefix.
func (e envReader) key(names []string) string {
	for _, n := range names {
		if v := e.get(n); v != "" {
			return v
		}
		if v := e.get("CLAUDE_PLUGIN_OPTION_" + n); v != "" {
			return v
		}
	}
	return ""
}

// backendSpec is one row of _BACKENDS.
type backendSpec struct {
	url       func(e envReader) string
	keys      []string
	model     func(e envReader) string
	auth      string
	textState bool
}

func fixedModel(name string) func(envReader) string {
	return func(envReader) string { return name }
}

func baseURL(e envReader, name, def, suffix string) string {
	return strings.TrimRight(e.getDefault(name, def), "/") + suffix
}

var backendTable = map[string]backendSpec{
	"typesafe": {
		url: func(e envReader) string {
			return baseURL(e, "TYPESAFE_BASE_URL", "https://api.typesafe.ai", "/v1/systemone")
		},
		keys:  []string{"TYPESAFE_API_KEY"},
		model: fixedModel("jev-latest"),
	},
	"subq": {
		url:   func(e envReader) string { return baseURL(e, "SUBQ_BASE_URL", "https://api.subq.ai/v1", "/systemone") },
		keys:  []string{"SUBQ_API_KEY", "SUBQUADRATIC_API_KEY"},
		model: fixedModel("subq-snap-1.2"),
	},
	"openrouter": {
		url:   func(envReader) string { return "https://openrouter.ai/api/alpha/decisions" },
		keys:  []string{"OPENROUTER_API_KEY"},
		model: fixedModel("typesafe/jev-1.13"),
	},
	"scaledown": {
		url: func(e envReader) string {
			return baseURL(e, "SCALEDOWN_BASE_URL", "https://api.scaledown.xyz", "/v1/scaledown")
		},
		keys:      []string{"SCALEDOWN_API_KEY", "DECISIONS_API_KEY"},
		model:     fixedModel("classify-1"),
		auth:      "x-api-key",
		textState: true,
	},
	"scaledown-or": {
		url:   func(envReader) string { return "https://openrouter.ai/api/alpha/decisions" },
		keys:  []string{"OPENROUTER_API_KEY"},
		model: fixedModel("scaledown/classify-1"),
	},
	"cloudflare": {
		url: func(e envReader) string {
			account := e.getDefault("CLOUDFLARE_ACCOUNT_ID", "MISSING_ACCOUNT_ID")
			return "https://api.cloudflare.com/client/v4/accounts/" + account + "/ai/run/@cf/cloudflare/{model}"
		},
		keys:  []string{"CLOUDFLARE_API_TOKEN"},
		model: fixedModel("clef-flash"),
	},
	"systemone": {
		url: func(e envReader) string {
			return e.getDefault("LEGION_DECIDE_URL", "http://127.0.0.1:8088/v1/systemone")
		},
		keys:  []string{"LEGION_DECIDE_KEY"},
		model: func(e envReader) string { return e.getDefault("LEGION_DECIDE_MODEL", "laya") },
	},
}

// resolveBackend is _resolve_backend: the backend name and model, or two empty
// strings when the model is off, unknown or has no key.
func resolveBackend(s Settings, e envReader) (string, string) {
	want := lowerOr("off", e.get("LEGION_DECIDE_BACKEND"), s.Backend)
	switch want {
	case "off", "none", "":
		return "", ""
	}
	if want == "auto" {
		switch {
		case e.get("LEGION_DECIDE_URL") != "":
			want = "systemone"
		case e.key([]string{"SCALEDOWN_API_KEY", "DECISIONS_API_KEY"}) != "":
			want = "scaledown"
		case e.key([]string{"SUBQ_API_KEY", "SUBQUADRATIC_API_KEY"}) != "":
			want = "subq"
		case e.key([]string{"TYPESAFE_API_KEY"}) != "":
			want = "typesafe"
		case e.key([]string{"OPENROUTER_API_KEY"}) != "":
			want = "openrouter"
		case e.key([]string{"CLOUDFLARE_API_TOKEN"}) != "" && e.get("CLOUDFLARE_ACCOUNT_ID") != "":
			want = "cloudflare"
		default:
			return "", ""
		}
	}
	spec, known := backendTable[want]
	if !known {
		return "", ""
	}
	if want != "systemone" && e.key(spec.keys) == "" {
		return "", ""
	}
	model := e.get("LEGION_DECIDE_MODEL")
	if model == "" {
		model = s.Model
	}
	if model == "" {
		model = spec.model(e)
	}
	return want, model
}
