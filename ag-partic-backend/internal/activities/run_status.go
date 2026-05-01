package activities

import "context"

func (a *Activities) MarkRunStarted(ctx context.Context, runID string) error {
	return a.postWorkerStatus(ctx, runID, "started", nil)
}

func (a *Activities) MarkRunCompleted(ctx context.Context, runID string, totalProfiles, totalUpserted int64) error {
	return a.postWorkerStatus(ctx, runID, "completed", map[string]interface{}{
		"total_profiles": totalProfiles,
		"total_upserted": totalUpserted,
	})
}

func (a *Activities) MarkRunFailed(ctx context.Context, runID, message string) error {
	return a.postWorkerStatus(ctx, runID, "failed", map[string]interface{}{"error": message})
}
func (a *Activities) SetRunKlaviyoTotal(ctx context.Context, runID string, total int64) error {
	return a.postWorkerStatus(ctx, runID, "klaviyo-total", map[string]interface{}{"total": total})
}

func (a *Activities) UpdateRunProgress(ctx context.Context, runID string, totalProfiles, totalUpserted int64) error {
	return a.postWorkerStatus(ctx, runID, "progress", map[string]interface{}{
		"total_profiles": totalProfiles,
		"total_upserted": totalUpserted,
	})
}
