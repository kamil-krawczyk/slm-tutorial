# Dziennik weryfikacji — Moduł 1, Lekcja 2: Architektura Transformera w pigułce praktyka

- **Data:** 2026-12-28
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS 27.3.1 (Build 26C91, `darwin/arm64`)
- **Aktywny profil:** weryfikacja metadanych, tokenizacji (`/tokenize`) i alokacji KV Cache wykonana na maszynie klasy **PRO** dla modeli obu profili (`Bielik-1.5B-v3.0-Instruct`, `Qwen3-4B`, `Qwen3-14B`).
- **Środowisko (`01-fundamenty-teoretyczne/shell.nix`):** `nixpkgs 27.05pre-git`, `go 1.27.4`, `llama-cpp 1.1.1 (build 12977)`, `python3 3.14.10`, `curl 8.23.0`, `jq 1.8.2`.

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / plik | Rewizja (SHA) | Rozmiar pliku | Licencja i link |
|---|---|---|---|---|
| Bielik 1.5B v3.0 (`Q8_0`) | `speakleash/Bielik-1.5B-v3.0-Instruct-GGUF` / `Bielik-1.5B-v3.0-Instruct.Q8_0.gguf` | `d3f43577b7b23c3e8a9671e1b35d26d74736277f` | 1 620 MiB (~1,58 GiB) | **Apache 2.0** — https://huggingface.co/speakleash/Bielik-1.5B-v3.0-Instruct-GGUF/raw/main/README.md |
| Qwen3 4B (`Q4_K_M`) | `Qwen/Qwen3-4B-GGUF` / `Qwen3-4B-Q4_K_M.gguf` | `bc640142c66e1fdd12af0bd68f40445458f3869b` | 2 381 MiB (~2,33 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-4B-GGUF/raw/main/LICENSE |
| Qwen3 14B (`Q4_K_M`) | `Qwen/Qwen3-14B-GGUF` / `Qwen3-14B-Q4_K_M.gguf` | `530227a7d994db8eca5ab5ced2fb692b614357fd` | 8 584 MiB (~8,38 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-14B-GGUF/raw/main/LICENSE |

## Przebieg weryfikacji poleceń i kodu

### 1. Odczyt metadanych GGUF (`llama-server --verbose --ctx-size 2048 -np 1`)
- **Status:** `uruchomione`
- **Surowe parametry z logów:**
  - `Bielik-1.5B-v3.0`: `arch=llama`, `n_ctx_train=8192`, `n_embd=1536`, `n_layer=32`, `n_head=12`, `n_head_kv=2`, `n_embd_head_k=128`, `n_embd_head_v=128`, `n_vocab=32000`, `MTL0 KV buffer size = 64.00 MiB`.
  - `Qwen3-4B`: `arch=qwen3`, `n_ctx_train=40960`, `n_embd=2560`, `n_layer=36`, `n_head=32`, `n_head_kv=8`, `n_embd_head_k=128`, `n_embd_head_v=128`, `n_vocab=151936`, `MTL0 KV buffer size = 288.00 MiB`.
  - `Qwen3-14B`: `arch=qwen3`, `n_ctx_train=40960`, `n_embd=5120`, `n_layer=40`, `n_head=40`, `n_head_kv=8`, `n_embd_head_k=128`, `n_embd_head_v=128`, `n_vocab=151936`, `MTL0 KV buffer size = 320.00 MiB`.

### 2. Testy jednostkowe i kalkulator KV (`code/02-tokeny-i-kv`)
- **Status:** `uruchomione`
- **Katalog roboczy:** `/Users/kamil/Projects/tutorials/slm-tutorial/01-fundamenty-teoretyczne/code/02-tokeny-i-kv`
- **Polecenia:** `go test -v ./...`, `go run . -tryb kv`, `go run . -tryb kv -sloty 4`
- **Surowe wyjście:**
  ```text
  PASS
  ok  	tokeny_i_kv	0.332s
  Kalkulator KV Cache (FP16 = 2 B/element, liczba slotów: 1)
  Model                 GQA   KiB/tok   ctx 2048   ctx 8192  ctx 32768
  Bielik-1.5B-v3.0      6:1        32    64.0 MiB   256.0 MiB  1024.0 MiB
  Qwen3-4B              4:1       144   288.0 MiB  1152.0 MiB  4608.0 MiB
  Qwen3-14B             5:1       160   320.0 MiB  1280.0 MiB  5120.0 MiB
  ```

### 3. Porównanie tokenizacji EN vs PL (`Qwen3-4B` oraz `Bielik-1.5B-v3.0`)
- **Status:** `uruchomione`
- **Surowe wyjście (`Qwen3-4B`):**
  ```text
  Przykład                EN tok  PL tok  Narzut PL Znak/tok PL
  Wsparcie (krótkie)          19      28     +47.4%       2.61
  Awaria (techniczne)         18      28     +55.6%       2.36
  Klauzula biznesowa          14      30    +114.3%       3.87
  Komentarz i kod Go          11      23    +109.1%       2.91
  Znaki diakrytyczne          10      25    +150.0%       1.88
  RAZEM                       72     134     +86.1%
  ```
- **Surowe wyjście (`Bielik-1.5B-v3.0`):**
  ```text
  Przykład                EN tok  PL tok  Narzut PL Znak/tok PL
  Wsparcie (krótkie)          26      22     -15.4%       3.32
  Awaria (techniczne)         30      18     -40.0%       3.67
  Klauzula biznesowa          31      17     -45.2%       6.82
  Komentarz i kod Go          21      16     -23.8%       4.19
  Znaki diakrytyczne          17      18      +5.9%       2.61
  RAZEM                      125      91     -27.2%
  ```

### 4. Empiryczna alokacja KV Cache i RSS w `llama-server` (`Qwen3-4B-Q4_K_M`, `-np 1`)
- **Status:** `uruchomione`
- **Surowe wyjście (prompt: 1 821 tokenów, odpowiedź: 32 tokeny):**
  ```text
  ctx=2048 extra=[] | MTL0 KV buffer size = 288.00 MiB | RSS przed=2826 MiB -> po=2844 MiB
  ctx=8192 extra=[] | MTL0 KV buffer size = 1152.00 MiB | RSS przed=3688 MiB -> po=3706 MiB
  ctx=32768 extra=[] | MTL0 KV buffer size = 4608.00 MiB | RSS przed=7147 MiB -> po=7164 MiB
  ctx=8192 extra=[-ctk q8_0 -ctv q8_0] | MTL0 KV buffer size = 612.00 MiB | RSS przed=3157 MiB -> po=3175 MiB
  ```

## Weryfikacja mutacyjna testów

- **Celowo zepsuta linia:** `code/02-tokeny-i-kv/main.go` (kopia w `/tmp/test-mut-02`): zamiana `int64(2) * int64(a.Warstwy)` na `int64(1) * int64(a.Warstwy)` (pominięcie jednego z tensorów K/V).
- **Wynik testu po zepsuciu:** `padł zgodnie z oczekiwaniem` (`TestObliczKVCacheBajty` wykrył połowę oczekiwanych MiB na wszystkich 4 przypadkach).
- **Wynik po cofnięciu zmiany:** `PASS`.

## Weryfikacja ćwiczeń

- **Ćwiczenie 1 (`"Przeanalizuj załączoną fakturę korygującą za usługi informatyczne."`, 66 znaków):** `uruchomione` na obu modelach:
  - `Qwen3-4B`: **24 tokeny** (`"Pr"`, `"ze"`, `"anal"`, `"iz"`, `"uj"`, `" za"`, `"łącz"`, `"on"`, `"ą"`, `" fakt"`, `"ur"`, `"ę"`, `" k"`, `"ory"`, `"gu"`, `"jącą"`, `" za"`, `" us"`, `"ł"`, `"ugi"`, `" informat"`, `"ycz"`, `"ne"`, `"."`).
  - `Bielik-1.5B-v3.0`: **15 tokenów** (`" Prze"`, `"ana"`, `"li"`, `"zu"`, `"j"`, `" załą"`, `"czoną"`, `" fakturę"`, `" korygu"`, `"jącą"`, `" za"`, `" usługi"`, `" informaty"`, `"czne"`, `"."`).
- **Ćwiczenie 2 i 3:** zweryfikowane wzorem `ObliczKVCacheBajty` i pomiarami `llama-server` powyżej.

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty stan (`go test` + `go build` w `/tmp/clean-l2`):** `uruchomione` — `PASS` (`0.467s`) i poprawna binarka.
- **`narzedzia/sprawdz_lekcje.py`:** `uruchomione` — `OK: sprawdzono plików: 10, 0 błędów.`
- **Pozostałe procesy `llama-server`:** `brak uruchomionych llama-server`.

## Obserwacje i notatki techniczne

- **Obserwacja empiryczna („czy zużycie RAM rośnie w trakcie rozmowy w każdym silniku, czy bywa rezerwowane z góry”):** zweryfikowano empirycznie. W `llama-server` bufor KV Cache jest **rezerwowany z góry przy starcie** pod pełne `--ctx-size` (wzrost RSS po prompcie na 1 821 tokenów wyniósł jedynie 17–18 MiB). W lekcji wyraźnie rozdzielono alokację statyczną z góry (`llama.cpp`) od dynamicznej (np. `mlx-lm`).
- **Kwantyzacja `Q8_0` KV Cache:** zajmuje `34/32` bajta na element (ze względu na 2-bajtową skalę FP16 co 32 elementy), czyli `612,00 MiB` zamiast naiwnych `576,00 MiB` dla `ctx=8192` w `Qwen3-4B`.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-28: `speakleash/Bielik-1.5B-v3.0-Instruct-GGUF` (Apache 2.0, `n_vocab=32000`, `n_head=12`, `n_head_kv=2`) — https://huggingface.co/speakleash/Bielik-1.5B-v3.0-Instruct-GGUF
- 2026-12-28: `Qwen/Qwen3-4B-GGUF` i `Qwen/Qwen3-14B-GGUF` (Apache 2.0, metadane odczytane z `llama-server 1.1.1 --verbose`).
