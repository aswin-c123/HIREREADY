import os
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def _load_env() -> None:
    f = ROOT.parents[1] / ".env"
    if f.exists():
        for line in f.read_text(encoding="utf-8").splitlines():
            if "=" in line and not line.lstrip().startswith("#"):
                k, v = line.split("=", 1)
                os.environ.setdefault(k.strip(), v.strip().strip('"'))


_load_env()


@dataclass(frozen=True)
class Config:
    secret: str = os.environ.get("API_JWT_SECRET", "")
    fake: bool = os.environ.get("VOICE_FAKE") == "1"
    stt_model: str = os.environ.get("STT_MODEL", "small.en")
    tts_model: str = os.environ.get("TTS_MODEL", str(ROOT / "models" / "kokoro-v1.0.int8.onnx"))
    tts_voices: str = os.environ.get("TTS_VOICES", str(ROOT / "models" / "voices-v1.0.bin"))
    voice: str = os.environ.get("TTS_VOICE", "af_heart")
    max_audio_bytes: int = 6 * 1024 * 1024
    max_audio_seconds: float = 180.0
    max_text_chars: int = 500


CFG = Config()
