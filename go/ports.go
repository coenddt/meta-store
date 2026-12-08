package metastore

import (
	"context"
	"net/http"
)

// DefinitionRow is one append-only definition version. Defn must be pure JSON.
type DefinitionRow struct {
	ID        string         `json:"_id,omitempty"`
	Tenant    string         `json:"tenant"`
	Env       string         `json:"env"`
	Name      string         `json:"name"`
	Version   int            `json:"version"`
	Defn      map[string]any `json:"defn"`
	Status    string         `json:"status,omitempty"`
	CreatedBy any            `json:"createdBy,omitempty"`
	CreatedAt any            `json:"createdAt,omitempty"`
	UpdatedAt any            `json:"updatedAt,omitempty"`
}

// ListQuery scopes a definition listing. Name nil means all names; a non-nil
// pointer to an empty string is rejected by the HTTP layer before this call.
type ListQuery struct {
	Tenant string
	Env    string
	Name   *string
}

// PersistOptions carries actor metadata.
type PersistOptions struct {
	Tenant string
	Env    string
	Actor  any
}

// RollbackQuery identifies a historical version without rewriting it.
type RollbackQuery struct {
	Tenant  string
	Env     string
	Name    string
	Version int
	Actor   any
}

// DefinitionStore is the schema-definition host port.
type DefinitionStore interface {
	PersistDef(ctx context.Context, defn map[string]any, opts PersistOptions) (*DefinitionRow, error)
	ListDefs(ctx context.Context, query ListQuery) ([]DefinitionRow, error)
	RollbackTo(ctx context.Context, query RollbackQuery) (*DefinitionRow, error)
}

// WorkflowDefinitionStore is the workflow-definition host port.
type WorkflowDefinitionStore interface {
	PersistWorkflowDef(ctx context.Context, defn map[string]any, opts PersistOptions) (*DefinitionRow, error)
	ListWorkflowDefs(ctx context.Context, query ListQuery) ([]DefinitionRow, error)
	RollbackWorkflowTo(ctx context.Context, query RollbackQuery) (*DefinitionRow, error)
}

// Config is a single-tenant/environment control-plane instance.
type Config struct {
	Tenant     string `json:"tenant"`
	Env        string `json:"env"`
	Port       int    `json:"port"`
	ReloadHook string `json:"reloadHook,omitempty"`
	// Warn receives the mandatory no-reload-hook warning. Defaults to log.Printf.
	Warn func(string)
	// HTTPClient is used for reload hooks; nil uses a 10s timeout client.
	HTTPClient HTTPDoer
}

// HTTPDoer is the subset of *http.Client used by reload hooks.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}
