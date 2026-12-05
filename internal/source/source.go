// Package source handles source paths as model.Sources defines them: what
// they belong to, how to show them, where they link to and their lines.
package source

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/lynxbase/nsop/internal/model"
)

// Origin says what a source path belongs to. The values are those of
// ProfileFunction.origin in the API.
type Origin string

const (
	Repo Origin = "repo" // the benchmarked module
	Dep  Origin = "dep"  // a dependency
	Std  Origin = "std"  // the Go standard library
)

// Classify returns the origin of source path p in a run of module.
func Classify(p, module string) Origin {
	first, _, _ := strings.Cut(p, "/")
	switch {
	case module != "" && strings.HasPrefix(p, module+"/"):
		return Repo
	case strings.Contains(p, "@"):
		// "module@version/file", as -trimpath records a dependency.
		return Dep
	case strings.Contains(first, "."):
		// A domain as the first element without a version: a dependency
		// replaced by a local directory.
		return Dep
	default:
		return Std
	}
}

// Short returns the file name of p for display: "hash.go".
func Short(p string) string { return path.Base(p) }

// RepoPath returns p relative to the repository root when p is a file of
// module: "pkg/vec/hash.go".
func RepoPath(p, module string) (string, bool) {
	if module == "" || Classify(p, module) != Repo {
		return "", false
	}
	return strings.TrimPrefix(p, module+"/"), true
}

var (
	// goTag matches Go release tags: go1.27.0, go1.27rc1, go1.20.
	goTag = regexp.MustCompile(`^go1(\.\d+){1,2}((rc|beta)\d+)?$`)
	// pseudoVersion matches the module pseudo-version forms and captures
	// the commit hash prefix.
	pseudoVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+-(?:[0-9A-Za-z-]+\.)*\d{14}-([0-9a-f]{12})(?:\+incompatible)?$`)
	semver        = regexp.MustCompile(`^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+incompatible)?$`)
)

// Link returns the URL of source path p at the commit of run, pointing at
// line, or at the range line..endLine when endLine is after line. Without a
// line (0) it points at the file. It returns "" when the run lacks what the
// URL needs.
//
//   - Files of the benchmarked module link to GitHub at the run's commit.
//   - Files of a github.com dependency link to GitHub at the module version:
//     its tag, or the commit of a pseudo-version.
//   - Files of other dependencies link to the package on pkg.go.dev, which has
//     no line anchors.
//   - Files of the standard library link to github.com/golang/go at the tag
//     of the run's Go version.
func Link(run *model.Run, p string, line, endLine int) string {
	switch Classify(p, run.Repo.Module) {
	case Repo:
		rel, _ := RepoPath(p, run.Repo.Module)
		if run.Repo.GitHub == "" || run.Commit == "" {
			return ""
		}
		return "https://github.com/" + run.Repo.GitHub + "/blob/" + run.Commit + "/" + rel + anchor(line, endLine)
	case Std:
		if !goTag.MatchString(run.Go.Version) {
			return ""
		}
		return "https://github.com/golang/go/blob/" + run.Go.Version + "/src/" + p + anchor(line, endLine)
	default:
		return depLink(p, line, endLine)
	}
}

func depLink(p string, line, endLine int) string {
	modVer, rel, ok := strings.Cut(p, "/")
	for ok && !strings.Contains(modVer, "@") {
		var next string
		next, rel, ok = strings.Cut(rel, "/")
		modVer += "/" + next
	}
	if !ok {
		return ""
	}
	mod, ver, _ := strings.Cut(modVer, "@")
	if !semver.MatchString(ver) {
		return ""
	}
	// Only a module at the root of its repository maps to the repository
	// tree directly; nested modules and /vN modules can live in a
	// subdirectory, so they go to pkg.go.dev.
	if elems := strings.Split(mod, "/"); elems[0] == "github.com" && len(elems) == 3 {
		ref := strings.TrimSuffix(ver, "+incompatible")
		if m := pseudoVersion.FindStringSubmatch(ver); m != nil {
			ref = m[1]
		}
		return "https://" + mod + "/blob/" + ref + "/" + rel + anchor(line, endLine)
	}
	pkg := mod + "@" + ver
	if dir := path.Dir(rel); dir != "." {
		pkg += "/" + dir
	}
	return "https://pkg.go.dev/" + pkg
}

func anchor(line, endLine int) string {
	switch {
	case line <= 0:
		return ""
	case endLine > line:
		return fmt.Sprintf("#L%d-L%d", line, endLine)
	default:
		return fmt.Sprintf("#L%d", line)
	}
}

// Snippet is a range of lines of a source file.
type Snippet struct {
	Start int      // number of the first line in Lines, from 1
	Lines []string // without line terminators
	Total int      // lines in the whole file
}

// Lines returns lines start..end, inclusive and counted from 1, of content.
// The range is clamped to the file; end 0 means the last line.
func Lines(content []byte, start, end int) Snippet {
	content = bytes.TrimSuffix(content, []byte("\n"))
	var all []string
	if len(content) > 0 {
		all = strings.Split(string(content), "\n")
	}
	total := len(all)
	if start < 1 {
		start = 1
	}
	if end <= 0 || end > total {
		end = total
	}
	if start > end {
		return Snippet{Start: start, Lines: []string{}, Total: total}
	}
	lines := all[start-1 : end]
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return Snippet{Start: start, Lines: lines, Total: total}
}
