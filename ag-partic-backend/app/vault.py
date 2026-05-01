from dataclasses import dataclass

import hvac


@dataclass
class ConnectionSecrets:
    auth_type: str = ""
    klaviyo_api_key: str = ""
    access_token: str = ""
    refresh_token: str = ""
    token_type: str = ""
    scope: str = ""
    expires_at: int = 0
    mysql_host: str = ""
    mysql_port: int = 0
    mysql_database: str = ""
    mysql_username: str = ""
    mysql_password: str = ""


def connection_path(user_id: str, connection_id: str) -> str:
    return f"connections/{user_id}/{connection_id}"


class VaultStore:
    def __init__(self, addr: str, token: str) -> None:
        self.client = hvac.Client(url=addr, token=token)

    def save_connection(self, path: str, secrets: ConnectionSecrets) -> None:
        self.client.secrets.kv.v2.create_or_update_secret(
            mount_point="secret",
            path=path,
            secret={
                "auth_type": secrets.auth_type,
                "klaviyo_api_key": secrets.klaviyo_api_key,
                "access_token": secrets.access_token,
                "refresh_token": secrets.refresh_token,
                "token_type": secrets.token_type,
                "scope": secrets.scope,
                "expires_at": secrets.expires_at,
                "mysql_host": secrets.mysql_host,
                "mysql_port": secrets.mysql_port,
                "mysql_database": secrets.mysql_database,
                "mysql_username": secrets.mysql_username,
                "mysql_password": secrets.mysql_password,
            },
        )

    def load_connection(self, path: str) -> ConnectionSecrets:
        result = self.client.secrets.kv.v2.read_secret_version(
            mount_point="secret", path=path, raise_on_deleted_version=True
        )
        data = result["data"]["data"]
        return ConnectionSecrets(
            auth_type=str(data.get("auth_type") or ""),
            klaviyo_api_key=str(data.get("klaviyo_api_key") or ""),
            access_token=str(data.get("access_token") or ""),
            refresh_token=str(data.get("refresh_token") or ""),
            token_type=str(data.get("token_type") or ""),
            scope=str(data.get("scope") or ""),
            expires_at=int(data.get("expires_at") or 0),
            mysql_host=str(data.get("mysql_host") or ""),
            mysql_port=int(data.get("mysql_port") or 0),
            mysql_database=str(data.get("mysql_database") or ""),
            mysql_username=str(data.get("mysql_username") or ""),
            mysql_password=str(data.get("mysql_password") or ""),
        )
