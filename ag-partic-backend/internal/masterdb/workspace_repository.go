package masterdb

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *Store) CreateWorkspace(ctx context.Context, userID, name string) (*Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "My Workspace"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	workspace := &Workspace{ID: NewID(), OwnerUserID: userID, Name: name}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO workspaces (id, owner_user_id, name) VALUES ($1, $2, $3) RETURNING created_at`,
		workspace.ID, workspace.OwnerUserID, workspace.Name,
	).Scan(&workspace.CreatedAt); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'owner')`,
		workspace.ID, userID,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return workspace, nil
}

func (s *Store) ListWorkspaces(ctx context.Context, userID string) ([]Workspace, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT w.id, w.owner_user_id, w.name, w.created_at
		 FROM workspaces w
		 JOIN workspace_members wm ON wm.workspace_id = w.id
		 WHERE wm.user_id = $1
		 ORDER BY w.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var workspaces []Workspace
	for rows.Next() {
		var w Workspace
		if err := rows.Scan(&w.ID, &w.OwnerUserID, &w.Name, &w.CreatedAt); err != nil {
			return nil, err
		}
		workspaces = append(workspaces, w)
	}
	return workspaces, rows.Err()
}

func (s *Store) GetWorkspace(ctx context.Context, userID, workspaceID string) (*Workspace, error) {
	workspace := &Workspace{}
	err := s.db.QueryRowContext(ctx,
		`SELECT w.id, w.owner_user_id, w.name, w.created_at
		 FROM workspaces w
		 JOIN workspace_members wm ON wm.workspace_id = w.id
		 WHERE w.id = $1 AND wm.user_id = $2`,
		workspaceID, userID,
	).Scan(&workspace.ID, &workspace.OwnerUserID, &workspace.Name, &workspace.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return workspace, err
}

func (s *Store) CreateProject(ctx context.Context, userID, workspaceID, name string) (*Project, *Pipeline, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil, errors.New("project name is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2
		)`,
		workspaceID, userID,
	).Scan(&exists); err != nil {
		return nil, nil, err
	}
	if !exists {
		return nil, nil, ErrNotFound
	}

	project := &Project{ID: NewID(), WorkspaceID: workspaceID, OwnerUserID: userID, Name: name}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO projects (id, workspace_id, owner_user_id, name) VALUES ($1, $2, $3, $4) RETURNING created_at`,
		project.ID, project.WorkspaceID, project.OwnerUserID, project.Name,
	).Scan(&project.CreatedAt); err != nil {
		return nil, nil, err
	}
	pipeline := &Pipeline{ID: NewID(), ProjectID: project.ID, OwnerUserID: userID, Name: DefaultPipelineName, Kind: DefaultPipelineKind}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO pipelines (id, project_id, owner_user_id, name, kind) VALUES ($1, $2, $3, $4, $5) RETURNING created_at`,
		pipeline.ID, pipeline.ProjectID, pipeline.OwnerUserID, pipeline.Name, pipeline.Kind,
	).Scan(&pipeline.CreatedAt); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return project, pipeline, nil
}

func (s *Store) ListProjects(ctx context.Context, userID, workspaceID string) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.workspace_id, p.owner_user_id, p.name, p.created_at
		 FROM projects p
		 JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
		 WHERE p.workspace_id = $1 AND wm.user_id = $2
		 ORDER BY p.created_at DESC`,
		workspaceID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.OwnerUserID, &p.Name, &p.CreatedAt); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

func (s *Store) GetProject(ctx context.Context, userID, projectID string) (*Project, error) {
	project := &Project{}
	err := s.db.QueryRowContext(ctx,
		`SELECT p.id, p.workspace_id, p.owner_user_id, p.name, p.created_at
		 FROM projects p
		 JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
		 WHERE p.id = $1 AND wm.user_id = $2`,
		projectID, userID,
	).Scan(&project.ID, &project.WorkspaceID, &project.OwnerUserID, &project.Name, &project.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return project, err
}

func (s *Store) ListPipelines(ctx context.Context, userID, projectID string) ([]Pipeline, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT pl.id, pl.project_id, pl.owner_user_id, pl.name, pl.kind, pl.created_at
		 FROM pipelines pl
		 JOIN projects p ON p.id = pl.project_id
		 JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
		 WHERE pl.project_id = $1 AND wm.user_id = $2
		 ORDER BY pl.created_at ASC`,
		projectID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pipelines []Pipeline
	for rows.Next() {
		var p Pipeline
		if err := rows.Scan(&p.ID, &p.ProjectID, &p.OwnerUserID, &p.Name, &p.Kind, &p.CreatedAt); err != nil {
			return nil, err
		}
		pipelines = append(pipelines, p)
	}
	return pipelines, rows.Err()
}

func (s *Store) GetPipeline(ctx context.Context, userID, pipelineID string) (*Pipeline, error) {
	pipeline := &Pipeline{}
	err := s.db.QueryRowContext(ctx,
		`SELECT pl.id, pl.project_id, pl.owner_user_id, pl.name, pl.kind, pl.created_at
		 FROM pipelines pl
		 JOIN projects p ON p.id = pl.project_id
		 JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
		 WHERE pl.id = $1 AND wm.user_id = $2`,
		pipelineID, userID,
	).Scan(&pipeline.ID, &pipeline.ProjectID, &pipeline.OwnerUserID, &pipeline.Name, &pipeline.Kind, &pipeline.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return pipeline, err
}

func (s *Store) CreateEnvironment(ctx context.Context, userID, projectID, name string) (*Environment, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("environment name is required")
	}
	if _, err := s.GetProject(ctx, userID, projectID); err != nil {
		return nil, err
	}
	env := &Environment{ID: NewID(), ProjectID: projectID, Name: name}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO environments (id, project_id, name) VALUES ($1, $2, $3) RETURNING created_at`,
		env.ID, env.ProjectID, env.Name,
	).Scan(&env.CreatedAt)
	if err != nil {
		return nil, err
	}
	return env, nil
}

func (s *Store) ListEnvironments(ctx context.Context, userID, projectID string) ([]Environment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT e.id, e.project_id, e.name, e.created_at
		 FROM environments e
		 JOIN projects p ON p.id = e.project_id
		 JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
		 WHERE e.project_id = $1 AND wm.user_id = $2
		 ORDER BY e.created_at ASC`,
		projectID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var envs []Environment
	for rows.Next() {
		var e Environment
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.Name, &e.CreatedAt); err != nil {
			return nil, err
		}
		envs = append(envs, e)
	}
	return envs, rows.Err()
}

func (s *Store) GetEnvironment(ctx context.Context, userID, environmentID string) (*Environment, error) {
	env := &Environment{}
	err := s.db.QueryRowContext(ctx,
		`SELECT e.id, e.project_id, e.name, e.created_at
		 FROM environments e
		 JOIN projects p ON p.id = e.project_id
		 JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
		 WHERE e.id = $1 AND wm.user_id = $2`,
		environmentID, userID,
	).Scan(&env.ID, &env.ProjectID, &env.Name, &env.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return env, err
}
