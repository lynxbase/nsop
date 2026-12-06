// Package release reads the git metadata of a run from a clone: the commit a
// ref names, the release tag on it, the parent release and the commits since
// that release. It shells out to git.
package release

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lynxbase/nsop/internal/model"
)

// DefaultTagPattern matches release tags: v0.2.5, v26.12.2.9-stable,
// v26.12.2.9-lts. Nightly and prerelease tags do not match.
const DefaultTagPattern = `^v\d+\.\d+\.\d+(\.\d+)?(-stable|-lts)?$`

// maxFiles bounds model.Commit.Files.
const maxFiles = 200

// Version returns the release a tag names, as readers write it: the tag
// without its "v" prefix and "-stable" or "-lts" suffix.
func Version(tag string) string {
	v := strings.TrimPrefix(tag, "v")
	v = strings.TrimSuffix(v, "-stable")
	return strings.TrimSuffix(v, "-lts")
}

// CommitType is the changelog section of a commit.
type CommitType string

const (
	Breaking CommitType = "breaking"
	Feat     CommitType = "feat"
	Perf     CommitType = "perf"
	Fix      CommitType = "fix"
	Other    CommitType = "other"
)

// conventionalRe matches "type: text", "type(scope): text" and the same with
// "!" before the colon.
var conventionalRe = regexp.MustCompile(`^([a-z]+)(\([^)]*\))?(!)?:\s*(.*)$`)

// ParseSubject returns the type of a commit by the rules of LynxDB's
// changelog and the subject as the changelog prints it: without the
// "type:" prefix, first letter upper case. "type!:" is a backward
// incompatible change whatever the type. A subject without a prefix is
// other and keeps its text.
func ParseSubject(subject string) (CommitType, string) {
	m := conventionalRe.FindStringSubmatch(subject)
	if m == nil {
		return Other, upperFirst(subject)
	}
	text := upperFirst(m[4])
	if m[3] == "!" {
		return Breaking, text
	}
	switch m[1] {
	case "feat":
		return Feat, text
	case "perf":
		return Perf, text
	case "fix":
		return Fix, text
	}
	return Other, text
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// GitHubRepo returns "owner/name" for a github.com remote URL in its https,
// ssh or scp form, and "" for any other URL.
func GitHubRepo(url string) string {
	var host, path string
	if i := strings.Index(url, "://"); i >= 0 {
		rest := url[i+3:]
		j := strings.Index(rest, "/")
		if j < 0 {
			return ""
		}
		host, path = rest[:j], rest[j+1:]
		if k := strings.LastIndex(host, ":"); k >= 0 {
			host = host[:k]
		}
	} else if i := strings.Index(url, ":"); i >= 0 {
		host, path = url[:i], url[i+1:]
	} else {
		return ""
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	if !strings.EqualFold(host, "github.com") {
		return ""
	}
	path = strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git")
	owner, name, ok := strings.Cut(path, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return ""
	}
	return path
}

// Info is the git metadata of a run.
type Info struct {
	Commit     string // full hash
	CommitDate time.Time
	// Branch is the ref when it names a branch of the origin and no tag;
	// "" when it names a tag or a commit.
	Branch string
	// Tag is the release tag on Commit, "" when none. ReleaseDate is its
	// date: the tagger date of an annotated tag, else the committer date.
	Tag         string
	ReleaseDate *time.Time
	// Parent is the newest release tag that is an ancestor of Commit and
	// does not point at it. Commits lists Parent..Commit, newest first;
	// both are empty when there is no such tag.
	Parent  *model.ReleaseRef
	Commits []model.Commit
}

type tag struct {
	name   string
	commit string
	date   time.Time
}

// Resolve reads the metadata of ref in the git repository dir. A ref is
// looked up as a tag, then as a branch of origin, then as any revision git
// accepts. Release tags are those matching tagPattern.
func Resolve(ctx context.Context, dir, ref string, tagPattern *regexp.Regexp) (*Info, error) {
	commit, branch, err := resolveCommit(ctx, dir, ref)
	if err != nil {
		return nil, err
	}
	out, err := git(ctx, dir, "show", "-s", "--format=%cI", commit)
	if err != nil {
		return nil, err
	}
	commitDate, err := time.Parse(time.RFC3339, out)
	if err != nil {
		return nil, fmt.Errorf("commit date of %s: %w", commit, err)
	}
	info := &Info{Commit: commit, CommitDate: commitDate.UTC(), Branch: branch}

	tags, err := releaseTags(ctx, dir, tagPattern)
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		if t.commit == commit {
			info.Tag = t.name
			info.ReleaseDate = &t.date
			break
		}
	}
	for _, t := range tags {
		if t.commit == commit {
			continue
		}
		ancestor, err := isAncestor(ctx, dir, t.commit, commit)
		if err != nil {
			return nil, err
		}
		if ancestor {
			info.Parent = &model.ReleaseRef{Tag: t.name, Version: Version(t.name), Commit: t.commit}
			break
		}
	}
	if info.Parent != nil {
		info.Commits, err = commits(ctx, dir, info.Parent.Commit, commit)
		if err != nil {
			return nil, err
		}
	}
	return info, nil
}

// resolveCommit returns the commit ref names in the clone dir, and ref as
// the branch when it is a branch of the origin.
func resolveCommit(ctx context.Context, dir, ref string) (commit, branch string, err error) {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return "", "", fmt.Errorf("invalid ref %q", ref)
	}
	branch = ref
	if ref == "HEAD" { // origin/HEAD is the origin's default branch, whatever its name
		branch = ""
	}
	for _, c := range []struct{ rev, branch string }{
		{"refs/tags/" + ref, ""},
		{"refs/remotes/origin/" + ref, branch},
		{ref, ""},
	} {
		if out, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", c.rev+"^{commit}"); err == nil {
			return out, c.branch, nil
		}
	}
	return "", "", fmt.Errorf("ref %s names no commit", ref)
}

