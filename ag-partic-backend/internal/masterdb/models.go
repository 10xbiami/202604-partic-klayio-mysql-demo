package masterdb

import "time"

type User struct {
	ID           string
	Username     string
	PasswordHash string
}

type Session struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
}

type Workspace struct {
	ID          string    `json:"id"`
	OwnerUserID string    `json:"owner_user_id"`
	Name        string    `json:"name"`
	CreatedAt   time.Time `json:"created_at"`
}

type Project struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	OwnerUserID string    `json:"owner_user_id"`
	Name        string    `json:"name"`
	CreatedAt   time.Time `json:"created_at"`
}

type Pipeline struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	OwnerUserID string    `json:"owner_user_id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`
	CreatedAt   time.Time `json:"created_at"`
}

type Environment struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"project_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type Connection struct {
	ID             string
	UserID         string
	ProjectID      string
	EnvironmentID  string
	Name           string
	VaultPath      string
	AuthType       string
	MySQLHost      string
	MySQLPort      int
	MySQLDatabase  string
	CreatedAt      time.Time
	DisconnectedAt *time.Time
}

type OAuthState struct {
	State               string
	UserID              string
	ProjectID           string
	EnvironmentID       string
	ConnectionID        string
	Name                string
	VaultPath           string
	CodeVerifier        string
	RedirectURI         string
	FrontendRedirectURL string
	MySQLHost           string
	MySQLPort           int
	MySQLDatabase       string
	ExpiresAt           time.Time
}

type Deployment struct {
	ID            string    `json:"id"`
	UserID        string    `json:"-"`
	ProjectID     string    `json:"project_id,omitempty"`
	PipelineID    string    `json:"pipeline_id,omitempty"`
	EnvironmentID string    `json:"environment_id,omitempty"`
	ConnectionID  string    `json:"connection_id"`
	Name          string    `json:"name"`
	Version       int       `json:"version"`
	APIKeyHash    string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
}

type SyncRun struct {
	ID            string     `json:"id"`
	UserID        string     `json:"user_id"`
	ProjectID     string     `json:"project_id,omitempty"`
	PipelineID    string     `json:"pipeline_id,omitempty"`
	EnvironmentID string     `json:"environment_id,omitempty"`
	ConnectionID  string     `json:"connection_id"`
	WorkflowID    string     `json:"workflow_id"`
	TemporalRunID string     `json:"temporal_run_id"`
	Status        string     `json:"status"`
	ErrorMessage  string     `json:"error_message"`
	TotalProfiles int64      `json:"total_profiles"`
	TotalUpserted int64      `json:"total_upserted"`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at"`
	CompletedAt   *time.Time `json:"completed_at"`
	SyncType      string     `json:"sync_type"`
	DeploymentID  string     `json:"deployment_id,omitempty"`
	KlaviyoTotal  int64      `json:"klaviyo_total"`
	ProgressPct   *float64   `json:"progress_pct"`
}

const DefaultPipelineKind = "klaviyo_profile_sync"
const DefaultPipelineName = "Klaviyo Profile Sync"
