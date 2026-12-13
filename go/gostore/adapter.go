// Package gostore adapts metadef persistence to meta-store HTTP ports.
package gostore

import (
	"context"
	"errors"
	"strings"

	metadef "github.com/coenddt/go-store/metadef"
	metastore "github.com/coenddt/meta-store-go"
)

// SchemaAdapter implements metastore.DefinitionStore.
type SchemaAdapter struct{ Service *metadef.Service }

// PersistDef publishes one schema definition.
func (a SchemaAdapter) PersistDef(ctx context.Context, defn map[string]any, opts metastore.PersistOptions) (*metastore.DefinitionRow, error) {
	row, err := a.Service.Persist(ctx, defn, metadef.Options{Tenant: opts.Tenant, Env: opts.Env, Actor: opts.Actor})
	if err != nil {
		return nil, err
	}
	return toMetaRow(row), nil
}

// ListDefs lists schema versions in descending version order.
func (a SchemaAdapter) ListDefs(ctx context.Context, query metastore.ListQuery) ([]metastore.DefinitionRow, error) {
	rows, err := a.Service.List(ctx, toListQuery(query))
	if err != nil {
		return nil, err
	}
	return toMetaRows(rows), nil
}

// RollbackTo appends a historical schema definition as a new version.
func (a SchemaAdapter) RollbackTo(ctx context.Context, query metastore.RollbackQuery) (*metastore.DefinitionRow, error) {
	row, err := a.Service.Rollback(ctx, metadef.RollbackQuery{
		Tenant: query.Tenant, Env: query.Env, Name: query.Name,
		Version: query.Version, Actor: query.Actor,
	})
	if err != nil {
		return nil, mapRollbackError(err, query)
	}
	return toMetaRow(row), nil
}

// WorkflowAdapter implements metastore.WorkflowDefinitionStore.
type WorkflowAdapter struct{ Service *metadef.WorkflowService }

// PersistWorkflowDef publishes one workflow definition.
func (a WorkflowAdapter) PersistWorkflowDef(ctx context.Context, defn map[string]any, opts metastore.PersistOptions) (*metastore.DefinitionRow, error) {
	row, err := a.Service.PersistWorkflowDef(ctx, defn, metadef.Options{Tenant: opts.Tenant, Env: opts.Env, Actor: opts.Actor})
	if err != nil {
		return nil, err
	}
	return toMetaRow(row), nil
}

// ListWorkflowDefs lists workflow versions.
func (a WorkflowAdapter) ListWorkflowDefs(ctx context.Context, query metastore.ListQuery) ([]metastore.DefinitionRow, error) {
	rows, err := a.Service.ListWorkflowDefs(ctx, toListQuery(query))
	if err != nil {
		return nil, err
	}
	return toMetaRows(rows), nil
}

// RollbackWorkflowTo appends a historical workflow definition.
func (a WorkflowAdapter) RollbackWorkflowTo(ctx context.Context, query metastore.RollbackQuery) (*metastore.DefinitionRow, error) {
	row, err := a.Service.RollbackWorkflowTo(ctx, metadef.RollbackQuery{
		Tenant: query.Tenant, Env: query.Env, Name: query.Name,
		Version: query.Version, Actor: query.Actor,
	})
	if err != nil {
		return nil, mapRollbackError(err, query)
	}
	return toMetaRow(row), nil
}

func mapRollbackError(err error, query metastore.RollbackQuery) error {
	var metaErr *metadef.MetaDefError
	if errors.As(err, &metaErr) && strings.HasPrefix(metaErr.Error(), "metadef: 版本不存在 ") {
		return &metastore.VersionNotFound{Name: query.Name, Version: query.Version}
	}
	return err
}

func toListQuery(query metastore.ListQuery) metadef.ListQuery {
	name := ""
	if query.Name != nil {
		name = *query.Name
	}
	return metadef.ListQuery{Tenant: query.Tenant, Env: query.Env, Name: name}
}

func toMetaRows(rows []metadef.Row) []metastore.DefinitionRow {
	out := make([]metastore.DefinitionRow, 0, len(rows))
	for i := range rows {
		out = append(out, *toMetaRow(&rows[i]))
	}
	return out
}

func toMetaRow(row *metadef.Row) *metastore.DefinitionRow {
	if row == nil {
		return nil
	}
	return &metastore.DefinitionRow{
		ID: row.ID, Tenant: row.Tenant, Env: row.Env, Name: row.Name,
		Version: row.Version, Defn: row.Defn, Status: row.Status,
		CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}
