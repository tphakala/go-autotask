package autotasktest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	autotask "github.com/tphakala/go-autotask"
)

// defaultPageSize is the default maximum number of items per page.
const defaultPageSize = 500

// RecordedRequest captures details of an HTTP request for test assertions.
type RecordedRequest struct {
	Method  string
	Path    string
	Headers http.Header
	Body    []byte
}

// TestServer is a validating mock Autotask REST API server for testing.
type TestServer struct {
	*httptest.Server
	mu       sync.Mutex
	entities map[string]*entityStore
	// childRoutes maps "Parent/Segment" to the store name WithChildEntity
	// registered for that child URL.
	childRoutes map[string]string
	// childOnlySegments maps a child segment to the "Parent/Segment" routes that
	// WithChildOnlyWrites allows for it.
	childOnlySegments map[string]map[string]bool
	auth              authConfig
	requests          []RecordedRequest
	opts              serverOptions
	t                 testing.TB
}

type authConfig struct {
	username        string
	secret          string
	integrationCode string
}

type serverOptions struct {
	pageSize   int
	latency    time.Duration
	errorRules []errorRule
	metadata   map[string]*entityMetadata
	zoneInfo   *zoneConfig
}

// errorRule is a canned response for requests matching method and pathSuffix.
// It answers with the JSON error envelope, or with raw when raw is set.
type errorRule struct {
	method     string
	pathSuffix string
	status     int
	errors     []string
	headers    map[string]string // extra headers to set on error response (e.g., Retry-After)
	raw        *rawResponse
	limit      int // maximum number of requests the rule answers; 0 means unlimited
	hits       int // requests answered so far; guarded by TestServer.mu
}

// rawResponse is a fixed response body sent as is.
type rawResponse struct {
	contentType string
	body        string
}

type zoneConfig struct {
	name string
	url  string
}

type entityMetadata struct {
	info   *EntityInfoResponse
	fields []FieldInfoResponse
	udfs   []UDFInfoResponse
}

// EntityInfoResponse is exported for use with WithEntityMetadata.
type EntityInfoResponse struct {
	Name                 string `json:"name"`
	CanCreate            bool   `json:"canCreate"`
	CanUpdate            bool   `json:"canUpdate"`
	CanDelete            bool   `json:"canDelete"`
	CanQuery             bool   `json:"canQuery"`
	HasUserDefinedFields bool   `json:"hasUserDefinedFields"`
}

// FieldInfoResponse is exported for use with WithEntityMetadata.
type FieldInfoResponse struct {
	Name                string `json:"name"`
	Label               string `json:"label"`
	DataType            string `json:"dataType"`
	Length              int    `json:"length,omitempty"`
	IsRequired          bool   `json:"isRequired"`
	IsReadOnly          bool   `json:"isReadOnly"`
	IsQueryable         bool   `json:"isQueryable"`
	IsPickList          bool   `json:"isPickList"`
	IsReference         bool   `json:"isReference"`
	ReferenceEntityType string `json:"referenceEntityType,omitempty"`
}

// UDFInfoResponse is exported for use with WithEntityMetadata.
type UDFInfoResponse struct {
	Name           string                  `json:"name"`
	Label          string                  `json:"label"`
	DataType       string                  `json:"dataType"`
	Length         int                     `json:"length,omitempty"`
	IsRequired     bool                    `json:"isRequired"`
	IsPickList     bool                    `json:"isPickList"`
	PickListValues []PickListValueResponse `json:"picklistValues,omitempty"`
}

// PickListValueResponse is exported for use with WithEntityMetadata.
type PickListValueResponse struct {
	Value     string `json:"value"`
	Label     string `json:"label"`
	IsActive  bool   `json:"isActive"`
	SortOrder int    `json:"sortOrder,omitempty"`
}

// NewServer creates a new TestServer and a Client pointed at it.
// The server is cleaned up automatically when the test finishes.
func NewServer(tb testing.TB, opts ...ServerOption) (*TestServer, *autotask.Client) {
	tb.Helper()
	ts := &TestServer{
		entities:          make(map[string]*entityStore),
		childRoutes:       make(map[string]string),
		childOnlySegments: make(map[string]map[string]bool),
		auth: authConfig{
			username:        "test-user",
			secret:          "test-secret",
			integrationCode: "test-code",
		},
		opts: serverOptions{
			pageSize: defaultPageSize,
			metadata: make(map[string]*entityMetadata),
		},
		t: tb,
	}
	for _, opt := range opts {
		opt(ts)
	}
	ts.Server = httptest.NewServer(ts.handler())
	tb.Cleanup(ts.Close)

	auth := autotask.AuthConfig{
		Username:        ts.auth.username,
		Secret:          ts.auth.secret,
		IntegrationCode: ts.auth.integrationCode,
	}
	client, err := autotask.NewClient(tb.Context(), auth, autotask.WithBaseURL(ts.URL))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = client.Close() })
	return ts, client
}

// Requests returns all recorded requests.
func (ts *TestServer) Requests() []RecordedRequest {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	cp := make([]RecordedRequest, len(ts.requests))
	copy(cp, ts.requests)
	return cp
}

