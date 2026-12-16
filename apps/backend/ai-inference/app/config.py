from pydantic import AliasChoices, Field
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_file=".env", extra="ignore")

    # Supabase & DB
    supabase_url: str = ""
    supabase_service_role_key: str = ""
    database_url: str = "postgres://postgres:postgres@localhost:5432/postgres"

    # LLM Providers
    openai_api_key: str | None = None
    anthropic_api_key: str | None = None
    huggingface_api_key: str | None = None

    # Default model per persona
    menato_model: str = "gpt-4o"
    spectre_model: str = "gpt-4o"
    nelly_model: str = "gpt-4o-mini"
    elly_model: str = "gpt-4o"

    # RAG
    embedding_model: str = "text-embedding-3-small"
    embedding_dimensions: int = 1536

    # Service
    internal_api_key: str = Field(
        default="",
        validation_alias=AliasChoices("AI_INTERNAL_KEY", "INTERNAL_API_KEY"),
    )
    log_level: str = "INFO"

settings = Settings()
