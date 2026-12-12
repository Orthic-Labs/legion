package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

// compareEntryMetadata checks description, tier and phone_capable of a library entry
// against the source SKILL.md, as library_entry in skill-library/tools/manifest.py derives them.
// Other entry fields and nested metadata are neither read nor rewritten.
func compareEntryMetadata(entry json.RawMessage, source []byte) error {
	want, err := entrySourceMetadata(source)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(entry, &fields); err != nil || fields == nil {
		return errors.New("entry is not a JSON object")
	}
	var errs []error
	var desc, tier string
	var phone bool
	if err := entryField(fields, "description", &desc); err != nil {
		errs = append(errs, err)
	} else if desc != want.description {
		errs = append(errs, fmt.Errorf("description %q differs from source %q", desc, want.description))
	}
	if err := entryField(fields, "tier", &tier); err != nil {
		errs = append(errs, err)
	} else if tier != want.tier {
		errs = append(errs, fmt.Errorf("tier %q differs from source %q", tier, want.tier))
	}
	if err := entryField(fields, "phone_capable", &phone); err != nil {
		errs = append(errs, err)
	} else if phone != want.phone {
		errs = append(errs, fmt.Errorf("phone_capable %t differs from source %t", phone, want.phone))
	}
	return errors.Join(errs...)
}

type entryMetadata struct {
	description, tier string
	phone             bool
}

func entrySourceMetadata(source []byte) (entryMetadata, error) {
	var m entryMetadata
	tree, legion, err := entryListsTree(source)
	if err != nil {
		return m, err
	}
	desc, ok := tree["description"].(string)
	if !ok || desc == "" {
		return m, errors.New("source description is missing or empty")
	}
	tier, _ := legion["tier"].(string)
	limit := 140
	switch tier {
	case "always":
		limit = 200
	case "domain", "paths", "user-only", "alias":
	default:
		return m, errors.New("source metadata.legion.tier is invalid")
	}
	if utf8.RuneCountInString(desc) > limit {
		return m, fmt.Errorf("source description exceeds %d characters", limit)
	}
	phone, ok := legion["phone_capable"].(bool)
	if !ok {
		return m, errors.New("source metadata.legion.phone_capable is not a boolean")
	}
	return entryMetadata{desc, tier, phone}, nil
}

func entryField(fields map[string]json.RawMessage, key string, dst any) error {
	raw, ok := fields[key]
	if !ok {
		return fmt.Errorf("entry %s is missing", key)
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil {
		kind := "a string"
		if _, isBool := dst.(*bool); isBool {
			kind = "a boolean"
		}
		return fmt.Errorf("entry %s is not %s", key, kind)
	}
	return nil
}
