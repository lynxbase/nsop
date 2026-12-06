// Command nsop runs Go benchmarks, imports their output into a results store
// and serves the benchmark site over it.
package main

import (
	"fmt"
	"os"
)

const usage = `Usage: nsop <command> [flags]

Commands:
  run      run the benchmarks of a Go repository at a commit and write a bundle
  import   import a bundle into the results store
  serve    serve the site and its API from the results store
  sync     copy runs from one results store to another
  suite    run, import, list and check suites, which compare a project with other systems
  env      print the environment of this machine and its ID
  version  print the version, commit and build date

Run "nsop <command> -h" for the flags of a command.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "run":
		err = cmdRun(args)
	case "import":
		err = cmdImport(args)
	case "serve":
		err = cmdServe(args)
	case "sync":
		err = cmdSync(args)
	case "suite":
		err = cmdSuite(args)
	case "env":
		err = cmdEnv(args)
	case "version", "-version", "--version":
		err = cmdVersion(args)
	case "-h", "-help", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "nsop: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "nsop:", err)
		os.Exit(1)
	}
}
