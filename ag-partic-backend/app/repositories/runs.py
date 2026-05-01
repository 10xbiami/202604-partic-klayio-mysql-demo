from __future__ import annotations

from typing import Any

from ..tokens import new_id
from .shared import NotFound, _nullable, _progress


class RunRepository:
    def create_scoped_run(
        self,
        user_id: str,
        project_id: str,
        pipeline_id: str,
        environment_id: str,
        connection_id: str,
        workflow_id: str,
        sync_type: str,
        deployment_id: str,
    ) -> dict[str, Any]:
        if not sync_type:
            sync_type = "full"
        run = {
            "id": new_id(),
            "user_id": user_id,
            "project_id": project_id,
            "pipeline_id": pipeline_id,
            "environment_id": environment_id,
            "connection_id": connection_id,
            "workflow_id": workflow_id,
            "sync_type": sync_type,
            "deployment_id": deployment_id,
            "status": "queued",
        }
        with self.pool.connection() as conn:
            conn.execute(
                """INSERT INTO sync_runs
                   (id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, sync_type, deployment_id, status)
                   VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)""",
                (
                    run["id"],
                    user_id,
                    _nullable(project_id),
                    _nullable(pipeline_id),
                    _nullable(environment_id),
                    connection_id,
                    workflow_id,
                    sync_type,
                    _nullable(deployment_id),
                    "queued",
                ),
            )
        return run


    def set_run_temporal_run_id(self, run_id: str, temporal_run_id: str) -> None:
        with self.pool.connection() as conn:
            conn.execute("UPDATE sync_runs SET temporal_run_id = %s WHERE id = %s", (temporal_run_id, run_id))


    def mark_run_started(self, run_id: str) -> None:
        with self.pool.connection() as conn:
            conn.execute(
                "UPDATE sync_runs SET status = 'running', started_at = now(), error_message = '' WHERE id = %s",
                (run_id,),
            )


    def mark_run_completed(self, run_id: str, total_profiles: int, total_upserted: int) -> None:
        with self.pool.connection() as conn:
            conn.execute(
                """UPDATE sync_runs
                   SET status = 'completed', completed_at = now(), total_profiles = %s, total_upserted = %s
                   WHERE id = %s""",
                (total_profiles, total_upserted, run_id),
            )


    def mark_run_failed(self, run_id: str, message: str) -> None:
        with self.pool.connection() as conn:
            conn.execute(
                "UPDATE sync_runs SET status = 'failed', completed_at = now(), error_message = %s WHERE id = %s",
                (message[:2000], run_id),
            )


    def set_run_klaviyo_total(self, run_id: str, total: int) -> None:
        with self.pool.connection() as conn:
            conn.execute("UPDATE sync_runs SET klaviyo_total = %s WHERE id = %s", (total, run_id))


    def update_run_progress(self, run_id: str, total_profiles: int, total_upserted: int) -> None:
        with self.pool.connection() as conn:
            conn.execute(
                "UPDATE sync_runs SET total_profiles = %s, total_upserted = %s WHERE id = %s",
                (total_profiles, total_upserted, run_id),
            )


    def _run_query(self, where: str, params: tuple[Any, ...], many: bool = False) -> Any:
        sql = f"""SELECT id, user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id,
                         temporal_run_id, status, error_message, total_profiles, total_upserted, klaviyo_total,
                         sync_type, deployment_id, created_at, started_at, completed_at
                  FROM sync_runs WHERE {where}"""
        with self.pool.connection() as conn:
            rows = conn.execute(sql, params).fetchall() if many else conn.execute(sql, params).fetchone()
        if many:
            return [_progress(dict(row)) for row in rows]
        if rows is None:
            raise NotFound()
        return _progress(dict(rows))


    def get_run(self, user_id: str, run_id: str) -> dict[str, Any]:
        return self._run_query("id = %s AND user_id = %s", (run_id, user_id))


    def list_runs_by_connection(self, user_id: str, connection_id: str, limit: int = 50, offset: int = 0) -> list[dict[str, Any]]:
        return self._run_query(
            "user_id = %s AND connection_id = %s ORDER BY created_at DESC LIMIT %s OFFSET %s",
            (user_id, connection_id, limit, offset),
            many=True,
        )


    def get_last_successful_run(self, user_id: str, connection_id: str) -> dict[str, Any]:
        return self._run_query(
            "user_id = %s AND connection_id = %s AND status = 'completed' ORDER BY completed_at DESC LIMIT 1",
            (user_id, connection_id),
        )


    def list_runs_by_deployment(self, user_id: str, deployment_id: str, limit: int = 50, offset: int = 0) -> list[dict[str, Any]]:
        return self._run_query(
            "user_id = %s AND deployment_id = %s ORDER BY created_at DESC LIMIT %s OFFSET %s",
            (user_id, deployment_id, limit, offset),
            many=True,
        )


    def list_runs_by_project(self, user_id: str, project_id: str, limit: int = 50, offset: int = 0) -> list[dict[str, Any]]:
        return self._run_query(
            "user_id = %s AND project_id = %s ORDER BY created_at DESC LIMIT %s OFFSET %s",
            (user_id, project_id, limit, offset),
            many=True,
        )


    def list_runs_by_environment(self, user_id: str, environment_id: str, limit: int = 50, offset: int = 0) -> list[dict[str, Any]]:
        return self._run_query(
            "user_id = %s AND environment_id = %s ORDER BY created_at DESC LIMIT %s OFFSET %s",
            (user_id, environment_id, limit, offset),
            many=True,
        )


