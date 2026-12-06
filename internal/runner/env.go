package runner

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/lynxbase/nsop/internal/model"
)

// environment is what the runner records about the machine and toolchain.
type environment struct {
	goVersion, goos, goarch string
	goroot, modCache        string
	module                  string // Go module path of the checkout
	gomaxprocs              int
	cpu                     string
	cores                   int
	memoryBytes             int64
}

// readEnvironment reads the toolchain the go command selects in the
// checkout dir, the module path and the machine.
func readEnvironment(dir string) (environment, error) {
	out, err := command(dir, "go", "env", "GOVERSION", "GOOS", "GOARCH", "GOROOT", "GOMODCACHE")
	if err != nil {
		return environment{}, err
	}
	v := strings.Split(out, "\n")
	if len(v) != 5 {
		return environment{}, fmt.Errorf("go env: unexpected output %q", out)
	}
	module, err := command(dir, "go", "list", "-m")
	if err != nil {
		return environment{}, err
	}
	module, _, _ = strings.Cut(module, "\n")
	env := environment{
		goVersion: v[0], goos: v[1], goarch: v[2], goroot: v[3], modCache: v[4],
		module:      module,
		gomaxprocs:  runtime.NumCPU(),
		cpu:         cpuModel(),
		cores:       runtime.NumCPU(),
		memoryBytes: memoryBytes(),
	}
	if s := os.Getenv("GOMAXPROCS"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return environment{}, fmt.Errorf("GOMAXPROCS=%q is not a positive number", s)
		}
		env.gomaxprocs = n
	}
	return env, nil
}

// EnvOptions are the facts of an environment that nsop cannot read from
// the machine.
type EnvOptions struct {
	Name, MachineType, Disk, Note string
}

// ReadEnvironment returns the environment of this machine: the facts of
// opts and what the machine says about its CPU, memory, operating system
// and kernel. OS and Arch are those nsop was built for.
func ReadEnvironment(opts EnvOptions) model.Environment {
	return model.Environment{
		Name:        opts.Name,
		MachineType: opts.MachineType,
		CPU:         cpuModel(),
		Cores:       runtime.NumCPU(),
		MemoryBytes: memoryBytes(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		OSVersion:   osVersion(),
		Kernel:      kernel(),
		Disk:        opts.Disk,
		Note:        opts.Note,
	}
}

// Describe names the identifying facts of e on one line:
// "m6i.8xlarge, Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz, 32 cores,
// 125 GiB, linux/amd64".
func Describe(e model.Environment) string {
	var parts []string
	for _, s := range []string{e.Name, e.MachineType, e.CPU} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if e.Cores > 0 {
		parts = append(parts, fmt.Sprintf("%d cores", e.Cores))
	}
	if e.MemoryBytes > 0 {
		parts = append(parts, fmt.Sprintf("%d GiB", (e.MemoryBytes+1<<29)>>30))
	}
	if e.OS != "" || e.Arch != "" {
		parts = append(parts, e.OS+"/"+e.Arch)
	}
	if e.Nodes > 1 {
		parts = append(parts, fmt.Sprintf("%d nodes", e.Nodes))
	}
	return strings.Join(parts, ", ")
}

// osVersion names the operating system release: "Ubuntu 24.04.1 LTS",
// "macOS 26.1".
func osVersion() string {
	switch runtime.GOOS {
	case "darwin":
		name, _ := command("", "sw_vers", "-productName")
		version, _ := command("", "sw_vers", "-productVersion")
		return strings.TrimSpace(name + " " + version)
	case "linux":
		data, err := os.ReadFile("/etc/os-release")
		if err != nil {
			return ""
		}
		for line := range strings.Lines(string(data)) {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "PRETTY_NAME="); ok {
				if u, err := strconv.Unquote(v); err == nil {
					return u
				}
				return strings.Trim(v, `'"`)
			}
		}
	}
	return ""
}

func kernel() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	out, _ := command("", "uname", "-r")
	return out
}

func cpuModel() string {
	switch runtime.GOOS {
	case "darwin":
		out, _ := command("", "sysctl", "-n", "machdep.cpu.brand_string")
		return out
	case "linux":
		return procField("/proc/cpuinfo", "model name")
	}
	return ""
}

func memoryBytes() int64 {
	switch runtime.GOOS {
	case "darwin":
		out, _ := command("", "sysctl", "-n", "hw.memsize")
		n, _ := strconv.ParseInt(out, 10, 64)
		return n
	case "linux":
		kb, _, _ := strings.Cut(procField("/proc/meminfo", "MemTotal"), " ")
		n, _ := strconv.ParseInt(kb, 10, 64)
		return n * 1024
	}
	return 0
}

// procField returns the value of the first "key: value" line of a /proc file.
func procField(file, key string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// command runs name in dir and returns its trimmed standard output.
func command(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	detach(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}
