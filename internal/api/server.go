// Package api serves the JSON API under /api/v1 and the embedded web app.
// openapi.yaml at the repository root describes the endpoints and
// openapi_test.go holds the server to it; types.go holds the Go side of
// web/src/lib/api/types.ts.
package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/lynxbase/nsop"
	"github.com/lynxbase/nsop/internal/buildinfo"
	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/web"
)

// Prefix is the path every API endpoint starts with.
const Prefix = "/api/v1"

// minGzip is the smallest body worth compressing.
const minGzip = 1024

// Server serves the API over a catalog and the web app for every other
// path.
type Server struct {
	cat *catalog.Catalog
	log *slog.Logger
	imp *importer.Importer
	// uploadToken is the bearer token of POST /runs and POST
	// /suites/results; uploads are off when it is empty.
	uploadToken string
	// results serializes the uploads of suite results, so that what
	// suite.Add finds in the store still holds when it writes.
	results sync.Mutex
	// etagSalt makes ETags of one process differ from those of another,
	// whose responses may have another shape.
	etagSalt string
	mux      *http.ServeMux
	// routes are the patterns of the API endpoints, "GET /api/v1/runs", in
	// the order they were registered. openapi.yaml describes each.
	routes []string
}

// New returns the server over cat, which reads st. uploadToken enables
// POST /api/v1/runs and POST /api/v1/suites/results when it is not empty.
func New(cat *catalog.Catalog, st *store.Store, log *slog.Logger, uploadToken string) *Server {
	s := &Server{
		cat:         cat,
		log:         log,
		imp:         &importer.Importer{Store: st, Functions: profile.IndexFunctions},
		uploadToken: uploadToken,
		etagSalt:    rand.Text(),
		mux:         http.NewServeMux(),
	}
	route := func(method, pattern string, h http.Handler) {
		p := method + " " + Prefix + pattern
		s.routes = append(s.routes, p)
		s.mux.Handle(p, h)
	}
	get := func(pattern string, h handlerFunc) {
		route(http.MethodGet, pattern, s.cached(h))
	}
	get("/runs", s.listRuns)
	get("/runs/{ref}", s.runDetail)
	get("/runs/{ref}/benchmark", s.benchmarkDetail)
	get("/runs/{ref}/profile", s.profile)
	get("/runs/{ref}/profile/source", s.profileSource)
	get("/runs/{ref}/source", s.source)
	get("/runs/{ref}/raw", s.raw)
	get("/runs/{ref}/log", s.runLog)
	get("/runs/{ref}/csv", s.runCSV)
	get("/runs/{ref}/profiles.zip", s.profilesZip)
	get("/runs/{ref}/pprof", s.pprof)
	get("/runs/{ref}/results.json", s.resultsFile)
	get("/runs/{ref}/run.json", s.runFile)
	get("/compare", s.compare)
	get("/compare/benchstat", s.benchstat)
	get("/compare/csv", s.compareCSV)
	get("/search", s.search)
	get("/suites", s.listSuites)
	get("/suites/{suite}", s.suiteView)
	get("/suites/{suite}/queries/{query}", s.suiteQuery)
	get("/suites/{suite}/results/{id}/{path...}", s.suiteResultFile)
	get("/suites/{suite}/results/{id}/queries/{query}/profile", s.queryProfile)
	route(http.MethodGet, "/openapi.yaml", staticFile("application/yaml", nsop.OpenAPI))
	route(http.MethodPost, "/runs", s.handle(s.upload))
	route(http.MethodPost, "/suites/results", s.handle(s.uploadResult))
	s.mux.Handle(apiFallback, s.handle(s.noEndpoint))
	s.mux.Handle("GET /llms.txt", staticFile("text/plain; charset=utf-8", nsop.LLMs))
	app := web.Handler()
	s.mux.Handle("GET /r/{ref}", s.runPage(app))
	s.mux.Handle("GET /r/{ref}/{rest...}", s.runPage(app))
	s.mux.Handle("/", app)
	return s
}

