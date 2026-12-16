import httpx
from datetime import datetime, timezone
from fastapi import HTTPException
from app.config import settings


async def get_agent_config(agent_key: str) -> dict:
    if not settings.supabase_url or not settings.supabase_service_role_key:
        raise HTTPException(status_code=503, detail="Agent controls are not configured")
    url = settings.supabase_url.rstrip("/") + "/rest/v1/ai_agent_config"
    params = {
        "select": "agent_key,model,system_prompt,tools_enabled,tools_disabled,status,daily_token_budget,tokens_used_today,tokens_reset_at",
        "agent_key": f"eq.{agent_key}",
        "limit": "1",
    }
    headers = {
        "apikey": settings.supabase_service_role_key,
        "Authorization": f"Bearer {settings.supabase_service_role_key}",
    }
    try:
        async with httpx.AsyncClient(timeout=5) as client:
            response = await client.get(url, params=params, headers=headers)
            response.raise_for_status()
            rows = response.json()
    except (httpx.HTTPError, ValueError) as exc:
        raise HTTPException(status_code=503, detail="Agent controls could not be loaded") from exc
    if not rows:
        raise HTTPException(status_code=503, detail="Agent has no registered control record")
    config = rows[0]
    if config.get("status") != "active":
        raise HTTPException(status_code=423, detail="This agent is paused by the President")
    reset_at = config.get("tokens_reset_at")
    reset_today = False
    if reset_at:
        try:
            reset_today = datetime.fromisoformat(reset_at.replace("Z", "+00:00")).date() == datetime.now(timezone.utc).date()
        except (AttributeError, ValueError):
            raise HTTPException(status_code=503, detail="Agent usage state is invalid")
    used = int(config.get("tokens_used_today", 0)) if reset_today else 0
    if used >= int(config.get("daily_token_budget", 0)):
        raise HTTPException(status_code=429, detail="This agent reached its daily token budget")
    return config


async def record_agent_usage(agent_key: str, tokens: int) -> None:
    if tokens <= 0:
        return
    url = settings.supabase_url.rstrip("/") + "/rest/v1/rpc/record_ai_agent_usage"
    headers = {
        "apikey": settings.supabase_service_role_key,
        "Authorization": f"Bearer {settings.supabase_service_role_key}",
        "Content-Type": "application/json",
    }
    try:
        async with httpx.AsyncClient(timeout=5) as client:
            response = await client.post(url, json={"p_agent": agent_key, "p_tokens": tokens}, headers=headers)
            response.raise_for_status()
    except httpx.HTTPError as exc:
        raise HTTPException(status_code=503, detail="Agent usage could not be recorded") from exc
