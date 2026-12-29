# Dziennik weryfikacji — Moduł 2, Lekcja 3: Formaty modeli i środowiska sprzętowe

- **Data:** 2026-12-28
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS 27.3.1 (Build 26C91, `darwin/arm64`)
- **Środowisko:**
  - `02-sprzet-i-kwantyzacja/shell.nix`: `go 1.27.4`, `llama-cpp 1.1.1`, `uv 0.13.10`
  - `code/03-gguf-vs-mlx/mlx_bench/.venv` (`uv.lock`): CPython `3.12.16` arm64, `mlx 0.33.0`, `mlx-metal 0.33.0`, `mlx-lm 0.32.2`, `transformers 5.27.1`, `huggingface-hub 2.8.0`.

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium | Rewizja (SHA) | Rozmiar | Licencja i link |
|---|---|---|---|---|
| Qwen3 4B (MLX 4-bit) | `mlx-community/Qwen3-4B-4bit` | `4dcb3d101c2a062e5c1d4bb173588c54ea6c4d25` | 2 158 MiB (~2,11 GiB) | **Apache 2.0** — https://huggingface.co/mlx-community/Qwen3-4B-4bit |
| Pliki GGUF z lekcji 1 i 2 | `Bielik-1.5B`, `Qwen3-4B`, `Qwen3-8B`, `Qwen3-14B`, `Qwen3-32B` | jak w dziennikach L1/L2 | 1,58–18,40 GiB | **Apache 2.0** |

## Przebieg weryfikacji poleceń i kodu

### 1. Parser nagłówka GGUF (`code/03-gguf-vs-mlx/naglowek_gguf`)
- **Status:** `uruchomione`
- **Surowe wyjście (`go test -v ./...` oraz `go run .`):**
  ```text
  PASS
  ok  	naglowek_gguf	0.304s
  Bielik-1.5B-v3.0-Instruct.Q8_0.gguf
    format: GGUF v3 | rozmiar: 1.58 GiB | tensory: 515 | wpisy metadanych KV: 42
  Qwen3-4B-Q4_K_M.gguf
    format: GGUF v3 | rozmiar: 2.33 GiB | tensory: 398 | wpisy metadanych KV: 28
  Qwen3-14B-Q4_K_M.gguf
    format: GGUF v3 | rozmiar: 8.38 GiB | tensory: 443 | wpisy metadanych KV: 28
  ```

### 2. Benchmark MLX (`code/03-gguf-vs-mlx/mlx_bench/bench_mlx.py`)
- **Status:** `uruchomione`
- **Surowe wyjście:**
  ```text
  Urządzenie MLX: Device(gpu, 0) | Model: mlx-community/Qwen3-4B-4bit
  Aktywna pamięć Metal po załadowaniu wag: 2159.8 MiB
  Próba 1 (prompt 787 tok, gen 26 tok): prefill 861.9 tok/s (TTFT 913 ms) | decode 91.4 tok/s | szczyt Metal 3051.3 MiB
  Próba 2 (prompt 787 tok, gen 26 tok): prefill 857.0 tok/s (TTFT 918 ms) | decode 91.2 tok/s | szczyt Metal 3051.3 MiB
  Próba 3 (prompt 787 tok, gen 26 tok): prefill 860.3 tok/s (TTFT 915 ms) | decode 90.9 tok/s | szczyt Metal 3051.3 MiB
  Zakres 3 prób (prompt ~787 tok): prefill 857.0–861.9 tok/s (mediana 860.3) | decode 90.9–91.4 tok/s (mediana 91.2)
  Dłuższy prompt (3091 tok): prefill 794.8 tok/s (TTFT 3889 ms) | decode 79.9 tok/s | szczyt Metal 3218.4 MiB
  ```

## Weryfikacja ćwiczeń, mutacji i `sprawdz_lekcje.py`

- **Ćwiczenie 1 (inspekcja tensorów):** `uruchomione` — `Qwen3-8B-Q8_0.gguf` = `399` tensorów, `Qwen3-32B-Q4_K_M.gguf` = `707` tensorów.
- **Test mutacyjny `naglowek_gguf`:** po naprawieniu testu na pełne 24 bajty wyłączenie warunku `"GGUF"` obaliło `TestOdczytajNaglowekGGUF` (`MUTACJA_GGUF_OK`).
- **Wszystkie testy Go Modułu 2 (`go test -count=1`):** `PASS` (`kalkulator_sprzetu`, `test_kwantyzacji`, `naglowek_gguf`).
- **`narzedzia/sprawdz_lekcje.py`:** `OK: sprawdzono plików: 19, 0 błędów.`

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-28: `mlx-community/Qwen3-4B-4bit` (Apache 2.0) — https://huggingface.co/mlx-community/Qwen3-4B-4bit
- 2026-12-28: `mlx 0.33.0` i `mlx-lm 0.32.2` sprawdzone lokalnie na Apple M4 Pro.
