package metastore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// MetaDefError marks host-level definition validation failures as HTTP 400.
type MetaDefError struct {
	Message string
	Cause   error
}

func (e *MetaDefError) Error() string { return e.Message }
func (e *MetaDefError) Unwrap() error { return e.Cause }

// PublishBody is the shared publish request.
type PublishBody struct {
	Defn  map[string]any `json:"defn"`
	Actor any            `json:"actor"`
}

// RollbackBody is the shared rollback request. Version is a pointer so a
// missing/null version is distinguishable from zero.
type RollbackBody struct {
	Version    *float64 `json:"version"`
	Actor      any      `json:"actor"`
	versionRaw json.RawMessage
}

func (b *RollbackBody) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	var actor any
	if raw, ok := fields["actor"]; ok {
		if err := json.Unmarshal(raw, &actor); err != nil {
			return err
		}
	}
	decoded := RollbackBody{Actor: actor, versionRaw: fields["version"]}
	if raw := fields["version"]; len(raw) > 0 && string(bytes.TrimSpace(raw)) != "null" {
		var number float64
		if err := json.Unmarshal(raw, &number); err == nil {
			decoded.Version = &number
		}
	}
	*b = decoded
	return nil
}

func decodeObject(raw []byte, target any) error {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return &badRequest{message: "请求体须为 JSON 对象 {defn, actor?}"}
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return &badRequest{message: "请求体须为 JSON 对象: " + err.Error()}
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return &badRequest{message: "请求体必须是单个 JSON 对象，且其后不允许追加内容"}
	}
	return nil
}

func readBody(r *http.Request) ([]byte, error) {
	// meta-store/spec does not define a body-size cap; Node buffers the complete
	// request. Do not truncate a large valid definition at an invented limit.
	return io.ReadAll(r.Body)
}

type badRequest struct{ message string }

func (e *badRequest) Error() string { return "INVALID_BODY:" + e.message }

// ValidatePublish validates the outer shape and defn.name. Go JSON cannot
// represent JavaScript functions, so containsFunction only detects explicit
// non-JSON markers and unsupported host values before persistence.
func ValidatePublish(body PublishBody) error {
	if body.Defn == nil {
		return &badRequest{message: "缺 defn 或 defn.name（非空字符串）"}
	}
	name, ok := body.Defn["name"].(string)
	if !ok || name == "" {
		return &badRequest{message: "缺 defn 或 defn.name（非空字符串）"}
	}
	if err := ensureJSONValue(body.Defn, map[string]bool{}); err != nil {
		return &badRequest{message: err.Error()}
	}
	return nil
}

func ensureJSONValue(value any, seen map[string]bool) error {
	switch typed := value.(type) {
	case nil, string, bool, json.Number, float64, int, int64:
		return nil
	case map[string]any:
		for key, child := range typed {
			if err := ensureJSONValue(child, seen); err != nil {
				return fmt.Errorf("defn.%s 不可持久化: %w", key, err)
			}
		}
		return nil
	case []any:
		for _, child := range typed {
			if err := ensureJSONValue(child, seen); err != nil {
				return fmt.Errorf("defn 含不可持久化数组值: %w", err)
			}
		}
		return nil
	default:
		return fmt.Errorf("含函数值或非 JSON 类型 %T（计算列/回调请写 fnRef 字符串）", value)
	}
}

// ValidateRollback requires an integer version. JSON numbers are decoded as
// float64 by the public helper; non-integral values are rejected explicitly.
func ValidateRollback(body RollbackBody) (int, error) {
	if len(body.versionRaw) > 0 {
		raw := strings.TrimSpace(string(body.versionRaw))
		if raw == "null" {
			return 0, &badRequest{message: "缺 version"}
		}
		var value any
		decoder := json.NewDecoder(strings.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return 0, &badRequest{message: "version 须为整数"}
		}
		switch typed := value.(type) {
		case json.Number:
			parsed, err := strconv.ParseFloat(typed.String(), 64)
			if err != nil {
				return 0, &badRequest{message: fmt.Sprintf("version 须为整数，收到 %s", raw)}
			}
			return validateVersionFloat(parsed, raw)
		case string:
			parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
			if err != nil || strings.TrimSpace(typed) == "" {
				return 0, &badRequest{message: fmt.Sprintf("version 须为整数，收到 %s", typed)}
			}
			return validateVersionFloat(parsed, typed)
		default:
			return 0, &badRequest{message: fmt.Sprintf("version 须为整数，收到 %v", value)}
		}
	}
	if body.Version == nil {
		return 0, &badRequest{message: "缺 version"}
	}
	return validateVersionFloat(*body.Version, fmt.Sprintf("%v", *body.Version))
}

func validateVersionFloat(version float64, display any) (int, error) {
	if math.IsNaN(version) || math.IsInf(version, 0) || math.Trunc(version) != version ||
		version < math.MinInt || version > math.MaxInt {
		return 0, &badRequest{message: fmt.Sprintf("version 须为整数，收到 %v", display)}
	}
	return int(version), nil
}

// ReadNameQuery distinguishes an absent name from a present-but-blank name.
func ReadNameQuery(values map[string][]string, present bool, raw string) (*string, error) {
	if !present {
		return nil, nil
	}
	if strings.TrimSpace(raw) == "" {
		return nil, &badRequest{message: "name 参数不得为空（缺省表示列出全部定义）"}
	}
	return &raw, nil
}
