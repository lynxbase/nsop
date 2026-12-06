package suite

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// FieldError is one problem with a file: the path of the field and what is
// wrong with it. Paths name JSON fields and YAML keys as written, with list
// indexes: "queries[2].hot[1]", "suites[0].scales[1].rows".
type FieldError struct {
	Path string
	Msg  string
}

func (e *FieldError) Error() string {
	if e.Path == "" {
		return e.Msg
	}
	return e.Path + ": " + e.Msg
}

// problems collects the FieldErrors of one validation.
type problems []error

func (p *problems) add(path, format string, args ...any) {
	*p = append(*p, &FieldError{Path: path, Msg: fmt.Sprintf(format, args...)})
}

// err returns the problems as one error, one per line, or nil.
func (p problems) err() error { return errors.Join(p...) }

func index(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

func field(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// decodeStrict decodes JSON data into v and reports fields that v's type
// does not have, and values of the wrong type, with their paths.
func decodeStrict(data []byte, v any) error {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return &FieldError{Msg: "not valid JSON: " + err.Error()}
	}
	var p problems
	unknownFields(raw, reflect.TypeOf(v).Elem(), "", &p)
	if err := p.err(); err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return &FieldError{Path: indexPath(te.Field), Msg: fmt.Sprintf("is a JSON %s, want %s", te.Value, jsonKind(te.Type))}
		}
		return err
	}
	return nil
}

// indexPath writes the list indexes of a path of encoding/json,
// "queries.0.cold", as the other paths have them: "queries[0].cold".
func indexPath(p string) string {
	var b strings.Builder
	for i, seg := range strings.Split(p, ".") {
		if _, err := strconv.Atoi(seg); err == nil && i > 0 {
			b.WriteString("[" + seg + "]")
			continue
		}
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(seg)
	}
	return b.String()
}

// unknownFields walks a decoded JSON value along type t and records every
// object key that t has no field for.
func unknownFields(v any, t reflect.Type, path string, p *problems) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch x := v.(type) {
	case map[string]any:
		switch t.Kind() {
		case reflect.Map:
			for _, k := range sortedKeys(x) {
				unknownFields(x[k], t.Elem(), field(path, k), p)
			}
		case reflect.Struct:
			fields := jsonFields(t)
			for _, k := range sortedKeys(x) {
				ft, ok := fields[k]
				if !ok {
					p.add(field(path, k), "unknown field")
					continue
				}
				unknownFields(x[k], ft, field(path, k), p)
			}
		}
	case []any:
		if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
			for i, e := range x {
				unknownFields(e, t.Elem(), index(path, i), p)
			}
		}
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// jsonFields maps the JSON names of the exported fields of struct t to
// their types.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	m := make(map[string]reflect.Type)
	for f := range t.Fields() {
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		m[name] = f.Type
	}
	return m
}

func jsonKind(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Int, reflect.Int64, reflect.Int32, reflect.Uint, reflect.Uint64:
		return "a whole number"
	case reflect.Float64, reflect.Float32:
		return "a number"
	case reflect.Slice, reflect.Array:
		return "a list"
	default:
		return "an object"
	}
}
