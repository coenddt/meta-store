package main

import (
	"fmt"
	"os"
	"strconv"
)

type processConfig struct {
	tenant     string
	env        string
	port       int
	reloadHook string
	mongoURI   string
	mongoDB    string
	sqliteDSN  string
}

func loadProcessConfig(getenv func(string) string) (processConfig, error) {
	cfg := processConfig{
		tenant: getenv("META_TENANT"), env: getenv("META_ENV"),
		port: 8600, reloadHook: getenv("META_RELOAD_HOOK"),
		mongoURI: getenv("MONGO_URI"), mongoDB: getenv("META_DB"),
		sqliteDSN: getenv("META_SQLITE_DSN"),
	}
	if cfg.tenant == "" || cfg.env == "" {
		return cfg, fmt.Errorf("ERR_META_CONFIG: META_TENANT 与 META_ENV 必填（禁默认值）")
	}
	if cfg.mongoURI == "" && cfg.sqliteDSN == "" {
		return cfg, fmt.Errorf("ERR_META_CONFIG: MONGO_URI 或 META_SQLITE_DSN 必填（禁止隐式数据库）")
	}
	if cfg.mongoDB == "" {
		cfg.mongoDB = "meta_store"
	}
	if raw := getenv("META_PORT"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return cfg, fmt.Errorf("META_PORT 非法: %w", err)
		}
		cfg.port = parsed
	}
	return cfg, nil
}

func environment(key string) string { return os.Getenv(key) }
