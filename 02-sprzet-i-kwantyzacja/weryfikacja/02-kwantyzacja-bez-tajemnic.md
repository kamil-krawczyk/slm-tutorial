# Dziennik weryfikacji — Moduł 2, Lekcja 2: Kwantyzacja bez tajemnic

- **Data:** 2026-12-28
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS 27.3.1 (Build 26C91, `darwin/arm64`)
- **Środowisko (`02-sprzet-i-kwantyzacja/shell.nix`):** `nixpkgs 27.05pre-git`, `go 1.27.4`, `llama-cpp 1.1.1 (build 12977)`, `uv 0.13.10`.

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / plik | Rewizja (SHA) | Rozmiar pliku | Licencja i link |
|---|---|---|---|---|
| Qwen3 4B (`Q8_0`) | `unsloth/Qwen3-4B-GGUF` / `Qwen3-4B-Q8_0.gguf` | `22c9fc8a8c7700b76a1789366280a6a5a1ad1120` | 4 082 MiB (3,98 GiB) | **Apache 2.0** — https://huggingface.co/unsloth/Qwen3-4B-GGUF |
| Qwen3 4B (`Q4_K_M`) | `Qwen/Qwen3-4B-GGUF` / `Qwen3-4B-Q4_K_M.gguf` | `bc640142c66e1fdd12af0bd68f40445458f3869b` | 2 381 MiB (2,32 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-4B-GGUF/raw/main/LICENSE |
| Qwen3 4B (`Q2_K`) | `unsloth/Qwen3-4B-GGUF` / `Qwen3-4B-Q2_K.gguf` | `22c9fc8a8c7700b76a1789366280a6a5a1ad1120` | 1 592 MiB (1,55 GiB) | **Apache 2.0** — https://huggingface.co/unsloth/Qwen3-4B-GGUF |
| Qwen3 8B (`Q8_0`) | `Qwen/Qwen3-8B-GGUF` / `Qwen3-8B-Q8_0.gguf` | `7c41481f57cb95916b40956ab2f0b139b296d974` | 8 306 MiB (8,11 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-8B-GGUF/raw/main/LICENSE |
| Qwen3 14B (`Q4_K_M`) | `Qwen/Qwen3-14B-GGUF` / `Qwen3-14B-Q4_K_M.gguf` | `530227a7d994db8eca5ab5ced2fb692b614357fd` | 8 584 MiB (8,38 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-14B-GGUF/raw/main/LICENSE |
| Qwen3 32B (`Q4_K_M`) | `Qwen/Qwen3-32B-GGUF` / `Qwen3-32B-Q4_K_M.gguf` | `938a7432affaec9157f883a87164e2646ae17555` | 18 846 MiB (18,40 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-32B-GGUF/raw/main/LICENSE |

## Przebieg weryfikacji poleceń i kodu

### 1. Testy jednostkowe, mutacja i `-tryb symulacja` (`code/02-test-kwantyzacji`)
- **Status:** `uruchomione` (`PASS` w `0.326s`).
- **Mutacja:** zamiana `q := math.Round(w / skala)` na `q := 0.0` w kopii `/tmp/test-mut-m2l2` → `FAIL TestKwantyzujBlok` (`MUTACJA_WYKRYTA_OK`).
- **Wynik symulacji (`MAE` 4-bit):** blok jednorodny `0.01071`, blok z outlierem `2.40` → `0.08321` (7,77× wyższy błąd).

### 2. `llama-bench` (`-p 512 -n 128 -r 3`) oraz 12-zadaniowy benchmark jakości (3 próby, `ctx=4096, -np 1`)
- **Status:** `uruchomione` dla wszystkich 6 modeli:
  - `Qwen3-4B Q8_0`: `pp512 870.55 ± 2.21`, `tg128 52.54 ± 0.47`, RSS `4.69 GiB`, jakość `10/12` (L 4/4, K 3/4, P 3/4), błędy JSON `0`.
  - `Qwen3-4B Q4_K_M`: `pp512 834.02 ± 1.07`, `tg128 79.63 ± 0.98`, RSS `3.02 GiB`, jakość `9/12` (L 4/4, K 3/4, P 2/4), błędy JSON `0`.
  - `Qwen3-4B Q2_K`: `pp512 823.04 ± 1.65`, `tg128 73.97 ± 0.06`, RSS `2.26 GiB`, jakość `7/12` (L 4/4, K 2/4, P 1/4), błędy JSON `1` (`K1` uszkodzone nawiasy JSON).
  - `Qwen3-8B Q8_0`: `pp512 472.44 ± 0.61`, `tg128 29.83 ± 0.10`, RSS `8.82 GiB`, jakość `8/12` (L 2/4, K 3/4, P 3/4), błędy JSON `0`.
  - `Qwen3-14B Q4_K_M`: `pp512 239.20 ± 3.81`, `tg128 27.17 ± 0.01`, RSS `9.03 GiB`, jakość `9/12` (L 2/4, K 3/4, P 4/4), błędy JSON `0`.
  - `Qwen3-32B Q4_K_M`: `pp512 101.04 ± 1.07`, `tg128 12.28 ± 0.02`, RSS `19.55 GiB`, jakość `11/12` (L 4/4, K 3/4, P 4/4), błędy JSON `0`.

## Obserwacje i notatki techniczne

- `Qwen3-4B Q2_K` (1,55 GiB) był w `llama-bench` wolniejszy (`73,97 t/s`) niż `Qwen3-4B Q4_K_M` (`79,63 t/s`, 2,32 GiB) z powodu większej złożoności dekwantyzacji 2-bitowych superbloków w kernelu Metal — opisano to wprost w lekcji.
- W zadaniu `K2` (śledzenie współdzielonego slice'a Go bez trybu `<think>`) wszystkie 6 modeli popełniło błąd, co rzetelnie omówiono jako granicę pojedynczego tokenu bez rozumowania pośredniego.
