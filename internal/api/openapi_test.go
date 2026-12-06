package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/google/pprof/profile"

	"github.com/lynxbase/nsop"
)

// loadOpenAPI parses openapi.yaml and checks that it is a valid OpenAPI 3.1
// document whose examples match their schemas.
func loadOpenAPI(t *testing.T) *openapi3.T {
	t.Helper()
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData([]byte(nsop.OpenAPI))
	if err != nil {
		t.Fatalf("load openapi.yaml: %v", err)
	}
	if !doc.IsOpenAPI31OrLater() {
		t.Fatalf("openapi.yaml is OpenAPI %s, want 3.1", doc.OpenAPI)
	}
	if err := doc.Validate(loader.Context); err != nil {
		t.Fatalf("openapi.yaml is not valid: %v", err)
	}
	return doc
}

// TestOpenAPIRoutes checks that openapi.yaml describes every API endpoint the
// server registers and nothing else.
func TestOpenAPIRoutes(t *testing.T) {
	doc := loadOpenAPI(t)
	if len(doc.Servers) != 1 || doc.Servers[0].URL != Prefix {
		t.Fatalf("servers = %v, want the one URL %s", doc.Servers, Prefix)
	}
	registered := make(map[string]bool)
	for _, r := range New(nil, nil, slog.New(slog.DiscardHandler), "").routes {
		method, pattern, _ := strings.Cut(r, " ")
		// A wildcard {path...} is a path parameter {path} of openapi.yaml.
		registered[method+" "+strings.ReplaceAll(strings.TrimPrefix(pattern, Prefix), "...}", "}")] = true
	}
	described := make(map[string]bool)
	for p, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			described[method+" "+p] = true
		}
	}
	for _, r := range slices.Sorted(maps.Keys(registered)) {
		if !described[r] {
			t.Errorf("the server serves %s %s, which openapi.yaml does not describe", Prefix, r)
		}
	}
	for _, r := range slices.Sorted(maps.Keys(described)) {
		if !registered[r] {
			t.Errorf("openapi.yaml describes %s, which the server does not serve", r)
		}
	}
}

// TestOpenAPIServed checks that the document is served as it is in the
// repository, with an ETag that a restart keeps.
func TestOpenAPIServed(t *testing.T) {
	var etags []string
	for range 2 {
		srv := testServer(t)
		resp, err := http.Get(srv.URL + Prefix + "/openapi.yaml")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/yaml" || string(body) != nsop.OpenAPI {
			t.Fatalf("GET openapi.yaml: %s, %s, %d bytes; want 200, application/yaml, openapi.yaml", resp.Status, resp.Header.Get("Content-Type"), len(body))
		}
		etags = append(etags, resp.Header.Get("ETag"))
	}
	if etags[0] != etags[1] {
		t.Errorf("ETags of two servers differ: %s, %s", etags[0], etags[1])
	}
}

// apiCase is one request to the test server and the operation and status
// openapi.yaml must describe its answer with.
type apiCase struct {
	op     string // operationId
	method string // GET when empty
	path   string // below Prefix, with the query
	status int
	header http.Header
	body   []byte
	// badRequest marks a request that breaks the description on purpose, to
	// see the error it gets.
	badRequest bool
	// srv is the server to ask; the one of the test's runs when nil.
	srv *httptest.Server
}

