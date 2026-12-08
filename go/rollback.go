package metastore

import (
	"io"
	"net/http"
	"net/url"
	"strings"
)

func (s *Server) rollbackSchema(w http.ResponseWriter, r *http.Request) {
	s.rollback(w, r, schemaFamily{s: s}, "/meta/defs/")
}

func (s *Server) rollbackWorkflow(w http.ResponseWriter, r *http.Request) {
	s.rollback(w, r, workflowFamily{s: s}, "/meta/workflowDefs/")
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request, family family, prefix string) {
	if r.Method != http.MethodPost {
		sendError(w, methodError(r.Method))
		return
	}
	name, ok := rollbackName(r.URL.Path, prefix)
	if !ok {
		http.NotFound(w, r)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		sendError(w, err)
		return
	}
	var body RollbackBody
	if err := decodeObject(raw, &body); err != nil {
		sendError(w, err)
		return
	}
	version, err := ValidateRollback(body)
	if err != nil {
		sendError(w, err)
		return
	}
	history, err := family.list(r.Context(), ListQuery{Tenant: s.cfg.Tenant, Env: s.cfg.Env, Name: &name})
	if err != nil {
		sendError(w, err)
		return
	}
	found := false
	for _, row := range history {
		if row.Version == version {
			found = true
			break
		}
	}
	if !found {
		sendError(w, &VersionNotFound{Name: name, Version: version})
		return
	}
	row, err := family.rollback(r.Context(), RollbackQuery{
		Tenant: s.cfg.Tenant, Env: s.cfg.Env, Name: name, Version: version, Actor: body.Actor,
	})
	if err != nil {
		sendError(w, err)
		return
	}
	if err := AfterPublish(r.Context(), s.cfg); err != nil {
		sendError(w, err)
		return
	}
	sendData(w, http.StatusOK, row)
}

func rollbackName(path, prefix string) (string, bool) {
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[1] != "rollback" || parts[0] == "" {
		return "", false
	}
	name, err := url.PathUnescape(parts[0])
	if err != nil {
		return "", false
	}
	return name, true
}
