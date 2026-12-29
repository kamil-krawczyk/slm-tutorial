# Dziennik weryfikacji: Moduł 09, Lekcja 01 — Architektura Go, Sidecar i Multi-user

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `09-praktyka-go/01-architektura-go-sidecar-i-multiuser.md`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`)

## 1. Weryfikacja merytoryczna i techniczna

- Lekcja architektoniczna (bez osobnego programu w `code/` — pełna implementacja wszystkich omawianych wzorców: `SidecarLlama`, `WywolajStrumienSSE` z `context.Context`, `PulaInferencji` z `ErrKolejkaPelna`, oraz pomiary 6 równoległych pracowników na `-np 2` znajdują się w Lekcji 2 i `code/01-asystent-onpremise/`).
- Zweryfikowano licencje omawianych bibliotek Go: `stdlib` (BSD-3), `ollama/api` (MIT), `openai-go` (Apache 2.0), `langchaingo` (MIT), `Firebase Genkit for Go` (Apache 2.0).
- Sprawdzono obliczenia pamięci KV Cache dla `Qwen3-14B` (`-np 4 × 4096 = 16 384 tok` → `~2,50 GiB` w `f16` / `~1,25 GiB` w `q8_0`).
