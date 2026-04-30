package workflows

import (
	"time"

	"ag-patric-backend/internal/activities"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// continueAsNewHistorySize triggers ContinueAsNew before hitting Temporal's ~52MB limit.
// Each page stores ~100KB of profile JSON in history; 200 pages ≈ 20MB.
const continueAsNewHistorySize = 20_000_000

type SyncRequest struct {
	UserID         string
	ProjectID      string
	PipelineID     string
	EnvironmentID  string
	ConnectionID   string
	RunID          string
	DeploymentID   string
	SyncType       string // "full" or "incremental"
	SinceTimestamp string // RFC3339; empty means full sync
	Cursor         string // non-empty on ContinueAsNew continuations
	TotalProfiles  int64  // accumulated across continuations
	TotalUpserted  int64  // accumulated across continuations
}

type SyncResult struct {
	TotalProfiles int64
	TotalUpserted int64
}

func KlaviyoSyncWorkflow(ctx workflow.Context, req SyncRequest) (SyncResult, error) {
	activityOptions := workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		HeartbeatTimeout:    30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:        time.Second,
			BackoffCoefficient:     2,
			MaximumInterval:        30 * time.Second,
			MaximumAttempts:        5,
			NonRetryableErrorTypes: []string{"KlaviyoAuth", "KlaviyoBadRequest"},
		},
	}
	ctx = workflow.WithActivityOptions(ctx, activityOptions)

	result := SyncResult{
		TotalProfiles: req.TotalProfiles,
		TotalUpserted: req.TotalUpserted,
	}

	// Only run setup activities on the first execution, not on ContinueAsNew resumptions.
	if req.Cursor == "" {
		if err := workflow.ExecuteActivity(ctx, "MarkRunStarted", req.RunID).Get(ctx, nil); err != nil {
			return result, err
		}
		if err := workflow.ExecuteActivity(ctx, "EnsureMySQLSchema", req.UserID, req.ConnectionID).Get(ctx, nil); err != nil {
			_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
			return result, err
		}

		// Fetch total count for progress tracking (non-fatal if unavailable).
		var klaviyoTotal int64
		_ = workflow.ExecuteActivity(ctx, "FetchKlaviyoProfileCount", req.UserID, req.ConnectionID, req.SinceTimestamp).Get(ctx, &klaviyoTotal)
		if klaviyoTotal > 0 {
			_ = workflow.ExecuteActivity(ctx, "SetRunKlaviyoTotal", req.RunID, klaviyoTotal).Get(ctx, nil)
		}
	}

	// Pipeline: fetch page N+1 while upserting page N to overlap I/O waits.
	cursor := req.Cursor
	var pendingUpsert workflow.Future

	drainUpsert := func() error {
		if pendingUpsert == nil {
			return nil
		}
		var upserted int64
		if err := pendingUpsert.Get(ctx, &upserted); err != nil {
			return err
		}
		result.TotalUpserted += upserted
		pendingUpsert = nil
		return nil
	}

	for {
		// ContinueAsNew before hitting the Temporal history size limit.
		if workflow.GetInfo(ctx).GetCurrentHistorySize() >= continueAsNewHistorySize {
			if err := drainUpsert(); err != nil {
				_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
				return result, err
			}
			return result, workflow.NewContinueAsNewError(ctx, KlaviyoSyncWorkflow, SyncRequest{
				UserID:         req.UserID,
				ProjectID:      req.ProjectID,
				PipelineID:     req.PipelineID,
				EnvironmentID:  req.EnvironmentID,
				ConnectionID:   req.ConnectionID,
				RunID:          req.RunID,
				DeploymentID:   req.DeploymentID,
				SyncType:       req.SyncType,
				SinceTimestamp: req.SinceTimestamp,
				Cursor:         cursor,
				TotalProfiles:  result.TotalProfiles,
				TotalUpserted:  result.TotalUpserted,
			})
		}

		fetchFuture := workflow.ExecuteActivity(ctx, "FetchProfilePage", req.UserID, req.ConnectionID, cursor, req.SinceTimestamp)

		if err := drainUpsert(); err != nil {
			_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
			return result, err
		}

		// Update progress after draining the previous upsert.
		_ = workflow.ExecuteActivity(ctx, "UpdateRunProgress", req.RunID, result.TotalProfiles, result.TotalUpserted).Get(ctx, nil)

		var page activities.FetchPageResult
		if err := fetchFuture.Get(ctx, &page); err != nil {
			_ = drainUpsert()
			_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
			return result, err
		}
		result.TotalProfiles += int64(len(page.Profiles))

		if len(page.Profiles) > 0 {
			pendingUpsert = workflow.ExecuteActivity(ctx, "UpsertProfilesBatch", req.UserID, req.ConnectionID, page.Profiles)
		}

		if page.NextCursor == "" {
			if err := drainUpsert(); err != nil {
				_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
				return result, err
			}
			break
		}
		cursor = page.NextCursor
	}

	if err := workflow.ExecuteActivity(ctx, "MarkRunCompleted", req.RunID, result.TotalProfiles, result.TotalUpserted).Get(ctx, nil); err != nil {
		return result, err
	}
	return result, nil
}
