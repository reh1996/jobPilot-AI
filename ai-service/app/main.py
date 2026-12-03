from fastapi import FastAPI
from fastapi.responses import JSONResponse

from app.ollama import (
    OllamaUnavailable,
    ReadinessClient,
    configured_ollama_client,
)


def create_app(readiness_client: ReadinessClient | None = None) -> FastAPI:
    client = readiness_client or configured_ollama_client()
    app = FastAPI(title="JobPilot AI Service", version="0.1.0")

    @app.get("/healthz")
    async def healthz() -> dict[str, str]:
        return {"status": "ok", "service": "ai-service"}

    @app.get("/readyz")
    async def readyz() -> JSONResponse:
        try:
            dependency_status = await client.check()
        except OllamaUnavailable as error:
            return JSONResponse(
                status_code=503,
                content={
                    "status": "not_ready",
                    "service": "ai-service",
                    "reason": str(error),
                },
            )

        if dependency_status["models_available"] is not True:
            return JSONResponse(
                status_code=503,
                content={
                    "status": "not_ready",
                    "service": "ai-service",
                    **dependency_status,
                },
            )
        return JSONResponse(
            status_code=200,
            content={
                "status": "ready",
                "service": "ai-service",
                **dependency_status,
            },
        )

    return app


app = create_app()
