package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func compareGoWorkspaces(scope audit.Scope, raw []byte) (audit.GoWorkspaceReport, error) {
	dirs, err := decodeWorkspaceUses(raw)
	if err != nil {
		return audit.GoWorkspaceReport{}, err
	}
	observed := make([]audit.GoWorkspaceUse, 0, len(dirs))
	for _, d := range dirs {
		use, err := audit.ResolveGoWorkspaceUses(d.workspace, d.uses)
		if err != nil {
			return audit.GoWorkspaceReport{}, err
		}
		observed = append(observed, use)
	}
	return audit.ReconcileGoWorkspaces(scope.Go.Workspaces, observed, scope.Go.Modules)
}

type workspaceDirs struct {
	workspace string
	uses      []string
}

func decodeWorkspaceUses(raw []byte) ([]workspaceDirs, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("workspace input is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := expectDelim(dec, '['); err != nil {
		return nil, fmt.Errorf("audit: workspace uses: %w", err)
	}
	out := make([]workspaceDirs, 0)
	for i := 0; dec.More(); i++ {
		entry, err := decodeWorkspaceEntry(dec)
		if err != nil {
			return nil, fmt.Errorf("audit: workspace uses entry %d: %w", i, err)
		}
		out = append(out, entry)
	}
	if err := expectDelim(dec, ']'); err != nil {
		return nil, fmt.Errorf("audit: workspace uses: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("audit: workspace uses: trailing data")
	}
	return out, nil
}

func decodeWorkspaceEntry(dec *json.Decoder) (workspaceDirs, error) {
	if err := expectDelim(dec, '{'); err != nil {
		return workspaceDirs{}, err
	}
	var workspace *string
	var uses *[]string
	seen := make(map[string]struct{}, 2)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return workspaceDirs{}, err
		}
		key, _ := tok.(string)
		if _, dup := seen[key]; dup {
			return workspaceDirs{}, fmt.Errorf("duplicate key %q", key)
		}
		seen[key] = struct{}{}
		switch key {
		case "workspace":
			err = dec.Decode(&workspace)
		case "uses":
			err = dec.Decode(&uses)
		default:
			return workspaceDirs{}, fmt.Errorf("unknown key %q", key)
		}
		if err != nil {
			return workspaceDirs{}, fmt.Errorf("key %q: %w", key, err)
		}
	}
	if err := expectDelim(dec, '}'); err != nil {
		return workspaceDirs{}, err
	}
	if workspace == nil || uses == nil {
		return workspaceDirs{}, errors.New("missing workspace or uses")
	}
	return workspaceDirs{workspace: *workspace, uses: *uses}, nil
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		return fmt.Errorf("want %q, got %v", rune(want), tok)
	}
	return nil
}
