// Package config exposes canonical runtime model policy.
package config

import (
	_ "embed"
	"encoding/json"
)

//go:embed model-tiers.json
var tiersJSON []byte

//go:embed browser-pin.json
var browserPinJSON []byte

// BrowserPinJSON is the pinned Chrome for Testing build that Legion's contained browser runs.
func BrowserPinJSON() []byte { return append([]byte(nil), browserPinJSON...) }

func TierModel(tier, host string) (string, bool) {
	var policy struct {
		Tiers map[string]struct {
			Hosts map[string]string `json:"hosts"`
		} `json:"tiers"`
	}
	if json.Unmarshal(tiersJSON, &policy) != nil {
		return "", false
	}
	model := policy.Tiers[tier].Hosts[host]
	return model, model != ""
}
