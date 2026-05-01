from __future__ import annotations

from psycopg.rows import dict_row
from psycopg_pool import ConnectionPool

from .auth import AuthRepository
from .connections import ConnectionRepository
from .deployments import DeploymentRepository
from .migrations import MigrationRepository
from .oauth_states import OAuthStateRepository
from .projects import ProjectRepository
from .runs import RunRepository
from .shared import NotFound
from .workspaces import WorkspaceRepository


class Store(
    MigrationRepository,
    AuthRepository,
    WorkspaceRepository,
    ProjectRepository,
    ConnectionRepository,
    OAuthStateRepository,
    RunRepository,
    DeploymentRepository,
):
    def __init__(self, dsn: str) -> None:
        self.pool = ConnectionPool(dsn, min_size=1, max_size=10, kwargs={"row_factory": dict_row})

    def close(self) -> None:
        self.pool.close()