// runPage serves a page of a run, redirecting an address without its
// environment, or with a prefix of it, to the address with the environment
// of the run it names: /r/26.12.2.9/b/... to /r/26.12.2.9@dc4942fac865/b/...
// The redirect is temporary, since latest and a branch move. A run id is
// an address as it is, and what names no run is left to the app.
func (s *Server) runPage(app http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if to := s.canonicalRunPath(r); to != "" {
			w.Header().Set("Cache-Control", "no-cache")
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		app.ServeHTTP(w, r)
	})
}

// canonicalRunPath returns the path and query r should be redirected to, or
// "" when its address is canonical or names no run.
func (s *Server) canonicalRunPath(r *http.Request) string {
	snap, err := s.cat.Snapshot()
	if err != nil {
		return ""
	}
	address := r.PathValue("ref")
	repos := snap.Repositories()
	if slug := r.URL.Query().Get("repo"); slug != "" {
		repo := snap.Repository(slug)
		if repo == nil {
			return ""
		}
		repos = []*catalog.Repository{repo}
	}
	run, err := catalog.ResolveIn(repos, address)
	if err != nil || run == nil || run.ID == address {
		return ""
	}
	ref, env := catalog.SplitAddress(address)
	if env == "" {
		ref = address
	}
	canonical := ref + "@" + run.Host.ID
	if canonical == address {
		return ""
	}
	// The rest of the path as the request spelled it.
	segs := strings.SplitN(r.URL.EscapedPath(), "/", 4)
	segs[2] = url.PathEscape(canonical)
	to := strings.Join(segs, "/")
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}
	return to
}

// apiFallback is the pattern of every API request no route takes.
const apiFallback = "/api/"

// noEndpoint answers a request no route takes: 405 with the methods that
// path takes in Allow when it is the path of a route, else 404.
func (s *Server) noEndpoint(w http.ResponseWriter, r *http.Request) error {
	var allow []string
	for _, m := range []string{http.MethodGet, http.MethodPost} {
		probe := r.Clone(r.Context())
		probe.Method = m
		if _, pattern := s.mux.Handler(probe); pattern != apiFallback {
			allow = append(allow, m)
			if m == http.MethodGet {
				allow = append(allow, http.MethodHead)
			}
		}
	}
	if allow == nil {
		return notFound("no API endpoint %s %s", r.Method, r.URL.Path)
	}
	w.Header().Set("Allow", strings.Join(allow, ", "))
	return &httpError{http.StatusMethodNotAllowed, fmt.Sprintf("%s takes %s, not %s", r.URL.Path, strings.Join(allow, ", "), r.Method)}
}

// staticFile serves a file embedded in the binary. Its ETag is a hash of
// the content, so it holds across restarts of the same build.
func staticFile(contentType, content string) http.Handler {
	sum := sha256.Sum256([]byte(content))
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	body := []byte(content)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", etag)
		if match := r.Header.Get("If-None-Match"); match != "" && etagMatch(match, etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		writeBody(w, r, contentType, body)
	})
}

// ServeHTTP names the version in the Server header, logs the request and
// turns a panic into a 500.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	w.Header().Set("Server", "nsop/"+buildinfo.Version)
	rec := &recorder{ResponseWriter: w}
	defer func() {
		if v := recover(); v != nil {
			if v == http.ErrAbortHandler {
				panic(v)
			}
			s.log.Error("panic", "method", r.Method, "path", r.URL.Path, "panic", v, "stack", string(debug.Stack()))
			if rec.status == 0 {
				writeError(rec, http.StatusInternalServerError, "internal server error")
			}
		}
		s.log.Info("request", "method", r.Method, "path", r.URL.RequestURI(), "status", rec.code(), "duration", time.Since(start))
	}()
	s.mux.ServeHTTP(rec, r)
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *recorder) code() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

