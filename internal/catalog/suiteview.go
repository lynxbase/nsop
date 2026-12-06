package catalog

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/lynxbase/nsop/internal/suite"
)

// UnknownRevisionError is returned for a revision ref that names no own
// result at the scale and machine.
type UnknownRevisionError struct{ Ref string }

func (e *UnknownRevisionError) Error() string {
	return fmt.Sprintf("no result of revision %q at this scale and machine", e.Ref)
}

// ViewOptions are the filters of the Systems screen.
type ViewOptions struct {
	// Systems are system keys, Types system tags; empty keeps all. A
	// system passes Types when it has one of them.
	Systems, Types []string
	// Version is the revision ref of the own row, empty for the newest
	// with an ok or partial result; Second that of a second own row, empty
	// for none.
	Version, Second string
}

// View is a suite at one scale and machine with the filters of the Systems
// screen applied.
type View struct {
	Field *Field
	// Systems are the systems with a result at the scale and machine,
	// before the filters: the own system first, then by name.
	Systems []*SuiteSystem
	// Version and Second are the own results of the two rows; nil when
	// there is none.
	Version, Second *SuiteResult
	// Ranked are the ok and partial results after the filters, best
	// combined score first, the second row among them.
	Ranked []Ranked
	// Failed are the failed results after the filters.
	Failed []*SuiteResult
}

// Ranked is a result with its cells and scores in a view.
type Ranked struct {
	Result *SuiteResult
	Second bool
	suite.Scored
	// Place is by the combined score; 0 for the second row.
	Place int
}

// OwnResult returns the result that counts at f of the own revision ref; the
// newest with an ok or partial result for an empty ref, else the newest.
// It returns nil when f has no own result, and an *UnknownRevisionError
// when ref names none.
func (f *Field) OwnResult(ref string) (*SuiteResult, error) {
	if ref == "" {
		for _, r := range f.Own {
			if suite.Usable(r.Result) {
				return r, nil
			}
		}
		if len(f.Own) > 0 {
			return f.Own[0], nil
		}
		return nil, nil
	}
	for _, r := range f.Own {
		if r.MatchesRef(ref) {
			return r, nil
		}
	}
	return nil, &UnknownRevisionError{ref}
}

// View ranks the results of f with the filters of opt.
func (st *Suite) View(f *Field, opt ViewOptions) (*View, error) {
	v := &View{Field: f}
	var err error
	if v.Version, err = f.OwnResult(opt.Version); err != nil {
		return nil, err
	}
	if opt.Second != "" {
		if v.Second, err = f.OwnResult(opt.Second); err != nil {
			return nil, err
		}
		if v.Second == v.Version {
			v.Second = nil
		}
	}
	v.Systems = st.fieldSystems(f)

	shown := func(r *SuiteResult) bool {
		if r == nil || len(opt.Systems) > 0 && !slices.Contains(opt.Systems, r.System.Key) {
			return false
		}
		return len(opt.Types) == 0 || slices.ContainsFunc(st.Systems[r.System.Key].Tags, func(t string) bool { return slices.Contains(opt.Types, t) })
	}
	var compared []*SuiteResult
	for _, r := range append([]*SuiteResult{v.Version}, f.Others...) {
		switch {
		case !shown(r):
		case suite.Usable(r.Result):
			compared = append(compared, r)
		default:
			v.Failed = append(v.Failed, r)
		}
	}
	var extra []*SuiteResult
	if shown(v.Second) && suite.Usable(v.Second.Result) {
		extra = append(extra, v.Second)
	}
	if len(compared) == 0 {
		return v, nil
	}
	scored, extraScored := suite.Compare(resultsOf(compared), resultsOf(extra), st.QueryKeys())
	scores := make([]float64, len(scored))
	for i, sc := range scored {
		scores[i] = sc.Scores.Combined
	}
	for i, sc := range scored {
		v.Ranked = append(v.Ranked, Ranked{Result: compared[i], Scored: sc, Place: suite.Place(scores[i], scores)})
	}
	for i, sc := range extraScored {
		v.Ranked = append(v.Ranked, Ranked{Result: extra[i], Second: true, Scored: sc})
	}
	slices.SortStableFunc(v.Ranked, func(a, b Ranked) int { return cmp.Compare(a.Scores.Combined, b.Scores.Combined) })
	return v, nil
}

func resultsOf(rs []*SuiteResult) []*suite.Result {
	out := make([]*suite.Result, len(rs))
	for i, r := range rs {
		out[i] = r.Result
	}
	return out
}

// QueryView is one query of a suite at one scale and machine.
type QueryView struct {
	Field *Field
	Query suite.QueryDecl
	// Shown is the own result whose texts, stages and files show; nil when
	// the field has no own result.
	Shown *SuiteResult
	// Definition is the suite.json of Shown, else of the suite; nil when
	// neither has one. Texts are its texts of the query, the own system's
	// first.
	Definition *suite.Definition
	Texts      []suite.Text
	// Systems are those of View.Systems, then the systems with a result
	// elsewhere that only a text names.
	Systems []*SuiteSystem
	// Rows are the ok and partial results that hold the query, the own
	// result shown among them, fastest best hot attempt first.
	Rows []QueryRow
	// History holds the ok and partial own results, one per revision,
	// oldest first.
	History []QueryRow
	// Measures are the query measures that the history holds values of.
	Measures []suite.Measure
	// FastestHot and FastestCold are the rows of other systems with the
	// fastest best hot and cold attempt; nil when none has one.
	FastestHot, FastestCold *QueryRow
}

