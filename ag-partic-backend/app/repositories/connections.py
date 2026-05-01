from __future__ import annotations

from typing import Any

from ..tokens import new_id
from .shared import NotFound, _nullable


class ConnectionRepository:
    def create_connection(self, conn_data: dict[str, Any]) -> dict[str, Any]:
        conn_data = dict(conn_data)
        conn_data.setdefault("id", new_id())
        conn_data.setdefault("auth_type", "api_key")
        with self.pool.connection() as conn:
            conn.execute(
                """INSERT INTO connections
                   (id, user_id, project_id, environment_id, name, vault_path, auth_type, mysql_host, mysql_port, mysql_database)
                   VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)""",
                (
                    conn_data["id"],
                    conn_data["user_id"],
                    _nullable(conn_data.get("project_id")),
                    _nullable(conn_data.get("environment_id")),
                    conn_data["name"],
                    conn_data["vault_path"],
                    conn_data["auth_type"],
                    conn_data["mysql_host"],
                    conn_data["mysql_port"],
                    conn_data["mysql_database"],
                ),
            )
        return conn_data


    def _connection_query(self, where: str, params: tuple[Any, ...]) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                f"""SELECT id, user_id, project_id, environment_id, name, vault_path, auth_type,
                           mysql_host, mysql_port, mysql_database, created_at, disconnected_at
                    FROM connections WHERE {where}""",
                params,
            ).fetchone()
        if row is None:
            raise NotFound()
        return row


    def get_connection(self, user_id: str, connection_id: str) -> dict[str, Any]:
        return self._connection_query("id = %s AND user_id = %s", (connection_id, user_id))


    def get_connection_in_environment(self, user_id: str, environment_id: str, connection_id: str) -> dict[str, Any]:
        return self._connection_query(
            "id = %s AND environment_id = %s AND user_id = %s",
            (connection_id, environment_id, user_id),
        )


    def list_connections(self, user_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            return list(conn.execute(
                """SELECT id, user_id, project_id, environment_id, name, vault_path, auth_type,
                          mysql_host, mysql_port, mysql_database, created_at, disconnected_at
                   FROM connections WHERE user_id = %s ORDER BY created_at DESC""",
                (user_id,),
            ).fetchall())


    def list_connections_by_environment(self, user_id: str, environment_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            return list(conn.execute(
                """SELECT id, user_id, project_id, environment_id, name, vault_path, auth_type,
                          mysql_host, mysql_port, mysql_database, created_at, disconnected_at
                   FROM connections WHERE user_id = %s AND environment_id = %s ORDER BY created_at DESC""",
                (user_id, environment_id),
            ).fetchall())


    def update_connection_mysql(self, user_id: str, connection_id: str, name: str, host: str, port: int, database: str) -> None:
        with self.pool.connection() as conn:
            result = conn.execute(
                """UPDATE connections SET name = %s, mysql_host = %s, mysql_port = %s,
                          mysql_database = %s, disconnected_at = NULL
                   WHERE id = %s AND user_id = %s""",
                (name, host, port, database, connection_id, user_id),
            )
        if result.rowcount == 0:
            raise NotFound()


    def disconnect_connection(self, user_id: str, connection_id: str) -> None:
        with self.pool.connection() as conn:
            result = conn.execute(
                "UPDATE connections SET disconnected_at = now() WHERE id = %s AND user_id = %s",
                (connection_id, user_id),
            )
        if result.rowcount == 0:
            raise NotFound()


