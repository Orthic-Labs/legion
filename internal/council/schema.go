package council

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

func typeMatches(value any, name string) bool {
	switch name {
	case "object":
		_, ok := value.(*pyjson.Object)
		return ok
	case "array":
		return isList(value)
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number":
		return pyjson.IsNumber(value)
	case "integer":
		return pyjson.IsInt(value)
	case "null":
		return value == nil
	}
	return true
}

// patternCache holds compiled schema patterns. A nil entry is a pattern that
// Go's regular expressions cannot compile; it is ignored, as Python ignores a
// pattern that fails to compile.
var patternCache = map[string]*regexp.Regexp{}

// compilePattern turns a Python re pattern into a Go one. A final $ matches
// before a trailing newline in Python, so it becomes an optional newline at the
// end of the text.
func compilePattern(pattern string) *regexp.Regexp {
	if re, ok := patternCache[pattern]; ok {
		return re
	}
	source := pattern
	if strings.HasSuffix(source, "$") && !strings.HasSuffix(source, `\$`) {
		source = strings.TrimSuffix(source, "$") + `\n?\z`
	}
	re, err := regexp.Compile(source)
	if err != nil {
		re = nil
	}
	patternCache[pattern] = re
	return re
}

func schemaWalk(value any, schema any, path string, errs *errList) {
	sch, ok := schema.(*pyjson.Object)
	if !ok {
		return
	}
	if kind := sch.Value("type"); kind != nil {
		var names []string
		known := false
		switch k := kind.(type) {
		case string:
			names, known = []string{k}, true
		case []any:
			known = true
			for _, n := range k {
				if s, isStr := n.(string); isStr {
					names = append(names, s)
				}
			}
		}
		if known {
			matched := false
			for _, n := range names {
				if typeMatches(value, n) {
					matched = true
					break
				}
			}
			if !matched {
				errs.add("%s has the wrong type", path)
				return
			}
		}
	}
	if branches, isList := sch.Value("oneOf").([]any); isList {
		matches := 0
		for _, branch := range branches {
			trial := &errList{}
			schemaWalk(value, branch, path, trial)
			if len(trial.items) == 0 {
				matches++
			}
		}
		if matches != 1 {
			errs.add("%s must match exactly one of its allowed shapes", path)
		}
	}
	if sch.Has("const") && !pyjson.Equal(sch.Value("const"), value) {
		errs.add("%s must equal %s", path, pyjson.Dumps(sch.Value("const"), scalarOptions))
	}
	if options, isList := sch.Value("enum").([]any); isList {
		found := false
		for _, option := range options {
			if pyjson.Equal(option, value) {
				found = true
				break
			}
		}
		if !found {
			errs.add("%s is not an allowed value", path)
		}
	}
	if text, isStr := value.(string); isStr {
		if minLength, isInt := sch.Value("minLength").(int64); isInt && int64(utf8.RuneCountInString(text)) < minLength {
			errs.add("%s is shorter than %d", path, minLength)
		}
		if pattern, isPattern := sch.Value("pattern").(string); isPattern {
			if re := compilePattern(pattern); re != nil && !re.MatchString(text) {
				errs.add("%s does not match %s", path, pattern)
			}
		}
	}
	if number, isNum := pyjson.Float(value); isNum && pyjson.IsNumber(value) {
		if minimum := sch.Value("minimum"); pyjson.IsNumber(minimum) {
			if m, _ := pyjson.Float(minimum); number < m {
				errs.add("%s is below %s", path, pyjson.Str(minimum))
			}
		}
		if maximum := sch.Value("maximum"); pyjson.IsNumber(maximum) {
			if m, _ := pyjson.Float(maximum); number > m {
				errs.add("%s is above %s", path, pyjson.Str(maximum))
			}
		}
	}
	if obj, isObj := value.(*pyjson.Object); isObj {
		if required, isArr := sch.Value("required").([]any); isArr {
			for _, key := range required {
				if name, isStr := key.(string); isStr && !obj.Has(name) {
					errs.add("%s.%s is required", path, name)
				}
			}
		}
		props := asObject(sch.Value("properties"))
		for _, key := range obj.Keys() {
			if props.Has(key) {
				schemaWalk(obj.Value(key), props.Value(key), path+"."+key, errs)
			} else if sch.Value("additionalProperties") == false {
				errs.add("%s.%s is not an allowed property", path, key)
			}
		}
	}
	if list, isArr := value.([]any); isArr {
		if items := sch.Value("items"); asObject(items) != nil {
			for i, item := range list {
				schemaWalk(item, items, fmt.Sprintf("%s[%d]", path, i), errs)
			}
		}
	}
}

// ValidateAgainstSchema is validate_against_schema: the subset of JSON Schema
// the Council record schema uses (type, const, enum, minLength, pattern,
// minimum, maximum, required, properties, additionalProperties and items).
func ValidateAgainstSchema(value, schema any) []string {
	errs := &errList{}
	schemaWalk(value, schema, "$", errs)
	return errs.items
}
