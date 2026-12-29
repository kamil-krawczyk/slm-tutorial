# Dziennik weryfikacji — 00. Przygotowanie środowiska

- **Data:** 2026-12-28
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS 27.3.1 (Build 26C91, `darwin/arm64`), 515 GiB wolnego dysku
- **Aktywny profil:** testowano oba warianty konfiguracji (`SLM_PROFILE=neo` oraz `SLM_PROFILE=pro`) na maszynie klasy **PRO**
- **Środowisko (`shell.nix` / host):**
  - Nix: `nix (Determinate Nix 3.26.0) 2.36.1`, `nixpkgs 27.05pre-git`
  - `go`: `go1.27.4 darwin/arm64`
  - `uv`: `0.13.10 (aarch64-apple-darwin)`
  - `python3` (Nix): `3.14.10`; `python3` (uv `.venv` dla MLX): `CPython 3.12.16`
  - `llama-cpp`: `1.1.1 (build 12977, commit 1579b02)`
  - `ollama`: `0.40.21`
  - `ffmpeg`: `9.0.2`
  - `sqlite3`: `3.54.0`
  - `jq`: `1.8.2`
  - `dart`: `3.14.0` (Homebrew, `/opt/homebrew/bin/dart`)
  - `flutter`: `3.50.0` (Homebrew, `/opt/homebrew/bin/flutter`)

## Użyte modele i licencje (Commercial-Safe)

