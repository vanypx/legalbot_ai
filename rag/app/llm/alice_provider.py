from __future__ import annotations

import logging
import time
from typing import AsyncIterator

from openai import AsyncOpenAI

from app.config import settings
from app.llm.base import LLMProvider

logger = logging.getLogger(__name__)

# OpenAI-совместимый endpoint Yandex Foundation Models (YandexGPT / «Алиса»).
# Тот же хост, что у эмбеддингов (llm.api.cloud.yandex.net). Аутентификация —
# API-ключ передаётся как Bearer-токен (совместимый слой это допускает);
# folder_id зашит в model URI (gpt://<folder>/<model>), отдельного заголовка нет.
_BASE_URL = "https://llm.api.cloud.yandex.net/v1"


class AliceProvider(LLMProvider):
    """YandexGPT через OpenAI-совместимый chat/completions API Yandex Cloud."""

    def __init__(self, api_key: str, folder_id: str, model: str = "yandexgpt/latest") -> None:
        # max_retries: SDK сам делает экспоненциальный backoff на 429/5xx.
        # Free-tier Yandex ~1 RPS — поэтому запас побольше (как у YandexEmbedder).
        self._client = AsyncOpenAI(api_key=api_key, base_url=_BASE_URL, max_retries=6)
        # model URI вида gpt://<folder_id>/yandexgpt/latest
        self._model = f"gpt://{folder_id}/{model}"

    async def complete(self, system: str, user: str, max_tokens: int = 2048) -> str:
        start = time.perf_counter()
        resp = await self._client.chat.completions.create(
            model=self._model,
            messages=[
                {"role": "system", "content": system},
                {"role": "user", "content": user},
            ],
            max_tokens=max_tokens,
            # Аналитическая задача — нужна воспроизводимость вердикта.
            # temperature берётся из конфига (по умолчанию 0.0 = жадная генерация).
            temperature=settings.llm_temperature,
        )
        content = resp.choices[0].message.content or ""
        usage = getattr(resp, "usage", None)
        logger.info(
            "llm_call",
            extra={
                "provider": "alice",
                "model": self._model,
                "duration_ms": int((time.perf_counter() - start) * 1000),
                "answer_len": len(content),
                "prompt_tokens": getattr(usage, "prompt_tokens", None),
                "completion_tokens": getattr(usage, "completion_tokens", None),
                "stream": False,
            },
        )
        return content

    async def stream(self, system: str, user: str) -> AsyncIterator[str]:
        logger.info("llm_call", extra={"provider": "alice", "model": self._model, "stream": True})
        async with await self._client.chat.completions.create(
            model=self._model,
            messages=[
                {"role": "system", "content": system},
                {"role": "user", "content": user},
            ],
            stream=True,
            temperature=settings.llm_temperature,  # как в complete()
        ) as resp:
            async for chunk in resp:
                if not chunk.choices:
                    continue
                delta = chunk.choices[0].delta.content
                if delta:
                    yield delta