// TestOpenAPIResponses sends a request to every operation of openapi.yaml,
// errors included, and checks the requests and answers against it: status,
// headers, body schema, and that every field of a JSON body is described.
func TestOpenAPIResponses(t *testing.T) {
	doc := loadOpenAPI(t)
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	openapi3filter.RegisterBodyDecoder("application/zip", openapi3filter.FileBodyDecoder)
	t.Cleanup(func() { openapi3filter.UnregisterBodyDecoder("application/zip") })

	const token = "secret"
	srv := newTestServer(t, token, profiledBundles(t)...)
	bench := "pkg=pkg%2Fa&name=BenchmarkPhrase%2Fphrase"
	fn := url.QueryEscape("example.com/m/pkg/a.match")
	bearer := http.Header{"Authorization": {"Bearer " + token}}
	cases := []apiCase{
		{op: "listRuns", path: "/runs", status: 200},
		{op: "listRuns", path: "/runs?repo=o%2Fm", status: 200},
		{op: "listRuns", path: "/runs?repo=x%2Fy", status: 404},
		{op: "getRun", path: "/runs/main", status: 200},
		{op: "getRun", path: "/runs/0.3.0", status: 200},
		{op: "getRun", path: "/runs/0.1.0", status: 200},
		{op: "getRun", path: "/runs/f1?repo=o%2Fm", status: 200},
		{op: "getRun", path: "/runs/9.9.9", status: 404},
		{op: "getBenchmark", path: "/runs/main/benchmark?" + bench, status: 200},
		{op: "getBenchmark", path: "/runs/0.2.0/benchmark?pkg=pkg%2Fa&name=BenchmarkWords", status: 200},
		{op: "getBenchmark", path: "/runs/0.1.0/benchmark?" + bench, status: 200},
		{op: "getBenchmark", path: "/runs/main/benchmark?pkg=pkg%2Fa", status: 400, badRequest: true},
		{op: "getBenchmark", path: "/runs/f1/benchmark?" + bench, status: 404},
		{op: "getProfile", path: "/runs/main/profile?" + bench, status: 200},
		{op: "getProfile", path: "/runs/main/profile?" + bench + "&type=alloc_space&base=0.3.0", status: 200},
		{op: "getProfile", path: "/runs/main/profile?" + bench + "&type=inuse_space&base=0.3.0", status: 200},
		{op: "getProfile", path: "/runs/main/profile?" + bench + "&type=heap", status: 400, badRequest: true},
		{op: "getProfile", path: "/runs/main/profile?" + bench + "&type=mutex", status: 404},
		{op: "getProfileSource", path: "/runs/main/profile/source?" + bench + "&func=" + fn, status: 200},
		{op: "getProfileSource", path: "/runs/main/profile/source?" + bench + "&func=nope", status: 404},
		{op: "getSourceFile", path: "/runs/main/source?path=example.com%2Fm%2Fpkg%2Fa%2Fa_test.go&start=3&end=6", status: 200},
		{op: "getSourceFile", path: "/runs/main/source?path=example.com%2Fm%2Fpkg%2Fa%2Fa_test.go&start=99", status: 200},
		{op: "getSourceFile", path: "/runs/main/source?path=example.com%2Fm%2Fpkg%2Fa%2Fa_test.go&start=6&end=3", status: 400},
		{op: "downloadRunOutput", path: "/runs/main/raw", status: 200},
		{op: "downloadRunOutput", path: "/runs/main/raw?inline=1", status: 200},
		{op: "downloadRunOutput", path: "/runs/main/raw?" + bench, status: 200},
		{op: "downloadRunOutput", path: "/runs/main/raw?pkg=pkg%2Fa", status: 400},
		{op: "downloadRunOutput", path: "/runs/main/raw?pkg=pkg%2Fa&name=BenchmarkNope", status: 404},
		{op: "downloadRunLog", path: "/runs/0.2.0/log", status: 200},
		{op: "downloadRunLog", path: "/runs/0.1.0/log", status: 404},
		{op: "downloadRunCsv", path: "/runs/main/csv", status: 200},
		{op: "downloadRunCsv", path: "/runs/f1/csv", status: 404},
		{op: "downloadRunProfiles", path: "/runs/main/profiles.zip", status: 200},
		{op: "downloadRunResults", path: "/runs/0.3.0/results.json", status: 200},
		{op: "downloadRunResults", path: "/runs/f1/results.json", status: 404},
		{op: "downloadRunMetadata", path: "/runs/0.3.0/run.json", status: 200},
		{op: "downloadRunMetadata", path: "/runs/f1/run.json?repo=o%2Fm", status: 200},
		{op: "downloadRunMetadata", path: "/runs/9.9.9/run.json", status: 404},
		{op: "downloadProfile", path: "/runs/main/pprof?" + bench + "&type=cpu", status: 200},
		{op: "downloadProfile", path: "/runs/main/pprof?" + bench + "&type=alloc_space", status: 200},
		{op: "downloadProfile", path: "/runs/main/pprof?" + bench + "&type=heap", status: 400, badRequest: true},
		{op: "compareRuns", path: "/compare?base=0.1.0&head=main", status: 200},
		{op: "compareRuns", path: "/compare?base=0.3.0&head=0.1.0&metric=B%2Fop", status: 200},
		{op: "compareRuns", path: "/compare?base=0.1.0&head=main&metric=ns%2Fop", status: 400},
		{op: "compareRuns", path: "/compare?base=0.1.0&head=f1", status: 404},
		{op: "compareRunsBenchstat", path: "/compare/benchstat?base=0.1.0&head=main", status: 200},
		{op: "compareRunsCsv", path: "/compare/csv?base=0.1.0&head=main&metric=B%2Fs", status: 200},
		{op: "search", path: "/search?q=phrase", status: 200},
		{op: "search", path: "/search?q=is%3Aslower+pkg%3Aa+in%3Amain&scope=benchmarks&limit=5", status: 200},
		{op: "search", path: "/search?q=func%3Amatch&in=0.3.0", status: 200},
		{op: "search", path: "/search?q=faster+re%3A%22%5EFaster+p%22", status: 200},
		{op: "search", path: "/search?q=is%3Aworse", status: 200},
		{op: "search", path: "/search?q=phrase&limit=1001", status: 400, badRequest: true},
		{op: "search", path: "/search?q=phrase&scope=systems", status: 200},
		{op: "search", path: "/search?q=suite%3Ajsonbench+phrase", status: 200},
		{op: "getOpenAPIDocument", path: "/openapi.yaml", status: 200},
		{op: "uploadRun", method: "POST", path: "/runs", header: bearer, body: bundleArchive(t, commitBundle()), status: 201},
		{op: "uploadRun", method: "POST", path: "/runs", header: bearer, body: []byte("not gzip"), status: 400},
		{op: "uploadRun", method: "POST", path: "/runs", body: bundleArchive(t, commitBundle()), status: 401},
		{op: "uploadSuiteResult", method: "POST", path: "/suites/results", header: bearer, body: resultArchive(t, "", nil), status: 201},
		{op: "uploadSuiteResult", method: "POST", path: "/suites/results", header: bearer, body: resultArchive(t, "", nil), status: 200},
		{op: "uploadSuiteResult", method: "POST", path: "/suites/results", header: bearer,
			body: resultArchive(t, "", resultWith(t, `"log": "log.txt"`, `"notes": "measured again", "log": "log.txt"`)), status: 409},
		{op: "uploadSuiteResult", method: "POST", path: "/suites/results", header: bearer, body: []byte("not gzip"), status: 400},
		{op: "uploadSuiteResult", method: "POST", path: "/suites/results", body: resultArchive(t, "", nil), status: 401},
	}

	suites := suitesServer(t)
	result := "/suites/jsonbench/results/" + exampleResultID
	older := getJSON(t, suites, "/suites/jsonbench/queries/q2?version=26.12.1.106")
	prof := strings.TrimPrefix(at(t, older, "insight.profile").(string), Prefix)
	noProf := strings.Replace(prof, "/q2/", "/q1/", 1)
	cases = append(cases,
		apiCase{op: "listSuites", path: "/suites", status: 200, srv: suites},
		apiCase{op: "listSuites", path: "/suites?repo=o%2Fm", status: 200, srv: suites},
		apiCase{op: "listSuites", path: "/suites?repo=x%2Fy", status: 404, srv: suites},
		apiCase{op: "getSuite", path: "/suites/jsonbench", status: 200, srv: suites},
		apiCase{op: "getSuite", path: "/suites/jsonbench?repo=lynxbase%2Flynxdb&scale=1000m&machine=m6i.8xlarge&types=search&version=26.12.2.9", status: 200, srv: suites},
		apiCase{op: "getSuite", path: "/suites/jsonbench?systems=clickhouse", status: 200, srv: suites},
		apiCase{op: "getSuite", path: "/suites/jsonbench?version=9.9", status: 404, srv: suites},
		apiCase{op: "getSuite", path: "/suites/jsonbench?scale=1m", status: 404, srv: suites},
		apiCase{op: "getSuite", path: "/suites/clickbench", status: 404, srv: suites},
		apiCase{op: "getSuiteQuery", path: "/suites/jsonbench/queries/q2", status: 200, srv: suites},
		apiCase{op: "getSuiteQuery", path: "/suites/jsonbench/queries/q9", status: 404, srv: suites},
		apiCase{op: "downloadSuiteResultFile", path: result + "/result.json", status: 200, srv: suites},
		apiCase{op: "downloadSuiteResultFile", path: result + "/log.txt", status: 200, srv: suites},
		apiCase{op: "downloadSuiteResultFile", path: result + "/original.json", status: 404, srv: suites},
		apiCase{op: "downloadSuiteResultFile", path: "/suites/clickbench/results/" + exampleResultID + "/result.json", status: 404, srv: suites},
		apiCase{op: "getQueryProfile", path: prof, status: 200, srv: suites},
		apiCase{op: "getQueryProfile", path: prof + "?type=alloc_space", status: 404, srv: suites},
		apiCase{op: "getQueryProfile", path: prof + "?type=nope", status: 400, srv: suites, badRequest: true},
		apiCase{op: "getQueryProfile", path: noProf, status: 404, srv: suites},
		apiCase{op: "listRuns", path: "/runs", status: 200, srv: suites},
		apiCase{op: "search", path: "/search?q=count", status: 200, srv: suites},
		apiCase{op: "search", path: "/search?q=suite%3Ajsonbench+re%3A%22%5EJSON%22&scope=systems", status: 200, srv: suites},
		apiCase{op: "search", path: "/search?q=phrase&scope=benchmarks", status: 200, srv: suites},
		apiCase{op: "getRun", path: "/runs/26.12.2.9?repo=lynxbase%2Flynxdb", status: 200, srv: suites},
		apiCase{op: "getRun", path: "/runs/c1?repo=lynxbase%2Flynxdb", status: 200, srv: suites},
	)

	tested := make(map[string]bool)
	for _, c := range cases {
		tested[c.op] = true
		target := srv
		if c.srv != nil {
			target = c.srv
		}
		resp, body := sendCase(t, target, c)
		route, params := findRoute(t, router, c)
		if route.Operation.OperationID != c.op {
			t.Errorf("%s %s is operation %s, want %s", c.method, c.path, route.Operation.OperationID, c.op)
			continue
		}
		if resp.StatusCode != c.status {
			t.Errorf("%s %s: status %d, want %d: %s", c.method, c.path, resp.StatusCode, c.status, body)
			continue
		}
		validateCase(t, route, params, c, resp, body)
		if c.method != "" {
			continue
		}
		if etag := resp.Header.Get("ETag"); resp.StatusCode == http.StatusOK && etag != "" {
			c.header = http.Header{"If-None-Match": {etag}}
			c.status = http.StatusNotModified
			resp, body = sendCase(t, target, c)
			if resp.StatusCode != c.status {
				t.Errorf("%s with If-None-Match: status %d, want 304", c.path, resp.StatusCode)
				continue
			}
			// A handler that answers 304 before the work of the body sets
			// none of the headers of a body (net/http drops Content-Type).
			if h := resp.Header; h.Get("Vary") != "" || h.Get("Content-Disposition") != "" {
				t.Errorf("%s with If-None-Match: 304 with headers of a body; the handler does not call unchanged", c.path)
			}
			validateCase(t, route, params, c, resp, body)
		} else if resp.StatusCode >= 400 {
			// A stale ETag of a wrong URL gets the error, not a 304.
			c.header = http.Header{"If-None-Match": {"*"}}
			again, againBody := sendCase(t, target, c)
			if again.StatusCode != resp.StatusCode || string(againBody) != string(body) {
				t.Errorf("%s with If-None-Match *: %d %s, want %d %s", c.path, again.StatusCode, againBody, resp.StatusCode, body)
			}
		}
	}

	// Uploads that are off.
	off := testServer(t)
	c := apiCase{op: "uploadRun", method: "POST", path: "/runs", header: bearer, body: bundleArchive(t, commitBundle()), status: 404}
	resp, body := sendCase(t, off, c)
	route, params := findRoute(t, router, c)
	if resp.StatusCode != c.status {
		t.Errorf("upload when off: status %d, want 404", resp.StatusCode)
	} else {
		validateCase(t, route, params, c, resp, body)
	}

	// latest and a branch of a repository whose only run failed.
	other := testServer(t, failedRepository())
	for _, path := range []string{"/runs/latest?repo=example.com%2Fother", "/runs/main?repo=example.com%2Fother"} {
		c := apiCase{op: "getRun", path: path, status: 404}
		resp, body := sendCase(t, other, c)
		route, params := findRoute(t, router, c)
		if resp.StatusCode != c.status {
			t.Errorf("%s: status %d, want 404", path, resp.StatusCode)
		} else {
			validateCase(t, route, params, c, resp, body)
		}
	}

	for p, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if !tested[op.OperationID] {
				t.Errorf("no request tests %s %s (%s)", method, p, op.OperationID)
			}
		}
	}
}

