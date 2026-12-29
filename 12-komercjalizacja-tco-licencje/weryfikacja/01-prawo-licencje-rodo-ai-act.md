# Dziennik weryfikacji — Moduł 12, Lekcja 1: Prawo, licencje i RODO / AI Act

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM, macOS (`darwin/arm64`)
- **Plik lekcji:** `12-komercjalizacja-tco-licencje/01-prawo-licencje-rodo-ai-act.md`
- **Typ lekcji:** analiza licencji modeli i ram regulacyjnych (bez osobnego programu w `code/` — kalkulator TCO/ROI i testy znajdują się w Lekcji 2).

## Przebieg weryfikacji

### 1. Weryfikacja licencji omawianych rodzin modeli
- **Status:** `uruchomione` (potwierdzone przez API Hugging Face i pliki `LICENSE` w Modułach 3–8)
- **Zakres:** Apache 2.0 (`Qwen3`, `Bielik v3`, `Ministral 3`, `IBM Granite 4`), MIT (`Phi-4`, `whisper.cpp`, `llama.cpp`), oraz rozróżnienie licencji z warunkami (`Llama Community License`, `Gemma Terms of Use`), których seria świadomie nie używa w kodzie.

### 2. Walidator `narzedzia/sprawdz_lekcje.py`
- **Status:** `uruchomione` — `0 błędów`.

## Źródła faktów i licencji (sprawdzono 2026-12-29)
- 2026-12-29: `Qwen/Qwen3-4B-GGUF` (Apache 2.0) — https://huggingface.co/Qwen/Qwen3-4B-GGUF/raw/main/LICENSE
- 2026-12-29: `speakleash/Bielik-4.5B-v3.0-Instruct` (Apache 2.0) — https://huggingface.co/speakleash/Bielik-4.5B-v3.0-Instruct
- 2026-12-29: Audyt licencji HF z Modułu 3 — `../03-ekosystem-i-optymalizacja/weryfikacja/01-rodziny-modeli-i-karty-hf.md`.
