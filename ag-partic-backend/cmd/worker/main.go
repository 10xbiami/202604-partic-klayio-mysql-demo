package main

import (
	"context"
	"log"
	"time"

	"ag-patric-backend/internal/activities"
	"ag-patric-backend/internal/config"
	"ag-patric-backend/internal/masterdb"
	"ag-patric-backend/internal/vaultstore"
	"ag-patric-backend/internal/workflows"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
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

	c, err := dialTemporal(ctx, cfg)
	if err != nil {
		log.Fatalf("temporal client: %v", err)
	}
	defer c.Close()

	acts := activities.New(cfg, store, secrets)
	w := worker.New(c, cfg.TemporalTaskQueue, worker.Options{})
	w.RegisterWorkflow(workflows.KlaviyoSyncWorkflow)
	w.RegisterActivityWithOptions(acts.MarkRunStarted, activityName("MarkRunStarted"))
	w.RegisterActivityWithOptions(acts.MarkRunCompleted, activityName("MarkRunCompleted"))
	w.RegisterActivityWithOptions(acts.MarkRunFailed, activityName("MarkRunFailed"))
	w.RegisterActivityWithOptions(acts.EnsureMySQLSchema, activityName("EnsureMySQLSchema"))
	w.RegisterActivityWithOptions(acts.FetchProfilePage, activityName("FetchProfilePage"))
	w.RegisterActivityWithOptions(acts.FetchKlaviyoProfileCount, activityName("FetchKlaviyoProfileCount"))
	w.RegisterActivityWithOptions(acts.SetRunKlaviyoTotal, activityName("SetRunKlaviyoTotal"))
	w.RegisterActivityWithOptions(acts.UpdateRunProgress, activityName("UpdateRunProgress"))
	w.RegisterActivityWithOptions(acts.UpsertProfilesBatch, activityName("UpsertProfilesBatch"))

	log.Printf("worker listening on task queue %s", cfg.TemporalTaskQueue)
	if err := w.Run(worker.InterruptCh()); err != nil {
		log.Fatalf("worker: %v", err)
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

func dialTemporal(ctx context.Context, cfg *config.Config) (client.Client, error) {
	var lastErr error
	for {
		c, err := client.Dial(client.Options{
			HostPort:  cfg.TemporalAddress,
			Namespace: cfg.TemporalNamespace,
		})
		if err == nil {
			return c, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, lastErr
		case <-time.After(2 * time.Second):
			log.Printf("waiting for temporal: %v", lastErr)
		}
	}
}

func activityName(name string) activity.RegisterOptions {
	return activity.RegisterOptions{Name: name}
}
