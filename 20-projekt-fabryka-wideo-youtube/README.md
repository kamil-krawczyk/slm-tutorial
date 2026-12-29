# Moduł 20: Projekt praktyczny — Lokalna Fabryka Wideo na YouTube (100% Free & Commercial-Safe)

Celem tego finałowego modułu jest zbudowanie w 100% darmowego, działającego lokalnie i w pełni bezpiecznego do komercyjnej monetyzacji (JDG / YouTube Partner Program) narzędzia **„SLM Video Studio”** w **Go**, które z krótkich notatek lub tematu generuje gotowy film **YouTube 16:9 (1080p)** oraz pionowy skrót **YouTube Shorts 9:16**, z lektorem wyrównanym do **`-14 LUFS`**, napisami **`.srt`** z lokalnego **Whispera**, podkładem z *audio ducking* oraz szybkim **cache scen SHA-256**.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 4 (Structured Outputs)](../04-inzynieria-wyjscia-i-bezpieczenstwo/README.md), [Modułu 5 (Workflows)](../05-workflow-i-context-engineering/README.md), [Modułu 9 (Go)](../09-praktyka-go/README.md) oraz [Modułu 19 (Lokalny TTS SLM)](../19-projekt-lokalny-tts-slm/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `whisper-cpp 1.9.5`, `ffmpeg 9.0.2`, `python3`, `uv`, `jq`, `curl`).
- Stos 100% Commercial-Safe (**Apache 2.0 / MIT / LGPL**):
  - `Qwen/Qwen3-4B-GGUF:Q4_K_M` (Apache 2.0 — scenopis JSON i pętla samonaprawcza)
  - Lokalny serwer TTS z Modułu 19 (`Qwen3-TTS` Apache 2.0 / `Chatterbox Multilingual` MIT)
  - `whisper-cli 1.9.5` + `ggml-large-v3-turbo-q5_0.bin` (MIT — napisy `.srt`)
  - `ffmpeg 9.0.2` (`loudnorm`, `xfade`, `sidechaincompress`, `subtitles`, `drawtext`, `zoompan`)
  - Opcjonalnie: **Manim CE `0.22.1`** (MIT) oraz **FLUX.2 [klein] 4B** (`black-forest-labs/FLUX.2-klein-4B`, Apache 2.0 + `mflux 0.25.0`, MIT)

Wejście do środowiska modułu (z katalogu `20-projekt-fabryka-wideo-youtube/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Architektura Fabryki Wideo YouTube (100% Free & Commercial-Safe) i Scenopis JSON](01-architektura-i-scenopis-json.md) | `code/01-scenopis-json/` | [weryfikacja/01-architektura-i-scenopis-json.md](weryfikacja/01-architektura-i-scenopis-json.md) |
| 2 | [2. Scenariusz, ścieżka lektorska (-14 LUFS) i napisy Whisper SRT](02-scenariusz-lektor-lufs-srt.md) | `code/02-fabryka-wideo-go/` | [weryfikacja/02-scenariusz-lektor-lufs-srt.md](weryfikacja/02-scenariusz-lektor-lufs-srt.md) |
| 3 | [3. Spójna grafika z kodu (Ścieżka A: Wektor/Manim + samonaprawa) i Ścieżka B (FLUX + Ken Burns)](03-grafika-animacje-i-samonaprawa.md) | `code/02-fabryka-wideo-go/` | [weryfikacja/03-grafika-animacje-i-samonaprawa.md](weryfikacja/03-grafika-animacje-i-samonaprawa.md) |
| 4 | [4. Automatyczny montaż MP4 w ffmpeg (16:9 + Shorts 9:16, audio ducking i rozdziały)](04-montaz-ffmpeg-16-9-i-shorts.md) | `code/02-fabryka-wideo-go/` | [weryfikacja/04-montaz-ffmpeg-16-9-i-shorts.md](weryfikacja/04-montaz-ffmpeg-16-9-i-shorts.md) |
| 5 | [5. Monetyzacja YouTube (YPP / JDG), ochrona przed „AI slop” i cache scen w Go](05-monetyzacja-ypp-i-cache-scen.md) | `code/02-fabryka-wideo-go/` | [weryfikacja/05-monetyzacja-ypp-i-cache-scen.md](weryfikacja/05-monetyzacja-ypp-i-cache-scen.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Architektura „Scenopis → Audio → Animacja → MP4” (100% MIT / Apache 2.0 / LGPL) + JSON Schema scenopisu | [01-architektura-i-scenopis-json.md](01-architektura-i-scenopis-json.md#stos-100-commercial-safe-zweryfikowany-w-api-hf--pypi) |
| Pipeline w Go: TTS na scenę, `ffprobe`, wyrównanie do **`-14 LUFS`** (`ffmpeg loudnorm`), napisy `.srt` z lokalnego Whispera | [02-scenariusz-lektor-lufs-srt.md](02-scenariusz-lektor-lufs-srt.md#dlaczego-audio-dyktuje-długość-każdej-sceny-wideo-a-nie-odwrotnie) |
| Ścieżka A (wektor/Manim/szablon marki + pętla samonaprawcza) i Ścieżka B (`FLUX.2 [klein] 4B` + Ken Burns) | [03-grafika-animacje-i-samonaprawa.md](03-grafika-animacje-i-samonaprawa.md#ścieżka-a-100-wektorkod-dla-neo-8-gb-i-pro-48-gb) |
| Montaż `ffmpeg`: `xfade`, muzyka CC0 + `sidechaincompress` (*audio ducking*), napisy `.srt`, 16:9 + Shorts 9:16 + rozdziały | [04-montaz-ffmpeg-16-9-i-shorts.md](04-montaz-ffmpeg-16-9-i-shorts.md#rzeczywiste-wyniki-montażu-169-i-916--wariant-polski--lang-pl-i-angielski--lang-english) |
| Zasady YPP / JDG, workflow *human-in-the-loop* przeciwko „AI slop” oraz **cache scen w Go (SHA-256)** | [05-monetyzacja-ypp-i-cache-scen.md](05-monetyzacja-ypp-i-cache-scen.md#cache-scen-sha-256-w-go-błyskawiczna-iteracja-po-edycji-1-sceny) |
