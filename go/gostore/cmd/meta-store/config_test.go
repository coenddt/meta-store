package main

import (
	"strings"
	"testing"
)

func TestProcessConfigMongoContractAndExplicitSQLite(t *testing.T) {
	base := map[string]string{"META_TENANT": "t", "META_ENV": "test"}
	cfg, err := loadProcessConfig(func(key string) string {
		if key == "MONGO_URI" {
			return "mongodb://localhost:27017"
		}
		return base[key]
	})
	if err != nil || cfg.mongoURI == "" || cfg.mongoDB != "meta_store" || cfg.port != 8600 {
		t.Fatalf("mongo config=%+v err=%v", cfg, err)
	}
	cfg, err = loadProcessConfig(func(key string) string {
		if key == "META_SQLITE_DSN" {
			return "file:meta.db?cache=shared"
		}
		return base[key]
	})
	if err != nil || cfg.sqliteDSN == "" || cfg.mongoURI != "" {
		t.Fatalf("sqlite config=%+v err=%v", cfg, err)
	}
	_, err = loadProcessConfig(func(key string) string { return base[key] })
	if err == nil || !strings.Contains(err.Error(), "MONGO_URI") {
		t.Fatalf("missing database config err=%v", err)
	}
}
