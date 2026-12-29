# Dziennik weryfikacji — Moduł 2, Lekcja 1: Matematyka pamięci, przepustowość RAM, TTFT i tok/s

- **Data:** 2026-12-28
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B, katalogowa przepustowość 273 GB/s), macOS 27.3.1 (Build 26C91, `darwin/arm64`)
- **Aktywny profil:** pomiary `llama-bench` i RSS na maszynie klasy **PRO** (Apple M4 Pro 48 GiB); prognozy dla profilu `neo` (8 GiB, szac. 60 GB/s) wyliczone kalkulatorem (nieuruchomione na fizycznym MacBooku Neo 8 GB z powodu braku fizycznej maszyny 8 GB w tej sesji — odnotowano w lekcji).
- **Środowisko (`02-sprzet-i-kwantyzacja/shell.nix`):** `nixpkgs 27.05pre-git`, `go 1.27.4`, `llama-cpp 1.1.1 (build 12977)`, `uv 0.13.10`, `python3 3.14.10`, `jq 1.8.2`, `curl 8.23.0`.

## Użyte modele i licencje (Commercial-Safe)

Wszystkie 3 modele znajdowały się już w lokalnym cache `~/.cache/huggingface/hub` z Modułu 1:
- `speakleash/Bielik-1.5B-v3.0-Instruct-GGUF` (`d3f43577`, `Q8_0`, `1.58 GiB`, **Apache 2.0**)
- `Qwen/Qwen3-4B-GGUF` (`bc640142`, `Q4_K_M`, `2.32 GiB`, **Apache 2.0**)
- `Qwen/Qwen3-14B-GGUF` (`530227a7`, `Q4_K_M`, `8.38 GiB`, **Apache 2.0**)

## Przebieg weryfikacji poleceń i kodu

### 1. `llama-bench` dla 3 modeli (`-p 512 -n 128 -r 3`) oraz skalowanie promptu (`-p 128,512,2048`)
- **Status:** `uruchomione`
- **Urządzenie Metal:** `MTL0 (Apple M4 Pro)`, `recommendedMaxWorkingSetSize = 40200.90 MB`
- **Surowe wyjście:**
  ```text
  | model                          |       size |     params | backend    | ngl |            test |                  t/s |
  | ------------------------------ | ---------: | ---------: | ---------- | --: | --------------: | -------------------: |
  | llama 7B Q8_0                  |   1.58 GiB |     1.60 B | MTL        |  -1 |           pp512 |       1980.93 ± 4.45 |
  | llama 7B Q8_0                  |   1.58 GiB |     1.60 B | MTL        |  -1 |           tg128 |        115.40 ± 0.32 |
  | qwen3 4B Q4_K - Medium         |   2.32 GiB |     4.02 B | MTL        |  -1 |           pp512 |        834.28 ± 2.88 |
  | qwen3 4B Q4_K - Medium         |   2.32 GiB |     4.02 B | MTL        |  -1 |           tg128 |         79.56 ± 0.10 |
  | qwen3 14B Q4_K - Medium        |   8.38 GiB |    14.77 B | MTL        |  -1 |           pp512 |        239.20 ± 3.81 |
  | qwen3 14B Q4_K - Medium        |   8.38 GiB |    14.77 B | MTL        |  -1 |           tg128 |         27.17 ± 0.01 |

  | qwen3 4B Q4_K - Medium         |   2.32 GiB |     4.02 B | MTL        |  -1 |           pp128 |        797.30 ± 1.24 |
  | qwen3 4B Q4_K - Medium         |   2.32 GiB |     4.02 B | MTL        |  -1 |           pp512 |        836.68 ± 0.29 |
  | qwen3 4B Q4_K - Medium         |   2.32 GiB |     4.02 B | MTL        |  -1 |          pp2048 |        779.24 ± 0.19 |
  | qwen3 4B Q4_K - Medium         |   2.32 GiB |     4.02 B | MTL        |  -1 |           tg128 |         79.61 ± 0.04 |
  ```

