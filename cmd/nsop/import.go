package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	iofs "io/fs"
	"os"

	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/store"
)

func cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `Usage:
  nsop import [--data store] <bundle dir>...
  nsop import [--data store] --reindex [run id...]

Import run bundles into the results store, or rebuild results.json and
functions.json of stored runs (all runs when no id is given).

`)
		fs.PrintDefaults()
	}
	data := fs.String("data", "./data", "results `store`: a directory or s3://bucket/prefix")
	reindex := fs.Bool("reindex", false, "rebuild the derived files of stored runs")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	st, err := store.Open(context.Background(), *data)
	if err != nil {
		return err
	}
	im := &importer.Importer{Store: st, Functions: profile.IndexFunctions}

	if !*reindex {
		if fs.NArg() == 0 {
			fs.Usage()
			return errors.New("import: no bundle given")
		}
		for _, dir := range fs.Args() {
			imp, err := im.Import(dir)
			if err != nil {
				return err
			}
			printImported(imp)
		}
		return nil
	}

	ids := fs.Args()
	all := len(ids) == 0
	if all {
		if ids, err = st.RunIDs(); err != nil {
			return err
		}
	}
	for _, id := range ids {
		imp, err := im.Reindex(id)
		if all && errors.Is(err, iofs.ErrNotExist) {
			continue // a run being written
		}
		if err != nil {
			return err
		}
		printImported(imp)
	}
	return nil
}

func printImported(imp *importer.Imported) {
	fmt.Fprintf(os.Stdout, "%s\t%d benchmarks\t%s\n", imp.Run.ID, imp.Benchmarks, imp.Run.Status)
}