func sendCase(t *testing.T, srv *httptest.Server, c apiCase) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(c.verb(), srv.URL+Prefix+c.path, bytes.NewReader(c.body))
	if err != nil {
		t.Fatal(err)
	}
	maps.Copy(req.Header, c.header)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, body
}

// verb is the request method, GET when method is empty.
func (c apiCase) verb() string {
	if c.method == "" {
		return http.MethodGet
	}
	return c.method
}

// findRoute returns the operation of openapi.yaml that c's request is for.
func findRoute(t *testing.T, router routers.Router, c apiCase) (*routers.Route, map[string]string) {
	t.Helper()
	req := httptest.NewRequest(c.verb(), Prefix+c.path, nil)
	route, params, err := router.FindRoute(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, c.path, err)
	}
	return route, params
}

func validateCase(t *testing.T, route *routers.Route, params map[string]string, c apiCase, resp *http.Response, body []byte) {
	t.Helper()
	ctx := context.Background()
	name := c.verb() + " " + c.path
	if route.Operation.Responses.Status(resp.StatusCode) == nil {
		t.Errorf("%s: status %d is not described", name, resp.StatusCode)
		return
	}
	req := httptest.NewRequest(c.verb(), Prefix+c.path, bytes.NewReader(c.body))
	maps.Copy(req.Header, c.header)
	if c.body != nil {
		req.Header.Set("Content-Type", "application/gzip")
	}
	in := &openapi3filter.RequestValidationInput{
		Request:    req,
		PathParams: params,
		Route:      route,
		Options: &openapi3filter.Options{
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
			MultiError:         true,
		},
	}
	if !c.badRequest {
		if err := openapi3filter.ValidateRequest(ctx, in); err != nil {
			t.Errorf("%s: the request does not match openapi.yaml: %v", name, err)
		}
	}
	out := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in,
		Status:                 resp.StatusCode,
		Header:                 resp.Header,
		Body:                   io.NopCloser(bytes.NewReader(body)),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true},
	}
	if err := openapi3filter.ValidateResponse(ctx, out); err != nil {
		t.Errorf("%s: the answer does not match openapi.yaml: %v", name, err)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return
	}
	mt := route.Operation.Responses.Status(resp.StatusCode).Value.Content.Get("application/json")
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	for _, f := range undescribed("", v, mt.Schema.Value) {
		t.Errorf("%s: field %s is not described in openapi.yaml", name, f)
	}
}