// QueryRow is a result's attempts at one query.
type QueryRow struct {
	Result *SuiteResult
	Query  *suite.QueryResult
	// Hot and Cold are the best attempts; nil when none succeeded.
	Hot, Cold *float64
	// Ratio is Hot against the fastest row's; nil without Hot.
	Ratio *float64
}

func queryRow(r *SuiteResult, key string) (QueryRow, bool) {
	for i := range r.Queries {
		q := &r.Queries[i]
		if q.Key != key {
			continue
		}
		row := QueryRow{Result: r, Query: q}
		if v, ok := suite.BestTime(q, true); ok {
			row.Hot = &v
		}
		if v, ok := suite.BestTime(q, false); ok {
			row.Cold = &v
		}
		return row, true
	}
	return QueryRow{}, false
}

// QueryView returns query key of the suite at f, with the texts and files
// of the own result of revision ref (see Field.OwnResult).
func (st *Suite) QueryView(f *Field, key, ref string) (*QueryView, error) {
	i := slices.IndexFunc(st.Queries, func(q suite.QueryDecl) bool { return q.Key == key })
	if i < 0 {
		return nil, nil
	}
	v := &QueryView{Field: f, Query: st.Queries[i]}
	var err error
	if v.Shown, err = f.OwnResult(ref); err != nil {
		return nil, err
	}
	def := st.Definition
	if v.Shown != nil && v.Shown.Definition != nil {
		def = v.Shown.Definition
	}
	v.Definition = def
	if def != nil {
		for _, t := range def.Texts {
			if t.Query == key {
				v.Texts = append(v.Texts, t)
			}
		}
		slices.SortStableFunc(v.Texts, func(a, b suite.Text) int {
			return cmp.Compare(btoi(a.System != def.System.Key), btoi(b.System != def.System.Key))
		})
	}
	v.Systems = st.fieldSystems(f)
	for _, t := range v.Texts {
		if sys := st.Systems[t.System]; sys != nil && !slices.Contains(v.Systems, sys) {
			v.Systems = append(v.Systems, sys)
		}
	}

	candidates := slices.Clone(f.Others)
	if v.Shown != nil {
		candidates = append([]*SuiteResult{v.Shown}, candidates...)
	}
	fastest := math.Inf(1)
	for _, r := range candidates {
		if !suite.Usable(r.Result) {
			continue
		}
		if row, ok := queryRow(r, key); ok {
			v.Rows = append(v.Rows, row)
			if row.Hot != nil {
				fastest = min(fastest, *row.Hot)
			}
		}
	}
	for i := range v.Rows {
		row := &v.Rows[i]
		if row.Hot != nil {
			ratio := suite.TimeRatio(*row.Hot, fastest)
			row.Ratio = &ratio
		}
	}
	slices.SortStableFunc(v.Rows, func(a, b QueryRow) int {
		switch {
		case a.Hot == nil || b.Hot == nil:
			return cmp.Compare(btoi(a.Hot == nil), btoi(b.Hot == nil))
		}
		return cmp.Compare(*a.Hot, *b.Hot)
	})
	// After the sort: FastestHot and FastestCold point into v.Rows.
	for i := range v.Rows {
		row := &v.Rows[i]
		if row.Result.Own() {
			continue
		}
		if row.Hot != nil && (v.FastestHot == nil || *row.Hot < *v.FastestHot.Hot) {
			v.FastestHot = row
		}
		if row.Cold != nil && (v.FastestCold == nil || *row.Cold < *v.FastestCold.Cold) {
			v.FastestCold = row
		}
	}

	measures := map[string]bool{}
	for _, r := range slices.Backward(f.Own) {
		if !suite.Usable(r.Result) {
			continue
		}
		row, _ := queryRow(r, key)
		if row.Result == nil {
			row = QueryRow{Result: r}
		}
		v.History = append(v.History, row)
		if row.Query == nil {
			continue
		}
		for _, m := range r.Measures {
			if _, ok := row.Query.Values[m.Key]; ok && m.Scope == "query" && !measures[m.Key] {
				measures[m.Key] = true
				v.Measures = append(v.Measures, m)
			}
		}
	}
	return v, nil
}

// fieldSystems returns the systems with a result in f: the own system
// first, then by name.
func (st *Suite) fieldSystems(f *Field) []*SuiteSystem {
	var out []*SuiteSystem
	if len(f.Own) > 0 {
		out = append(out, st.Systems[f.Own[0].System.Key])
	}
	for _, r := range f.Others {
		out = append(out, st.Systems[r.System.Key])
	}
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// OneLine returns text on one line, cut to at most n characters with an
// ellipsis.
func OneLine(text string, n int) string {
	s := strings.Join(strings.Fields(text), " ")
	if r := []rune(s); len(r) > n {
		return strings.TrimRight(string(r[:n-1]), " ") + "…"
	}
	return s
}
