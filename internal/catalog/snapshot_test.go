package catalog

import (
	"strings"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/model"
)

var day0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func day(n int) time.Time { return day0.AddDate(0, 0, n) }

// sha makes a 40-character hash from a short name.
func sha(name string) string { return name + strings.Repeat("0", 40-len(name)) }

func commits(names ...string) []model.Commit {
	var out []model.Commit
	for _, n := range names {
		out = append(out, model.Commit{SHA: sha(n), Subject: "fix: " + n})
	}
	return out
}

func release(id, version string, date int, commit string, parent *model.Run, status model.RunStatus, cs []model.Commit) *model.Run {
	rd := day(date)
	r := &model.Run{
		ID: id, Kind: model.KindRelease, Version: version, Tag: "v" + version, Commit: sha(commit),
		ReleaseDate: &rd, StartedAt: day(10 + date), Status: status, Commits: cs,
	}
	if parent != nil {
		r.Parent = &model.ReleaseRef{Tag: parent.Tag, Version: parent.Version, Commit: parent.Commit}
	}
	return r
}

func other(id string, kind model.RunKind, branch string, started int, commit string, parent *model.Run, status model.RunStatus, cs []model.Commit) *model.Run {
	r := &model.Run{
		ID: id, Kind: kind, Branch: branch, Commit: sha(commit),
		StartedAt: day(started), Status: status, Commits: cs,
	}
	if parent != nil {
		r.Parent = &model.ReleaseRef{Tag: parent.Tag, Version: parent.Version, Commit: parent.Commit}
	}
	return r
}

func testSnapshot() *Snapshot {
	ok, failed := model.StatusOK, model.StatusFailed
	r1 := release("r1", "0.1.0", 1, "a1", nil, ok, commits("a1"))
	r1.Branch = "stable"
	r2 := release("r2", "0.2.0", 2, "b2", r1, ok, commits("b2", "b1"))
	r2b := release("r2b", "0.2.0", 3, "b2", r1, failed, commits("b2", "b1"))
	r3 := release("r3", "0.3.0", 4, "c3", r2, model.StatusPartial, commits("c3", "c2"))
	runs := []*model.Run{
		r1, r2, r2b, r3,
		other("n1", model.KindNightly, "main", 20, "d1", r3, ok, commits("d1")),
		other("n2", model.KindNightly, "main", 21, "d2", r3, ok, commits("d2", "d1")),
		other("n0", model.KindNightly, "dev", 19, "f1", r3, ok, commits("f1")),
		other("c1", model.KindCommit, "", 22, "e1", r3, ok, commits("e1", "d2", "d1")),
		other("c1b", model.KindCommit, "", 23, "e1", r3, failed, commits("e1", "d2", "d1")),
		other("q1", model.KindCommit, "feat/x", 24, "aaaaaaa1", nil, model.StatusQueued, nil),
	}
	var data []*runData
	for _, r := range runs {
		data = append(data, &runData{id: r.ID, token: "t", run: r})
	}
	return newSnapshot("token", data)
}

func ids(runs []*Run) string {
	var s []string
	for _, r := range runs {
		s = append(s, r.ID)
	}
	return strings.Join(s, " ")
}

func TestResolve(t *testing.T) {
	s := testSnapshot()
	tests := []struct{ ref, want string }{
		{"r2b", "r2b"},
		{"0.2.0", "r2"}, // r2b is newer but failed
		{"v0.2.0", "r2"},
		{"latest", "r3"},
		{sha("e1"), "c1"},
		{"e100000", "c1"},
		{"E100000", "c1"},
		{"e10000", ""}, // too short for a hash
		{"aaaaaaa", "q1"},
		{"0.9.0", ""},
		// Branches: the newest commit with results, a release only when
		// the branch has no other run; a run without a branch is on main.
		{"main", "c1"},
		{"dev", "n0"},
		{"stable", "r1"},
		{"feat/x", ""},
	}
	for _, tt := range tests {
		got := ""
		if r := s.Resolve(tt.ref); r != nil {
			got = r.ID
		}
		if got != tt.want {
			t.Errorf("Resolve(%q) = %q, want %q", tt.ref, got, tt.want)
		}
	}
}

