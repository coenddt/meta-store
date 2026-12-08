package metastore

import (
	"encoding/json"
	"fmt"
	"math"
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
	Version *float64 `json:"version"`
	Actor   any      `json:"actor"`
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
	return nil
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
	if body.Version == nil {
		return 0, &badRequest{message: "缺 version"}
	}
	version := *body.Version
	if math.Trunc(version) != version || version < math.MinInt || version > math.MaxInt {
		return 0, &badRequest{message: fmt.Sprintf("version 须为整数，收到 %v", version)}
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
