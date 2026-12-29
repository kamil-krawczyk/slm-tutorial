# Moduł 19: Projekt praktyczny — Lokalny TTS oparty na SLM i Aplikacja Lektorska

Celem tego modułu jest zbudowanie kompletnego, działającego w 100% offline i w pełni bezpiecznego komercyjnie (Apache 2.0 / MIT) systemu **„Lokalny Lektor SLM”**: od teorii LLM-TTS i kodeków 12 Hz, przez natywny silnik **Qwen3-TTS** w **MLX-Audio**, strumieniowy serwer TTS w **Go** (kompatybilny z OpenAI API, z cache'em SHA-256 i przerywaniem *barge-in*), aż po aplikację desktopową we **Flutterze** oraz **zero-shot voice cloning** i **fine-tuning LoRA pod język polski** (+ gotowe polskie silniki bez treningu).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 7 (Multimodalność Audio)](../07-multimodalnosc-vision-audio/README.md), [Modułu 9 (Praktyka w Go)](../09-praktyka-go/README.md) oraz [Modułu 10 (Praktyka w Dart i Flutter)](../10-praktyka-dart-flutter/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `python3`, `uv`, `ffmpeg 9.0.2`, `jq`, `curl` + Flutter z Homebrew).
- Silnik MLX (`code/02-silnik-qwen3-tts-mlx/`): `mlx-audio 0.6.13` (MIT), `mlx 0.33.0`, `soundfile 0.14.0`.
- Modele Commercial-Safe (**Apache 2.0 / MIT**):
  - `mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` (NEO, SHA `049ef77f`, Apache 2.0)
  - `mlx-community/Qwen3-TTS-12Hz-1.7B-CustomVoice-8bit` (PRO, SHA `41d3337e`, Apache 2.0)
  - `mlx-community/Qwen3-TTS-12Hz-0.6B-Base-8bit` (klonowanie / LoRA, SHA `50f45ef0`, Apache 2.0)
  - `mlx-community/Qwen3-TTS-12Hz-1.7B-VoiceDesign-8bit` (projektowanie barwy głosu z opisu, SHA `f90d6177`, Apache 2.0)
  - `mlx-community/chatterbox-multilingual-v3` (SHA `03565773`, MIT — natywny język polski + klonowanie `ref_audio`)

Wejście do środowiska modułu (z katalogu `19-projekt-lokalny-tts-slm/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Jak mały LLM generuje mowę: teoria LLM-TTS, kodeki audio i licencje](01-teoria-llm-tts-i-kodeki.md) | *(architektura i audyt licencji)* | [weryfikacja/01-teoria-llm-tts-i-kodeki.md](weryfikacja/01-teoria-llm-tts-i-kodeki.md) |
| 2 | [2. Silnik Qwen3-TTS w MLX: normalizator tekstu, emocje i benchmark RTF / TTFA](02-qwen3-tts-mlx-i-benchmark.md) | `code/02-silnik-qwen3-tts-mlx/` | [weryfikacja/02-qwen3-tts-mlx-i-benchmark.md](weryfikacja/02-qwen3-tts-mlx-i-benchmark.md) |
| 3 | [3. Streaming audio i własny lokalny serwer TTS w Go](03-serwer-tts-streaming-go.md) | `code/03-serwer-tts-go/` | [weryfikacja/03-serwer-tts-streaming-go.md](weryfikacja/03-serwer-tts-streaming-go.md) |
| 4 | [4. Aplikacja lektorska we Flutterze: Tekst → Mowa na żywo i eksport WAV](04-aplikacja-lektorska-flutter.md) | `code/04-lokalny_lektor_flutter/` | [weryfikacja/04-aplikacja-lektorska-flutter.md](weryfikacja/04-aplikacja-lektorska-flutter.md) |
| 5 | [5. Klonowanie głosu, język polski i projektowanie własnego lektora (VoiceDesign → Chatterbox v3)](05-klonowanie-i-polski-lora.md) | `code/05-klonowanie-i-polski-lora/` | [weryfikacja/05-klonowanie-i-polski-lora.md](weryfikacja/05-klonowanie-i-polski-lora.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Teoria LLM-TTS vs VITS/Piper, kodeki (`12Hz`, `SNAC`, `WavTokenizer`), macierz Commercial-Safe NEO vs PRO | [01-teoria-llm-tts-i-kodeki.md](01-teoria-llm-tts-i-kodeki.md#jak-dźwięk-zamienia-się-w-tokeny-kodeki-neuronowe-12hz-snac-wavtokenizer) |
| Uruchomienie Qwen3-TTS w MLX, normalizacja tekstu, `CustomVoice`/`VoiceDesign`, benchmark RTF i TTFA | [02-qwen3-tts-mlx-i-benchmark.md](02-qwen3-tts-mlx-i-benchmark.md#rzeczywiste-pomiary-06b-klasa-neo-kontra-17b-klasa-pro) |
| Streaming audio, serwer TTS w Go (`/v1/audio/speech`, `/v1/audio/stream`), `barge-in` (`Context`), kolejka i cache | [03-serwer-tts-streaming-go.md](03-serwer-tts-streaming-go.md#4-implementacja-wielomodelowy-worker-mlx--serwer-tts-w-go) |
| Aplikacja lektorska we Flutterze (Czytaj/Pauza/Stop, podświetlanie zdań, eksport WAV) | [04-aplikacja-lektorska-flutter.md](04-aplikacja-lektorska-flutter.md#1-zasada-invisible-ai-w-wielojęzycznej-aplikacji-tts) |
| Zero-shot voice cloning (`Qwen3-TTS-12Hz-Base`), fine-tuning LoRA pod polski (PRO → NEO) + Chatterbox Multilingual (MIT) / Piper | [05-klonowanie-i-polski-lora.md](05-klonowanie-i-polski-lora.md#1-zero-shot-voice-cloning-na-qwen3-tts-12hz-06b-base-8bit) |
