package metastore

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	coremetadef "github.com/coenddt/go-store/metadef"
)

// Error is the stable control-plane error payload.
type Error struct {
	Code    string `json:"code"`
	Message any    `json:"message"`
}

// MapError follows spec/00: 403 first, then 409, 400, 404, otherwise 500.
func MapError(err error) (int, string, any) {
	if err == nil {
		return http.StatusInternalServerError, "INTERNAL", nil
	}
	message := err.Error()
	code := hostCode(err)
	if strings.HasPrefix(message, "ERR_PERMISSION:") {
		return http.StatusForbidden, "PERMISSION", message
	}
	if code == "no_context" || strings.HasPrefix(message, "ERR_NO_CONTEXT:") {
		return http.StatusForbidden, "NO_CONTEXT", message
	}
	if code == "DUPLICATE_KEY" || code == "11000" || regexp.MustCompile(`(?i)duplicate key|UNIQUE constraint failed`).MatchString(message) {
		return http.StatusConflict, "CONFLICT", message
	}
	var bad *badRequest
	var metaDef *MetaDefError
	var coreMetaDef *coremetadef.MetaDefError
	if errors.As(err, &bad) || errors.As(err, &metaDef) || errors.As(err, &coreMetaDef) || code == "INVALID_BODY" {
		return http.StatusBadRequest, "BAD_REQUEST", message
	}
	var notFound *VersionNotFound
	if errors.As(err, &notFound) {
		return http.StatusNotFound, "NOT_FOUND", message
	}
	if code == "" {
		code = "INTERNAL"
	}
	return http.StatusInternalServerError, code, message
}

func hostCode(err error) string {
	var coder interface{ Code() string }
	if errors.As(err, &coder) {
		return coder.Code()
	}
	var legacy interface{ ErrorCode() string }
	if errors.As(err, &legacy) && legacy.ErrorCode() != "" {
		return legacy.ErrorCode()
	}
	// Node _codeOf: err.code first, err.name as the fallback protocol code.
	var named interface{ ErrorName() string }
	if errors.As(err, &named) {
		return named.ErrorName()
	}
	return ""
}

// VersionNotFound is returned after the pre-check finds no target version.
type VersionNotFound struct {
	Name    string
	Version int
}

func (e *VersionNotFound) Error() string {
	return "metadef: 版本不存在 " + e.Name + "@" + itoa(e.Version)
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	buf := make([]byte, 0, 12)
	for value > 0 {
		buf = append([]byte{byte('0' + value%10)}, buf...)
		value /= 10
	}
	if negative {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}
