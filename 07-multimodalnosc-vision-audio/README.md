# Moduł 7: Multimodalność lokalna — Vision (OCR/dokumenty) i Audio (STT/TTS)

Celem tego modułu jest wejście w najbardziej dochodowe nisze lokalnego AI: czytanie dokumentów wizualnych (**VLM / OCR → JSON**) oraz offline’owe przetwarzanie mowy (**STT `whisper.cpp` → action items** + przegląd Commercial-Safe TTS, który rozwiniemy w pełny projekt w Module 13).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 4: Structured Outputs](../04-inzynieria-wyjscia-i-bezpieczenstwo/02-structured-outputs-gbnf.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `whisper-cpp 1.9.5`, `ffmpeg 9.0.2`, `python3`, `uv`, `jq`, `curl`).
- Dodatkowe modele w cache (100% Commercial-Safe):
  - `unsloth/Qwen3-VL-4B-Instruct-GGUF:Q4_K_M` (`2,38 GiB` + `mmproj-F16.gguf` `797 MiB`, **Apache 2.0**),
  - `ggerganov/whisper.cpp` → `ggml-large-v3-turbo-q5_0.bin` (`547 MiB`, **MIT**).

Wejście do środowiska modułu (z katalogu `07-multimodalnosc-vision-audio/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Lokalne modele Vision-Language (VLM) i OCR dokumentów bezpośrednio do JSON](01-lokalny-vlm-ocr-do-json.md) | `code/01-vlm-ocr-faktura/` | [weryfikacja/01-lokalny-vlm-ocr-do-json.md](weryfikacja/01-lokalny-vlm-ocr-do-json.md) |
| 2 | [2. Lokalne Audio offline: STT (`whisper.cpp`), pipeline Voice-to-Action i przegląd TTS](02-lokalne-audio-stt-i-tts.md) | `code/02-audio-stt-notatki/` | [weryfikacja/02-lokalne-audio-stt-i-tts.md](weryfikacja/02-lokalne-audio-stt-i-tts.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Przegląd lokalnych VLM i OCR (Apache 2.0 / MIT): `Qwen3-VL`, `SmolVLM`, `PaddleOCR-VL`, `DeepSeek-OCR` | [01-lokalny-vlm-ocr-do-json.md — sekcja 1](01-lokalny-vlm-ocr-do-json.md#1-przegląd-lokalnych-modeli-vlm-i-ocr-commercial-safe) |
| Przetwarzanie faktur, paragonów i skanów bezpośrednio do JSON (VLM + Structured Outputs + walidacja arytmetyczna) | [01-lokalny-vlm-ocr-do-json.md — sekcje 2–4](01-lokalny-vlm-ocr-do-json.md#2-jak-działa-vlm-w-llamacpp-projektor-wizyjny-mmproj) |
| Lokalne STT: `whisper.cpp`, MLX Whisper, `NVIDIA Parakeet TDT` (z weryfikacją licencji) | [02-lokalne-audio-stt-i-tts.md — sekcja 1](02-lokalne-audio-stt-i-tts.md#1-lokalne-rozpoznawanie-mowy-stt-whispercpp-mlx-whisper-i-parakeet) |
| Pipeline głosowy Voice-to-Action: nagranie → `whisper-cli` → SLM JSON (`streszczenie`, `decyzje`, `zadania`) | [02-lokalne-audio-stt-i-tts.md — sekcje 2 i 3](02-lokalne-audio-stt-i-tts.md#2-pipeline-voice-to-action-w-go-02-audio-stt-notatki) |
| Przegląd Commercial-Safe TTS (`Piper`, `Kokoro-82M`, `Qwen3-TTS`, `Chatterbox Multilingual`) | [02-lokalne-audio-stt-i-tts.md — sekcja 4](02-lokalne-audio-stt-i-tts.md#4-przegląd-lokalnych-silników-tts-commercial-safe) |
