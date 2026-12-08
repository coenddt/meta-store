package metastore

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

type fakeWorkflowStore struct{ fakeDefinitionStore }

func (f *fakeWorkflowStore) PersistWorkflowDef(ctx context.Context, defn map[string]any, opts PersistOptions) (*DefinitionRow, error) {
	return f.PersistDef(ctx, defn, opts)
}
func (f *fakeWorkflowStore) ListWorkflowDefs(ctx context.Context, q ListQuery) ([]DefinitionRow, error) {
	return f.ListDefs(ctx, q)
}
func (f *fakeWorkflowStore) RollbackWorkflowTo(ctx context.Context, q RollbackQuery) (*DefinitionRow, error) {
	return f.RollbackTo(ctx, q)
}

func TestWorkflowDefinitionRoutes(t *testing.T) {
	store := &fakeWorkflowStore{}
	cfg := Config{Tenant: "t", Env: "dev", Warn: func(string) {}}
	server, err := NewServer(cfg, nil, store)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()
	rec := request(t, handler, http.MethodPost, "/meta/workflowDefs", `{"defn":{"name":"flow","steps":[]}}`)
	if rec.Code != 200 {
		t.Fatalf("publish workflow %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, handler, http.MethodGet, "/meta/workflowDefs", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"flow"`) {
		t.Fatalf("list workflow %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, handler, http.MethodPost, "/meta/workflowDefs/flow/rollback", `{"version":1}`)
	if rec.Code != 200 {
		t.Fatalf("rollback workflow %d %s", rec.Code, rec.Body.String())
	}
}

func TestMissingFamilyIsExplicit(t *testing.T) {
	server := newTestServer(t, nil, "")
	rec := request(t, server.Handler(), http.MethodGet, "/meta/defs", "")
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "SCHEMA_DEF_STORE_NOT_CONFIGURED") {
		t.Fatalf("missing store %d %s", rec.Code, rec.Body.String())
	}
}
