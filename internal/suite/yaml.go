package suite

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
)

// maxYAMLNodes bounds the values a document may expand to through aliases,
// so that a few lines of anchors cannot make nsop build a huge tree.
const maxYAMLNodes = 10_000

// decodeYAML decodes the single YAML document in data into the struct v
// points to. It walks the parsed nodes itself instead of letting the YAML
// package decode, so that every problem carries the field path:
//   - a field of a string type takes the literal text of any scalar, so
//     1.10, 25.11, 1000m, on and no arrive as written, never as numbers or
//     booleans;
//   - a field of an integer type takes an integer, else it is an error;
//   - unknown and repeated keys, a list where a value belongs and the other
//     way round are errors.
func decodeYAML(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return &FieldError{Msg: "the file is empty"}
		}
		return yamlSyntaxError(data, err)
	}
	var next yaml.Node
	switch err := dec.Decode(&next); {
	case err == nil:
		return &FieldError{Path: fmt.Sprintf("line %d", next.Line), Msg: "a second document starts here; the file holds one"}
	case !errors.Is(err, io.EOF):
		return yamlSyntaxError(data, err)
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return &FieldError{Msg: fmt.Sprintf("the document is %s, want a mapping of keys to values", nodeKind(root))}
	}
	d := &yamlDecoder{}
	d.value(root, reflect.ValueOf(v).Elem(), "")
	return d.p.err()
}

var yamlLine = regexp.MustCompile(`^yaml: line (\d+): (.*)$`)

// yamlSyntaxError turns an error of the YAML parser into a FieldError for
// its line, and names a tab in the indentation, which the parser reports
// as a character that cannot start a token.
func yamlSyntaxError(data []byte, err error) error {
	m := yamlLine.FindStringSubmatch(err.Error())
	if m == nil {
		return &FieldError{Msg: strings.TrimPrefix(err.Error(), "yaml: ")}
	}
	n, _ := strconv.Atoi(m[1])
	lines := strings.Split(string(data), "\n")
	// The parser reports the line before the tab or the tab's own line.
	for i := max(0, n-1); i < min(len(lines), n+1); i++ {
		l := lines[i]
		if strings.Contains(l[:len(l)-len(strings.TrimLeft(l, " \t"))], "\t") {
			return &FieldError{Path: fmt.Sprintf("line %d", i+1), Msg: "a tab in the indentation; YAML indents with spaces"}
		}
	}
	return &FieldError{Path: "line " + m[1], Msg: m[2]}
}

type yamlDecoder struct {
	p     problems
	nodes int
}

var durationType = reflect.TypeFor[duration]()

func (d *yamlDecoder) value(n *yaml.Node, v reflect.Value, path string) {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if d.nodes++; d.nodes == maxYAMLNodes+1 {
		d.p.add(path, "the aliases of the document expand to more than %d values", maxYAMLNodes)
	}
	if d.nodes > maxYAMLNodes {
		return
	}
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return // key: with no value, or ~; left at its zero value
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		v = v.Elem()
	}
	if v.Type() == durationType {
		if n.Kind != yaml.ScalarNode {
			d.p.add(path, "is %s, want a duration such as 12h", nodeKind(n))
			return
		}
		t, err := time.ParseDuration(n.Value)
		if err != nil {
			d.p.add(path, "%q is not a duration such as 12h or 90m", n.Value)
			return
		}
		v.Set(reflect.ValueOf(duration{t}))
		return
	}
	switch v.Kind() {
	case reflect.String:
		if n.Kind != yaml.ScalarNode {
			d.p.add(path, "is %s, want text", nodeKind(n))
			return
		}
		v.SetString(n.Value)
	case reflect.Int, reflect.Int64:
		var x int64
		if n.Kind != yaml.ScalarNode || n.Decode(&x) != nil {
			d.p.add(path, "is %s, want a whole number", describe(n))
			return
		}
		v.SetInt(x)
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode {
			d.p.add(path, "is %s, want a list", describe(n))
			return
		}
		s := reflect.MakeSlice(v.Type(), len(n.Content), len(n.Content))
		for i, e := range n.Content {
			d.value(e, s.Index(i), index(path, i))
		}
		v.Set(s)
	case reflect.Struct:
		if n.Kind != yaml.MappingNode {
			d.p.add(path, "is %s, want a mapping of keys to values", describe(n))
			return
		}
		fields := yamlFields(v.Type())
		seen := make(map[string]int)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, val := n.Content[i], n.Content[i+1]
			kp := field(path, k.Value)
			if k.Kind != yaml.ScalarNode {
				d.p.add(path, "line %d: a key is %s, want a name", k.Line, nodeKind(k))
				continue
			}
			if line, dup := seen[k.Value]; dup {
				d.p.add(kp, "is written twice, on lines %d and %d", line, k.Line)
				continue
			}
			seen[k.Value] = k.Line
			f, ok := fields[k.Value]
			if !ok {
				d.p.add(kp, "unknown key")
				continue
			}
			d.value(val, v.FieldByIndex(f), kp)
		}
	default:
		panic("decodeYAML: no rule for " + v.Type().String())
	}
}

// yamlFields maps the names of the fields of struct t in YAML to their
// indexes: the yaml tag, else the name of the json tag.
func yamlFields(t reflect.Type) map[string][]int {
	m := make(map[string][]int)
	for f := range t.Fields() {
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if name == "" {
			name, _, _ = strings.Cut(f.Tag.Get("json"), ",")
		}
		if name == "" || name == "-" {
			continue
		}
		m[name] = f.Index
	}
	return m
}

func nodeKind(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "a mapping"
	case yaml.SequenceNode:
		return "a list"
	default:
		return "a value"
	}
}

// describe names a node for an error: a scalar by its text, which the
// author can find in the file.
func describe(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		return strconv.Quote(n.Value)
	}
	return nodeKind(n)
}
