package model

import "testing"

func TestEnvironmentID(t *testing.T) {
	e := Environment{MachineType: "m6i.8xlarge", CPU: "Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz",
		Cores: 32, MemoryBytes: 133_984_256_000, OS: "linux", Arch: "amd64"}
	same := e
	same.CPU = "  intel(r) xeon(r)  platinum 8375c cpu @ 2.90ghz"
	same.MemoryBytes += 50 << 20 // another kernel reserves 50 MiB less
	same.OSVersion, same.Kernel, same.Note = "Ubuntu 24.04", "6.8.0-1021-aws", "dedicated"
	same.Nodes = 1
	// The ID appears in URLs and in the logs of stored results, so its
	// canonical form must not change.
	if id := e.ID(); id != "7004ce3f6e02" {
		t.Errorf("ID() = %s, want 7004ce3f6e02", id)
	}
	if e.ID() != same.ID() {
		t.Errorf("IDs differ for the same facts: %s, %s", e.ID(), same.ID())
	}
	for name, change := range map[string]func(*Environment){
		"name":    func(e *Environment) { e.Name = "lab-a" },
		"cores":   func(e *Environment) { e.Cores = 16 },
		"memory":  func(e *Environment) { e.MemoryBytes /= 2 },
		"arch":    func(e *Environment) { e.Arch = "arm64" },
		"no cpu":  func(e *Environment) { e.CPU = "" },
		"cluster": func(e *Environment) { e.Nodes = 3 },
	} {
		other := e
		change(&other)
		if other.ID() == e.ID() {
			t.Errorf("%s: the ID did not change", name)
		}
	}
	if m := e.Machine(); m != "m6i.8xlarge" {
		t.Errorf("Machine() = %q", m)
	}
	if m := (Environment{MachineType: "c6a.4xlarge", Nodes: 3}).Machine(); m != "c6a.4xlarge-x3" {
		t.Errorf("Machine() of a cluster = %q", m)
	}
	if bare := (Environment{CPU: "Apple M4 Pro"}); bare.Machine() != bare.ID() {
		t.Errorf("Machine() without type or name = %q, want the ID", bare.Machine())
	}
}

// A run stored before run.json had an environment matches a new run on the
// same machine, which records its environment with more facts.
func TestEnvOfOldRuns(t *testing.T) {
	old := &Run{
		Machine: Machine{Type: "m6i.8xlarge", CPU: "Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz", Cores: 32, MemoryBytes: 133_984_256_000},
		Go:      GoEnv{GOOS: "linux", GOARCH: "amd64"},
	}
	recorded := old.Env()
	recorded.OSVersion, recorded.Kernel, recorded.Disk = "Ubuntu 24.04.1 LTS", "6.8.0-1021-aws", "gp3 1.5 TB"
	recorded.MemoryBytes -= 30 << 20
	current := *old
	current.Environment = &recorded
	if a, b := old.Env().ID(), current.Env().ID(); a != b || a != "7004ce3f6e02" {
		t.Errorf("old run %s, current run %s, want both 7004ce3f6e02", a, b)
	}
	recorded.Name = "bench-a"
	if current.Env().ID() == old.Env().ID() {
		t.Error("a named environment has the ID of the unnamed one")
	}
}
