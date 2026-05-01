from __future__ import annotations


class MigrationRepository:
    def migrate(self) -> None:
        statements = [
            "SELECT pg_advisory_lock(%s)",
            """CREATE TABLE IF NOT EXISTS users (
                id text PRIMARY KEY,
                username text NOT NULL UNIQUE,
                password_hash text NOT NULL,
                created_at timestamptz NOT NULL DEFAULT now()
            )""",
            """CREATE TABLE IF NOT EXISTS sessions (
                token_hash text PRIMARY KEY,
                user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                expires_at timestamptz NOT NULL,
                created_at timestamptz NOT NULL DEFAULT now()
            )""",
            "CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id)",
            """CREATE TABLE IF NOT EXISTS workspaces (
                id text PRIMARY KEY,
                owner_user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                name text NOT NULL,
                created_at timestamptz NOT NULL DEFAULT now()
            )""",
            "CREATE INDEX IF NOT EXISTS idx_workspaces_owner_user_id ON workspaces(owner_user_id)",
            """CREATE TABLE IF NOT EXISTS workspace_members (
                workspace_id text NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
                user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                role text NOT NULL,
                created_at timestamptz NOT NULL DEFAULT now(),
                PRIMARY KEY (workspace_id, user_id)
            )""",
            "CREATE INDEX IF NOT EXISTS idx_workspace_members_user_id ON workspace_members(user_id)",
            """CREATE TABLE IF NOT EXISTS projects (
                id text PRIMARY KEY,
                workspace_id text NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
                owner_user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                name text NOT NULL,
                created_at timestamptz NOT NULL DEFAULT now()
            )""",
            "CREATE INDEX IF NOT EXISTS idx_projects_workspace_id ON projects(workspace_id)",
            "CREATE INDEX IF NOT EXISTS idx_projects_owner_user_id ON projects(owner_user_id)",
            """CREATE TABLE IF NOT EXISTS pipelines (
                id text PRIMARY KEY,
                project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
                owner_user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                name text NOT NULL,
                kind text NOT NULL,
                created_at timestamptz NOT NULL DEFAULT now(),
                UNIQUE (project_id, kind)
            )""",
            "CREATE INDEX IF NOT EXISTS idx_pipelines_project_id ON pipelines(project_id)",
            """CREATE TABLE IF NOT EXISTS environments (
                id text PRIMARY KEY,
                project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
                name text NOT NULL,
                created_at timestamptz NOT NULL DEFAULT now(),
                UNIQUE (project_id, name)
            )""",
            "CREATE INDEX IF NOT EXISTS idx_environments_project_id ON environments(project_id)",
            """CREATE TABLE IF NOT EXISTS connections (
                id text PRIMARY KEY,
                user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                project_id text NULL REFERENCES projects(id) ON DELETE CASCADE,
                environment_id text NULL REFERENCES environments(id) ON DELETE CASCADE,
                name text NOT NULL,
                vault_path text NOT NULL,
                auth_type text NOT NULL DEFAULT 'api_key',
                mysql_host text NOT NULL,
                mysql_port integer NOT NULL,
                mysql_database text NOT NULL,
                disconnected_at timestamptz NULL,
                created_at timestamptz NOT NULL DEFAULT now()
            )""",
            "ALTER TABLE connections ADD COLUMN IF NOT EXISTS auth_type text NOT NULL DEFAULT 'api_key'",
            "ALTER TABLE connections ADD COLUMN IF NOT EXISTS project_id text NULL",
            "ALTER TABLE connections ADD COLUMN IF NOT EXISTS environment_id text NULL",
            "ALTER TABLE connections ADD COLUMN IF NOT EXISTS disconnected_at timestamptz NULL",
            """DO $$ BEGIN
                IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_connections_project_id') THEN
                    ALTER TABLE connections ADD CONSTRAINT fk_connections_project_id FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE;
                END IF;
                IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_connections_environment_id') THEN
                    ALTER TABLE connections ADD CONSTRAINT fk_connections_environment_id FOREIGN KEY (environment_id) REFERENCES environments(id) ON DELETE CASCADE;
                END IF;
            END $$""",
            "CREATE INDEX IF NOT EXISTS idx_connections_user_id ON connections(user_id)",
            "CREATE INDEX IF NOT EXISTS idx_connections_environment_id ON connections(environment_id)",
            """CREATE TABLE IF NOT EXISTS oauth_states (
                state text PRIMARY KEY,
                user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                project_id text NOT NULL DEFAULT '',
                environment_id text NOT NULL DEFAULT '',
                connection_id text NOT NULL,
                name text NOT NULL,
                vault_path text NOT NULL,
                code_verifier text NOT NULL,
                redirect_uri text NOT NULL,
                frontend_redirect_url text NOT NULL DEFAULT '',
                mysql_host text NOT NULL,
                mysql_port integer NOT NULL,
                mysql_database text NOT NULL,
                expires_at timestamptz NOT NULL,
                created_at timestamptz NOT NULL DEFAULT now()
            )""",
            "ALTER TABLE oauth_states ADD COLUMN IF NOT EXISTS frontend_redirect_url text NOT NULL DEFAULT ''",
            "ALTER TABLE oauth_states ADD COLUMN IF NOT EXISTS project_id text NOT NULL DEFAULT ''",
            "ALTER TABLE oauth_states ADD COLUMN IF NOT EXISTS environment_id text NOT NULL DEFAULT ''",
            "CREATE INDEX IF NOT EXISTS idx_oauth_states_expires_at ON oauth_states(expires_at)",
            """CREATE TABLE IF NOT EXISTS sync_runs (
                id text PRIMARY KEY,
                user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                project_id text NULL REFERENCES projects(id) ON DELETE SET NULL,
                pipeline_id text NULL REFERENCES pipelines(id) ON DELETE SET NULL,
                environment_id text NULL REFERENCES environments(id) ON DELETE SET NULL,
                connection_id text NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
                workflow_id text NOT NULL UNIQUE,
                temporal_run_id text NOT NULL DEFAULT '',
                status text NOT NULL,
                error_message text NOT NULL DEFAULT '',
                total_profiles bigint NOT NULL DEFAULT 0,
                total_upserted bigint NOT NULL DEFAULT 0,
                created_at timestamptz NOT NULL DEFAULT now(),
                started_at timestamptz NULL,
                completed_at timestamptz NULL
            )""",
            "CREATE INDEX IF NOT EXISTS idx_sync_runs_user_id ON sync_runs(user_id)",
            "CREATE INDEX IF NOT EXISTS idx_sync_runs_connection_id ON sync_runs(connection_id)",
            "ALTER TABLE sync_runs ADD COLUMN IF NOT EXISTS sync_type text NOT NULL DEFAULT 'full'",
            "ALTER TABLE sync_runs ADD COLUMN IF NOT EXISTS deployment_id text NULL",
            "ALTER TABLE sync_runs ADD COLUMN IF NOT EXISTS klaviyo_total bigint NOT NULL DEFAULT 0",
            "ALTER TABLE sync_runs ADD COLUMN IF NOT EXISTS project_id text NULL",
            "ALTER TABLE sync_runs ADD COLUMN IF NOT EXISTS pipeline_id text NULL",
            "ALTER TABLE sync_runs ADD COLUMN IF NOT EXISTS environment_id text NULL",
            """DO $$ BEGIN
                IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_sync_runs_project_id') THEN
                    ALTER TABLE sync_runs ADD CONSTRAINT fk_sync_runs_project_id FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE SET NULL;
                END IF;
                IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_sync_runs_pipeline_id') THEN
                    ALTER TABLE sync_runs ADD CONSTRAINT fk_sync_runs_pipeline_id FOREIGN KEY (pipeline_id) REFERENCES pipelines(id) ON DELETE SET NULL;
                END IF;
                IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_sync_runs_environment_id') THEN
                    ALTER TABLE sync_runs ADD CONSTRAINT fk_sync_runs_environment_id FOREIGN KEY (environment_id) REFERENCES environments(id) ON DELETE SET NULL;
                END IF;
            END $$""",
            "CREATE INDEX IF NOT EXISTS idx_sync_runs_project_id ON sync_runs(project_id)",
            "CREATE INDEX IF NOT EXISTS idx_sync_runs_environment_id ON sync_runs(environment_id)",
            """CREATE TABLE IF NOT EXISTS deployments (
                id text PRIMARY KEY,
                user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                project_id text NULL REFERENCES projects(id) ON DELETE CASCADE,
                pipeline_id text NULL REFERENCES pipelines(id) ON DELETE CASCADE,
                environment_id text NULL REFERENCES environments(id) ON DELETE CASCADE,
                connection_id text NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
                name text NOT NULL,
                version integer NOT NULL DEFAULT 1,
                api_key_hash text NOT NULL UNIQUE,
                created_at timestamptz NOT NULL DEFAULT now()
            )""",
            "CREATE INDEX IF NOT EXISTS idx_deployments_user_id ON deployments(user_id)",
            "CREATE INDEX IF NOT EXISTS idx_deployments_api_key_hash ON deployments(api_key_hash)",
            "ALTER TABLE deployments ADD COLUMN IF NOT EXISTS project_id text NULL",
            "ALTER TABLE deployments ADD COLUMN IF NOT EXISTS pipeline_id text NULL",
            "ALTER TABLE deployments ADD COLUMN IF NOT EXISTS environment_id text NULL",
            "ALTER TABLE deployments ADD COLUMN IF NOT EXISTS version integer NOT NULL DEFAULT 1",
            """DO $$ BEGIN
                IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_deployments_project_id') THEN
                    ALTER TABLE deployments ADD CONSTRAINT fk_deployments_project_id FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE;
                END IF;
                IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_deployments_pipeline_id') THEN
                    ALTER TABLE deployments ADD CONSTRAINT fk_deployments_pipeline_id FOREIGN KEY (pipeline_id) REFERENCES pipelines(id) ON DELETE CASCADE;
                END IF;
                IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_deployments_environment_id') THEN
                    ALTER TABLE deployments ADD CONSTRAINT fk_deployments_environment_id FOREIGN KEY (environment_id) REFERENCES environments(id) ON DELETE CASCADE;
                END IF;
            END $$""",
            "CREATE INDEX IF NOT EXISTS idx_deployments_project_id ON deployments(project_id)",
            "CREATE INDEX IF NOT EXISTS idx_deployments_environment_id ON deployments(environment_id)",
        ]
        with self.pool.connection() as conn:
            try:
                with conn.transaction():
                    conn.execute(statements[0], (918273645,))
                    for statement in statements[1:]:
                        conn.execute(statement)
            finally:
                conn.execute("SELECT pg_advisory_unlock(%s)", (918273645,))