// handlerFunc is an API handler. A returned *httpError becomes its status
// and message; any other error a logged 500.
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func badRequest(format string, args ...any) error {
	return &httpError{http.StatusBadRequest, fmt.Sprintf(format, args...)}
}

func notFound(format string, args ...any) error {
	return &httpError{http.StatusNotFound, fmt.Sprintf(format, args...)}
}

func (s *Server) handle(h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		err := h(w, r)
		if err == nil {
			return
		}
		w.Header().Del("ETag")
		var he *httpError
		if errors.As(err, &he) {
			writeError(w, he.status, he.msg)
			return
		}
		s.log.Error("request failed", "method", r.Method, "path", r.URL.RequestURI(), "err", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	})
}

func writeError(w http.ResponseWriter, status int, msg string) {
	b, _ := json.Marshal(APIError{Error: msg})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(b)
}

type (
	snapshotKey  struct{}
	unchangedKey struct{}
)

// cached gives h the current snapshot and sets the ETag of the store state
// and URL. When If-None-Match holds it, the answer is 304 once h has found
// the request valid: h calls unchanged after its checks and before the work
// of the answer, and a body h writes all the same is dropped. An error of h
// is sent as it is, so a stale ETag of a URL that has become wrong gets the
// error.
func (s *Server) cached(h handlerFunc) http.Handler {
	return s.handle(func(w http.ResponseWriter, r *http.Request) error {
		snap, err := s.cat.Snapshot()
		if err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(s.etagSalt + "\n" + snap.Token + "\n" + r.URL.RequestURI()))
		etag := `"` + hex.EncodeToString(sum[:16]) + `"`
		w.Header().Set("ETag", etag)
		ctx := context.WithValue(r.Context(), snapshotKey{}, snap)
		if match := r.Header.Get("If-None-Match"); match != "" && etagMatch(match, etag) {
			ctx = context.WithValue(ctx, unchangedKey{}, true)
			w = &notModifiedWriter{ResponseWriter: w}
		}
		return h(w, r.WithContext(ctx))
	})
}

// unchanged answers 304 and reports true when the request's If-None-Match
// holds its ETag. A handler calls it once the request is known to be valid
// and what it names to exist, and returns when it reports true.
func unchanged(w http.ResponseWriter, r *http.Request) bool {
	if r.Context().Value(unchangedKey{}) == nil {
		return false
	}
	w.WriteHeader(http.StatusNotModified)
	return true
}

// notModifiedWriter turns a 200 into a 304 without a body.
type notModifiedWriter struct {
	http.ResponseWriter
	wrote, dropBody bool
}

func (w *notModifiedWriter) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.wrote = true
	if code == http.StatusOK || code == http.StatusNotModified {
		code, w.dropBody = http.StatusNotModified, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *notModifiedWriter) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	if w.dropBody {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

func etagMatch(header, etag string) bool {
	for t := range strings.SplitSeq(header, ",") {
		t = strings.TrimSpace(t)
		if t == "*" || strings.TrimPrefix(t, "W/") == etag {
			return true
		}
	}
	return false
}

func snapshot(r *http.Request) *catalog.Snapshot {
	return r.Context().Value(snapshotKey{}).(*catalog.Snapshot)
}

func writeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	writeBody(w, r, "application/json", b)
	return nil
}

// writeBody writes a complete body, gzipped when the client accepts it.
func writeBody(w http.ResponseWriter, r *http.Request, contentType string, body []byte) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Add("Vary", "Accept-Encoding")
	if len(body) >= minGzip && acceptsGzip(r) {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
		zw.Write(body)
		zw.Close()
		h.Set("Content-Encoding", "gzip")
		body = buf.Bytes()
	}
	if r.Method == http.MethodHead {
		return
	}
	w.Write(body)
}

func acceptsGzip(r *http.Request) bool {
	for enc := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(enc), ";")
		if strings.TrimSpace(name) == "gzip" && strings.ReplaceAll(params, " ", "") != "q=0" {
			return true
		}
	}
	return false
}
