package masterdb

import (
	"context"
	"database/sql"
	"errors"
)

func scanSyncRun(s interface {
	Scan(...interface{}) error
}) (*SyncRun, error) {
	run := &SyncRun{}
	var startedAt, completedAt sql.NullTime
	var projectID, pipelineID, environmentID, deploymentID sql.NullString
	err := s.Scan(
		&run.ID, &run.UserID, &projectID, &pipelineID, &environmentID, &run.ConnectionID, &run.WorkflowID, &run.TemporalRunID,
		&run.Status, &run.ErrorMessage, &run.TotalProfiles, &run.TotalUpserted, &run.KlaviyoTotal,
		&run.SyncType, &deploymentID, &run.CreatedAt, &startedAt, &completedAt,
	)
	if err != nil {
		return nil, err
	}
	if startedAt.Valid {
		run.StartedAt = &startedAt.Time
	}
	if completedAt.Valid {
		run.CompletedAt = &completedAt.Time
	}
	if projectID.Valid {
		run.ProjectID = projectID.String
	}
	if pipelineID.Valid {
		run.PipelineID = pipelineID.String
	}
	if environmentID.Valid {
		run.EnvironmentID = environmentID.String
	}
	if deploymentID.Valid {
		run.DeploymentID = deploymentID.String
	}
	if run.KlaviyoTotal > 0 {
		pct := float64(run.TotalUpserted) / float64(run.KlaviyoTotal) * 100
		if pct > 100 {
			pct = 100
		}
		run.ProgressPct = &pct
	}
	return run, nil
}

func scanSyncRuns(rows *sql.Rows) ([]SyncRun, error) {
	var runs []SyncRun
	for rows.Next() {
		run, err := scanSyncRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, *run)
	}
	return runs, rows.Err()
}

func (s *Store) CreateRun(ctx context.Context, userID, connectionID, workflowID, syncType, deploymentID string) (*SyncRun, error) {
	return s.CreateScopedRun(ctx, userID, "", "", "", connectionID, workflowID, syncType, deploymentID)
}

func (s *Store) CreateScopedRun(ctx context.Context, userID, projectID, pipelineID, environmentID, connectionID, workflowID, syncType, deploymentID string) (*SyncRun, error) {
	if syncType == "" {
		syncType = "full"
	}
	run := &SyncRun{
		ID:            NewID(),
		UserID:        userID,
		ProjectID:     projectID,
		PipelineID:    pipelineID,
		EnvironmentID: environmentID,
		ConnectionID:  connectionID,
		WorkflowID:    workflowID,
		SyncType:      syncType,
		DeploymentID:  deploymentID,
		Status:        "queued",
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sync_runs (id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, sync_type, deployment_id, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		run.ID, run.UserID, nullString(run.ProjectID), nullString(run.PipelineID), nullString(run.EnvironmentID),
		run.ConnectionID, run.WorkflowID, run.SyncType, nullString(run.DeploymentID), run.Status,
	)
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Store) SetRunTemporalRunID(ctx context.Context, runID, temporalRunID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sync_runs SET temporal_run_id = $2 WHERE id = $1`,
		runID, temporalRunID,
	)
	return err
}

func (s *Store) MarkRunStarted(ctx context.Context, runID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sync_runs SET status = 'running', started_at = now(), error_message = '' WHERE id = $1`,
		runID,
	)
	return err
}

func (s *Store) MarkRunCompleted(ctx context.Context, runID string, totalProfiles, totalUpserted int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sync_runs
		 SET status = 'completed', completed_at = now(), total_profiles = $2, total_upserted = $3
		 WHERE id = $1`,
		runID, totalProfiles, totalUpserted,
	)
	return err
}

func (s *Store) MarkRunFailed(ctx context.Context, runID, message string) error {
	if len(message) > 2000 {
		message = message[:2000]
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE sync_runs SET status = 'failed', completed_at = now(), error_message = $2 WHERE id = $1`,
		runID, message,
	)
	return err
}

func (s *Store) GetRun(ctx context.Context, userID, runID string) (*SyncRun, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, temporal_run_id, status, error_message,
		        total_profiles, total_upserted, klaviyo_total, sync_type, deployment_id,
		        created_at, started_at, completed_at
		 FROM sync_runs WHERE id = $1 AND user_id = $2`,
		runID, userID,
	)
	run, err := scanSyncRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return run, err
}
func (s *Store) ListRunsByConnection(ctx context.Context, userID, connectionID string, limit, offset int) ([]SyncRun, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, temporal_run_id, status, error_message,
		        total_profiles, total_upserted, klaviyo_total, sync_type, deployment_id,
		        created_at, started_at, completed_at
		 FROM sync_runs WHERE user_id = $1 AND connection_id = $2
		 ORDER BY created_at DESC LIMIT $3 OFFSET $4`,
		userID, connectionID, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSyncRuns(rows)
}

func (s *Store) GetLastSuccessfulRun(ctx context.Context, userID, connectionID string) (*SyncRun, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, temporal_run_id, status, error_message,
		        total_profiles, total_upserted, klaviyo_total, sync_type, deployment_id,
		        created_at, started_at, completed_at
		 FROM sync_runs WHERE user_id = $1 AND connection_id = $2 AND status = 'completed'
		 ORDER BY completed_at DESC LIMIT 1`,
		userID, connectionID,
	)
	run, err := scanSyncRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return run, err
}

func (s *Store) SetRunKlaviyoTotal(ctx context.Context, runID string, total int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sync_runs SET klaviyo_total = $2 WHERE id = $1`,
		runID, total,
	)
	return err
}

func (s *Store) UpdateRunProgress(ctx context.Context, runID string, totalProfiles, totalUpserted int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sync_runs SET total_profiles = $2, total_upserted = $3 WHERE id = $1`,
		runID, totalProfiles, totalUpserted,
	)
	return err
}
func (s *Store) ListRunsByDeployment(ctx context.Context, userID, deploymentID string, limit, offset int) ([]SyncRun, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, temporal_run_id, status, error_message,
		        total_profiles, total_upserted, klaviyo_total, sync_type, deployment_id,
		        created_at, started_at, completed_at
		 FROM sync_runs WHERE user_id = $1 AND deployment_id = $2
		 ORDER BY created_at DESC LIMIT $3 OFFSET $4`,
		userID, deploymentID, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSyncRuns(rows)
}

func (s *Store) ListRunsByProject(ctx context.Context, userID, projectID string, limit, offset int) ([]SyncRun, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, temporal_run_id, status, error_message,
		        total_profiles, total_upserted, klaviyo_total, sync_type, deployment_id,
		        created_at, started_at, completed_at
		 FROM sync_runs WHERE user_id = $1 AND project_id = $2
		 ORDER BY created_at DESC LIMIT $3 OFFSET $4`,
		userID, projectID, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSyncRuns(rows)
}

func (s *Store) ListRunsByEnvironment(ctx context.Context, userID, environmentID string, limit, offset int) ([]SyncRun, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, temporal_run_id, status, error_message,
		        total_profiles, total_upserted, klaviyo_total, sync_type, deployment_id,
		        created_at, started_at, completed_at
		 FROM sync_runs WHERE user_id = $1 AND environment_id = $2
		 ORDER BY created_at DESC LIMIT $3 OFFSET $4`,
		userID, environmentID, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSyncRuns(rows)
}
