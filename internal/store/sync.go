package store

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
)

// SyncOptions controls Sync.
type SyncOptions struct {
	// Runs and Results limit the copy to these runs, the blobs their
	// sources.json names, and these suite results. With both empty Sync
	// copies every complete run, every blob and every complete result.
	Runs    []string
	Results []string
	DryRun  bool
	// Concurrency is the number of files copied at once.
	Concurrency int
	// Progress is called once for the blobs, with Name "blobs", and once
	// for each run and each result.
	Progress func(SyncResult)
}

// SyncResult counts what Sync did for the blobs, a run or in total.
type SyncResult struct {
	Name string
	// Files and Bytes are what was copied, or would be in a dry run.
	Files   int
	Bytes   int64
	Skipped int // files that to has already
	Err     error
}

func (r *SyncResult) add(o SyncResult) {
	r.Files += o.Files
	r.Bytes += o.Bytes
	r.Skipped += o.Skipped
}

// Sync copies to to the blobs, runs and suite results of from that to
// lacks. Blobs come first, then the files of each run, its run.json last,
// then the files of each result, its result.json last, so a reader of to
// never sees a run or a result in part. A result rewritten in place by
// nsop suite import --replace keeps its result.json, so the files of a
// result that to has complete are compared as syncResult says. Blobs and
// the files the runner writes are written once, so a file that to has with
// the same size is skipped; the derived files and run.json are compared by
// content and replaced when they differ. Runs of from that are not
// complete are skipped. Sync deletes no file that from lacks; when it has
// to replace files of a complete run of to, it removes that run's run.json
// first and writes it again last.
//
// A run that fails is reported and left without run.json when it had none;
// Sync goes on with the next one and returns an error at the end. Sync can
// be interrupted and run again.
func Sync(ctx context.Context, from, to *Store, opt SyncOptions) (SyncResult, error) {
	opt.Concurrency = max(opt.Concurrency, 1)
	total := SyncResult{Name: "total"}
	var failed []string
	report := func(r SyncResult) {
		total.add(r)
		if r.Err != nil {
			failed = append(failed, r.Name)
		}
		if opt.Progress != nil {
			opt.Progress(r)
		}
	}

	named := len(opt.Runs) > 0 || len(opt.Results) > 0
	ids, results := opt.Runs, opt.Results
	if !named {
		var err error
		if ids, err = from.RunIDs(); err != nil {
			return total, err
		}
		if results, err = from.ResultIDs(); err != nil {
			return total, err
		}
	}
	for _, id := range append(slices.Clone(ids), results...) {
		if err := CheckID(id); err != nil {
			return total, err
		}
	}
	if !named || len(opt.Runs) > 0 {
		report(syncBlobs(ctx, from, to, opt))
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			report(SyncResult{Name: id, Err: ctx.Err()})
			break
		}
		r, ok := syncRun(ctx, from, to, id, opt)
		if ok || named {
			report(r)
		}
	}
	for _, id := range results {
		if ctx.Err() != nil {
			report(SyncResult{Name: id, Err: ctx.Err()})
			break
		}
		r, ok := syncResult(ctx, from, to, id, opt)
		if ok || named {
			report(r)
		}
	}
	if len(failed) > 0 {
		return total, fmt.Errorf("sync failed for %s", strings.Join(failed, ", "))
	}
	return total, nil
}

func syncBlobs(ctx context.Context, from, to *Store, opt SyncOptions) SyncResult {
	res := SyncResult{Name: "blobs"}
	list := func(s *Store) (map[string]Info, error) {
		m := make(map[string]Info)
		err := s.b.List(ctx, "blobs/", false, func(e Entry) error {
			m[e.Key] = e.Info
			return nil
		})
		return m, err
	}
	have, err := list(from)
	if err != nil {
		res.Err = err
		return res
	}
	want := have
	if len(opt.Runs) > 0 {
		want = make(map[string]Info)
		for _, id := range opt.Runs {
			src, err := from.Sources(id)
			if err != nil {
				continue // the run's own sync reports a missing or broken run
			}
			for _, sum := range src.Files {
				if sumPattern.MatchString(sum) {
					if fi, ok := have[blobKey(sum)]; ok {
						want[blobKey(sum)] = fi
					}
				}
			}
		}
	}
	got, err := list(to)
	if err != nil {
		res.Err = err
		return res
	}
	var keys []string
	for key, fi := range want {
		if ti, ok := got[key]; ok && ti.Size == fi.Size {
			res.Skipped++
			continue
		}
		keys = append(keys, key)
		res.Files++
		res.Bytes += fi.Size
	}
	if !opt.DryRun {
		res.Err = copyObjects(ctx, from.b, to.b, keys, opt.Concurrency)
	}
	return res
}