// undescribed lists the paths of the object fields in v that schema s does
// not describe, following allOf, oneOf, items, prefixItems and
// additionalProperties.
func undescribed(path string, v any, s *openapi3.Schema) []string {
	// The empty schema {} allows any value, such as a file of the store
	// that another document describes.
	if s.Type == nil && len(s.Properties) == 0 && s.AdditionalProperties.Schema == nil &&
		len(s.AllOf) == 0 && len(s.OneOf) == 0 && s.Items == nil {
		return nil
	}
	var out []string
	switch v := v.(type) {
	case map[string]any:
		props := make(map[string]*openapi3.Schema)
		var extra *openapi3.Schema
		var collect func(s *openapi3.Schema)
		collect = func(s *openapi3.Schema) {
			for k, p := range s.Properties {
				props[k] = p.Value
			}
			if s.AdditionalProperties.Schema != nil {
				extra = s.AdditionalProperties.Schema.Value
			}
			for _, sub := range s.AllOf {
				collect(sub.Value)
			}
			for _, sub := range s.OneOf {
				if sub.Value.Type.Is("object") || len(sub.Value.Properties) > 0 || len(sub.Value.AllOf) > 0 {
					collect(sub.Value)
				}
			}
		}
		collect(s)
		for _, k := range slices.Sorted(maps.Keys(v)) {
			p := props[k]
			if p == nil {
				p = extra
			}
			if p == nil {
				out = append(out, path+"."+k)
				continue
			}
			out = append(out, undescribed(path+"."+k, v[k], p)...)
		}
	case []any:
		for i, x := range v {
			var items *openapi3.Schema
			switch {
			case i < len(s.PrefixItems):
				items = s.PrefixItems[i].Value
			case s.Items != nil:
				items = s.Items.Value
			default:
				for _, sub := range s.OneOf {
					if sub.Value.Type.Is("array") && sub.Value.Items != nil {
						items = sub.Value.Items.Value
					}
				}
			}
			if items != nil {
				out = append(out, undescribed(path+"."+strconv.Itoa(i), x, items)...)
			}
		}
	}
	return out
}

