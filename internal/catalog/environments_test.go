package catalog

import (
	"errors"
	"strings"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
)

// twoEnvironments is a store with three revisions run in environment a,
// then in environment b, and nightlies in a in between.
func twoEnvironments(extra ...*model.Run) *Snapshot {
	ok := model.StatusOK
	var runs []*model.Run
	for i, m := range []string{"a", "b"} {
		start := 10 + 10*i
		r1 := release(m+"1", "1.0.0", 1, "a1", nil, ok, commits("a1"))
		r2 := release(m+"2", "1.1.0", 2, "b2", r1, ok, commits("b2"))
		r1.StartedAt, r2.StartedAt = day(start), day(start+1)
		c3 := other(m+"3", model.KindCommit, "main", start+2, "c3", r2, ok, commits("c3"))
		runs = append(runs, r1, r2, c3)
	}
	runs = append(runs,
		other("an1", model.KindNightly, "main", 13, "d1", runs[1], ok, commits("d1")),
		other("an2", model.KindNightly, "main", 14, "d2", runs[1], ok, commits("d2", "d1")),
		other("bn2", model.KindNightly, "main", 24, "d2", runs[4], ok, commits("d2", "d1")),
	)
	runs = append(runs, extra...)
	var data []*runData
	for _, r := range runs {
		r.Repo = model.Repo{Module: "example.com/toy", GitHub: "acme/toy"}
		r.Machine.Type = map[byte]string{'a': "32vcpu-128gb", 'b': "c8g.4xlarge"}[r.ID[0]]
		data = append(data, &runData{id: r.ID, token: "t", run: r})
	}
	return newSnapshot("token", data)
}

func TestComparedInOwnEnvironment(t *testing.T) {
	s := twoEnvironments()
	tests := []struct{ id, previous, history string }{
		{"a1", "", "a1"},
		{"a2", "a1", "a1 a2"},
		{"a3", "a2", "a1 a2 a3"},
		{"an2", "an1", "a1 a2 an2"},
		{"b1", "", "b1"},
		{"b2", "b1", "b1 b2"},
		{"b3", "b2", "b1 b2 b3"},
		// a's nightlies of d1 and d2 are in another environment.
		{"bn2", "b2", "b1 b2 bn2"},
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

func TestResolveInEnvironments(t *testing.T) {
	ok := model.StatusOK
	// 0.9.0 ran in a only; b's run of 0.8.0 failed and a's has results.
	a09 := release("a09", "0.9.0", 0, "e9", nil, ok, nil)
	a08 := release("a08", "0.8.0", -1, "e8", nil, ok, nil)
	b08 := release("b08", "0.8.0", -1, "e8", nil, model.StatusFailed, nil)
	b08.StartedAt = day(25)
	// Branches whose names hold "@" and "/".
	at := other("ax1", model.KindNightly, "fix@deadbeef", 15, "f1", nil, ok, nil)
	slash := other("bx1", model.KindNightly, "perf/in-subquery", 26, "f2", nil, ok, nil)
	s := twoEnvironments(a09, a08, b08, at, slash)
	repo := s.Repository("acme/toy")

	var hosts []string
	for _, h := range repo.Hosts() {
		hosts = append(hosts, h.ID)
	}
	if len(hosts) != 2 {
		t.Fatalf("Hosts = %v, want two", hosts)
	}
	a, b := hosts[0], hosts[1]
	if a != s.Resolve("a1").Host.ID || b != s.Resolve("b1").Host.ID {
		t.Fatalf("Hosts = %v, want a's environment first, the one that appeared first", hosts)
	}
	for id, n := range map[string]int{a: 8, b: 6} {
		if got := len(repo.RunsIn(id)); got != n {
			t.Errorf("RunsIn(%s) has %d runs, want %d", id, got, n)
		}
	}

	tests := []struct{ address, want string }{
		// A fixed ref names the run of the environment that measured it first.
		{"1.1.0", "a2"},
		{"v1.1.0", "a2"},
		{"c300000", "a3"},
		{"0.9.0", "a09"},
		{"0.8.0", "a08"},
		// A moving ref names the newest of each environment's.
		{"latest", "b2"},
		{"main", "bn2"},
		// A run id is exact.
		{"b2", "b2"},
		{"1.1.0@" + b, "b2"},
		{"1.1.0@" + strings.ToUpper(b[:6]), "b2"},
		{"latest@" + a, "a2"},
		{"main@" + a, "an2"},
		{"c300000@" + b, "b3"},
		{"0.8.0@" + b, "b08"},
		{"b2@" + a, ""},
		{"0.9.0@" + b, ""},
		{"fix@deadbeef", "ax1"},
		{"fix@deadbeef@" + a, "ax1"},
		{"perf/in-subquery@" + b[:8], "bx1"},
		{"perf/in-subquery@" + a, ""},
	}
	for _, tt := range tests {
		r, err := ResolveIn(s.Repositories(), tt.address)
		got := ""
		if r != nil {
			got = r.ID
		}
		if err != nil || got != tt.want {
			t.Errorf("ResolveIn(%q) = %q, %v; want %q", tt.address, got, err, tt.want)
		}
	}

	var envErr *EnvironmentError
	if _, err := ResolveIn(s.Repositories(), "1.1.0@abcdef"); !errors.As(err, &envErr) || len(envErr.IDs) != 0 {
		t.Errorf("an unknown environment: %v, want an EnvironmentError", err)
	}
	// Two environments whose IDs share the prefix.
	repo.hosts[1].ID = a[:6] + "ffffff"
	_, err := ResolveIn(s.Repositories(), "1.1.0@"+a[:6])
	if !errors.As(err, &envErr) || len(envErr.IDs) != 2 || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("an ambiguous environment: %v, want an EnvironmentError naming both", err)
	}
	repo.hosts[1].ID = b

	for id, want := range map[string][2]string{
		"a2":  {"1.1.0", "1.1.0@" + a},
		"b2":  {"b2", "1.1.0@" + b},
		"a3":  {"c300000", "c300000@" + a},
		"b3":  {"b3", "c300000@" + b},
		"b08": {"b08", "0.8.0@" + b},
	} {
		r := s.Resolve(id)
		if r.Ref != want[0] || r.Address != want[1] {
			t.Errorf("%s: Ref, Address = %q, %q; want %q, %q", id, r.Ref, r.Address, want[0], want[1])
		}
	}
}

func TestSplitAddress(t *testing.T) {
	for in, want := range map[string][2]string{
		"26.12.2.9@dc4942fac865":    {"26.12.2.9", "dc4942fac865"},
		"main@DC4942":               {"main", "dc4942"},
		"main@dc494":                {"main@dc494", ""},
		"main@dc4942fac8651":        {"main@dc4942fac8651", ""},
		"user@example":              {"user@example", ""},
		"perf/x@dc4942fac865":       {"perf/x", "dc4942fac865"},
		"0a693a0":                   {"0a693a0", ""},
		"fix@deadbeef@dc4942fac865": {"fix@deadbeef", "dc4942fac865"},
	} {
		if ref, env := SplitAddress(in); ref != want[0] || env != want[1] {
			t.Errorf("SplitAddress(%q) = %q, %q; want %q, %q", in, ref, env, want[0], want[1])
		}
	}
}
