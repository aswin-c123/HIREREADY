"""Settings, read from the environment (the repo's .env is loaded when present)."""
from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path


def _load_dotenv() -> None:
    for p in [Path(".env"), Path("../../.env"), Path(__file__).resolve().parents[3] / ".env"]:
        if p.is_file():
            for line in p.read_text(encoding="utf-8").splitlines():
                line = line.strip()
                if line and not line.startswith("#") and "=" in line:
                    k, v = line.split("=", 1)
                    os.environ.setdefault(k.strip(), v.strip())
            return


_load_dotenv()


def _int(name: str, default: int) -> int:
    try:
        return int(os.environ.get(name, default))
    except ValueError:
        return default


@dataclass(frozen=True)
class Config:
    ollama_url: str = os.environ.get("OLLAMA_URL", "http://127.0.0.1:11434")
    model: str = os.environ.get("BRAIN_MODEL", "qwen3:4b-instruct-2507-q4_K_M")
    fallback_model: str = os.environ.get("BRAIN_FALLBACK_MODEL", "qwen3:1.7b")
    # 99 asks Ollama to put every layer on the GPU. Part 0 measured this 2 to 3 times faster than its default.
    num_gpu: int = _int("BRAIN_NUM_GPU", 99)
    num_ctx: int = _int("BRAIN_NUM_CTX", 4096)
    keep_alive: str = os.environ.get("BRAIN_KEEP_ALIVE", "24h")
    fake: bool = os.environ.get("BRAIN_FAKE", "") == "1"
    # a failed top level is retried after this many seconds, in case GPU memory was freed
    recover_after_s: int = _int("BRAIN_RECOVER_AFTER_S", 300)
    call_timeout_s: int = _int("BRAIN_CALL_TIMEOUT_S", 45)
    # shared with the Go API so only it can call the brain
    secret: str = os.environ.get("API_JWT_SECRET", "")


CFG = Config()
