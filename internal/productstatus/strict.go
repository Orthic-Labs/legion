package productstatus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"unicode/utf8"
)

func readStrict(path string, dest any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return decodeStrict(path, data, dest)
}

func decodeStrict(path string, data []byte, dest any) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("%s: invalid UTF-8", path)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := checkDocument(d, reflect.TypeOf(dest).Elem()); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%s: trailing content", path)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func checkDocument(d *json.Decoder, typ reflect.Type) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	if typ != nil && typ.Kind() == reflect.Pointer {
		if token == nil {
			return nil
		}
		typ = typ.Elem()
	}
	if typ == reflect.TypeOf(json.RawMessage{}) {
		typ = nil
	}
	if token == nil && typ != nil && typ.Kind() != reflect.Interface {
		return fmt.Errorf("unexpected null for %s", typ)
	}
	switch token {
	case json.Delim('{'):
		var fields map[string]reflect.Type
		required := map[string]bool{}
		if typ != nil && typ.Kind() == reflect.Struct {
			fields = map[string]reflect.Type{}
			for i := 0; i < typ.NumField(); i++ {
				f := typ.Field(i)
				key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				if key == "" {
					key = f.Name
				}
				fields[key] = f.Type
				if f.Type.Kind() != reflect.Pointer && !strings.Contains(f.Tag.Get("json"), ",omitempty") {
					required[key] = true
				}
			}
		}
		seen := map[string]bool{}
		for d.More() {
			t, err := d.Token()
			if err != nil {
				return err
			}
			key, ok := t.(string)
			if !ok || seen[key] {
				return fmt.Errorf("invalid or duplicate field %q", key)
			}
			seen[key] = true
			delete(required, key)
			if fields != nil && fields[key] == nil {
				return fmt.Errorf("unknown field %q", key)
			}
			if err := checkDocument(d, fields[key]); err != nil {
				return err
			}
		}
		for name := range required {
			return fmt.Errorf("missing field %q", name)
		}
		_, err = d.Token()
	case json.Delim('['):
		var element reflect.Type
		if typ != nil && typ.Kind() == reflect.Slice {
			element = typ.Elem()
		}
		for d.More() {
			if err := checkDocument(d, element); err != nil {
				return err
			}
		}
		_, err = d.Token()
	}
	return err
}
