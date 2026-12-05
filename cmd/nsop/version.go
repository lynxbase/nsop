package main

import (
	"errors"
	"flag"
	"fmt"

	"github.com/lynxbase/nsop/internal/buildinfo"
)

func cmdVersion(args []string) error {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage:
  nsop version [--short]

Print the version, commit and build date of this binary.

`)
		fs.PrintDefaults()
	}
	short := fs.Bool("short", false, "print the version alone")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return errors.New("version: takes no arguments")
	}
	if *short {
		fmt.Println(buildinfo.Version)
		return nil
	}
	fmt.Println(buildinfo.String())
	return nil
}
