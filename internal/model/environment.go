package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// Environment is where a measurement ran. Micro benchmark runs and suite
// results record it the same way, so that two measurements ran in the same
// environment exactly when their IDs are equal.
//
// Name, MachineType, CPU, Cores, MemoryBytes, OS, Arch and Nodes identify
// the environment. The other fields describe it and do not enter the ID.
type Environment struct {
	// Name is given by the operator to tell apart environments whose
	// other facts are equal, such as two hosts of one model with different
	// tuning. Empty for most environments.
	Name string `json:"name,omitempty"`
	// MachineType is the cloud instance type or hardware model the operator
	// gives: "m6i.8xlarge".
	MachineType string `json:"machineType,omitempty"`
	CPU         string `json:"cpu,omitempty"`
	// Cores is the number of logical CPUs the process may use.
	Cores       int   `json:"cores,omitempty"`
	MemoryBytes int64 `json:"memoryBytes,omitempty"`
	// OS and Arch are Go's names: "linux", "amd64".
	OS   string `json:"os,omitempty"`
	Arch string `json:"arch,omitempty"`
	// Nodes is the number of machines of a cluster; 0 means one.
	Nodes int `json:"nodes,omitempty"`

	OSVersion string `json:"osVersion,omitempty"` // "Ubuntu 24.04"
	Kernel    string `json:"kernel,omitempty"`    // "6.8.0-1021-aws"
	Disk      string `json:"disk,omitempty"`      // "gp3 1.5 TB"
	Note      string `json:"note,omitempty"`      // "dedicated, turbo off"
}

const gib = 1 << 30

// ID is the identity of the environment: 12 hex digits of the SHA-256 of
// its identifying facts, normalized. Text is compared without regard to
// case and runs of white space, memory in whole GiB (rounded to the
// nearest, because the memory a kernel reports varies by a few MiB between
// boots and kernel versions), and Nodes 0 as 1. A fact that is not recorded
// is part of the identity as empty, so an environment that records the CPU
// and one that does not are different environments.
func (e Environment) ID() string {
	nodes := max(e.Nodes, 1)
	canonical := fmt.Sprintf("nsop environment 1\nname=%s\nmachine-type=%s\ncpu=%s\ncores=%d\nmemory-gib=%d\nos=%s\narch=%s\nnodes=%d\n",
		norm(e.Name), norm(e.MachineType), norm(e.CPU), e.Cores, (e.MemoryBytes+gib/2)/gib,
		norm(e.OS), norm(e.Arch), nodes)
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:6])
}

// Machine is the key under which the Systems screen compares systems: the
// machine type, with the number of nodes when there are several; else the
// name; else the ID. Results of other systems often record nothing but the
// machine type, so they are compared with the project's results by it.
func (e Environment) Machine() string {
	switch {
	case e.MachineType != "" && e.Nodes > 1:
		return fmt.Sprintf("%s-x%d", norm(e.MachineType), e.Nodes)
	case e.MachineType != "":
		return norm(e.MachineType)
	case e.Name != "":
		return norm(e.Name)
	}
	return e.ID()
}

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// Env is the environment of the run: Environment when run.json records
// it, else the one derived from machine and go, which every run records.
// The derived environment has no name, OS version, kernel or disk, and the
// same ID as a recorded one of the same machine without a name, so runs
// stored before run.json had Environment match suite results measured on
// the same machine.
func (r *Run) Env() Environment {
	if r.Environment != nil {
		return *r.Environment
	}
	return Environment{
		MachineType: r.Machine.Type,
		CPU:         r.Machine.CPU,
		Cores:       r.Machine.Cores,
		MemoryBytes: r.Machine.MemoryBytes,
		OS:          r.Go.GOOS,
		Arch:        r.Go.GOARCH,
		Note:        r.Runner.Note,
	}
}
