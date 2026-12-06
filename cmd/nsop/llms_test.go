package main

import (
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/lynxbase/nsop"
)

var commands = map[string]func([]string) error{
	"run": cmdRun, "import": cmdImport, "serve": cmdServe, "sync": cmdSync, "env": cmdEnv, "version": cmdVersion,
	"suite run": cmdSuiteRun, "suite import": cmdSuiteImport, "suite list": cmdSuiteList, "suite check": cmdSuiteCheck,
}

var (
	// helpFlag is a flag line of -h output: "  -benchtime string".
	helpFlag = regexp.MustCompile(`(?m)^  -([a-z-]+)`)
	// llmsCommand is a command line in llms.txt: at the start of a line or
	// of a code span, up to the end of either.
	llmsCommand = regexp.MustCompile("(?m)(?:^|`)nsop ([a-z]+(?: [a-z]+)?)([^`\n]*)")
	// llmsSection is the section of one command in llms.txt.
	llmsSection = regexp.MustCompile(`(?m)^### nsop ([a-z]+(?: [a-z]+)?)\n((?:[^#\n].*\n|\n)*)`)
	llmsFlag    = regexp.MustCompile(`--([a-z][a-z-]*)`)
)

// TestLLMsCLI checks that every command llms.txt names exists, that each
// has a section there, and that the flags the file gives a command are in
// its -h output.
func TestLLMsCLI(t *testing.T) {
	flags := map[string]map[string]bool{}
	for name, cmd := range commands {
		flags[name] = map[string]bool{}
		for _, m := range helpFlag.FindAllStringSubmatch(helpOutput(t, cmd), -1) {
			flags[name][m[1]] = true
		}
		if len(flags[name]) == 0 {
			t.Fatalf("nsop %s -h lists no flags", name)
		}
	}

	check := func(cmd, text string) {
		known, ok := flags[cmd]
		if !ok {
			t.Errorf("llms.txt names nsop %s, which is not a command", cmd)
			return
		}
		for _, m := range llmsFlag.FindAllStringSubmatch(text, -1) {
			if !known[m[1]] {
				t.Errorf("llms.txt gives nsop %s the flag --%s, which it does not have", cmd, m[1])
			}
		}
	}
	for _, m := range llmsCommand.FindAllStringSubmatch(nsop.LLMs, -1) {
		check(splitCommand(m[1], m[2]))
	}
	sections := map[string]bool{}
	for _, m := range llmsSection.FindAllStringSubmatch(nsop.LLMs, -1) {
		sections[m[1]] = true
		check(m[1], m[2])
	}
	for name := range commands {
		if !sections[name] {
			t.Errorf("llms.txt has no section ### nsop %s", name)
		}
	}
}

// splitCommand takes the second word of "nsop suite list" as part of the
// command, and that of "nsop sync ./data" as an argument.
func splitCommand(name, rest string) (string, string) {
	if first, second, ok := strings.Cut(name, " "); ok {
		if _, ok := commands[name]; !ok {
			return first, " " + second + rest
		}
	}
	return name, rest
}

// helpOutput returns what cmd prints for -h, which the flag package writes
// to standard error.
func helpOutput(t *testing.T, cmd func([]string) error) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	err = cmd([]string{"-h"})
	os.Stderr = stderr
	w.Close()
	out := <-done
	if err != nil {
		t.Fatalf("-h: %v", err)
	}
	return out
}
