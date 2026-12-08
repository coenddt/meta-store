package metastore

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Server exposes the seven meta endpoints on an http.Handler.
type Server struct {
	cfg       Config
	schemas   DefinitionStore
	workflows WorkflowDefinitionStore
}

// NewServer validates single-ns config and required stores. Either definition
// family may be nil only if its routes are not used; calls then return an
// explicit INTERNAL error instead of a nil-pointer panic.
func NewServer(cfg Config, schemas DefinitionStore, workflows WorkflowDefinitionStore) (*Server, error) {
	if strings.TrimSpace(cfg.Tenant) == "" || strings.TrimSpace(cfg.Env) == "" {
		return nil, errConfig("ERR_META_CONFIG:tenant 与 env 必填")
	}
	return &Server{cfg: cfg, schemas: schemas, workflows: workflows}, nil
}

type configError string

func (e configError) Error() string  { return string(e) }
func errConfig(message string) error { return configError(message) }

// Handler returns a mux with exact route patterns.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/meta/health", s.health)
	mux.HandleFunc("/meta/defs", s.listOrPublishSchema)
	mux.HandleFunc("/meta/defs/", s.rollbackSchema)
	mux.HandleFunc("/meta/workflowDefs", s.listOrPublishWorkflow)
	mux.HandleFunc("/meta/workflowDefs/", s.rollbackWorkflow)
	return mux
}

func sendData(w http.ResponseWriter, status int, data any) {
	w.Header().Set("content-type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func sendError(w http.ResponseWriter, err error) {
	status, code, message := MapError(err)
	w.Header().Set("content-type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "message": message}})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendError(w, methodError(r.Method))
		return
	}
	sendData(w, http.StatusOK, map[string]any{"ok": true, "tenant": s.cfg.Tenant, "env": s.cfg.Env})
}

func (s *Server) listOrPublishSchema(w http.ResponseWriter, r *http.Request) {
	s.listOrPublish(w, r, schemaFamily{s: s})
}

func (s *Server) listOrPublishWorkflow(w http.ResponseWriter, r *http.Request) {
	s.listOrPublish(w, r, workflowFamily{s: s})
}

type family interface {
	list(ctx context.Context, query ListQuery) ([]DefinitionRow, error)
	persist(ctx context.Context, defn map[string]any, opts PersistOptions) (*DefinitionRow, error)
	rollback(ctx context.Context, query RollbackQuery) (*DefinitionRow, error)
}

type schemaFamily struct{ s *Server }

func (f schemaFamily) list(ctx context.Context, q ListQuery) ([]DefinitionRow, error) {
	if f.s.schemas == nil {
		return nil, errConfig("SCHEMA_DEF_STORE_NOT_CONFIGURED")
	}
	return f.s.schemas.ListDefs(ctx, q)
}
func (f schemaFamily) persist(ctx context.Context, defn map[string]any, opts PersistOptions) (*DefinitionRow, error) {
	if f.s.schemas == nil {
		return nil, errConfig("SCHEMA_DEF_STORE_NOT_CONFIGURED")
	}
	return f.s.schemas.PersistDef(ctx, defn, opts)
}
func (f schemaFamily) rollback(ctx context.Context, q RollbackQuery) (*DefinitionRow, error) {
	if f.s.schemas == nil {
		return nil, errConfig("SCHEMA_DEF_STORE_NOT_CONFIGURED")
	}
	return f.s.schemas.RollbackTo(ctx, q)
}

type workflowFamily struct{ s *Server }

func (f workflowFamily) list(ctx context.Context, q ListQuery) ([]DefinitionRow, error) {
	if f.s.workflows == nil {
		return nil, errConfig("WORKFLOW_DEF_STORE_NOT_CONFIGURED")
	}
	return f.s.workflows.ListWorkflowDefs(ctx, q)
}
func (f workflowFamily) persist(ctx context.Context, defn map[string]any, opts PersistOptions) (*DefinitionRow, error) {
	if f.s.workflows == nil {
		return nil, errConfig("WORKFLOW_DEF_STORE_NOT_CONFIGURED")
	}
	return f.s.workflows.PersistWorkflowDef(ctx, defn, opts)
}
func (f workflowFamily) rollback(ctx context.Context, q RollbackQuery) (*DefinitionRow, error) {
	if f.s.workflows == nil {
		return nil, errConfig("WORKFLOW_DEF_STORE_NOT_CONFIGURED")
	}
	return f.s.workflows.RollbackWorkflowTo(ctx, q)
}

func (s *Server) listOrPublish(w http.ResponseWriter, r *http.Request, family family) {
	switch r.Method {
	case http.MethodGet:
		name, err := readName(r.URL)
		if err != nil {
			sendError(w, err)
			return
		}
		rows, err := family.list(r.Context(), ListQuery{Tenant: s.cfg.Tenant, Env: s.cfg.Env, Name: name})
		if err != nil {
			sendError(w, err)
			return
		}
		sendData(w, http.StatusOK, rows)
	case http.MethodPost:
		body, err := readPublishBody(r)
		if err != nil {
			sendError(w, err)
			return
		}
		row, err := family.persist(r.Context(), body.Defn, PersistOptions{Tenant: s.cfg.Tenant, Env: s.cfg.Env, Actor: body.Actor})
		if err != nil {
			sendError(w, err)
			return
		}
		if err := AfterPublish(r.Context(), s.cfg); err != nil {
			sendError(w, err)
			return
		}
		sendData(w, http.StatusOK, row)
	default:
		sendError(w, methodError(r.Method))
	}
}

func readName(u *url.URL) (*string, error) {
	values, present := u.Query()["name"]
	if !present {
		return nil, nil
	}
	raw := ""
	if len(values) > 0 {
		raw = values[0]
	}
	return ReadNameQuery(nil, true, raw)
}

func readPublishBody(r *http.Request) (PublishBody, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		return PublishBody{}, err
	}
	var body PublishBody
	if err := decodeObject(raw, &body); err != nil {
		return PublishBody{}, err
	}
	if err := ValidatePublish(body); err != nil {
		return PublishBody{}, err
	}
	return body, nil
}

func methodError(method string) error {
	return &badRequest{message: "不支持的方法: " + method}
}
