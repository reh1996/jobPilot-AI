import asyncio

import httpx
from fastapi import FastAPI

from app.main import create_app
from app.ollama import OllamaUnavailable


class StubReadinessClient:
    def __init__(self, result: dict[str, object] | Exception) -> None:
        self.result = result

    async def check(self) -> dict[str, object]:
        if isinstance(self.result, Exception):
            raise self.result
        return self.result


def request(app: FastAPI, path: str) -> httpx.Response:
    async def send() -> httpx.Response:
        transport = httpx.ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://testserver") as client:
            return await client.get(path)

    return asyncio.run(send())


def test_health_is_ok_without_model_dependency() -> None:
    response = request(create_app(StubReadinessClient(OllamaUnavailable("offline"))), "/healthz")
    assert response.status_code == 200
    assert response.json() == {"status": "ok", "service": "ai-service"}


def test_readiness_reports_missing_ollama() -> None:
    response = request(create_app(StubReadinessClient(OllamaUnavailable("offline"))), "/readyz")
    assert response.status_code == 503
    assert response.json()["reason"] == "offline"


def test_readiness_reports_missing_models() -> None:
    app = create_app(
        StubReadinessClient(
            {
                "ollama": "available",
                "models_available": False,
                "models": {"chat": {"available": True}, "embedding": {"available": False}},
            }
        )
    )
    response = request(app, "/readyz")
    assert response.status_code == 503
    assert response.json()["models"]["embedding"]["available"] is False


def test_readiness_is_ready_when_models_are_present() -> None:
    app = create_app(
        StubReadinessClient(
            {
                "ollama": "available",
                "models_available": True,
                "models": {"chat": {"available": True}, "embedding": {"available": True}},
            }
        )
    )
    response = request(app, "/readyz")
    assert response.status_code == 200
    assert response.json()["status"] == "ready"
