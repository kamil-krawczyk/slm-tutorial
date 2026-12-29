# Log weryfikacji — Moduł 19, Lekcja 3 (`03-serwer-tts-streaming-go.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `go 1.27.4`, `mlx-audio 0.6.13`, `ffmpeg 9.0.2`
- **Kod:** `19-projekt-lokalny-tts-slm/code/03-serwer-tts-go/` + `02-silnik-qwen3-tts-mlx/tts_worker.py`

## 1. Testy jednostkowe i test mutacyjny (Go)

- `go test -v ./...`: **3/3 PASS** (`0.383s`):
  - `TestPodzielNaZdaniaChroniSkroty` — PASS
  - `TestPolaczWAVICacheOrazStreaming` — PASS (sklejanie PCM 16-bit WAV + 100% cache hit na `/v1/audio/stream`)
  - `TestAnulowanieBargeIn` — PASS (natychmiastowe przerwanie po `context deadline`)
- **Test mutacyjny:** zamiana `!jestSkrotem` na `true` w `PodzielNaZdania` została natychmiast wykryta (`MUTATION KILLED OK`), po czym mutację cofnięto i potwierdzono PASS.

## 2. Weryfikacja na żywo E2E (`tts_worker.py` + serwer Go + `curl` + `ffprobe`)

- Model w workerze: `mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` (Apache 2.0) na porcie `8091`, serwer Go na porcie `8090`.
- `POST /v1/audio/stream` (1. uruchomienie, zimny MLX):
  - Zdanie 0: `z_cache: false`, `czas_ms: 845`, `wav_b64_len: 184380`
  - Zdanie 1: `z_cache: false`, `czas_ms: 927`, `wav_b64_len: 250940`
- `POST /v1/audio/stream` (2. uruchomienie, ciepły dyskowy cache SHA-256):
  - Zdanie 0: `z_cache: true`, **`czas_ms: 0`**
  - Zdanie 1: `z_cache: true`, **`czas_ms: 0`**
- `POST /v1/audio/speech` (sklejony plik `/tmp/m13_go_speech.wav`):
  - `ffprobe`: `codec_name=pcm_s16le`, `sample_rate=24000`, `channels=1`, `duration=6.800000`, `size=326444`
  - `volumedetect`: `mean_volume: -21.4 dB`, `max_volume: -2.8 dB` (poprawne, niebędące ciszą audio).

## 3. Weryfikacja dynamicznego routingu PL ⇄ EN (`RouterModeliMLX`, 2026-12-29)

- `test_router_worker.py`: **3/3 OK** + test mutacyjny zwalniania RAM w trybie `lazy` (NEO 8 GB) zabity (`MUTATION KILLED OK`).
- Na żywo (`tts_worker.py --ram-mode preload` + serwer Go `:8090`):
  - `lang_code: "pl"` → automatyczny routing do `mlx-community/chatterbox-4bit` (`czas_ms: 1615`).
  - `lang_code: "english"` → automatyczny routing do `mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` (`czas_ms: 1296`) na tym samym endpoincie bez restartu.
