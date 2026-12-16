from typing import AsyncIterator
import json
from openai import AsyncOpenAI
from app.tools.registry import registry
from app.config import settings
from app.agent_config import record_agent_usage

class BaseAgent:
    persona: str
    system_prompt: str
    model: str

    def __init__(self):
        self.client = AsyncOpenAI(api_key=settings.openai_api_key) if settings.openai_api_key else None

    async def stream_chat(
        self,
        message: str,
        history: list[dict],
        context: dict,
        agent_config: dict | None = None,
    ) -> AsyncIterator[dict]:
        config = agent_config or {}
        if self.client is None:
            raise RuntimeError("AI model provider is not configured")
        model = config.get("model") or self.model
        system_prompt = config.get("system_prompt") or self.system_prompt
        messages = [
            {"role": "system", "content": system_prompt},
            *history,
            {"role": "user", "content": message},
        ]

        tools = registry.openai_schemas(self.persona)
        enabled = set(config.get("tools_enabled") or [])
        disabled = set(config.get("tools_disabled") or [])
        if enabled:
            tools = [tool for tool in tools if tool.get("function", {}).get("name") in enabled]
        if disabled:
            tools = [tool for tool in tools if tool.get("function", {}).get("name") not in disabled]

        while True:
            stream = await self.client.chat.completions.create(
                model=model,
                messages=messages,
                tools=tools if tools else None,
                stream=True,
                stream_options={"include_usage": True},
            )

            tool_calls = {}
            assistant_content = ""
            tokens_used = 0

            async for chunk in stream:
                if chunk.usage:
                    tokens_used += chunk.usage.total_tokens or 0
                if not chunk.choices:
                    continue
                delta = chunk.choices[0].delta

                if delta.content:
                    assistant_content += delta.content
                    yield {"type": "text_delta", "content": delta.content}

                if delta.tool_calls:
                    for tc in delta.tool_calls:
                        idx = tc.index
                        if idx not in tool_calls:
                            tool_calls[idx] = {
                                "id": tc.id,
                                "name": tc.function.name,
                                "arguments": "",
                            }
                            yield {
                                "type": "tool_call_start",
                                "tool": tc.function.name,
                            }
                        if tc.function.arguments:
                            tool_calls[idx]["arguments"] += tc.function.arguments

            await record_agent_usage(self.persona, tokens_used)

            if tool_calls:
                messages.append({
                    "role": "assistant",
                    "content": assistant_content or None,
                    "tool_calls": [
                        {
                            "id": tc["id"],
                            "type": "function",
                            "function": {
                                "name": tc["name"],
                                "arguments": tc["arguments"],
                            },
                        }
                        for tc in tool_calls.values()
                    ],
                })

                for tc in tool_calls.values():
                    args = json.loads(tc["arguments"] or "{}")
                    result = await registry.execute(
                        tc["name"], args, {**context, "user_id": context.get("user_id")}
                    )
                    yield {
                        "type": "tool_call_result",
                        "tool": tc["name"],
                        "result": result,
                    }
                    messages.append({
                        "role": "tool",
                        "tool_call_id": tc["id"],
                        "content": json.dumps(result, default=str),
                    })
                continue

            yield {"type": "done"}
            break
