package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/runner"
)

// envFlags are the facts of an environment that nsop cannot read from the
// machine, shared by the commands that record one.
type envFlags runner.EnvOptions

func (e *envFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&e.MachineType, "machine-type", "", `machine type, "c7a.4xlarge"`)
	fs.StringVar(&e.Name, "env-name", "", "name of the environment, to tell apart machines whose other facts are equal")
	fs.StringVar(&e.Note, "runner-note", "", `note on the runner, "dedicated, turbo off"`)
	fs.StringVar(&e.Disk, "disk", "", `disk of the machine, "gp3 1.5 TB"`)
}

func cmdEnv(args []string) error {
	fs := flag.NewFlagSet("env", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage: nsop env [flags]

Print the environment of this machine and its ID, as nsop run and nsop suite
run record it. Measurements in environments with equal IDs are compared
with each other.

`)
		fs.PrintDefaults()
	}
	var env envFlags
	env.register(fs)
	asJSON := fs.Bool("json", false, "print the environment as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("env: unexpected arguments %q", fs.Args())
	}
	e := runner.ReadEnvironment(runner.EnvOptions(env))
	if *asJSON {
		b, err := json.MarshalIndent(struct {
			ID string `json:"id"`
			model.Environment
		}{e.ID(), e}, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	}
	fmt.Print(formatEnvironment(e))
	return nil
}

// formatEnvironment lists the facts of e under its ID.
func formatEnvironment(e model.Environment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "environment %s\n", e.ID())
	line := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "  %-13s %s\n", k, v)
		}
	}
	line("name", e.Name)
	line("machine type", e.MachineType)
	line("cpu", e.CPU)
	if e.Cores > 0 {
		line("cores", fmt.Sprint(e.Cores))
	}
	if e.MemoryBytes > 0 {
		line("memory", fmt.Sprintf("%d GiB", (e.MemoryBytes+1<<29)>>30))
	}
	os := e.OS + "/" + e.Arch
	for _, s := range []string{e.OSVersion, kernelText(e.Kernel)} {
		if s != "" {
			os += ", " + s
		}
	}
	line("os", os)
	line("disk", e.Disk)
	line("note", e.Note)
	return b.String()
}

func kernelText(k string) string {
	if k == "" {
		return ""
	}
	return "kernel " + k
}