### 2. Rzeczywisty RSS `llama-server` (`--ctx-size 4096 -np 1`)
- **Status:** `uruchomione`
- **Surowe wyjście:**
  ```text
  speakleash/Bielik-1.5B-v3.0-Instruct-GGUF:Q8_0 | RSS=1.82 GiB (1867 MiB) | MTL0 KV buffer size = 128.00 MiB
  Qwen/Qwen3-4B-GGUF:Q4_K_M | RSS=3.04 GiB (3113 MiB) | MTL0 KV buffer size = 576.00 MiB
  Qwen/Qwen3-14B-GGUF:Q4_K_M | RSS=9.16 GiB (9382 MiB) | MTL0 KV buffer size = 640.00 MiB
  ```

### 3. Testy jednostkowe i uruchomienie kalkulatora `code/01-kalkulator-sprzetu`
- **Status:** `uruchomione` (`PASS` w `0.207s`, uruchomienia dla `neo`, `pro`, oraz `-bw 1008 -budzet 22 -ctx 8192 -kv q8`).

## Weryfikacja mutacyjna testów

- **Celowo zepsuta linia:** `code/01-kalkulator-sprzetu/main.go` (kopia w `/tmp/test-mut-m2l1`): zamiana `maxTPS := sprzet.PrzepustowoscGBs / wagiGB` na `maxTPS := sprzet.PrzepustowoscGBs * wagiGB`.
- **Uwaga z pierwszej próby mutacji:** pierwotna wersja testu sprawdzała wyłącznie relację `SzacowaneTPS < MaxTeorTPS`, więc nie złapała błędu. Test został wzmocniony o asercję zakresu `107–113 tok/s` dla `Qwen3-4B` na M4 Pro.
- **Wynik po wzmocnieniu testu:** `padł zgodnie z oczekiwaniem` (`MaxTeorTPS = 679.1, oczekiwano ok. 110 tok/s`).
- **Wynik bez mutacji:** `PASS`.

## Weryfikacja ćwiczeń i `sprawdz_lekcje.py`

- **Ćwiczenie 1 (`-bw 1008 -budzet 22 -ctx 8192 -kv q8`):** `uruchomione` — wszystkie 6 modeli `TAK`, `Qwen3-32B` = `20.20 G`, `Max 49.8`, `Szac 38.9 t/s`.
- **Ćwiczenie 2 (`-sloty 4 -ctx 4096 -kv fp16` na `neo`):** `uruchomione` — `Qwen3-4B (Q4_K_M)`: `KV 2.25 G`, `Razem 4.87 G`, `Mieści? = NIE`.
- **Czysty stan (`go test` + `go build` w `/tmp/clean-m2l1`):** `uruchomione` — `PASS` (`0.201s`) i poprawna binarka.
- **`narzedzia/sprawdz_lekcje.py`:** `uruchomione` — `OK: sprawdzono plików: 15, 0 błędów.`
- **Pozostałe procesy `llama-server`:** `brak uruchomionych llama-server`.

## Rozbieżności względem wcześniejszych założeń / planu

- **`llama-cpp 1.1.1` i katalog cache na macOS:** odkryto, że `llama-server -hf` w wersji `1.1.1` zapisuje pobrane pliki GGUF bezpośrednio we wspólnym cache Hugging Face (`~/.cache/huggingface/hub/models--.../snapshots/...`), a nie w `~/Library/Caches/llama.cpp`. Zaktualizowano opis w `00-przygotowanie-srodowiska.md`.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-28: `llama-bench` (`llama-cpp 1.1.1`, build `12977`) uruchomiony lokalnie na Apple M4 Pro (48 GiB).
- 2026-12-28: Specyfikacja przepustowości pamięci Apple M4 Pro (273 GB/s) — oficjalna specyfikacja techniczna Apple MacBook Pro M4 Pro (spójna ze zmierzonym 244 GB/s = 89% dla `Qwen3-14B`).
