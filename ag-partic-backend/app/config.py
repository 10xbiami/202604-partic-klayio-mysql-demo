import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Config:
    api_addr: str
    session_ttl_hours: int
    master_database_url: str
    temporal_address: str
    temporal_namespace: str
    temporal_task_queue: str
    worker_api_token: str
    vault_addr: str
    vault_token: str
    klaviyo_oauth_authorize_url: str
    klaviyo_oauth_token_url: str
    klaviyo_oauth_client_id: str
    klaviyo_oauth_client_secret: str
    klaviyo_oauth_redirect_uri: str
    klaviyo_oauth_scopes: str


def _int_env(key: str, fallback: int) -> int:
    try:
        return int(os.getenv(key, str(fallback)))
    except ValueError:
        return fallback


def load_config() -> Config:
    return Config(
        api_addr=os.getenv("API_ADDR", ":8080"),
        session_ttl_hours=_int_env("SESSION_TTL_HOURS", 24),
        master_database_url=os.getenv(
            "MASTER_DATABASE_URL",
            "postgres://app:app_password@master-db:5432/app?sslmode=disable",
        ),
        temporal_address=os.getenv("TEMPORAL_ADDRESS", "temporal:7233"),
        temporal_namespace=os.getenv("TEMPORAL_NAMESPACE", "default"),
        temporal_task_queue=os.getenv("TEMPORAL_TASK_QUEUE", "klaviyo-sync"),
        worker_api_token=os.getenv("WORKER_API_TOKEN", "dev-worker-token"),
        vault_addr=os.getenv("VAULT_ADDR", "http://vault:8200"),
        vault_token=os.getenv("VAULT_TOKEN", "dev-root-token"),
        klaviyo_oauth_authorize_url=os.getenv(
            "KLAVIYO_OAUTH_AUTHORIZE_URL", "https://www.klaviyo.com/oauth/authorize"
        ),
        klaviyo_oauth_token_url=os.getenv(
            "KLAVIYO_OAUTH_TOKEN_URL", "https://a.klaviyo.com/oauth/token"
        ),
        klaviyo_oauth_client_id=os.getenv(
            "KLAVIYO_OAUTH_CLIENT_ID", "cd5d6872-1da5-44ee-890e-f05112247686"
        ),
        klaviyo_oauth_client_secret=os.getenv("KLAVIYO_OAUTH_CLIENT_SECRET", ""),
        klaviyo_oauth_redirect_uri=os.getenv(
            "KLAVIYO_OAUTH_REDIRECT_URI",
            "http://localhost:8080/api/klaviyo/oauth/callback",
        ),
        klaviyo_oauth_scopes=os.getenv(
            "KLAVIYO_OAUTH_SCOPES", "accounts:read profiles:read"
        ),
    )
