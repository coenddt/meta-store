package gostore

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	gostore "github.com/coenddt/go-store"
	metadef "github.com/coenddt/go-store/metadef"
	metastore "github.com/coenddt/meta-store-go"
)

func TestHTTPDefinitionPublishListRollbackWithSQLite(t *testing.T) {
	store, err := gostore.Open("sqlite::memory:")
	if err != nil {
		t.Skipf("[环境依赖] go-store FFI/SQLite 不可用: %v", err)
	}
	defer store.Close()
	if err := metadef.EnsureBuiltins(store, metadef.KindSchema); err != nil {
		t.Fatal(err)
	}
	if err := metadef.EnsureBuiltins(store, metadef.KindWorkflow); err != nil {
		t.Fatal(err)
	}
	schemas, err := metadef.NewService(store, metadef.KindSchema, nil)
	if err != nil {
		t.Fatal(err)
	}
	workflows, err := metadef.NewWorkflowService(store, func(defn map[string]any) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	server, err := metastore.NewServer(metastore.Config{
		Tenant: "t1", Env: "test", Warn: func(string) {},
	}, SchemaAdapter{Service: schemas}, WorkflowAdapter{Service: workflows})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()
	defn := map[string]any{
		"name": "User", "collection": "User", "idPrefix": "u",
		"fields": map[string]any{"name": map[string]any{"type": "string"}},
	}
	first := requestJSON(t, handler, http.MethodPost, "/meta/defs", map[string]any{"defn": defn, "actor": "tester"}, http.StatusOK)
	if first["version"].(float64) != 1 {
		t.Fatalf("first response = %+v", first)
	}
	defn["fields"].(map[string]any)["age"] = map[string]any{"type": "number"}
	second := requestJSON(t, handler, http.MethodPost, "/meta/defs", map[string]any{"defn": defn}, http.StatusOK)
	if second["version"].(float64) != 2 {
		t.Fatalf("second response = %+v", second)
	}
	listResponse := requestRaw(t, handler, http.MethodGet, "/meta/defs?name=User", nil)
	if listResponse.Status != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listResponse.Status, listResponse.Body)
	}
	rows, ok := listResponse.Data.([]any)
	if !ok {
		t.Fatalf("list data = %T, want array", listResponse.Data)
	}
	if len(rows) != 2 || rows[0].(map[string]any)["version"].(float64) != 2 {
		t.Fatalf("list = %+v", listResponse.Data)
	}
	rolled := requestJSON(t, handler, http.MethodPost, "/meta/defs/User/rollback", map[string]any{"version": 1}, http.StatusOK)
	if rolled["version"].(float64) != 3 {
		t.Fatalf("rollback response = %+v", rolled)
	}
	missing := requestRaw(t, handler, http.MethodPost, "/meta/defs/User/rollback", map[string]any{"version": 99})
	if missing.Code != "NOT_FOUND" || missing.Status != http.StatusNotFound {
		t.Fatalf("missing version status=%d code=%s body=%s", missing.Status, missing.Code, missing.Body)
	}
}

type apiResponse struct {
	Status int
	Body   string
	Code   string
	Data   any
}

func requestJSON(t *testing.T, handler http.Handler, method, path string, body any, wantStatus int) map[string]any {
	t.Helper()
	response := requestRaw(t, handler, method, path, body)
	if response.Status != wantStatus {
		t.Fatalf("%s %s status=%d want=%d body=%s", method, path, response.Status, wantStatus, response.Body)
	}
	return response.Data.(map[string]any)
}

func requestRaw(t *testing.T, handler http.Handler, method, path string, body any) apiResponse {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		encoded, _ := json.Marshal(body)
		reader = bytes.NewReader(encoded)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("content-type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	out := apiResponse{Status: rec.Code, Body: rec.Body.String()}
	var envelope struct {
		Data  any `json:"data"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &envelope)
	out.Data = envelope.Data
	out.Code = envelope.Error.Code
	return out
}

var _ metastore.DefinitionStore = SchemaAdapter{}
var _ metastore.WorkflowDefinitionStore = WorkflowAdapter{}
