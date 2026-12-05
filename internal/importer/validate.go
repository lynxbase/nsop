package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/store"
)

// InvalidBundleError lists what is wrong with a bundle, one problem per
// line, each naming the file and field it is about.
type InvalidBundleError struct {
	Problems []string
}

func (e *InvalidBundleError) Error() string {
	return "invalid bundle:\n  " + strings.Join(e.Problems, "\n  ")
}

// bundle is a validated bundle directory.
type bundle struct {
	root     *os.Root
	runJSON  []byte
	run      *model.Run
	manifest *model.Manifest // nil when the bundle has no benchmarks.json
}

func readBundle(root *os.Root) (*bundle, error) {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	b := &bundle{root: root}
	var err error
	b.runJSON, err = root.ReadFile(store.RunFile)
	if err != nil {
		return nil, &InvalidBundleError{[]string{fmt.Sprintf("%s: %v", store.RunFile, err)}}
	}
	b.run = new(model.Run)
	if err := json.Unmarshal(b.runJSON, b.run); err != nil {
		return nil, &InvalidBundleError{[]string{fmt.Sprintf("%s: %v", store.RunFile, err)}}
	}
	run := b.run
	if run.Schema != model.SchemaVersion {
		add("%s: schema: %d, want %d", store.RunFile, run.Schema, model.SchemaVersion)
	}
	if run.ID == "" {
		add("%s: id: missing", store.RunFile)
	} else if err := store.CheckID(run.ID); err != nil {
		add("%s: id: %v", store.RunFile, err)
	}
	if !slices.Contains([]model.RunKind{model.KindRelease, model.KindNightly, model.KindCommit}, run.Kind) {
		add("%s: kind: %q, want release, nightly or commit", store.RunFile, run.Kind)
	}
	if run.Commit == "" {
		add("%s: commit: missing", store.RunFile)
	}
	statuses := []model.RunStatus{model.StatusQueued, model.StatusRunning, model.StatusOK, model.StatusPartial, model.StatusFailed}
	if !slices.Contains(statuses, run.Status) {
		add("%s: status: %q, want queued, running, ok, partial or failed", store.RunFile, run.Status)
	}
	if run.StartedAt.IsZero() {
		add("%s: startedAt: missing", store.RunFile)
	}

	data, err := root.ReadFile(store.ManifestFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if run.Status == model.StatusOK || run.Status == model.StatusPartial {
			add("%s: missing, required for a run with status %s", store.ManifestFile, run.Status)
		}
	case err != nil:
		add("%s: %v", store.ManifestFile, err)
	default:
		b.manifest = new(model.Manifest)
		if err := json.Unmarshal(data, b.manifest); err != nil {
			add("%s: %v", store.ManifestFile, err)
			b.manifest = nil
			break
		}
		problems = append(problems, checkManifest(root, b.manifest)...)
	}

	if fi, err := root.Lstat(store.LogFile); err == nil && !fi.Mode().IsRegular() {
		add("%s: not a regular file", store.LogFile)
	}
	if len(problems) > 0 {
		return nil, &InvalidBundleError{problems}
	}
	return b, nil
}

func checkManifest(root *os.Root, m *model.Manifest) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, store.ManifestFile+": "+fmt.Sprintf(format, args...))
	}
	if m.Schema != model.SchemaVersion {
		add("schema: %d, want %d", m.Schema, model.SchemaVersion)
	}
	// checkPath requires a regular file below dir.
	checkPath := func(field, p, dir string) {
		if p != path.Clean(p) || !strings.HasPrefix(p, dir+"/") {
			add("%s: %q is not a clean path under %s/", field, p, dir)
			return
		}
		fi, err := root.Lstat(p)
		if err != nil {
			add("%s: %v", field, err)
		} else if !fi.Mode().IsRegular() {
			add("%s: %s is not a regular file", field, p)
		}
	}
	for i, e := range m.Benchmarks {
		at := fmt.Sprintf("benchmarks[%d]", i)
		if e.Package == "" {
			add("%s.package: missing", at)
		}
		if !strings.HasPrefix(e.Name, "Benchmark") {
			add("%s.name: %q does not start with Benchmark", at, e.Name)
		}
		switch e.Status {
		case model.EntryOK:
			if e.Output == "" {
				add("%s.output: missing, required for status ok", at)
			}
		case model.EntryFailed:
		default:
			add("%s.status: %q, want ok or failed", at, e.Status)
		}
		if e.Output != "" {
			checkPath(at+".output", e.Output, store.RawDir)
		}
		for _, k := range slices.Sorted(maps.Keys(e.Profiles)) {
			checkPath(fmt.Sprintf("%s.profiles.%s", at, k), e.Profiles[k], store.ProfilesDir)
		}
	}
	return problems
}
