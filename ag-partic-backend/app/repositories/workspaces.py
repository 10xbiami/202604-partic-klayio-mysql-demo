from __future__ import annotations

from typing import Any

from ..tokens import new_id
from .shared import DEFAULT_PIPELINE_KIND, DEFAULT_PIPELINE_NAME, NotFound


class WorkspaceRepository:
    def create_workspace(self, user_id: str, name: str) -> dict[str, Any]:
        name = name.strip() or "My Workspace"
        workspace = {"id": new_id(), "owner_user_id": user_id, "name": name}
        with self.pool.connection() as conn:
            with conn.transaction():
                row = conn.execute(
                    "INSERT INTO workspaces (id, owner_user_id, name) VALUES (%s, %s, %s) RETURNING created_at",
                    (workspace["id"], user_id, name),
                ).fetchone()
                conn.execute(
                    "INSERT INTO workspace_members (workspace_id, user_id, role) VALUES (%s, %s, 'owner')",
                    (workspace["id"], user_id),
                )
        workspace["created_at"] = row["created_at"]
        return workspace


    def list_workspaces(self, user_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            return list(conn.execute(
                """SELECT w.id, w.owner_user_id, w.name, w.created_at
                   FROM workspaces w
                   JOIN workspace_members wm ON wm.workspace_id = w.id
                   WHERE wm.user_id = %s
                   ORDER BY w.created_at DESC""",
                (user_id,),
            ).fetchall())


    def get_workspace(self, user_id: str, workspace_id: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                """SELECT w.id, w.owner_user_id, w.name, w.created_at
                   FROM workspaces w
                   JOIN workspace_members wm ON wm.workspace_id = w.id
                   WHERE w.id = %s AND wm.user_id = %s""",
                (workspace_id, user_id),
            ).fetchone()
        if row is None:
            raise NotFound()
        return row


    def create_project(self, user_id: str, workspace_id: str, name: str) -> tuple[dict[str, Any], dict[str, Any]]:
        name = name.strip()
        if not name:
            raise ValueError("project name is required")
        with self.pool.connection() as conn:
            with conn.transaction():
                exists = conn.execute(
                    "SELECT EXISTS (SELECT 1 FROM workspace_members WHERE workspace_id = %s AND user_id = %s) AS exists",
                    (workspace_id, user_id),
                ).fetchone()["exists"]
                if not exists:
                    raise NotFound()
                project = {"id": new_id(), "workspace_id": workspace_id, "owner_user_id": user_id, "name": name}
                row = conn.execute(
                    "INSERT INTO projects (id, workspace_id, owner_user_id, name) VALUES (%s, %s, %s, %s) RETURNING created_at",
                    (project["id"], workspace_id, user_id, name),
                ).fetchone()
                project["created_at"] = row["created_at"]
                pipeline = {
                    "id": new_id(),
                    "project_id": project["id"],
                    "owner_user_id": user_id,
                    "name": DEFAULT_PIPELINE_NAME,
                    "kind": DEFAULT_PIPELINE_KIND,
                }
                row = conn.execute(
                    "INSERT INTO pipelines (id, project_id, owner_user_id, name, kind) VALUES (%s, %s, %s, %s, %s) RETURNING created_at",
                    (pipeline["id"], pipeline["project_id"], user_id, DEFAULT_PIPELINE_NAME, DEFAULT_PIPELINE_KIND),
                ).fetchone()
                pipeline["created_at"] = row["created_at"]
        return project, pipeline


    def list_projects(self, user_id: str, workspace_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            return list(conn.execute(
                """SELECT p.id, p.workspace_id, p.owner_user_id, p.name, p.created_at
                   FROM projects p
                   JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
                   WHERE p.workspace_id = %s AND wm.user_id = %s
                   ORDER BY p.created_at DESC""",
                (workspace_id, user_id),
            ).fetchall())


