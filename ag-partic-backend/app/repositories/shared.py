from __future__ import annotations

from typing import Any


class NotFound(Exception):
    pass


DEFAULT_PIPELINE_KIND = "klaviyo_profile_sync"
DEFAULT_PIPELINE_NAME = "Klaviyo Profile Sync"


def _nullable(value: str | None) -> str | None:
    if value is None or str(value).strip() == "":
        return None
    return value


def _progress(run: dict[str, Any]) -> dict[str, Any]:
    total = int(run.get("klaviyo_total") or 0)
    if total > 0:
        pct = float(run.get("total_upserted") or 0) / float(total) * 100
        run["progress_pct"] = min(pct, 100.0)
    else:
        run["progress_pct"] = None
    return run