// releaseTags returns the tags matching pattern, newest first by tag date.
func releaseTags(ctx context.Context, dir string, pattern *regexp.Regexp) ([]tag, error) {
	// creatordate is the tagger date of an annotated tag and the committer
	// date of a lightweight one; *objectname is the commit an annotated tag
	// points at and empty for a lightweight one.
	out, err := git(ctx, dir, "for-each-ref", "--sort=-creatordate",
		"--format=%(refname:lstrip=2)%09%(objectname)%09%(*objectname)%09%(creatordate:iso-strict)", "refs/tags")
	if err != nil {
		return nil, err
	}
	var tags []tag
	for line := range strings.Lines(out) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != 4 || !pattern.MatchString(f[0]) {
			continue
		}
		date, err := time.Parse(time.RFC3339, f[3])
		if err != nil {
			return nil, fmt.Errorf("date of tag %s: %w", f[0], err)
		}
		t := tag{name: f[0], commit: f[1], date: date.UTC()}
		if f[2] != "" {
			t.commit = f[2]
		}
		tags = append(tags, t)
	}
	return tags, nil
}

func isAncestor(ctx context.Context, dir, ancestor, commit string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "merge-base", "--is-ancestor", ancestor, commit)
	cmd.Dir = dir
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("git merge-base --is-ancestor %s %s: %w", ancestor, commit, err)
	}
	return true, nil
}

// commits lists from..to, newest first, with the files each commit changed.
func commits(ctx context.Context, dir, from, to string) ([]model.Commit, error) {
	out, err := git(ctx, dir, "-c", "core.quotePath=false", "log", "--no-renames", "--name-only",
		"--format=%x1e%H%x09%cI%x09%s", from+".."+to)
	if err != nil {
		return nil, err
	}
	var list []model.Commit
	for rec := range strings.SplitSeq(out, "\x1e") {
		if rec == "" {
			continue
		}
		header, files, _ := strings.Cut(rec, "\n")
		f := strings.SplitN(header, "\t", 3)
		if len(f) != 3 {
			return nil, fmt.Errorf("git log: unexpected line %q", header)
		}
		date, err := time.Parse(time.RFC3339, f[1])
		if err != nil {
			return nil, fmt.Errorf("date of commit %s: %w", f[0], err)
		}
		c := model.Commit{SHA: f[0], Subject: f[2], Date: date.UTC()}
		for _, name := range strings.Split(files, "\n") {
			if name != "" && len(c.Files) < maxFiles {
				c.Files = append(c.Files, name)
			}
		}
		list = append(list, c)
	}
	return list, nil
}

// git runs git in dir and returns its output without the trailing newline.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}
