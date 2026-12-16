from openai import AsyncOpenAI
from app.config import settings

class Embedder:
    def __init__(self):
        self.client = AsyncOpenAI(api_key=settings.openai_api_key) if settings.openai_api_key else None

    async def generate_embedding(self, text: str) -> list[float]:
        if self.client is None:
            raise RuntimeError("AI embedding provider is not configured")

        resp = await self.client.embeddings.create(
            model=settings.embedding_model,
            input=text,
        )
        return resp.data[0].embedding

embedder = Embedder()
