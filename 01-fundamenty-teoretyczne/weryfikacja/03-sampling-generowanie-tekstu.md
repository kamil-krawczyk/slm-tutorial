# Dziennik weryfikacji — Moduł 1, Lekcja 3: Proces generowania tekstu i sampling

- **Data:** 2026-12-28
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS 27.3.1 (Build 26C91, `darwin/arm64`)
- **Aktywny profil:** weryfikacja na maszynie klasy **PRO** dla modeli obu profili (`Qwen3-4B-Q4_K_M` i `Qwen3-14B-Q4_K_M`).
- **Środowisko (`01-fundamenty-teoretyczne/shell.nix`):** `nixpkgs 27.05pre-git`, `go 1.27.4`, `llama-cpp 1.1.1 (build 12977)`, `python3 3.14.10`, `curl 8.23.0`, `jq 1.8.2`.

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / plik | Rewizja (SHA) | Rozmiar pliku | Licencja i link |
|---|---|---|---|---|
| Qwen3 4B (`Q4_K_M`) | `Qwen/Qwen3-4B-GGUF` / `Qwen3-4B-Q4_K_M.gguf` | `bc640142c66e1fdd12af0bd68f40445458f3869b` | 2 381 MiB (~2,33 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-4B-GGUF/raw/main/LICENSE |
| Qwen3 14B (`Q4_K_M`) | `Qwen/Qwen3-14B-GGUF` / `Qwen3-14B-Q4_K_M.gguf` | `530227a7d994db8eca5ab5ced2fb692b614357fd` | 8 584 MiB (~8,38 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-14B-GGUF/raw/main/LICENSE |

## Przebieg weryfikacji poleceń i kodu

### 1. Testy jednostkowe i symulator `-tryb demo` (`code/03-sampling`)
- **Status:** `uruchomione`
- **Katalog roboczy:** `/Users/kamil/Projects/tutorials/slm-tutorial/01-fundamenty-teoretyczne/code/03-sampling`
- **Polecenia:** `go test -v ./...`, `go run . -tryb demo`
- **Surowe wyjście:**
  ```text
  PASS
  ok  	sampling_demo	0.418s
  Symulacja samplingu na 5 kandydatach (surowe logity: NIP=4.2, konta=3.5, zamówienia=2.1, telefonu=0.8, smoka=-1.5)
  Softmax T=0.0:                      NIP         100.0%  konta         0.0%  zamówienia    0.0%  telefonu      0.0%  smoka         0.0%
  Softmax T=0.2:                      NIP          97.1%  konta         2.9%  zamówienia    0.0%  telefonu      0.0%  smoka         0.0%
  Softmax T=1.0:                      NIP          60.4%  konta        30.0%  zamówienia    7.4%  telefonu      2.0%  smoka         0.2%
  Softmax T=1.5:                      NIP          50.0%  konta        31.4%  zamówienia   12.3%  telefonu      5.2%  smoka         1.1%
  T=1.0 -> top_k=3:                   NIP          61.8%  konta        30.7%  zamówienia    7.6%
  T=1.0 -> top_p=0.90:                NIP          66.8%  konta        33.2%
  T=1.0 -> min_p=0.05:                NIP          61.8%  konta        30.7%  zamówienia    7.6%
  repeat_penalty=1.3 na 'NIP' (T=1):  NIP          36.6%  konta        48.0%  zamówienia   11.8%  telefonu      3.2%  smoka         0.3%
  ```

### 2. Eksperyment na jednym prompcie (`-tryb serwer`, `Qwen3-4B-Q4_K_M`)
- **Status:** `uruchomione`
- **Serwer:** `llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 --ctx-size 2048 -np 1`
- **Wyniki:**
  - `deterministyczny (T=0, seed=42)`: wszystkie 3 próby identyczne; top-4 dla 1. tokenu: `"W"=90.4%, "Ma"=4.5%, "U"=3.7%, "Z"=0.7%`.
  - `zrownowazony (T=0.6, min_p=0.05)` i `kreatywny (T=1.2, min_p=0.08)`: 3 różne, spójne tematycznie warianty.
  - `bez filtrow (T=2.0, min_p=0, seed=7)`: wielojęzyczny bełkot (`W urllib섯 CancellationTokenScope simpliciter a Nissan喹 Sorry...`).

### 3. Test niszczenia JSON przez `repeat_penalty=1.8` (`-tryb json-kara`)
- **Status:** `uruchomione` na `Qwen3-4B-Q4_K_M` oraz `Qwen3-14B-Q4_K_M`
- **Surowe wyniki:**
  - `Qwen3-4B`: `repeat_penalty=1.0` → `poprawny JSON: true`; `repeat_penalty=1.8` → `poprawny JSON: false` (cudzysłowy typograficzne `„”`, `«»`, `「」`, `：`, `stAtUs`).
  - `Qwen3-14B`: `repeat_penalty=1.0` → `poprawny JSON: true`; `repeat_penalty=1.8` → `poprawny JSON: false` (apostrofy, znaki pełnoszerokościowe `ｓｔａtｕＳ`, podmiana `"ok"` na `"error"`).

## Weryfikacja mutacyjna testów

- **Celowo zepsuta linia:** `code/03-sampling/main.go` (kopia w `/tmp/test-mut-03`): zamiana `wynik[i].Logit *= kara` na `wynik[i].Logit /= kara` w gałęzi ujemnego logitu `ZastosujRepeatPenalty`.
- **Wynik testu po zepsuciu:** `padł zgodnie z oczekiwaniem` (`TestRepeatPenalty`: `smoka logit = -1.0000, oczekiwano -2.25`).
- **Wynik po cofnięciu zmiany:** `PASS`.

## Weryfikacja ćwiczeń

- **Ćwiczenie 1 (`T=2.0`, `min_p=0.10`, `seed=7` przez `curl`):** `uruchomione` — spójna polska odpowiedź (`Włosek kawiarni ukryty w podziemiach starej kamienicy...`) zamiast wielojęzycznego bełkotu z `min_p=0.0`.
- **Ćwiczenie 2 (próg `repeat_penalty > 1,20`):** `uruchomione` w kopii `/tmp/clean-l3` — asercja `poProgu[0].Logit < poProgu[1].Logit` dla `kara = 1.21` przeszła z `PASS`.
- **Ćwiczenie 3:** analiza decyzyjna oparta na wynikach sekcji 4 i 5.

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty stan (`go test` + `go build` w `/tmp/clean-l3`) oraz pełny przebieg `go test -count=1` dla wszystkich 3 programów Modułu 1:** `uruchomione` — `PASS` (`slm_vs_zadanie`, `tokeny_i_kv`, `sampling_demo`).
- **`narzedzia/sprawdz_lekcje.py`:** `uruchomione` — `OK: sprawdzono plików: 12, 0 błędów.`
- **Pozostałe procesy `llama-server`:** `brak uruchomionych llama-server`.

## Obserwacje i notatki techniczne

- Brak rozbieżności merytorycznych. Dodatkowo wykryto szczegół walidacji API `llama-server 1.1.1`: przesłanie `top_logprobs > 0` bez `logprobs: true` zwraca `400 Bad Request` (`top_logprobs requires logprobs to be set to true`), co uwzględniono w kodzie (`omitempty`).

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-28: `Qwen/Qwen3-4B-GGUF` i `Qwen/Qwen3-14B-GGUF` (Apache 2.0) — https://huggingface.co/Qwen/Qwen3-4B-GGUF , https://huggingface.co/Qwen/Qwen3-14B-GGUF
- 2026-12-28: API `/v1/chat/completions` (`logprobs`, `top_logprobs`, `min_p`, `repeat_penalty`) zweryfikowane bezpośrednio na `llama-server` (`llama-cpp 1.1.1`, build `12977`).
