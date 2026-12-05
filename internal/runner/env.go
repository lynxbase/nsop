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
