from __future__ import annotations

from typing import Any

from ..tokens import new_id
from .shared import NotFound


class ProjectRepository:
    def get_project(self, user_id: str, project_id: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                """SELECT p.id, p.workspace_id, p.owner_user_id, p.name, p.created_at
                   FROM projects p
                   JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
                   WHERE p.id = %s AND wm.user_id = %s""",
                (project_id, user_id),
            ).fetchone()
        if row is None:
            raise NotFound()
        return row


    def list_pipelines(self, user_id: str, project_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            return list(conn.execute(
                """SELECT pl.id, pl.project_id, pl.owner_user_id, pl.name, pl.kind, pl.created_at
                   FROM pipelines pl
                   JOIN projects p ON p.id = pl.project_id
                   JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
                   WHERE pl.project_id = %s AND wm.user_id = %s
                   ORDER BY pl.created_at ASC""",
                (project_id, user_id),
            ).fetchall())


    def get_pipeline(self, user_id: str, pipeline_id: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                """SELECT pl.id, pl.project_id, pl.owner_user_id, pl.name, pl.kind, pl.created_at
                   FROM pipelines pl
                   JOIN projects p ON p.id = pl.project_id
                   JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
                   WHERE pl.id = %s AND wm.user_id = %s""",
                (pipeline_id, user_id),
            ).fetchone()
        if row is None:
            raise NotFound()
        return row


    def create_environment(self, user_id: str, project_id: str, name: str) -> dict[str, Any]:
        name = name.strip()
        if not name:
            raise ValueError("environment name is required")
        self.get_project(user_id, project_id)
        env = {"id": new_id(), "project_id": project_id, "name": name}
        with self.pool.connection() as conn:
            row = conn.execute(
                "INSERT INTO environments (id, project_id, name) VALUES (%s, %s, %s) RETURNING created_at",
                (env["id"], project_id, name),
            ).fetchone()
        env["created_at"] = row["created_at"]
        return env


    def list_environments(self, user_id: str, project_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            return list(conn.execute(
                """SELECT e.id, e.project_id, e.name, e.created_at
                   FROM environments e
                   JOIN projects p ON p.id = e.project_id
                   JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
                   WHERE e.project_id = %s AND wm.user_id = %s
                   ORDER BY e.created_at ASC""",
                (project_id, user_id),
            ).fetchall())


    def get_environment(self, user_id: str, environment_id: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                """SELECT e.id, e.project_id, e.name, e.created_at
                   FROM environments e
                   JOIN projects p ON p.id = e.project_id
                   JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
                   WHERE e.id = %s AND wm.user_id = %s""",
                (environment_id, user_id),
            ).fetchone()
        if row is None:
            raise NotFound()
        return row


