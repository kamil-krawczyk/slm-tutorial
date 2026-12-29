# Dziennik weryfikacji — Moduł 17, Lekcja 2: Voice B2B i playbooki sektorowe

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM, macOS (`darwin/arm64`)
- **Typ lekcji:** architektura i budżety opóźnień Voice B2B oraz 5 technicznych playbooków sektorowych (bez osobnego programu w `code/`).

## Przebieg weryfikacji

### 1. Spójność budżetu opóźnień z pomiarami serii
- **Status:** `uruchomione` (weryfikacja krzyżowa z dziennikami Modułów 7, 13 i 17)
- **Sprawdzone liczby:** TTFT `Qwen3-4B-Q4_K_M` (`63,6 ms` przy 1 użytkowniku, `806,5 ms` przy 10 użytkownikach — Moduł 15/01), lokalny STT `whisper.cpp` (Moduł 7/02) oraz streaming TTS z *barge-in* (Moduł 19/03).

### 2. Walidator `narzedzia/sprawdz_lekcje.py`
- **Status:** `uruchomione` — `0 błędów` (linki, struktura, kotwice).

## Źródła faktów i licencji (sprawdzono 2026-12-29)
- 2026-12-29: Pomiary TTFT — `../15-day2-operations-on-premise/weryfikacja/01-load-test-kolejki-i-degradacja.md`
- 2026-12-29: Pomiary STT/TTS (MIT / Apache 2.0) — `../07-multimodalnosc-vision-audio/weryfikacja/02-lokalne-audio-stt-i-tts.md` oraz `../19-projekt-lokalny-tts-slm/weryfikacja/03-serwer-tts-streaming-go.md`.
