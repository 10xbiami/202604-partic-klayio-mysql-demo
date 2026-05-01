from __future__ import annotations

from typing import Any

from ..tokens import new_id
from .shared import NotFound, _nullable


class DeploymentRepository:
    def create_deployment(self, dep: dict[str, Any]) -> dict[str, Any]:
        dep = dict(dep)
        dep.setdefault("id", new_id())
        if not dep.get("version") and dep.get("project_id") and dep.get("pipeline_id") and dep.get("environment_id"):
            with self.pool.connection() as conn:
                dep["version"] = conn.execute(
                    """SELECT COALESCE(MAX(version), 0) + 1 AS version
                       FROM deployments
                       WHERE user_id = %s AND project_id = %s AND pipeline_id = %s AND environment_id = %s""",
                    (dep["user_id"], dep["project_id"], dep["pipeline_id"], dep["environment_id"]),
                ).fetchone()["version"]
        dep.setdefault("version", 1)
        with self.pool.connection() as conn:
            row = conn.execute(
                """INSERT INTO deployments
                   (id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash)
                   VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s) RETURNING created_at""",
                (
                    dep["id"],
                    dep["user_id"],
                    _nullable(dep.get("project_id")),
                    _nullable(dep.get("pipeline_id")),
                    _nullable(dep.get("environment_id")),
                    dep["connection_id"],
                    dep["name"],
                    dep["version"],
                    dep["api_key_hash"],
                ),
            ).fetchone()
        dep["created_at"] = row["created_at"]
        return dep


    def _deployment_rows(self, where: str, params: tuple[Any, ...], many: bool) -> Any:
        sql = f"""SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, name, version, api_key_hash, created_at
                  FROM deployments WHERE {where}"""
        with self.pool.connection() as conn:
            rows = conn.execute(sql, params).fetchall() if many else conn.execute(sql, params).fetchone()
        if many:
            return list(rows)
        if rows is None:
            raise NotFound()
        return rows


    def get_deployment_by_api_key_hash(self, key_hash: str) -> dict[str, Any]:
        return self._deployment_rows("api_key_hash = %s", (key_hash,), False)


    def list_deployments(self, user_id: str) -> list[dict[str, Any]]:
        return self._deployment_rows("user_id = %s ORDER BY created_at DESC", (user_id,), True)


    def list_project_deployments(self, user_id: str, project_id: str) -> list[dict[str, Any]]:
        return self._deployment_rows("user_id = %s AND project_id = %s ORDER BY created_at DESC", (user_id, project_id), True)


    def get_deployment(self, user_id: str, deployment_id: str) -> dict[str, Any]:
        return self._deployment_rows("id = %s AND user_id = %s", (deployment_id, user_id), False)


    def list_environment_deployments(self, user_id: str, environment_id: str) -> list[dict[str, Any]]:
        return self._deployment_rows(
            "user_id = %s AND environment_id = %s ORDER BY version DESC, created_at DESC",
            (user_id, environment_id),
            True,
        )


    def list_pipeline_environment_deployments(self, user_id: str, pipeline_id: str, environment_id: str) -> list[dict[str, Any]]:
        return self._deployment_rows(
            "user_id = %s AND pipeline_id = %s AND environment_id = %s ORDER BY version DESC, created_at DESC",
            (user_id, pipeline_id, environment_id),
            True,
        )


    def delete_deployment(self, user_id: str, deployment_id: str) -> None:
        with self.pool.connection() as conn:
            result = conn.execute("DELETE FROM deployments WHERE id = %s AND user_id = %s", (deployment_id, user_id))
        if result.rowcount == 0:
            raise NotFound()

