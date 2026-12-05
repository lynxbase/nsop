package search

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		query   string
		terms   []string
		filters []Filter
		err     string // a substring of Query.Error
	}{
		{query: "", terms: []string{}, filters: []Filter{}},
		{query: "  phrase   slop ", terms: []string{"phrase", "slop"}, filters: []Filter{}},
		{
			query:   "repo:lynxdb pkg:tokenfilter span func:appendMatches is:slower in:26.12.1.106 suite:jsonbench re:^Hash",
			terms:   []string{"span"},
			filters: []Filter{{"repo", "lynxdb"}, {"pkg", "tokenfilter"}, {"func", "appendMatches"}, {"is", "slower"}, {"in", "26.12.1.106"}, {"suite", "jsonbench"}, {"re", "^Hash"}},
		},
		{
			query:   "foo:bar Pkg:x pkg: re:",
			terms:   []string{"foo:bar", "Pkg:x", "pkg:", "re:"},
			filters: []Filter{},
		},
		{
			query:   "BenchmarkX/key:value bytes=8 (*phrase).span",
			terms:   []string{"BenchmarkX/key:value", "bytes=8", "(*phrase).span"},
			filters: []Filter{},
		},
		{
			query:   `re:"Phrase/(slop|prefix) x" hash`,
			terms:   []string{"hash"},
			filters: []Filter{{"re", "Phrase/(slop|prefix) x"}},
		},
		{
			query:   `phrase re:"open quote`,
			terms:   []string{"phrase"},
			filters: []Filter{{"re", "open quote"}},
		},
		{
			query:   "pkg:a:b",
			terms:   []string{},
			filters: []Filter{{"pkg", "a:b"}},
		},
		{
			query:   "re:(unclosed phrase",
			terms:   []string{"phrase"},
			filters: []Filter{{"re", "(unclosed"}},
			err:     "missing closing )",
		},
		{
			query:   "is:changed is:slower re:[",
			terms:   []string{},
			filters: []Filter{{"is", "changed"}, {"is", "slower"}, {"re", "["}},
			err:     "is:changed",
		},
	}
	for _, tt := range tests {
		q := Parse(tt.query)
		if !reflect.DeepEqual(q.Terms, tt.terms) {
			t.Errorf("Parse(%q).Terms = %q, want %q", tt.query, q.Terms, tt.terms)
		}
		if !reflect.DeepEqual(q.Filters, tt.filters) {
			t.Errorf("Parse(%q).Filters = %q, want %q", tt.query, q.Filters, tt.filters)
		}
		if tt.err == "" && q.Error != "" || !strings.Contains(q.Error, tt.err) {
			t.Errorf("Parse(%q).Error = %q, want it to hold %q", tt.query, q.Error, tt.err)
		}
	}
}
