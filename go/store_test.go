package metastore

import (
	"context"
	"errors"
	"sync"
)

type fakeDefinitionStore struct {
	mu       sync.Mutex
	rows     []DefinitionRow
	persist  int
	rollback int
	errs     map[string]error
}

func newFakeStore() *fakeDefinitionStore {
	return &fakeDefinitionStore{errs: map[string]error{}}
}

func (f *fakeDefinitionStore) PersistDef(_ context.Context, defn map[string]any, opts PersistOptions) (*DefinitionRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.persist++
	if err := f.errs["persist"]; err != nil {
		return nil, err
	}
	row := &DefinitionRow{Tenant: opts.Tenant, Env: opts.Env, Name: defn["name"].(string), Version: len(f.rows) + 1, Defn: defn, CreatedBy: opts.Actor}
	f.rows = append(f.rows, *row)
	return row, nil
}

func (f *fakeDefinitionStore) ListDefs(_ context.Context, query ListQuery) ([]DefinitionRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.errs["list"]; err != nil {
		return nil, err
	}
	out := make([]DefinitionRow, 0)
	for _, row := range f.rows {
		if query.Name != nil && row.Name != *query.Name {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

func (f *fakeDefinitionStore) RollbackTo(_ context.Context, query RollbackQuery) (*DefinitionRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rollback++
	if err := f.errs["rollback"]; err != nil {
		return nil, err
	}
	for _, row := range f.rows {
		if row.Name == query.Name && row.Version == query.Version {
			next := row
			next.Version = len(f.rows) + 1
			next.CreatedBy = query.Actor
			f.rows = append(f.rows, next)
			return &next, nil
		}
	}
	return nil, &VersionNotFound{Name: query.Name, Version: query.Version}
}

type codedError struct{ code, msg string }

func (e *codedError) Error() string { return e.msg }
func (e *codedError) Code() string  { return e.code }

var errDuplicate = &codedError{code: "DUPLICATE_KEY", msg: "duplicate key"}
var errPermission = errors.New("ERR_PERMISSION:denied")