// LastRequest returns the most recent recorded request.
func (ts *TestServer) LastRequest() RecordedRequest {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if len(ts.requests) == 0 {
		ts.t.Fatal("no requests recorded")
	}
	return ts.requests[len(ts.requests)-1]
}

// RequestCount returns the number of recorded requests.
func (ts *TestServer) RequestCount() int {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return len(ts.requests)
}

func (ts *TestServer) recordRequest(r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	// Replace body so handlers can still read it.
	r.Body = io.NopCloser(strings.NewReader(string(body)))
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.requests = append(ts.requests, RecordedRequest{
		Method:  r.Method,
		Path:    r.URL.Path,
		Headers: r.Header.Clone(),
		Body:    body,
	})
}

func (ts *TestServer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.recordRequest(r)

		if ts.opts.latency > 0 {
			time.Sleep(ts.opts.latency)
		}

		// Check for error injection rules.
		if rule, ok := ts.matchRule(r); ok {
			for k, v := range rule.headers {
				w.Header().Set(k, v)
			}
			if rule.raw != nil {
				writeRawResponse(w, rule.status, *rule.raw)
				return
			}
			writeErrorResponse(w, rule.status, rule.errors)
			return
		}

		w.Header().Set("Content-Type", "application/json")

		// The client sends no credentials for zone discovery (discoverZone), so
		// the two discovery GETs are answered before the auth check.
		if r.Method == http.MethodGet {
			switch {
			case isZoneInfoPath(r.URL.Path):
				ts.handleZoneInfo(w, r)
				return
			case r.URL.Path == "/atservicesrest/versioninformation":
				ts.handleVersionInfo(w, r)
				return
			}
		}

		// Validate auth headers.
		if err := ts.validateAuth(r); err != nil {
			writeErrorResponse(w, http.StatusUnauthorized, []string{err.Error()})
			return
		}

		ts.route(w, r)
	})
}

// isZoneInfoPath reports whether path is /atservicesrest/<version>/zoneInformation,
// the zone request discoverZone sends to the server root.
func isZoneInfoPath(path string) bool {
	version, ok := strings.CutPrefix(path, "/atservicesrest/")
	if !ok {
		return false
	}
	version, ok = strings.CutSuffix(version, "/zoneInformation")
	return ok && version != "" && !strings.Contains(version, "/")
}

// matchRule returns a copy of the first rule that matches r and still has
// requests left, and counts the request against it. A rule that has answered
// its limit no longer matches, so later rules and the normal handler apply.
func (ts *TestServer) matchRule(r *http.Request) (errorRule, bool) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for i := range ts.opts.errorRules {
		rule := &ts.opts.errorRules[i]
		if rule.method != "" && r.Method != rule.method {
			continue
		}
		if !strings.HasSuffix(r.URL.Path, rule.pathSuffix) {
			continue
		}
		if rule.limit > 0 && rule.hits >= rule.limit {
			continue
		}
		rule.hits++
		return *rule, true
	}
	return errorRule{}, false
}

func (ts *TestServer) route(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Threshold info.
	if strings.HasSuffix(path, "/ThresholdInformation") {
		ts.handleThresholdInfo(w, r)
		return
	}

	// Entity metadata.
	if strings.HasSuffix(path, entityFieldsSuffix) {
		ts.handleEntityFields(w, r)
		return
	}
	if strings.HasSuffix(path, entityUDFsSuffix) {
		ts.handleEntityUDFs(w, r)
		return
	}
	if strings.HasSuffix(path, entityInfoSuffix) {
		ts.handleEntityInfo(w, r)
		return
	}

	// CRUD operations: extract entity name from path.
	// Paths: /v1.0/{entity}/{id}, /v1.0/{entity}/query, /v1.0/{entity}/query/count,
	//        /v1.0/{entity}, /v1.0/{parent}/{parentID}/{child}/...
	switch r.Method {
	case http.MethodGet:
		ts.handleGet(w, r)
	case http.MethodPost:
		switch {
		case strings.HasSuffix(path, "/query/count"):
			ts.handleCount(w, r)
		case strings.HasSuffix(path, "/query"):
			ts.handleQuery(w, r)
		default:
			ts.handleCreate(w, r)
		}
	case http.MethodPatch:
		ts.handleUpdate(w, r)
	case http.MethodDelete:
		ts.handleDelete(w, r)
	default:
		writeErrorResponse(w, http.StatusMethodNotAllowed, []string{"Method not allowed"})
	}
}

func writeErrorResponse(w http.ResponseWriter, status int, errors []string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": errors}) //nolint:errchkjson // test helper
}

func writeRawResponse(w http.ResponseWriter, status int, raw rawResponse) {
	if raw.contentType == "" {
		// A nil value stops net/http from sniffing a Content-Type.
		w.Header()["Content-Type"] = nil
	} else {
		w.Header().Set("Content-Type", raw.contentType)
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, raw.body)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v) //nolint:errchkjson // test helper
}
