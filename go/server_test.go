package metastore

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coremetadef "github.com/coenddt/go-store/metadef"
)

func newTestServer(t *testing.T, store DefinitionStore, hook string) *Server {
	t.Helper()
	cfg := Config{Tenant: "t1", Env: "dev", ReloadHook: hook, Warn: func(string) {}}
	server, err := NewServer(cfg, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func request(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(method, path, reader))
	return rec
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("body %s: %v", rec.Body.String(), err)
	}
	return payload
}

func TestHealthListAndPublish(t *testing.T) {
	store := newFakeStore()
	server := newTestServer(t, store, "")
	handler := server.Handler()
	rec := request(t, handler, http.MethodGet, "/meta/health", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tenant":"t1"`) {
		t.Fatalf("health %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, handler, http.MethodPost, "/meta/defs", `{"defn":{"name":"User","fields":{}},"actor":"a1"}`)
	if rec.Code != 200 {
		t.Fatalf("publish %d %s", rec.Code, rec.Body.String())
	}
	payload := decodeEnvelope(t, rec)
	if payload["error"] != nil || payload["data"] == nil {
		t.Fatalf("success envelope = %#v", payload)
	}
	rec = request(t, handler, http.MethodGet, "/meta/defs?name=User", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, handler, http.MethodGet, "/meta/defs?name=%20", "")
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "BAD_REQUEST") {
		t.Fatalf("blank name %d %s", rec.Code, rec.Body.String())
	}
}

func TestPublishValidation(t *testing.T) {
	server := newTestServer(t, newFakeStore(), "")
	for _, body := range []string{`null`, `[]`, `{}`, `{"defn":{}}`, `{"defn":{"name":""}}`, `{bad`} {
		rec := request(t, server.Handler(), http.MethodPost, "/meta/defs", body)
		if rec.Code != 400 {
			t.Errorf("body %s => %d %s", body, rec.Code, rec.Body.String())
		}
	}
}

type metaNamedError struct{ name, code string }

func (e *metaNamedError) Error() string     { return "host denied" }
func (e *metaNamedError) ErrorName() string { return e.name }
func (e *metaNamedError) ErrorCode() string { return e.code }

func TestTypedPermissionNamesAndTrailingJSON(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{&metaNamedError{name: "PermissionError"}, 500, "PermissionError"},
		{&metaNamedError{name: "NoContextError"}, 500, "NoContextError"},
		{&metaNamedError{code: "no_context"}, 403, "NO_CONTEXT"},
	} {
		status, code, _ := MapError(tc.err)
		if status != tc.status || code != tc.code {
			t.Fatalf("err=%+v status=%d code=%s", tc.err, status, code)
		}
	}
	server := newTestServer(t, newFakeStore(), "")
	for _, body := range []string{
		`{"defn":{"name":"U"}} {}`,
		`{"defn":{"name":"U"}} garbage`,
	} {
		rec := request(t, server.Handler(), http.MethodPost, "/meta/defs", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("trailing body %q status=%d body=%s", body, rec.Code, rec.Body.String())
		}
	}
}

func TestRollbackPrecheckAndAppend(t *testing.T) {
	store := newFakeStore()
	server := newTestServer(t, store, "")
	handler := server.Handler()
	_ = request(t, handler, http.MethodPost, "/meta/defs", `{"defn":{"name":"User","v":1}}`)
	rec := request(t, handler, http.MethodPost, "/meta/defs/User/rollback", `{"version":99}`)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "User@99") {
		t.Fatalf("missing version %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, handler, http.MethodPost, "/meta/defs/User/rollback", `{"version":1,"actor":"a2"}`)
	if rec.Code != 200 || store.rollback != 1 {
		t.Fatalf("rollback %d %s calls=%d", rec.Code, rec.Body.String(), store.rollback)
	}
	rec = request(t, handler, http.MethodPost, "/meta/defs/User/rollback", `{}`)
	if rec.Code != 400 {
		t.Fatalf("missing version %d", rec.Code)
	}
	rec = request(t, handler, http.MethodPost, "/meta/defs/User/rollback", `{"version":1.5}`)
	if rec.Code != 400 {
		t.Fatalf("float version %d", rec.Code)
	}
}

func TestCoreMetaDefErrorAndNumericStringVersion(t *testing.T) {
	status, code, _ := MapError(fmt.Errorf("persist: %w", &coremetadef.MetaDefError{Message: "bad fields"}))
	if status != 400 || code != "BAD_REQUEST" {
		t.Fatalf("core MetaDefError status=%d code=%s", status, code)
	}
	store := newFakeStore()
	server := newTestServer(t, store, "")
	handler := server.Handler()
	_ = request(t, handler, http.MethodPost, "/meta/defs", `{"defn":{"name":"User","v":1}}`)
	rec := request(t, handler, http.MethodPost, "/meta/defs/User/rollback", `{"version":"1"}`)
	if rec.Code != 200 {
		t.Fatalf("numeric string version %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, handler, http.MethodPost, "/meta/defs/User/rollback", `{"version":"abc"}`)
	if rec.Code != 400 {
		t.Fatalf("invalid string version %d %s", rec.Code, rec.Body.String())
	}
}

func TestErrorMappingAndReloadHook(t *testing.T) {
	store := newFakeStore()
	store.errs["persist"] = errDuplicate
	server := newTestServer(t, store, "")
	rec := request(t, server.Handler(), http.MethodPost, "/meta/defs", `{"defn":{"name":"U"}}`)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "CONFLICT") {
		t.Fatalf("duplicate %d %s", rec.Code, rec.Body.String())
	}
	store.errs["persist"] = errPermission
	rec = request(t, server.Handler(), http.MethodPost, "/meta/defs", `{"defn":{"name":"U"}}`)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "PERMISSION") {
		t.Fatalf("permission %d %s", rec.Code, rec.Body.String())
	}

	var hookCalls int
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hookCalls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer hook.Close()
	store.errs["persist"] = nil
	server = newTestServer(t, store, hook.URL)
	rec = request(t, server.Handler(), http.MethodPost, "/meta/defs", `{"defn":{"name":"U"}}`)
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "ERR_RELOAD_FAILED") || hookCalls != 1 {
		t.Fatalf("hook failure %d %s calls=%d", rec.Code, rec.Body.String(), hookCalls)
	}
}

func TestConfigFailFast(t *testing.T) {
	if _, err := NewServer(Config{}, nil, nil); err == nil || !strings.Contains(err.Error(), "ERR_META_CONFIG") {
		t.Fatalf("config = %v", err)
	}
	cfg, err := LoadConfig("t", "prod", 0, "")
	if err != nil || cfg.Port != 8600 {
		t.Fatalf("load config = %#v, %v", cfg, err)
	}
	if _, err := LoadConfig("", "prod", 0, ""); err == nil {
		t.Fatal("missing tenant accepted")
	}
}
