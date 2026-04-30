package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"ag-patric-backend/internal/config"
	"ag-patric-backend/internal/httpapi"
	"ag-patric-backend/internal/masterdb"
	"ag-patric-backend/internal/vaultstore"
)

func main() {
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, err := openMasterDB(ctx, cfg.MasterDatabaseURL)
	if err != nil {
		log.Fatalf("master db: %v", err)
	}
	defer store.Close()

	if err := store.Migrate(ctx); err != nil {
		log.Fatalf("master migrations: %v", err)
	}

	secrets, err := vaultstore.New(cfg.VaultAddr, cfg.VaultToken)
	if err != nil {
		log.Fatalf("vault: %v", err)
	}

	server := httpapi.NewServer(cfg, store, secrets)
	log.Printf("api listening on %s", cfg.APIAddr)
	if err := http.ListenAndServe(cfg.APIAddr, server.Routes()); err != nil {
		log.Fatalf("api server: %v", err)
	}
}

func openMasterDB(ctx context.Context, dsn string) (*masterdb.Store, error) {
	var lastErr error
	for {
		store, err := masterdb.Open(ctx, dsn)
		if err == nil {
			return store, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, lastErr
		case <-time.After(2 * time.Second):
			log.Printf("waiting for master db: %v", lastErr)
		}
	}
}
