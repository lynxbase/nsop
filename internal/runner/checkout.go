package runner

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"github.com/lynxbase/nsop/internal/release"
)

// Source is the repository at the commit a run measures, checked out.
type Source struct {
	// Dir is the checkout.
	Dir string
	// Origin is where it was cloned from, without credentials: the origin
	// remote of a local repository that has one, else the path or URL
	// given. GitHub is owner/name, given or parsed from the origin.
	Origin, GitHub string
	Info           *release.Info
}

// CheckOut clones repo, a local path or a URL, into dir, or fetches into
// an existing clone there, and checks out the commit ref resolves to with
// a clean tree. repo itself is never modified. github is owner/name; empty
// means parsed from the origin. releaseTag nil means
// release.DefaultTagPattern. nsop run and nsop suite run share it.
func CheckOut(ctx context.Context, log *Logger, repo, ref, dir, github string, releaseTag *regexp.Regexp) (*Source, error) {
	if releaseTag == nil {
		releaseTag = regexp.MustCompile(release.DefaultTagPattern)
	}
	if _, err := os.Stat(repo); err == nil {
		abs, err := filepath.Abs(repo)
		if err != nil {
			return nil, err
		}
		repo = abs
	}
	origin := repo
	if filepath.IsAbs(repo) {
		if remote, err := command(repo, "git", "remote", "get-url", "origin"); err == nil && remote != "" {
			origin = remote
		}
	}
	src := &Source{Dir: dir, Origin: withoutCredentials(origin), GitHub: github}
	if src.GitHub == "" {
		src.GitHub = release.GitHubRepo(origin)
	}

	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		log.Printf("git", "fetch %s into %s", repo, dir)
		if _, err := command(dir, "git", "remote", "set-url", "origin", repo); err != nil {
			return nil, err
		}
		if _, err := command(dir, "git", "fetch", "--quiet", "--tags", "--force", "origin"); err != nil {
			return nil, err
		}
	} else {
		log.Printf("git", "clone %s into %s", repo, dir)
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return nil, err
		}
		if _, err := command("", "git", "clone", "--quiet", "--no-checkout", repo, dir); err != nil {
			return nil, err
		}
	}
	info, err := release.Resolve(ctx, dir, ref, releaseTag)
	if err != nil {
		return nil, err
	}
	if _, err := command(dir, "git", "checkout", "--quiet", "--force", "--detach", info.Commit); err != nil {
		return nil, err
	}
	// Benchmarks and harnesses may leave files in the tree.
	if _, err := command(dir, "git", "clean", "-ffdxq"); err != nil {
		return nil, err
	}
	tag, parent := "none", "none"
	if info.Tag != "" {
		tag = info.Tag
	}
	if info.Parent != nil {
		parent = fmt.Sprintf("%s, %d commits since", info.Parent.Tag, len(info.Commits))
	}
	log.Printf("git", "%s is %s; release tag %s; parent release %s", ref, info.Commit, tag, parent)
	src.Info = info
	return src, nil
}

// withoutCredentials drops the user and password of a URL, which can carry
// an access token.
func withoutCredentials(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.User == nil || u.Host == "" {
		return s
	}
	u.User = nil
	return u.String()
}
