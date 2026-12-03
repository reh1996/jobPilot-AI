import os
from typing import Protocol

import httpx


class OllamaUnavailable(Exception):
    pass


class ReadinessClient(Protocol):
    async def check(self) -> dict[str, object]: ...


class OllamaClient:
    def __init__(
        self,
        base_url: str,
        chat_model: str,
        embedding_model: str,
        timeout_seconds: float,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.chat_model = chat_model
        self.embedding_model = embedding_model
        self.timeout_seconds = timeout_seconds

    async def check(self) -> dict[str, object]:
        try:
            async with httpx.AsyncClient(timeout=self.timeout_seconds) as client:
                response = await client.get(f"{self.base_url}/api/tags")
                response.raise_for_status()
                payload = response.json()
        except httpx.HTTPError as error:
            raise OllamaUnavailable(f"Ollama API unavailable: {error}") from error
        except ValueError as error:
            raise OllamaUnavailable("Ollama returned invalid JSON") from error

        model_entries = payload.get("models") if isinstance(payload, dict) else None
        if not isinstance(model_entries, list):
            raise OllamaUnavailable("Ollama response did not contain a models list")

        installed = {
            entry.get("name") or entry.get("model")
            for entry in model_entries
            if isinstance(entry, dict)
        }
        chat_available = _model_is_installed(self.chat_model, installed)
        embedding_available = _model_is_installed(self.embedding_model, installed)
        return {
            "ollama": "available",
            "models_available": chat_available and embedding_available,
            "models": {
                "chat": {"name": self.chat_model, "available": chat_available},
                "embedding": {
                    "name": self.embedding_model,
                    "available": embedding_available,
                },
            },
        }


def _model_is_installed(model: str, installed: set[object]) -> bool:
    candidates = {model, f"{model}:latest"} if ":" not in model else {model}
    return bool(candidates.intersection(installed))


def configured_ollama_client() -> OllamaClient:
    try:
        timeout_seconds = float(os.getenv("OLLAMA_TIMEOUT_SECONDS", "3"))
    except ValueError as error:
        raise ValueError("OLLAMA_TIMEOUT_SECONDS must be a number") from error
    if timeout_seconds <= 0:
        raise ValueError("OLLAMA_TIMEOUT_SECONDS must be greater than zero")

    return OllamaClient(
        base_url=os.getenv("OLLAMA_BASE_URL", "http://127.0.0.1:11434"),
        chat_model=os.getenv("OLLAMA_CHAT_MODEL", "qwen3:8b"),
        embedding_model=os.getenv("OLLAMA_EMBEDDING_MODEL", "nomic-embed-text"),
        timeout_seconds=timeout_seconds,
    )
