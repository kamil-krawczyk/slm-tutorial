# Dziennik weryfikacji: Moduł 07, Lekcja 02 — Lokalne Audio (STT whisper.cpp + Voice-to-Action + przegląd TTS)

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `07-multimodalnosc-vision-audio/02-lokalne-audio-stt-i-tts.md`
- **Kod lekcji:** `07-multimodalnosc-vision-audio/code/02-audio-stt-notatki/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `whisper-cpp 1.9.5`, `ffmpeg 9.0.2`, `llama-cpp 1.1.1`)

## 1. Zweryfikowane modele i licencje

- `ggerganov/whisper.cpp` → `ggml-large-v3-turbo-q5_0.bin` (`548 MiB`, SHA `5359861c`, licencja `mit`).
- `nvidia/parakeet-tdt-0.6b-v3`: zweryfikowano w API HF (`SHA 541d1f99`, `parakeet-tdt-0.6b-v3.q8_0.gguf 680 MiB`) — rzeczywista licencja to **`cc-by-4.0`** (poprawiono hipotezę planu o Apache 2.0!).

## 2. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.237s` — `TestWyczyscTranskrypcje`).
- Test mutacyjny: usunięcie `t = wzorTimestamp.ReplaceAllString(t, "")` spowodowało porażkę `TestWyczyscTranskrypcje` — mutacja zabita.

## 3. Uruchomienie na żywo (`whisper-cli` + `Qwen3-4B-Q4_K_M`)

- Wygenerowana próbka: `/tmp/m7_test/spotkanie_testowe.wav` (`16000 Hz`, mono, `14.841 s`, głos `Zosia pl_PL`).
- `whisper-cli -l pl`: czas `4.242 s`, **`RTF = 0.286` (3,5× szybciej niż real-time)**, bezbłędna polska transkrypcja.
- `Qwen3-4B` + JSON Schema: wyodrębniono `1` decyzję (`Przejście na lokalny serwer modeli z dnia 1 sierpnia.`) oraz `2` zadania (`Anna / piątek`, `Piotr / poniedziałek`).
