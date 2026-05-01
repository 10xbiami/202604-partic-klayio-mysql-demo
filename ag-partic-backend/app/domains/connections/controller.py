from fastapi import Request, Response

from ...common import (
    auth_context,
    ensure_project_environment,
    error,
    get_secrets,
    get_store,
    json_body,
    public_connection,
    public_connections,
)
from ...repositories.store import NotFound
from .repo import ConnectionRepo


class ConnectionController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.repo = ConnectionRepo(get_store(request))

    async def list_connections(self):
        conns = self.repo.list_connections(auth_context(self.request)["user_id"])
        return {"connections": [public_connection(c) for c in conns]}

    async def list_environment_connections(self, project_id: str, environment_id: str):
        checked = await ensure_project_environment(self.request, project_id, environment_id)
        if checked:
            return checked
        user_id = auth_context(self.request)["user_id"]
        conns = self.repo.list_connections_by_environment(user_id, environment_id)
        deps = self.repo.list_environment_deployments(user_id, environment_id)
        return {
            "project_id": project_id,
            "environment_id": environment_id,
            "connections": public_connections(conns, deps),
        }

    async def update_connection(self, connection_id: str, environment_id: str = ""):
        try:
            body = await json_body(
                self.request,
                {"name", "klaviyo_api_key", "mysql"},
                {"mysql": {"host", "port", "database", "username", "password"}},
            )
        except ValueError as exc:
            return error(400, str(exc))
        user_id = auth_context(self.request)["user_id"]
        try:
            conn = (
                self.repo.get_connection_in_environment(user_id, environment_id, connection_id)
                if environment_id
                else self.repo.get_connection(user_id, connection_id)
            )
        except NotFound:
            return error(404, "connection not found")

        name = str(body.get("name") or "").strip() or conn["name"]
        mysql_host = conn["mysql_host"]
        mysql_port = conn["mysql_port"]
        mysql_database = conn["mysql_database"]

        if body.get("mysql") is not None:
            mysql = body["mysql"]
            mysql_host = str(mysql.get("host") or mysql_host)
            mysql_port = int(mysql.get("port") or mysql_port)
            mysql_database = str(mysql.get("database") or mysql_database)
            try:
                secrets = get_secrets(self.request).load_connection(conn["vault_path"])
                if mysql.get("username"):
                    secrets.mysql_username = str(mysql["username"])
                if mysql.get("password"):
                    secrets.mysql_password = str(mysql["password"])
                secrets.mysql_host = mysql_host
                secrets.mysql_port = mysql_port
                secrets.mysql_database = mysql_database
                get_secrets(self.request).save_connection(conn["vault_path"], secrets)
            except Exception as exc:
                return error(502, f"vault read/write failed: {exc}")

        if body.get("klaviyo_api_key") and conn["auth_type"] == "api_key":
            try:
                secrets = get_secrets(self.request).load_connection(conn["vault_path"])
                secrets.klaviyo_api_key = str(body["klaviyo_api_key"])
                get_secrets(self.request).save_connection(conn["vault_path"], secrets)
            except Exception as exc:
                return error(502, f"vault read/write failed: {exc}")

        self.repo.update_connection_mysql(user_id, connection_id, name, mysql_host, mysql_port, mysql_database)
        return {
            "id": connection_id,
            "name": name,
            "mysql_host": mysql_host,
            "mysql_port": mysql_port,
            "mysql_database": mysql_database,
            "disconnected_at": None,
        }

    async def update_environment_connection(self, project_id: str, environment_id: str, connection_id: str):
        checked = await ensure_project_environment(self.request, project_id, environment_id)
        if checked:
            return checked
        return await self.update_connection(connection_id, environment_id)

    async def disconnect_environment_connection(self, project_id: str, environment_id: str, connection_id: str):
        checked = await ensure_project_environment(self.request, project_id, environment_id)
        if checked:
            return checked
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_connection_in_environment(user_id, environment_id, connection_id)
            self.repo.disconnect_connection(user_id, connection_id)
        except NotFound:
            return error(404, "connection not found")
        return Response(status_code=204)

    async def list_connection_runs(self, connection_id: str, environment_id: str = ""):
        user_id = auth_context(self.request)["user_id"]
        try:
            if environment_id:
                self.repo.get_connection_in_environment(user_id, environment_id, connection_id)
            else:
                self.repo.get_connection(user_id, connection_id)
        except NotFound:
            return error(404, "connection not found")
        return {"runs": self.repo.list_runs_by_connection(user_id, connection_id)}

    async def list_environment_connection_runs(self, project_id: str, environment_id: str, connection_id: str):
        checked = await ensure_project_environment(self.request, project_id, environment_id)
        if checked:
            return checked
        return await self.list_connection_runs(connection_id, environment_id)