W rozdziale 00 nie pobierano jeszcze żadnych wag modeli (jedynie weryfikacja silników, cache'y i akceleracji GPU Metal).

## Przebieg weryfikacji poleceń i kodu

### 1. Testy jednostkowe walidatora `narzedzia/sprawdz_lekcje.py`
- **Status:** `uruchomione`
- **Katalog roboczy:** `/Users/kamil/Projects/tutorials/slm-tutorial`
- **Polecenie:**
  ```console
  nix-shell --run "python3 -m unittest discover -s narzedzia -v"
  ```
- **Surowe wyjście:**
  ```text
  Środowisko slm-tutorial gotowe (SLM_PROFILE=neo).
  test_poprawna_lekcja_przechodzi (test_sprawdz_lekcje.TestSprawdzLekcje.test_poprawna_lekcja_przechodzi) ... ok
  test_wykrywa_brak_pliku_w_code (test_sprawdz_lekcje.TestSprawdzLekcje.test_wykrywa_brak_pliku_w_code) ... ok
  test_wykrywa_brak_sekcji (test_sprawdz_lekcje.TestSprawdzLekcje.test_wykrywa_brak_sekcji) ... ok
  test_wykrywa_martwy_link (test_sprawdz_lekcje.TestSprawdzLekcje.test_wykrywa_martwy_link) ... ok
  test_wykrywa_placeholder_w_kodzie (test_sprawdz_lekcje.TestSprawdzLekcje.test_wykrywa_placeholder_w_kodzie) ... ok
  test_wykrywa_roznice_w_kodzie (test_sprawdz_lekcje.TestSprawdzLekcje.test_wykrywa_roznice_w_kodzie) ... ok

  ----------------------------------------------------------------------
  Ran 6 tests in 0.004s

  OK
  ```

### 2. Weryfikacja narzędzi CLI, Metal w `llama.cpp` oraz `memory_pressure`
- **Status:** `uruchomione`
- **Katalog roboczy:** `/Users/kamil/Projects/tutorials/slm-tutorial`
- **Polecenia:** `go version`, `uv --version`, `llama-cli --version`, `llama-cli --list-devices`, `llama-cli --cache-list`, `ollama --version`, `memory_pressure -Q`
- **Surowe wyjście:**
  ```text
  go version go1.27.4 darwin/arm64
  uv 0.13.10 (aarch64-apple-darwin)
  version: 1.1.1 (build 12977, commit 1579b02)
  built with Clang 21.1.8 for Darwin arm64
  Available devices:
    MTL0: Apple M4 Pro (38338 MiB, 38338 MiB free)
  number of models in cache: 0
  Warning: could not connect to a running Ollama instance
  Warning: client version is 0.40.21
  The system has 51539607552 (3145728 pages with a page size of 16384).
  System-wide memory free percentage: 93%
  ```

### 3. Izolowane środowisko `uv` + `mlx` (GPU Metal) + `huggingface-hub` (`hf`)
- **Status:** `uruchomione` (w czystym katalogu `/tmp/test-slm-uv`, usuniętym po teście)
- **Polecenia:**
  ```console
  uv venv --python 3.12 .venv
  uv pip install --python .venv/bin/python mlx huggingface-hub
  .venv/bin/python -c "import mlx.core as mx, huggingface_hub as hf; print('mlx:', mx.__version__, 'device:', mx.default_device(), 'hf:', hf.__version__)"
  .venv/bin/hf version
  ```
- **Surowe wyjście:**
  ```text
  Using CPython 3.12.16
  mlx: 0.33.0 device: Device(gpu, 0) hf: 2.8.0
  version=2.8.0
  ```

### 4. Program kontrolny `code/sprawdz_srodowisko` (testy i uruchomienie)
- **Status:** `uruchomione`
- **Katalog roboczy:** `/Users/kamil/Projects/tutorials/slm-tutorial/code/sprawdz_srodowisko`
- **Polecenia:** `go test -v ./...`, `go run .`, `SLM_PROFILE=pro go run .`, `SLM_PROFILE=ultra go run .`
- **Surowe wyjście:**
  ```text
  PASS
  ok  	sprawdz_srodowisko	0.228s
  System:  darwin/arm64
  RAM:     48.0 GiB
  Profil:  pro (budżet na model: 32–36 GiB)
  Model:   Qwen/Qwen3-14B-GGUF (Q4_K_M)
  ...
  błąd konfiguracji: nieznany SLM_PROFILE="ultra" (dozwolone: neo, pro)
  exit status 1
  ```

## Weryfikacja mutacyjna testów

- **Celowo zepsuta linia:** `code/sprawdz_srodowisko/main.go` (na kopii w `/tmp/test-mutacja-srodowisko`): zamiana domyślnego `nazwa = "neo"` na `nazwa = "pro"`.
- **Wynik testu po zepsuciu:** `padł zgodnie z oczekiwaniem`:
  ```text
  --- FAIL: TestWczytajKonfiguracje/domyslnie_neo (0.00s)
      main_test.go:55: profil = "pro", oczekiwano "neo"
      main_test.go:58: model = "Qwen/Qwen3-14B-GGUF (Q4_K_M)", oczekiwano "Qwen/Qwen3-1.7B-GGUF (Q4_K_M)"
  ```
- **Wynik w repozytorium (bez mutacji):** `PASS`.

## Weryfikacja ćwiczeń

- **Ćwiczenie 1 (`SLM_PROFILE=ultra go run .`):** `uruchomione` — zwróciło `błąd konfiguracji: nieznany SLM_PROFILE="ultra" (dozwolone: neo, pro)` i `exit status 1`.
- **Ćwiczenie 2 (`SLM_PROFILE=neo SLM_MODEL=speakleash/Bielik-1.5B-v3.0-Instruct-GGUF go run .`):** `uruchomione` — wypisało `Profil:  neo (budżet na model: 3–4,5 GiB)` i `Model:   speakleash/Bielik-1.5B-v3.0-Instruct-GGUF`.
- **Ćwiczenie 3 (dodatkowy warunek `CzyRAMWystarczy(0, profile["pro"])` w `main_test.go`):** `uruchomione` (na kopii w `/tmp/test-cw3`) — `go test -v -run TestCzyRAMWystarczy ./...` przeszło z `PASS`.

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty katalog / `.venv`:** `uruchomione` (test `uv` w `/tmp/test-slm-uv` oraz program Go z nowymi plikami).
- **`narzedzia/sprawdz_lekcje.py`:** `uruchomione` — `OK: sprawdzono plików: 5, 0 błędów.`

## Obserwacje i notatki techniczne

- Brak rozbieżności merytorycznych. Doprecyzowano lokalizację cache `llama.cpp` na macOS (`~/Library/Caches/llama.cpp`, obok `~/.cache/huggingface` i `~/.ollama`) na podstawie rzeczywistego zachowania `llama-cli 1.1.1`.
- W `nixpkgs 27.05pre-git` domyślny `llama-cpp` ma natywnie włączone wsparcie Apple Metal (`MTL0`), więc nie wymaga ręcznej kompilacji ze źródeł.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-28: `llama-cli --help` oraz `llama-cli --list-devices` (wersja `1.1.1`, build `12977`, `nixpkgs 27.05pre-git`).
- 2026-12-28: `mlx 0.33.0` + `mlx-metal 0.33.0` + `huggingface-hub 2.8.0` sprawdzone lokalnie przez `uv 0.13.10`.
