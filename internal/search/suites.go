package search

import (
	"regexp"
	"strings"
)

// ScopeSystems returns the hits of suite queries only (SearchQueries).
const ScopeSystems Scope = "systems"

// SuiteQuery is a query of a suite as search sees it.
type SuiteQuery struct {
	ID int // the caller's own key, returned in hits
	// Suite and SuiteTitle are the suite's key and title.
	Suite, SuiteTitle string
	// Title is what hits display: the suite's title and the query's
	// label, "JSONBench Q2".
	Title string
	// Fields are the other strings a word may match: the query's title,
	// its texts in every system's language and the names of the systems
	// with results.
	Fields []string
}

// SearchQueries returns the suite queries that match q, in the order given,
// and how many match. A query matches when every word of q is part of its
// title or of one of its fields, without regard to case, and every re:
// expression matches one of them, with regard to case as for benchmarks,
// and when its suite's key or title
// equals a suite: filter, if q has one. A query with an error, with a pkg:,
// func: or is: filter, or with neither words, re: nor suite: matches
// nothing; repo: and in: are left to the caller.
func SearchQueries(qs []SuiteQuery, q Query, limit int) (hits []Hit, count int) {
	hits = []Hit{}
	if q.Error != "" || len(q.pkgs) > 0 || len(q.funcs) > 0 || len(q.is) > 0 {
		return hits, 0
	}
	var res []*regexp.Regexp
	var suites []string
	for _, t := range q.Terms {
		res = append(res, regexp.MustCompile("(?i)"+regexp.QuoteMeta(t)))
	}
	for _, f := range q.Filters {
		switch f.Key {
		case "re":
			// Parse has compiled it already.
			res = append(res, regexp.MustCompile(f.Value))
		case "suite":
			suites = append(suites, strings.ToLower(f.Value))
		}
	}
	if len(res) == 0 && len(suites) == 0 {
		return hits, 0
	}
	m := &matcher{}
	for _, sq := range qs {
		if !suiteMatches(sq, suites) || !allMatch(sq, res) {
			continue
		}
		count++
		if len(hits) >= max(limit, 0) {
			continue
		}
		m.spans = m.spans[:0]
		for _, re := range res {
			for _, loc := range re.FindAllStringIndex(sq.Title, -1) {
				if loc[0] < loc[1] {
					m.spans = append(m.spans, span{loc[0], loc[1]})
				}
			}
		}
		hits = append(hits, Hit{ID: sq.ID, Matches: m.ranges(sq.Title)})
	}
	return hits, count
}

func suiteMatches(sq SuiteQuery, suites []string) bool {
	if len(suites) == 0 {
		return true
	}
	for _, s := range suites {
		if s == strings.ToLower(sq.Suite) || s == strings.ToLower(sq.SuiteTitle) {
			return true
		}
	}
	return false
}

func allMatch(sq SuiteQuery, res []*regexp.Regexp) bool {
	for _, re := range res {
		found := re.MatchString(sq.Title)
		for _, f := range sq.Fields {
			if found {
				break
			}
			found = re.MatchString(f)
		}
		if !found {
			return false
		}
	}
	return true
}
