package masterdb

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) CreateDeployment(ctx context.Context, dep Deployment) (*Deployment, error) {
	if dep.ID == "" {
		dep.ID = NewID()
	}
	if dep.Version == 0 && dep.ProjectID != "" && dep.PipelineID != "" && dep.EnvironmentID != "" {
		if err := s.db.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(version), 0) + 1
			 FROM deployments
			 WHERE user_id = $1 AND project_id = $2 AND pipeline_id = $3 AND environment_id = $4`,
			dep.UserID, dep.ProjectID, dep.PipelineID, dep.EnvironmentID,
		).Scan(&dep.Version); err != nil {
			return nil, err
		}
	}
	if dep.Version == 0 {
		dep.Version = 1
	}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO deployments (id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING created_at`,
		dep.ID, dep.UserID, nullString(dep.ProjectID), nullString(dep.PipelineID), nullString(dep.EnvironmentID),
		dep.ConnectionID, dep.Name, dep.Version, dep.APIKeyHash,
	).Scan(&dep.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &dep, nil
}

func scanDeployment(s interface {
	Scan(...interface{}) error
}, dep *Deployment) error {
	var projectID, pipelineID, environmentID sql.NullString
	err := s.Scan(
		&dep.ID, &dep.UserID, &projectID, &pipelineID, &environmentID,
		&dep.ConnectionID, &dep.Name, &dep.Version, &dep.APIKeyHash, &dep.CreatedAt,
	)
	if err != nil {
		return err
	}
	if projectID.Valid {
		dep.ProjectID = projectID.String
	}
	if pipelineID.Valid {
		dep.PipelineID = pipelineID.String
	}
	if environmentID.Valid {
		dep.EnvironmentID = environmentID.String
	}
	return nil
}

func (s *Store) GetDeploymentByAPIKeyHash(ctx context.Context, hash string) (*Deployment, error) {
	dep := &Deployment{}
	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash, created_at
		 FROM deployments WHERE api_key_hash = $1`,
		hash,
	)
	err := scanDeployment(row, dep)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return dep, err
}

func (s *Store) ListDeployments(ctx context.Context, userID string) ([]Deployment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash, created_at
		 FROM deployments WHERE user_id = $1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var deps []Deployment
	for rows.Next() {
		var d Deployment
		if err := scanDeployment(rows, &d); err != nil {
			return nil, err
		}
		deps = append(deps, d)
	}
	return deps, rows.Err()
}

func (s *Store) ListProjectDeployments(ctx context.Context, userID, projectID string) ([]Deployment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash, created_at
		 FROM deployments WHERE user_id = $1 AND project_id = $2 ORDER BY created_at DESC`,
		userID, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var deps []Deployment
	for rows.Next() {
		var d Deployment
		if err := scanDeployment(rows, &d); err != nil {
			return nil, err
		}
		deps = append(deps, d)
	}
	return deps, rows.Err()
}

func (s *Store) GetDeployment(ctx context.Context, userID, deploymentID string) (*Deployment, error) {
	dep := &Deployment{}
	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash, created_at
		 FROM deployments WHERE id = $1 AND user_id = $2`,
		deploymentID, userID,
	)
	err := scanDeployment(row, dep)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return dep, err
}

func (s *Store) ListEnvironmentDeployments(ctx context.Context, userID, environmentID string) ([]Deployment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash, created_at
		 FROM deployments WHERE user_id = $1 AND environment_id = $2 ORDER BY version DESC, created_at DESC`,
		userID, environmentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var deps []Deployment
	for rows.Next() {
		var d Deployment
		if err := scanDeployment(rows, &d); err != nil {
			return nil, err
		}
		deps = append(deps, d)
	}
	return deps, rows.Err()
}

func (s *Store) ListPipelineEnvironmentDeployments(ctx context.Context, userID, pipelineID, environmentID string) ([]Deployment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash, created_at
		 FROM deployments
		 WHERE user_id = $1 AND pipeline_id = $2 AND environment_id = $3
		 ORDER BY version DESC, created_at DESC`,
		userID, pipelineID, environmentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var deps []Deployment
	for rows.Next() {
		var d Deployment
		if err := scanDeployment(rows, &d); err != nil {
			return nil, err
		}
		deps = append(deps, d)
	}
	return deps, rows.Err()
}

func (s *Store) DeleteDeployment(ctx context.Context, userID, deploymentID string) error {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM deployments WHERE id = $1 AND user_id = $2`,
		deploymentID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
