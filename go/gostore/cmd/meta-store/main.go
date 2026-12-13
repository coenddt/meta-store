// Command meta-store runs the definition control plane on MongoDB (matching
// the Node process contract) or an explicitly configured SQLite DSN.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	gostore "github.com/coenddt/go-store"
	"github.com/coenddt/go-store/metadef"
	"github.com/coenddt/go-store/mongodrivers"
	"github.com/coenddt/go-store/workflow"
	metastore "github.com/coenddt/meta-store-go"
	storeadapter "github.com/coenddt/meta-store-go/gostore"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := loadProcessConfig(environment)
	if err != nil {
		return err
	}
	if library := os.Getenv("RUST_STORE_FFI"); library != "" {
		gostore.LibraryPath = library
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var store *gostore.Store
	var mongo *mongodrivers.Source
	if cfg.mongoURI != "" {
		store, err = gostore.NewCoreStore("mongodb")
		if err != nil {
			return err
		}
		mongo, err = mongodrivers.Connect(ctx, store, cfg.mongoURI, cfg.mongoDB)
		if err != nil {
			_ = store.Close()
			return err
		}
		if err := store.RegisterSource(gostore.DefaultSource, mongo); err != nil {
			_ = mongo.Close(context.Background())
			_ = store.Close()
			return err
		}
		if err := metadef.RegisterSchemaAndWorkflowBuiltins(store); err != nil {
			_ = mongo.Close(context.Background())
			_ = store.Close()
			return err
		}
	} else {
		store, err = gostore.Open(cfg.sqliteDSN)
		if err != nil {
			return err
		}
		if err := metadef.EnsureSchemaAndWorkflowBuiltins(store); err != nil {
			_ = store.Close()
			return err
		}
	}
	defer store.Close()
	if mongo != nil {
		defer mongo.Close(context.Background())
	}

	schemas, err := metadef.NewService(store, metadef.KindSchema, nil)
	if err != nil {
		return err
	}
	registry := workflow.NewRegistry(store, nil)
	workflows, err := metadef.NewWorkflowService(store, registry.Replace)
	if err != nil {
		return err
	}
	httpConfig, err := metastore.LoadConfig(cfg.tenant, cfg.env, cfg.port, cfg.reloadHook)
	if err != nil {
		return err
	}
	server, err := metastore.NewServer(httpConfig,
		storeadapter.SchemaAdapter{Service: schemas},
		storeadapter.WorkflowAdapter{Service: workflows})
	if err != nil {
		return err
	}
	listener, err := metastore.Listen(server, cfg.port)
	if err != nil {
		return err
	}
	log.Printf("meta-store listening on %s tenant=%s env=%s", listener.Addr(), cfg.tenant, cfg.env)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	return listener.Close(shutdownCtx)
}
