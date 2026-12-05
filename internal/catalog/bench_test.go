package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/model"
)

// commit makes the hash of commit n.
func commit(n int) string {
	sum := sha256.Sum256([]byte(strconv.Itoa(n)))
	return hex.EncodeToString(sum[:20])
}

// syntheticRuns returns the runs of repos repositories with 50 runs each,
// ten releases and 40 nightlies on main, every repository with the same
// versions and branch.
func syntheticRuns(repos int) []*runData {
	var data []*runData
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for repo := range repos {
		var parent *model.Run
		for i := range 50 {
			n := repo*50 + i
			started := start.Add(time.Duration(n) * time.Minute)
			r := &model.Run{
				ID:         started.Format("20060102T150405Z") + fmt.Sprintf("-%07x", n),
				Kind:       model.KindNightly,
				Repo:       model.Repo{Module: fmt.Sprintf("example.com/org/repo%d", repo)},
				Commit:     commit(n),
				Branch:     "main",
				CommitDate: started,
				StartedAt:  started,
				Status:     model.StatusOK,
				Commits:    []model.Commit{{SHA: commit(n), Subject: "perf: faster"}},
			}
			if i%5 == 0 {
				r.Kind, r.Version, r.Tag, r.ReleaseDate = model.KindRelease, fmt.Sprintf("1.%d.0", i/5), fmt.Sprintf("v1.%d.0", i/5), &started
			}
			if parent != nil {
				r.Parent = &model.ReleaseRef{Tag: parent.Tag, Version: parent.Version, Commit: parent.Commit}
			}
			if r.Kind == model.KindRelease {
				parent = r
			}
			data = append(data, &runData{id: r.ID, token: "t", run: r})
		}
	}
	return data
}

// BenchmarkSnapshot builds a snapshot and relates every run to its previous
// run, as GET /runs does, with 20 repositories of 50 runs.
func BenchmarkSnapshot(b *testing.B) {
	data := syntheticRuns(20)
	b.Run("build", func(b *testing.B) {
		for b.Loop() {
			newSnapshot("token", data)
		}
	})
	s := newSnapshot("token", data)
	b.Run("previous", func(b *testing.B) {
		for b.Loop() {
			for _, r := range s.Runs() {
				s.Previous(r)
			}
		}
	})
}

// BenchmarkResolve resolves refs in a store of one repository and of 20,
// with and without the repository named.
func BenchmarkResolve(b *testing.B) {
	for _, repos := range []int{1, 20} {
		s := newSnapshot("token", syntheticRuns(repos))
		repo := s.Repository("example.com/org/repo0")
		for _, ref := range []string{"1.4.0", commit(42)[:9], "main", "latest"} {
			b.Run(fmt.Sprintf("repos=%d/ref=%s/any", repos, ref), func(b *testing.B) {
				for b.Loop() {
					s.Resolve(ref)
				}
			})
			b.Run(fmt.Sprintf("repos=%d/ref=%s/repo", repos, ref), func(b *testing.B) {
				for b.Loop() {
					repo.Resolve(ref)
				}
			})
		}
	}
}
