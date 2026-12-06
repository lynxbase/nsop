package api

import (
	"mime"
	"net/http"
	"strings"

	"github.com/lynxbase/nsop/internal/catalog"
)

// downloadName is the name a download is saved as. base is the name in a
// store of one repository, "nsop-26.12.2.9-raw.txt". In a store of several
// the slug follows "nsop-" with "/" as "-", so that the same version of two
// repositories gives two names: "nsop-lynxbase-lynxdb-26.12.2.9-raw.txt".
// Characters that some file system does not allow in a name become "_".
func downloadName(slug string, severalRepositories bool, base string) string {
	if severalRepositories {
		base = "nsop-" + strings.ReplaceAll(slug, "/", "-") + "-" + strings.TrimPrefix(base, "nsop-")
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, base)
}

// saveAs names the file a download of a run of repo is saved as.
func saveAs(w http.ResponseWriter, r *http.Request, repo *catalog.Repository, base string) {
	disposition(w, r, "attachment", repo, base)
}

// textDownload is saveAs, unless the request asks with inline=1 to show the
// text in the browser.
func textDownload(w http.ResponseWriter, r *http.Request, repo *catalog.Repository, base string) {
	if r.URL.Query().Get("inline") != "1" {
		saveAs(w, r, repo, base)
	}
}

// disposition sets Content-Disposition: kind is "attachment" or "inline".
func disposition(w http.ResponseWriter, r *http.Request, kind string, repo *catalog.Repository, base string) {
	name := downloadName(repo.Slug, len(snapshot(r).Repositories()) > 1, base)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(kind, map[string]string{"filename": name}))
}

// benchmarkFileName is the part of a file name that names a benchmark:
// "BenchmarkPhrase__phrase".
func benchmarkFileName(name string) string {
	return strings.ReplaceAll(name, "/", "__")
}
