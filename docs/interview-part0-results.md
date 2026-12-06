# Mock interview, Part 0: speed measurements

Measured on 2026-12-06 on the development laptop: Ryzen 5 7535HS (6 cores), 15 GB RAM, RTX 3050 Laptop with 4 GB of GPU memory. Nothing in the repo changed; the benchmark scripts live outside it. Test audio was synthetic speech (Kokoro), so word error rates are optimistic. Rerun with a real recording before relying on them.

## Results

| Part | Choice | Result |
|---|---|---|
| Brain | Qwen3 4B Instruct 2507, Q4_K_M, all layers on the GPU | 56 tokens/s. First token 0.05 s, first sentence 0.3 to 0.5 s, whole reply 0.7 s. 2.9 GB of GPU memory at a 4096 context. |
| Brain, Ollama default | same model | 20 to 26 tokens/s, first sentence about 0.9 to 1.0 s, because Ollama left 28 to 34% of the model on the CPU. Setting `num_gpu` high in the request fixes it. |
| Brain, smaller | Qwen3 1.7B | 115 tokens/s, whole reply 0.28 s, 1.7 GB. Its question ignored the resume project in the one sample, so quality needs the evaluation set before using it. |
| Speech to text | faster-whisper base.en, int8, CPU | 2.1 s for a 25 s answer. 0.6 to 0.8 s for the last 4 s. WER 2.7% (synthetic audio). |
| Speech to text | faster-whisper small.en, int8, CPU | 3.5 s for a 25 s answer. 1.8 to 2.2 s for the last 4 s. WER 2.7% (synthetic audio). |
| Voice | Kokoro 82M ONNX, CPU | Real-time factor about 0.35, so 1 s of speech takes 0.35 s. The int8 file is no faster than the full file. |
| Whole turn | base.en, Qwen3 4B all on GPU, Kokoro first clause | Median 1.72 s from the end of the answer to the first audio (0.71 speech to text, 0.58 brain, 0.47 voice). |
| Whole turn | small.en instead of base.en | Median about 4.1 s with the first sentence unsplit. Too slow. |

The 1.72 s excludes deciding that you have finished speaking, which was not measured (budget 0.2 to 0.4 s). So the expected time to first spoken word is about 2 s.

## What these mean

- The 2.5 s target is reachable on this laptop, but only with three settings: all model layers on the GPU, the small English speech model, and speaking the first clause as soon as it exists.
- GPU memory is tight. The brain at a 4096 context uses about 2.9 of 4 GB. An earlier check showed 2 GB in use by other programs. If they come back, the model will not fit and Ollama will offload layers, which makes it two to three times slower.
- Cold start of the brain was 3 to 87 s depending on whether the model file was in the disk cache. Load it at server start, never per interview.
- The first spoken chunk is a short clause (about 1 s of audio). The next chunk has to be ready before it ends. Voice synthesis runs at about 0.35 s per second of audio, so this is plausible but unproven. Check in the voice part.

## Not yet measured

- Deciding that you finished speaking (Silero VAD and Smart Turn).
- Speech to text on a real voice, with noise and an accent.
- Question quality of the 4B and 1.7B models on real resumes and job descriptions.
- Memory use and speed with Langfuse, RabbitMQ, Redis and Postgres running alongside.
- Sustained use: heat and clocks over a 20 minute interview.

## Setup used

- Ollama 0.40.21 (already installed). Server started with `OLLAMA_FLASH_ATTENTION=1` and `OLLAMA_KV_CACHE_TYPE=q8_0`. Request options: `num_gpu: 99`, `num_ctx: 4096`, `num_predict: 80`, `keep_alive: 30m`, JSON schema output.
- Models: `qwen3:4b-instruct-2507-q4_K_M` (2.5 GB), `qwen3:1.7b` (1.4 GB).
- Python 3.12 venv with faster-whisper 1.2.1, kokoro-onnx 0.6.1, onnxruntime 1.32.0, av 15.1.0 (av 16 and later break faster-whisper 1.2.1).
- Kokoro files `kokoro-v1.0.onnx` and `voices-v1.0.bin` from the kokoro-onnx model-files-v1.0 release.