// syncRun copies run id. It reports false when from has no complete run of
// that id.
func syncRun(ctx context.Context, from, to *Store, id string, opt SyncOptions) (SyncResult, bool) {
	res := SyncResult{Name: id}
	fail := func(err error) (SyncResult, bool) {
		res.Err = err
		return res, true
	}
	files, err := from.runFiles(ctx, id)
	if err != nil {
		return fail(err)
	}
	runInfo, ok := files[RunFile]
	if !ok {
		res.Err = fmt.Errorf("run %s is not complete in %s", id, from)
		return res, false
	}
	have, err := to.runFiles(ctx, id)
	if err != nil {
		return fail(err)
	}

	var keys []string
	replacing := false // a file the runner wrote differs from to's
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		if rel == RunFile {
			continue
		}
		fi := files[rel]
		ti, ok := have[rel]
		same := ok && ti.Size == fi.Size
		derived := slices.Contains(DerivedFiles, rel)
		if same && derived {
			if same, err = sameContent(ctx, from.b, to.b, runKey(id, rel), fi, ti); err != nil {
				return fail(err)
			}
		}
		if same {
			res.Skipped++
			continue
		}
		keys = append(keys, runKey(id, rel))
		res.Files++
		res.Bytes += fi.Size
		replacing = replacing || (ok && !derived)
	}
	ti, complete := have[RunFile]
	writeRun := !complete || replacing
	if complete && !writeRun {
		same, err := sameContent(ctx, from.b, to.b, runKey(id, RunFile), runInfo, ti)
		if err != nil {
			return fail(err)
		}
		writeRun = !same
	}
	if writeRun {
		res.Files++
		res.Bytes += runInfo.Size
	} else {
		res.Skipped++
	}
	if opt.DryRun || res.Files == 0 {
		return res, true
	}

	unlock := to.lockRun(id)
	defer unlock()
	if complete && replacing {
		if err := to.b.Delete(ctx, runKey(id, RunFile)); err != nil {
			return fail(err)
		}
	}
	if err := copyObjects(ctx, from.b, to.b, keys, opt.Concurrency); err != nil {
		return fail(err)
	}
	if writeRun {
		if err := copyObjects(ctx, from.b, to.b, []string{runKey(id, RunFile)}, 1); err != nil {
			return fail(err)
		}
	}
	if err := to.Changed("sync " + id); err != nil {
		return fail(err)
	}
	return res, true
}

// syncResult copies suite result id, its result.json last. It reports
// false when from has no complete result of that id. Of a result that to
// has complete, a file whose size differs, or suite.json whose content
// does, is copied with result.json removed first and written again last;
// with no such file the result is skipped.
func syncResult(ctx context.Context, from, to *Store, id string, opt SyncOptions) (SyncResult, bool) {
	res := SyncResult{Name: id}
	files, err := from.resultFiles(ctx, id)
	if err != nil {
		res.Err = err
		return res, true
	}
	if _, ok := files[ResultFile]; !ok {
		res.Err = fmt.Errorf("result %s is not complete in %s", id, from)
		return res, false
	}
	have, err := to.resultFiles(ctx, id)
	if err != nil {
		res.Err = err
		return res, true
	}
	_, complete := have[ResultFile]
	var keys []string
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		if rel == ResultFile {
			continue
		}
		fi := files[rel]
		ti, ok := have[rel]
		same := ok && ti.Size == fi.Size
		if same && rel == DefinitionFile {
			if same, err = sameContent(ctx, from.b, to.b, resultKey(id, rel), fi, ti); err != nil {
				res.Err = err
				return res, true
			}
		}
		if same {
			res.Skipped++
			continue
		}
		keys = append(keys, resultKey(id, rel))
		res.Files++
		res.Bytes += fi.Size
	}
	if complete && len(keys) == 0 {
		res.Skipped++
		return res, true
	}
	res.Files++
	res.Bytes += files[ResultFile].Size
	if opt.DryRun {
		return res, true
	}
	unlock := to.lockRun(SuitesDir + "/" + id)
	defer unlock()
	if complete {
		if err := to.b.Delete(ctx, resultKey(id, ResultFile)); err != nil {
			res.Err = err
			return res, true
		}
	}
	if err := copyObjects(ctx, from.b, to.b, keys, opt.Concurrency); err != nil {
		res.Err = err
		return res, true
	}
	if err := copyObjects(ctx, from.b, to.b, []string{resultKey(id, ResultFile)}, 1); err != nil {
		res.Err = err
		return res, true
	}
	if err := to.Changed("sync result " + id); err != nil {
		res.Err = err
	}
	return res, true
}

// copyObjects copies keys from a to b, n at a time.
func copyObjects(ctx context.Context, a, b Backend, keys []string, n int) error {
	sem := make(chan struct{}, n)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []error
	for _, key := range keys {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			if err := copyObject(ctx, a, b, key); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err // the copies in flight failed for the same reason
	}
	return errors.Join(errs...)
}

func copyObject(ctx context.Context, a, b Backend, key string) error {
	r, err := a.Get(ctx, key)
	if err != nil {
		return err
	}
	defer r.Close()
	return b.Put(ctx, key, r)
}

// sameContent compares object key of a and b by size and MD5, reading an
// object only when its backend does not know the MD5.
func sameContent(ctx context.Context, a, b Backend, key string, ai, bi Info) (bool, error) {
	if ai.Size != bi.Size {
		return false, nil
	}
	am, err := contentMD5(ctx, a, key, ai)
	if err != nil {
		return false, err
	}
	bm, err := contentMD5(ctx, b, key, bi)
	if err != nil {
		return false, err
	}
	return am == bm, nil
}

func contentMD5(ctx context.Context, b Backend, key string, info Info) (string, error) {
	if info.MD5 != "" {
		return info.MD5, nil
	}
	r, err := b.Get(ctx, key)
	if err != nil {
		return "", err
	}
	defer r.Close()
	h := md5.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", fmt.Errorf("read %s: %w", key, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
