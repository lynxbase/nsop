package release

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	for tag, want := range map[string]string{
		"v26.12.2.9-stable": "26.12.2.9",
		"v26.12.2.9-lts":    "26.12.2.9",
		"v0.2.5":            "0.2.5",
	} {
		if got := Version(tag); got != want {
			t.Errorf("Version(%q) = %q, want %q", tag, got, want)
		}
	}
}

func TestDefaultTagPattern(t *testing.T) {
	re := regexp.MustCompile(DefaultTagPattern)
	for tag, want := range map[string]bool{
		"v26.12.2.9-stable":                true,
		"v26.12.2.9-lts":                   true,
		"v0.2.5":                           true,
		"v26.12.2.9-prestable":             false,
		"v0.2.6-nightly.20261121.g6623322": false,
		"26.12.2.9":                        false,
	} {
		if got := re.MatchString(tag); got != want {
			t.Errorf("match %q = %v, want %v", tag, got, want)
		}
	}
}

func TestParseSubject(t *testing.T) {
	tests := []struct {
		subject string
		typ     CommitType
		text    string
	}{
		{"fix!: stop reading paths and URLs in search terms as comments (#276)", Breaking, "Stop reading paths and URLs in search terms as comments (#276)"},
		{"feat!: search field tokens in the search command (#235)", Breaking, "Search field tokens in the search command (#235)"},
		{"feat(query)!: drop the old syntax", Breaking, "Drop the old syntax"},
		{"feat: run query_string and related functions as filters (#234)", Feat, "Run query_string and related functions as filters (#234)"},
		{"perf: answer word searches from a block index (#214)", Perf, "Answer word searches from a block index (#214)"},
		{"fix(store): keep dollar signs", Fix, "Keep dollar signs"},
		{"docs: record the 26.12.2.9 changelog (#278)", Other, "Record the 26.12.2.9 changelog (#278)"},
		{"Merge pull request #94 from lynxbase/dependabot", Other, "Merge pull request #94 from lynxbase/dependabot"},
		{"fixes: not a type we know", Other, "Not a type we know"},
	}
	for _, tt := range tests {
		typ, text := ParseSubject(tt.subject)
		if typ != tt.typ || text != tt.text {
			t.Errorf("ParseSubject(%q) = %q, %q; want %q, %q", tt.subject, typ, text, tt.typ, tt.text)
		}
	}
}

func TestGitHubRepo(t *testing.T) {
	for url, want := range map[string]string{
		"git@github.com:lynxbase/lynxdb.git":          "lynxbase/lynxdb",
		"https://github.com/lynxbase/lynxdb":          "lynxbase/lynxdb",
		"https://github.com/lynxbase/lynxdb.git":      "lynxbase/lynxdb",
		"ssh://git@github.com:22/lynxbase/lynxdb.git": "lynxbase/lynxdb",
		"https://gitlab.com/lynxbase/lynxdb.git":      "",
		"/Users/someone/lynxdb":                       "",
	} {
		if got := GitHubRepo(url); got != want {
			t.Errorf("GitHubRepo(%q) = %q, want %q", url, got, want)
		}
	}
}

// TestResolve builds a repository with a lightweight release tag, an
// annotated release tag, a nightly tag and a later commit.
func TestResolve(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com",
			"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(file, subject, date string) string {
		t.Helper()
		if err := os.WriteFile(dir+"/"+file, []byte(subject), 0o644); err != nil {
			t.Fatal(err)
		}
		run("add", file)
		t.Setenv("GIT_COMMITTER_DATE", date)
		t.Setenv("GIT_AUTHOR_DATE", date)
		run("commit", "-q", "-m", subject)
		return run("rev-parse", "HEAD")
	}
	run("init", "-q", "-b", "main")
	first := commit("a.go", "feat: first", "2026-01-01T10:00:00Z")
	run("tag", "v0.1.0")
	commit("b.go", "fix: second", "2026-01-02T10:00:00Z")
	run("tag", "v0.1.1-nightly.20260102.gabc")
	third := commit("c.go", "perf: third", "2026-01-03T10:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-01-04T10:00:00Z")
	run("tag", "-a", "-m", "release", "v0.2.0-stable")
	head := commit("d.go", "docs: fourth", "2026-01-05T10:00:00Z")

	pattern := regexp.MustCompile(DefaultTagPattern)
	ctx := context.Background()

	info, err := Resolve(ctx, dir, "v0.2.0-stable", pattern)
	if err != nil {
		t.Fatal(err)
	}
	if info.Commit != third || info.Tag != "v0.2.0-stable" {
		t.Errorf("commit %s tag %q, want %s v0.2.0-stable", info.Commit, info.Tag, third)
	}
	if info.ReleaseDate == nil || info.ReleaseDate.Day() != 4 {
		t.Errorf("release date %v, want the tagger date of 2026-01-04", info.ReleaseDate)
	}
	if info.Parent == nil || info.Parent.Tag != "v0.1.0" || info.Parent.Version != "0.1.0" || info.Parent.Commit != first {
		t.Errorf("parent %+v, want v0.1.0 at %s", info.Parent, first)
	}
	var subjects []string
	for _, c := range info.Commits {
		subjects = append(subjects, c.Subject)
	}
	if want := []string{"perf: third", "fix: second"}; !slices.Equal(subjects, want) {
		t.Errorf("commits %q, want %q", subjects, want)
	}
	if len(info.Commits) == 2 && !slices.Equal(info.Commits[0].Files, []string{"c.go"}) {
		t.Errorf("files of the newest commit %q, want c.go", info.Commits[0].Files)
	}

	// Run by its hash, the commit of v0.2.0-stable compares with the release
	// before it, not with the release of the same commit.
	info, err = Resolve(ctx, dir, third, pattern)
	if err != nil {
		t.Fatal(err)
	}
	if info.Parent == nil || info.Parent.Tag != "v0.1.0" {
		t.Errorf("%s: parent %+v, want v0.1.0", third, info.Parent)
	}

	info, err = Resolve(ctx, dir, "main", pattern)
	if err != nil {
		t.Fatal(err)
	}
	if info.Commit != head || info.Tag != "" || info.ReleaseDate != nil {
		t.Errorf("main: commit %s tag %q, want %s and no tag", info.Commit, info.Tag, head)
	}
	if info.Parent == nil || info.Parent.Tag != "v0.2.0-stable" || len(info.Commits) != 1 {
		t.Errorf("main: parent %+v with %d commits, want v0.2.0-stable with 1", info.Parent, len(info.Commits))
	}

	info, err = Resolve(ctx, dir, "v0.1.0", pattern)
	if err != nil {
		t.Fatal(err)
	}
	if info.Tag != "v0.1.0" || info.ReleaseDate == nil || info.ReleaseDate.Day() != 1 || info.Parent != nil || len(info.Commits) != 0 {
		t.Errorf("v0.1.0: %+v, want the tag with its commit date and no parent", info)
	}
}