// profiledBundles returns a release 0.3.0 after 0.2.0 and a nightly on main
// after it, with CPU and heap profiles, a log and the source of the
// profiled function.
func profiledBundles(t *testing.T) []map[string]string {
	c3, c4 := strings.Repeat("5", 40), strings.Repeat("6", 40)
	raw := func(ns int) string {
		var b strings.Builder
		for i := range 6 {
			b.WriteString("BenchmarkPhrase/phrase-8 100 " + strconv.Itoa(ns+10*i) + " ns/op 5.00 MB/s 16 B/op 1 allocs/op\n")
		}
		return b.String()
	}
	// The environment's kernel describes the machine without changing it,
	// so the release stays on the machine of the other runs.
	release := strings.Replace(runJSON("r3", "release", "0.3.0", c3, strings.Repeat("2", 40), 5, "ok"),
		`"parent":{"tag":"v0.1.0","version":"0.1.0"`,
		`"environment":{"os":"linux","arch":"amd64","kernel":"6.8.0-1021-aws"},"parent":{"tag":"v0.2.0","version":"0.2.0"`, 1)
	nightly := strings.Replace(runJSON("n1", "nightly", "", c4, c3, 6, "ok"),
		`"parent":{"tag":"v0.1.0","version":"0.1.0"`, `"branch":"main","parent":{"tag":"v0.3.0","version":"0.3.0"`, 1)
	manifest := `{"schema":1,"benchmarks":[{"package":"pkg/a","name":"BenchmarkPhrase","output":"raw/0001.txt","status":"ok",
"profiles":{"cpu":"profiles/0001.cpu.pprof","mem":"profiles/0001.mem.pprof"}}]}`
	bundle := func(runJSON, raw string) map[string]string {
		return map[string]string{
			"run.json":                              runJSON,
			"benchmarks.json":                       manifest,
			"raw/0001.txt":                          raw,
			"log.txt":                               "2026-02-05T00:00:00Z runner start\n",
			"profiles/0001.cpu.pprof":               string(testProfile(t, "cpu", "nanoseconds")),
			"profiles/0001.mem.pprof":               string(testProfile(t, "alloc_space", "bytes")),
			"sources/example.com/m/pkg/a/a_test.go": testSource,
			"sources/example.com/m/pkg/a/phrase.go": "package a\n\nfunc match(s string) bool {\n\treturn len(s) > 3\n}\n",
		}
	}
	return []map[string]string{bundle(release, raw(1000)), bundle(nightly, raw(2000))}
}

