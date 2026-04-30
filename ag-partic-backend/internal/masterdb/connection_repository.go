package masterdb

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) CreateConnection(ctx context.Context, conn Connection) (*Connection, error) {
	if conn.ID == "" {
		conn.ID = NewID()
	}
	if conn.AuthType == "" {
		conn.AuthType = "api_key"
	}
	projectID := nullString(conn.ProjectID)
	environmentID := nullString(conn.EnvironmentID)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO connections (id, user_id, project_id, environment_id, name, vault_path, auth_type, mysql_host, mysql_port, mysql_database)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		conn.ID, conn.UserID, projectID, environmentID, conn.Name, conn.VaultPath, conn.AuthType, conn.MySQLHost, conn.MySQLPort, conn.MySQLDatabase,
	)
	if err != nil {
		return nil, err
	}
	return &conn, nil
}

func (s *Store) GetConnection(ctx context.Context, userID, connectionID string) (*Connection, error) {
	conn := &Connection{}
	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, project_id, environment_id, name, vault_path, auth_type, mysql_host, mysql_port, mysql_database, created_at, disconnected_at
		 FROM connections WHERE id = $1 AND user_id = $2`,
		connectionID, userID,
	)
	err := scanConnection(row, conn)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return conn, err
}

func (s *Store) GetConnectionInEnvironment(ctx context.Context, userID, environmentID, connectionID string) (*Connection, error) {
	conn := &Connection{}
	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, project_id, environment_id, name, vault_path, auth_type, mysql_host, mysql_port, mysql_database, created_at, disconnected_at
		 FROM connections WHERE id = $1 AND environment_id = $2 AND user_id = $3`,
		connectionID, environmentID, userID,
	)
	err := scanConnection(row, conn)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return conn, err
}

func (s *Store) CreateOAuthState(ctx context.Context, state OAuthState) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO oauth_states (
			state, user_id, project_id, environment_id, connection_id, name, vault_path, code_verifier, redirect_uri, frontend_redirect_url,
			mysql_host, mysql_port, mysql_database, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		state.State, state.UserID, state.ProjectID, state.EnvironmentID, state.ConnectionID, state.Name, state.VaultPath, state.CodeVerifier,
		state.RedirectURI, state.FrontendRedirectURL, state.MySQLHost, state.MySQLPort, state.MySQLDatabase,
		state.ExpiresAt.UTC(),
	)
	return err
}

func (s *Store) GetOAuthState(ctx context.Context, state string) (*OAuthState, error) {
	result := &OAuthState{}
	err := s.db.QueryRowContext(ctx,
		`SELECT state, user_id, project_id, environment_id, connection_id, name, vault_path, code_verifier, redirect_uri, frontend_redirect_url,
		        mysql_host, mysql_port, mysql_database, expires_at
		 FROM oauth_states WHERE state = $1 AND expires_at > now()`,
		state,
	).Scan(&result.State, &result.UserID, &result.ProjectID, &result.EnvironmentID, &result.ConnectionID, &result.Name, &result.VaultPath,
		&result.CodeVerifier, &result.RedirectURI, &result.FrontendRedirectURL, &result.MySQLHost, &result.MySQLPort,
		&result.MySQLDatabase, &result.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return result, err
}

func (s *Store) DeleteOAuthState(ctx context.Context, state string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM oauth_states WHERE state = $1`, state)
	return err
}

func scanConnection(s interface {
	Scan(...interface{}) error
}, conn *Connection) error {
	var projectID, environmentID sql.NullString
	var disconnectedAt sql.NullTime
	err := s.Scan(
		&conn.ID, &conn.UserID, &projectID, &environmentID, &conn.Name, &conn.VaultPath,
		&conn.AuthType, &conn.MySQLHost, &conn.MySQLPort, &conn.MySQLDatabase, &conn.CreatedAt, &disconnectedAt,
	)
	if err != nil {
		return err
	}
	if projectID.Valid {
		conn.ProjectID = projectID.String
	}
	if environmentID.Valid {
		conn.EnvironmentID = environmentID.String
	}
	if disconnectedAt.Valid {
		conn.DisconnectedAt = &disconnectedAt.Time
	}
	return nil
}
func (s *Store) ListConnections(ctx context.Context, userID string) ([]Connection, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, environment_id, name, vault_path, auth_type, mysql_host, mysql_port, mysql_database, created_at, disconnected_at
		 FROM connections WHERE user_id = $1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var conns []Connection
	for rows.Next() {
		var c Connection
		if err := scanConnection(rows, &c); err != nil {
			return nil, err
		}
		conns = append(conns, c)
	}
	return conns, rows.Err()
}

func (s *Store) ListConnectionsByEnvironment(ctx context.Context, userID, environmentID string) ([]Connection, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, project_id, environment_id, name, vault_path, auth_type, mysql_host, mysql_port, mysql_database, created_at, disconnected_at
		 FROM connections WHERE user_id = $1 AND environment_id = $2 ORDER BY created_at DESC`,
		userID, environmentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var conns []Connection
	for rows.Next() {
		var c Connection
		if err := scanConnection(rows, &c); err != nil {
			return nil, err
		}
		conns = append(conns, c)
	}
	return conns, rows.Err()
}

func (s *Store) UpdateConnectionMySQL(ctx context.Context, userID, connectionID, name string, host string, port int, database string) error {
	result, err := s.db.ExecContext(ctx,
		`UPDATE connections SET name = $3, mysql_host = $4, mysql_port = $5, mysql_database = $6, disconnected_at = NULL
		 WHERE id = $1 AND user_id = $2`,
		connectionID, userID, name, host, port, database,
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

func (s *Store) DisconnectConnection(ctx context.Context, userID, connectionID string) error {
	result, err := s.db.ExecContext(ctx,
		`UPDATE connections SET disconnected_at = now() WHERE id = $1 AND user_id = $2`,
		connectionID, userID,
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
