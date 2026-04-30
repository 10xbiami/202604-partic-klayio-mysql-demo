package activities

import "context"

func (a *Activities) MarkRunStarted(ctx context.Context, runID string) error {
	return a.store.MarkRunStarted(ctx, runID)
}

func (a *Activities) MarkRunCompleted(ctx context.Context, runID string, totalProfiles, totalUpserted int64) error {
	return a.store.MarkRunCompleted(ctx, runID, totalProfiles, totalUpserted)
}

func (a *Activities) MarkRunFailed(ctx context.Context, runID, message string) error {
	return a.store.MarkRunFailed(ctx, runID, message)
}
func (a *Activities) SetRunKlaviyoTotal(ctx context.Context, runID string, total int64) error {
	return a.store.SetRunKlaviyoTotal(ctx, runID, total)
}

func (a *Activities) UpdateRunProgress(ctx context.Context, runID string, totalProfiles, totalUpserted int64) error {
	return a.store.UpdateRunProgress(ctx, runID, totalProfiles, totalUpserted)
}
