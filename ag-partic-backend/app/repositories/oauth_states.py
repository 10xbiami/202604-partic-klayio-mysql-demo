from __future__ import annotations

from typing import Any

from .shared import NotFound


class OAuthStateRepository:
    def create_oauth_state(self, state: dict[str, Any]) -> None:
        with self.pool.connection() as conn:
            conn.execute(
                """INSERT INTO oauth_states
                   (state, user_id, project_id, environment_id, connection_id, name, vault_path,
                    code_verifier, redirect_uri, frontend_redirect_url, mysql_host, mysql_port, mysql_database, expires_at)
                   VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)""",
                (
                    state["state"],
                    state["user_id"],
                    state.get("project_id", ""),
                    state.get("environment_id", ""),
                    state["connection_id"],
                    state["name"],
                    state["vault_path"],
                    state["code_verifier"],
                    state["redirect_uri"],
                    state.get("frontend_redirect_url", ""),
                    state["mysql_host"],
                    state["mysql_port"],
                    state["mysql_database"],
                    state["expires_at"],
                ),
            )


    def get_oauth_state(self, state: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                """SELECT state, user_id, project_id, environment_id, connection_id, name, vault_path,
                          code_verifier, redirect_uri, frontend_redirect_url, mysql_host, mysql_port,
                          mysql_database, expires_at
                   FROM oauth_states WHERE state = %s AND expires_at > now()""",
                (state,),
            ).fetchone()
        if row is None:
            raise NotFound()
        return row


    def delete_oauth_state(self, state: str) -> None:
        with self.pool.connection() as conn:
            conn.execute("DELETE FROM oauth_states WHERE state = %s", (state,))


