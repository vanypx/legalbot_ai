from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    # LLM (production — alice через Yandex Foundation Models)
    llm_provider: str = "alice"
    gigachat_client_id: str = ""
    gigachat_client_secret: str = ""
    gigachat_model: str = "GigaChat-Pro"
    openai_api_key: str = ""
    openai_model: str = "gpt-4o-mini"
    alice_model: str = "aliceai-llm/latest"

    # Database
    database_url: str = "postgresql://postgres:postgres@localhost:5432/legalbot"

    # Security
    ingest_api_key: str = ""

    # RAG parameters
    default_top_k: int = 8
    chunk_max_len: int = 1500
    chunk_overlap: int = 200

    # Embeddings — provider: "gigachat" | "yandex"
    embedding_provider: str = "yandex"
    embedding_dim: int = 256               # 256 for yandex, 1024 for gigachat

    # Yandex Cloud
    yandex_folder_id: str = ""
    yandex_api_key: str = ""

    # Experiment H1: feature flag для recovery-механизма поверх json.loads.
    # При false остаётся только стандартный json.loads без bracket_slice/regex/retry.
    analyze_recovery_enabled: bool = True

    # Температура LLM. 0.0 = жадная генерация: максимальная воспроизводимость
    # ответа на одинаковый вход (для комплаенс-вердикта это важнее «креатива»).
    # Можно поднять через env (LLM_TEMPERATURE) для экспериментов — H4 измерялся
    # при 0.2.
    llm_temperature: float = 0.0

    model_config = SettingsConfigDict(env_file=".env", extra="ignore")


settings = Settings()
