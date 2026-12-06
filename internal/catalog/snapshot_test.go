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
	for _, r := range runs {
		r.Repo = model.Repo{Module: "github.com/lynxbase/lynxdb", GitHub: "lynxbase/lynxdb"}
	}

	// A second repository has the versions and branch names of the first,
	// and its first release is at the commit of r2, as in a fork.
	s1 := release("s1", "0.2.0", 5, "b2", nil, ok, commits("b2", "x1"))
	s2 := release("s2", "0.3.0", 6, "s2", s1, ok, commits("s2"))
	m1 := other("m1", model.KindNightly, "main", 30, "e9", s2, ok, commits("e9"))
	for _, r := range []*model.Run{s1, s2, m1} {
		r.Repo = model.Repo{Module: "example.com/acme/two", Origin: "/src/two"}
		runs = append(runs, r)
	}
	m1.Repo.Module = "example.com/Acme/Two"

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
	lynx := s.Repository("lynxbase/lynxdb")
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
		{"s1", ""}, // an id resolves in its own repository only
	}
	for _, tt := range tests {
		got := ""
		if r := lynx.Resolve(tt.ref); r != nil {
			got = r.ID
		}
		if got != tt.want {
			t.Errorf("Resolve(%q) = %q, want %q", tt.ref, got, tt.want)
		}
	}
}

func TestLatestAcrossRepositoriesByDate(t *testing.T) {
	// b1 was run long after its release; a1 was released later.
	a1 := release("a1", "1.0.0", 9, "a1", nil, model.StatusOK, nil)
	a1.Repo = model.Repo{Module: "example.com/a"}
	b1 := release("b1", "2.0.0", 5, "b1", nil, model.StatusOK, nil)
	b1.Repo = model.Repo{Module: "example.com/b"}
	b1.StartedAt = day(30)
	s := newSnapshot("token", []*runData{{id: "a1", token: "t", run: a1}, {id: "b1", token: "t", run: b1}})
	if got := s.Resolve("latest"); got == nil || got.ID != "a1" {
		t.Errorf("Resolve(latest) = %v, want a1, the later release date", got)
	}
	if got := ids(s.Runs()); got != "a1 b1" {
		t.Errorf("Runs() = %s, want a1 b1", got)
	}
}

func TestResolveAcrossRepositories(t *testing.T) {
	s := testSnapshot()
	two := s.Repository("EXAMPLE.com/acme/TWO")
	if two == nil || two.Slug != "example.com/Acme/Two" {
		t.Fatalf("Repository(example.com/acme/two) = %v, want the slug of its newest run", two)
	}
	// Without a repository the newest run any repository resolves to wins.
	tests := []struct{ ref, any, two string }{
		{"0.2.0", "s1", "s1"},
		{"v0.3.0", "s2", "s2"},
		{"0.1.0", "r1", ""},
		{"latest", "s2", "s2"},
		{"b200000", "s1", "s1"},
		{"main", "m1", "m1"},
		{"dev", "n0", ""},
		{"r2", "r2", ""},
	}
	for _, tt := range tests {
		got, gotTwo := "", ""
		if r := s.Resolve(tt.ref); r != nil {
			got = r.ID
		}
		if r := two.Resolve(tt.ref); r != nil {
			gotTwo = r.ID
		}
		if got != tt.any || gotTwo != tt.two {
			t.Errorf("Resolve(%q) = %q, in two %q; want %q, %q", tt.ref, got, gotTwo, tt.any, tt.two)
		}
	}
	var repos []string
	for _, repo := range s.Repositories() {
		repos = append(repos, repo.Slug+": "+ids(repo.Runs()))
	}
	want := "example.com/Acme/Two: m1 s2 s1, lynxbase/lynxdb: q1 c1b c1 n2 n1 n0 r3 r2b r2 r1"
	if got := strings.Join(repos, ", "); got != want {
		t.Errorf("Repositories() = %s, want %s", got, want)
	}
}

func TestSlug(t *testing.T) {
	tests := []struct {
		repo model.Repo
		want string
	}{
		{model.Repo{Module: "github.com/lynxbase/lynxdb", GitHub: "lynxbase/lynxdb"}, "lynxbase/lynxdb"},
		{model.Repo{Origin: "https://github.com/lynxbase/lynxdb.git"}, "lynxbase/lynxdb"},
		{model.Repo{Origin: "https://github.com/lynxbase/lynxdb"}, "lynxbase/lynxdb"},
		{model.Repo{Origin: "git@github.com:lynxbase/lynxdb.git"}, "lynxbase/lynxdb"},
		{model.Repo{Origin: "git@github.com:lynxbase/lynxdb"}, "lynxbase/lynxdb"},
		{model.Repo{Origin: "ssh://git@github.com/lynxbase/lynxdb.git"}, "lynxbase/lynxdb"},
		{model.Repo{Origin: "ssh://git@github.com:22/lynxbase/lynxdb"}, "lynxbase/lynxdb"},
		{model.Repo{Module: "gitlab.com/group/project", Origin: "git@gitlab.com:group/project.git"}, "gitlab.com/group/project"},
		{model.Repo{Origin: "https://gitlab.com/group/sub/project.git"}, "sub/project"},
		{model.Repo{Origin: "/src/acme/filetrace/"}, "acme/filetrace"},
		{model.Repo{Origin: `C:\src\acme\pq`}, "acme/pq"},
		{model.Repo{Origin: "pq"}, "pq"},
	}
	for _, tt := range tests {
		if got := Slug(tt.repo); got != tt.want {
			t.Errorf("Slug(%+v) = %q, want %q", tt.repo, got, tt.want)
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
		// A ref is unique within its repository only.
		{"s1", "0.2.0", "0.2.0"},
		{"m1", "e900000", "main @ e900000"},
	}
	for _, tt := range tests {
		r := s.Resolve(tt.id)
		if r.Ref != tt.ref || r.Label != tt.label {
			t.Errorf("run %s: ref %q label %q, want %q %q", tt.id, r.Ref, r.Label, tt.ref, tt.label)
		}
	}
	if got := ids(s.Runs()); got != "m1 q1 c1b c1 n2 n1 n0 s2 s1 r3 r2b r2 r1" {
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
		{"s1", "", "s1"},
		{"s2", "s1", "s1 s2"},
		{"m1", "s2", "s1 s2 m1"},
	}
	for _, tt := range tests {
		r := s.Resolve(tt.id)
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
	if got := ids(s.History(s.Resolve("r7"))); got != "r2 r3 r4 r5 r6 r7" {
		t.Errorf("History(r7) = %s", got)
	}
	if got := ids(s.History(s.Resolve("c"))); got != "r3 r4 r5 r6 r7 c" {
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
		{"s1", "m1", "e9 s2"},
		// s2's parent is at the commit of r2, in another repository.
		{"r2", "s2", "nil"},
		{"r1", "m1", "nil"},
	}
	for _, tt := range tests {
		cs := s.Commits(s.Resolve(tt.base), s.Resolve(tt.head))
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
	for _, tt := range []struct{ run, commit, want string }{
		{"r1", "b1", "r2"},
		{"r1", "b2", "r2"},
		{"r1", "d1", ""},
		{"r1", "x1", ""},
		{"m1", "b2", "s1"},
		{"m1", "s2", "s2"},
		{"m1", "c3", ""},
	} {
		got := ""
		if r := s.Shipped(s.Resolve(tt.run), sha(tt.commit)); r != nil {
			got = r.ID
		}
		if got != tt.want {
			t.Errorf("Shipped(%s) in the repository of %s = %q, want %q", tt.commit, tt.run, got, tt.want)
		}
	}
}