func TestRefAndLabel(t *testing.T) {
	s := testSnapshot()
	tests := []struct{ id, ref, label string }{
		{"r2", "0.2.0", "0.2.0"},
		{"r2b", "r2b", "0.2.0"},
		{"c1", "e100000", "main @ e100000"},
		{"c1b", "c1b", "main @ e100000"},
		{"q1", "aaaaaaa", "feat/x @ aaaaaaa"},
	}
	for _, tt := range tests {
		r := s.byID[tt.id]
		if r.Ref != tt.ref || r.Label != tt.label {
			t.Errorf("run %s: ref %q label %q, want %q %q", tt.id, r.Ref, r.Label, tt.ref, tt.label)
		}
	}
	if got := ids(s.Runs()); got != "q1 c1b c1 n2 n1 n0 r3 r2b r2 r1" {
		t.Errorf("Runs() = %s", got)
	}
}

func TestPreviousAndHistory(t *testing.T) {
	s := testSnapshot()
	tests := []struct{ id, previous, history string }{
		{"r1", "", "r1"},
		{"r2", "r1", "r1 r2"},
		{"r2b", "r1", "r1 r2b"},
		{"r3", "r2", "r1 r2 r3"},
		{"n1", "r3", "r1 r2 r3 n1"},
		{"n2", "n1", "r1 r2 r3 n2"},
		{"n0", "r3", "r1 r2 r3 n0"},
		{"c1", "r3", "r1 r2 r3 c1"},
		{"q1", "", "r1 r2 r3 q1"},
	}
	for _, tt := range tests {
		r := s.byID[tt.id]
		got := ""
		if p := s.Previous(r); p != nil {
			got = p.ID
		}
		if got != tt.previous {
			t.Errorf("Previous(%s) = %q, want %q", tt.id, got, tt.previous)
		}
		if got := ids(s.History(r)); got != tt.history {
			t.Errorf("History(%s) = %q, want %q", tt.id, got, tt.history)
		}
	}
}

func TestHistoryLength(t *testing.T) {
	var data []*runData
	var prev *model.Run
	for i := range 8 {
		v := "0." + string(rune('0'+i)) + ".0"
		r := release("r"+string(rune('0'+i)), v, i, "a"+string(rune('0'+i)), prev, model.StatusOK, nil)
		data = append(data, &runData{id: r.ID, token: "t", run: r})
		prev = r
	}
	c := other("c", model.KindCommit, "", 30, "c", prev, model.StatusOK, nil)
	data = append(data, &runData{id: "c", token: "t", run: c})
	s := newSnapshot("token", data)
	if got := ids(s.History(s.byID["r7"])); got != "r2 r3 r4 r5 r6 r7" {
		t.Errorf("History(r7) = %s", got)
	}
	if got := ids(s.History(s.byID["c"])); got != "r3 r4 r5 r6 r7 c" {
		t.Errorf("History(c) = %s", got)
	}
}

func TestCommits(t *testing.T) {
	s := testSnapshot()
	tests := []struct {
		base, head string
		want       string // "nil" for an unknown range
	}{
		{"r1", "r3", "c3 c2 b2 b1"},
		{"r2", "r3", "c3 c2"},
		{"r3", "n2", "d2 d1"},
		{"n1", "n2", "d2"},
		{"n1", "c1", "e1 d2"},
		{"r1", "c1", "e1 d2 d1 c3 c2 b2 b1"},
		{"c1", "c1b", ""},
		{"r3", "r1", "nil"},
		{"n0", "n2", "nil"},
	}
	for _, tt := range tests {
		cs := s.Commits(s.byID[tt.base], s.byID[tt.head])
		got := "nil"
		if cs != nil {
			var names []string
			for _, c := range cs {
				names = append(names, strings.TrimRight(c.SHA, "0"))
			}
			got = strings.Join(names, " ")
		}
		if got != tt.want {
			t.Errorf("Commits(%s, %s) = %q, want %q", tt.base, tt.head, got, tt.want)
		}
	}
	if r := s.Shipped(sha("b1")); r == nil || r.ID != "r2" {
		t.Errorf("Shipped(b1) = %v, want r2", r)
	}
	if r := s.Shipped(sha("d1")); r != nil {
		t.Errorf("Shipped(d1) = %s, want none", r.ID)
	}
}
