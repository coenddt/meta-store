package metastore

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// AfterPublish warns when no reload hook is configured and fails explicitly
// when a configured hook returns non-2xx. It never retries automatically.
func AfterPublish(ctx context.Context, cfg Config) error {
	if cfg.ReloadHook == "" {
		warn := cfg.Warn
		if warn == nil {
			warn = func(message string) { log.Print(message) }
		}
		warn("meta-store: 未配置 META_RELOAD_HOOK，新定义对协议面不可见（需手动重装配）")
		return nil
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.ReloadHook, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("ERR_RELOAD_FAILED: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("ERR_RELOAD_FAILED: %d", response.StatusCode)
	}
	return nil
}

// LoadConfig validates environment-style values without reading the process
// environment unless LoadConfigFromEnv is called.
func LoadConfig(tenant, env string, port int, reloadHook string) (Config, error) {
	if strings.TrimSpace(tenant) == "" || strings.TrimSpace(env) == "" {
		return Config{}, fmt.Errorf("ERR_META_CONFIG:META_TENANT 与 META_ENV 必填（禁默认值兜底）")
	}
	if port == 0 {
		port = 8600
	}
	return Config{Tenant: tenant, Env: env, Port: port, ReloadHook: reloadHook}, nil
}
