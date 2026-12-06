package catalog

import (
	"strings"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
)

// twoMachines is a store with three revisions run on machine a, then on
// machine b, and nightlies on a in between.
func twoMachines(extra ...*model.Run) *Snapshot {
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

func TestComparedOnOwnMachine(t *testing.T) {
	s := twoMachines()
	tests := []struct{ id, previous, history string }{
		{"a1", "", "a1"},
		{"a2", "a1", "a1 a2"},
		{"a3", "a2", "a1 a2 a3"},
		{"an2", "an1", "a1 a2 an2"},
		{"b1", "", "b1"},
		{"b2", "b1", "b1 b2"},
		{"b3", "b2", "b1 b2 b3"},
		// a's nightlies of d1 and d2 are on another machine.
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

func TestResolveOnMachines(t *testing.T) {
	ok := model.StatusOK
	// 0.9.0 ran on a only; b's run of 0.8.0 failed and a's has results.
	a09 := release("a09", "0.9.0", 0, "z9", nil, ok, nil)
	a08 := release("a08", "0.8.0", -1, "z8", nil, ok, nil)
	b08 := release("b08", "0.8.0", -1, "z8", nil, model.StatusFailed, nil)
	b08.StartedAt = day(25)
	s := twoMachines(a09, a08, b08)
	repo := s.Repository("acme/toy")

	if got := repo.DefaultMachine().Key; got != "c8g.4xlarge" {
		t.Errorf("DefaultMachine = %q, want c8g.4xlarge, the machine of the newest run with results", got)
	}
	var machines []string
	for _, m := range repo.Machines() {
		machines = append(machines, m.Key)
		if n := len(repo.RunsOn(m.Key)); n != map[string]int{"32vcpu-128gb": 7, "c8g.4xlarge": 5}[m.Key] {
			t.Errorf("RunsOn(%s) has %d runs", m.Key, n)
		}
	}
	if got := strings.Join(machines, " "); got != "32vcpu-128gb c8g.4xlarge" {
		t.Errorf("Machines = %q", got)
	}

	tests := []struct{ ref, machine, want string }{
		{"1.1.0", "", "b2"},
		{"v1.1.0", "", "b2"},
		{"latest", "", "b2"},
		{"main", "", "bn2"},
		{"c300000", "", "b3"},
		{"a2", "", "a2"},
		{"0.9.0", "", "a09"},
		{"0.8.0", "", "a08"},
		{"1.1.0", "32vcpu-128gb", "a2"},
		{"latest", "32vcpu-128gb", "a2"},
		{"main", "32vcpu-128gb", "an2"},
		{"c300000", "32vcpu-128gb", "a3"},
		{"b2", "32vcpu-128gb", ""},
		{"1.1.0", "m6i.8xlarge", ""},
	}
	for _, tt := range tests {
		r := repo.Resolve(tt.ref)
		if tt.machine != "" {
			r = repo.ResolveOn(tt.ref, tt.machine)
		}
		got := ""
		if r != nil {
			got = r.ID
		}
		if got != tt.want {
			t.Errorf("Resolve(%q) on %q = %q, want %q", tt.ref, tt.machine, got, tt.want)
		}
	}

	for id, ref := range map[string]string{"b2": "1.1.0", "a2": "a2", "b3": "c300000", "a3": "a3", "a09": "0.9.0"} {
		if got := s.Resolve(id).Ref; got != ref {
			t.Errorf("%s.Ref = %q, want %q", id, got, ref)
		}
	}

	for id, want := range map[string]string{"b2": "a2 b2", "a3": "a3 b3", "an2": "an2 bn2", "a09": "a09"} {
		if got := ids(s.OnMachines(s.Resolve(id))); got != want {
			t.Errorf("OnMachines(%s) = %q, want %q", id, got, want)
		}
	}
}