// testProfile returns a gzipped profile with samples of one type in which
// BenchmarkPhrase calls match. A heap profile also holds inuse_space.
func testProfile(t *testing.T, sampleType, unit string) []byte {
	t.Helper()
	p := &profile.Profile{
		SampleType:    []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: sampleType, Unit: unit}},
		PeriodType:    &profile.ValueType{Type: "cpu", Unit: "nanoseconds"},
		Period:        10_000_000,
		DurationNanos: 2_000_000_000,
	}
	if sampleType != "cpu" {
		p.SampleType = append(p.SampleType, &profile.ValueType{Type: "inuse_space", Unit: "bytes"})
	}
	var locs []*profile.Location
	for i, f := range []struct {
		name, file string
		line       int64
	}{
		{"example.com/m/pkg/a.match", "example.com/m/pkg/a/phrase.go", 3},
		{"example.com/m/pkg/a.BenchmarkPhrase.func1", "example.com/m/pkg/a/a_test.go", 6},
		{"testing.(*B).runN", "testing/benchmark.go", 190},
	} {
		fn := &profile.Function{ID: uint64(i + 1), Name: f.name, SystemName: f.name, Filename: f.file, StartLine: f.line}
		p.Function = append(p.Function, fn)
		loc := &profile.Location{ID: uint64(i + 1), Address: uint64(0x1000 + i), Line: []profile.Line{{Function: fn, Line: f.line + 1}}}
		p.Location = append(p.Location, loc)
		locs = append(locs, loc)
	}
	value := func(v int64) []int64 {
		if sampleType == "cpu" {
			return []int64{1, v}
		}
		return []int64{1, v, v / 2}
	}
	p.Sample = []*profile.Sample{
		{Location: locs, Value: value(30_000_000)},
		{Location: locs[1:], Value: value(10_000_000)},
	}
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// commitBundle is a commit run of one benchmark.
func commitBundle() map[string]string {
	return map[string]string{
		"run.json":        runJSON("c1", "commit", "", strings.Repeat("7", 40), "", 7, "ok"),
		"benchmarks.json": manifest,
		"raw/0001.txt":    "BenchmarkPhrase/phrase-8 100 1000 ns/op\n",
	}
}

// bundleArchive packs files as a gzip-compressed tar archive.
func bundleArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(files[name])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(files[name])); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
