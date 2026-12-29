# Dziennik weryfikacji — Moduł 1, Lekcja 1: Czym jest SLM i kiedy „mały” wygrywa z „dużym”

- **Data:** 2026-12-28
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS 27.3.1 (Build 26C91, `darwin/arm64`)
- **Aktywny profil:** testowano modele obu klas (`Qwen3-4B-Q4_K_M` z profilu `neo` oraz `Qwen3-14B-Q4_K_M` z profilu `pro`) na maszynie klasy **PRO** (Apple M4 Pro 48 GiB). Pomiaru szybkości na fizycznej maszynie NEO (8 GB RAM) nie wykonano (brak fizycznego urządzenia 8 GB w tej sesji) — odnotowano wprost w lekcji.
- **Środowisko (`01-fundamenty-teoretyczne/shell.nix`):**
  - `nixpkgs 27.05pre-git`
  - `go version go1.27.4 darwin/arm64`
  - `llama-cpp 1.1.1 (build 12977, commit 1579b02)` z Apple Metal (`MTL0: Apple M4 Pro`)
  - `python3 3.14.10`, `jq 1.8.2`, `curl 8.23.0`

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / plik | Rewizja (SHA) | Rozmiar pliku | Licencja i link |
|---|---|---|---|---|
| Qwen3 4B (`Q4_K_M`) | `Qwen/Qwen3-4B-GGUF` / `Qwen3-4B-Q4_K_M.gguf` | `bc640142c66e1fdd12af0bd68f40445458f3869b` | 2 381 MiB (~2,33 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-4B-GGUF/raw/main/LICENSE |
| Qwen3 14B (`Q4_K_M`) | `Qwen/Qwen3-14B-GGUF` / `Qwen3-14B-Q4_K_M.gguf` | `530227a7d994db8eca5ab5ced2fb692b614357fd` | 8 584 MiB (~8,38 GiB) | **Apache 2.0** — https://huggingface.co/Qwen/Qwen3-14B-GGUF/raw/main/LICENSE |

## Przebieg weryfikacji poleceń i kodu

### 1. Testy jednostkowe `code/01-slm-vs-zadanie`
- **Status:** `uruchomione`
- **Katalog roboczy:** `/Users/kamil/Projects/tutorials/slm-tutorial/01-fundamenty-teoretyczne/code/01-slm-vs-zadanie`
- **Polecenie:** `go test -v ./...`
- **Surowe wyjście:**
  ```text
  === RUN   TestWczytajKonfiguracje
  --- PASS: TestWczytajKonfiguracje (0.00s)
  === RUN   TestParsujEkstrakcje
  --- PASS: TestParsujEkstrakcje (0.00s)
  === RUN   TestSprawdzFakt
  --- PASS: TestSprawdzFakt (0.00s)
  === RUN   TestUruchomProbeZSerweremTestowym
  --- PASS: TestUruchomProbeZSerweremTestowym (0.01s)
  PASS
  ok  	slm_vs_zadanie	0.364s
  ```

### 2. Pomiar `Qwen3-4B-Q4_K_M` (profil `neo`, bez kontekstu RFC)
- **Status:** `uruchomione`
- **Serwer:** `llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 --ctx-size 2048`
- **Klient:** `SLM_PROFILE=neo go run . -proby 3 -szczegoly`
- **Surowe wyjście:**
  ```text
  Profil: neo | Model: Qwen/Qwen3-4B-GGUF:Q4_K_M | Serwer: http://127.0.0.1:8080 | Kontekst RFC: false
  Próba 1: Zestaw A (ekstrakcja) 7/8 (błędy JSON: 0) | Zestaw B (RFC) 0/8 | śr. 257ms | 72.9 tok/s
  Próba 2: Zestaw A (ekstrakcja) 7/8 (błędy JSON: 0) | Zestaw B (RFC) 0/8 | śr. 244ms | 73.4 tok/s
  Próba 3: Zestaw A (ekstrakcja) 7/8 (błędy JSON: 0) | Zestaw B (RFC) 0/8 | śr. 242ms | 73.7 tok/s
  Zakres (3 próby): czas/zapytanie 242ms–257ms | szybkość 72.9–73.7 tok/s
  Pomyłki Zestawu A:
    E7: otrzymano {Kategoria:faktura KwotaPLN:89 Pilne:true}, oczekiwano {Kategoria:faktura KwotaPLN:89 Pilne:false}
  Szczegóły Zestawu B: F1=8822(BŁĄD), F2=8338(BŁĄD), F3=3286(BŁĄD), F4=4067(BŁĄD), F5=5053(BŁĄD), F6=7634(BŁĄD), F7=3018(BŁĄD), F8=4012(BŁĄD)
  ```

### 3. Pomiar `Qwen3-4B-Q4_K_M` (profil `neo`, z kontekstem RFC — Ćwiczenie 1)
- **Status:** `uruchomione`
- **Klient:** `SLM_PROFILE=neo go run . -proby 3 -kontekst-fakty -szczegoly`
- **Surowe wyjście:**
  ```text
  Profil: neo | Model: Qwen/Qwen3-4B-GGUF:Q4_K_M | Serwer: http://127.0.0.1:8080 | Kontekst RFC: true
  Próba 1: Zestaw A (ekstrakcja) 7/8 (błędy JSON: 0) | Zestaw B (RFC) 8/8 | śr. 256ms | 72.4 tok/s
  Próba 2: Zestaw A (ekstrakcja) 7/8 (błędy JSON: 0) | Zestaw B (RFC) 8/8 | śr. 243ms | 73.8 tok/s
  Próba 3: Zestaw A (ekstrakcja) 7/8 (błędy JSON: 0) | Zestaw B (RFC) 8/8 | śr. 244ms | 73.1 tok/s
  Zakres (3 próby): czas/zapytanie 243ms–256ms | szybkość 72.4–73.8 tok/s
  Pomyłki Zestawu A:
    E7: otrzymano {Kategoria:faktura KwotaPLN:89 Pilne:true}, oczekiwano {Kategoria:faktura KwotaPLN:89 Pilne:false}
  Szczegóły Zestawu B: F1=8446(OK), F2=9000(OK), F3=9114(OK), F4=7519(OK), F5=8484(OK), F6=8949(OK), F7=6455(OK), F8=6749(OK)
  ```

### 4. Pomiar `Qwen3-14B-Q4_K_M` (profil `pro`, bez kontekstu RFC)
- **Status:** `uruchomione`
- **Serwer:** `llama-server -hf Qwen/Qwen3-14B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 --ctx-size 2048`
- **Klient:** `SLM_PROFILE=pro go run . -proby 3 -szczegoly`
- **Surowe wyjście:**
  ```text
  Profil: pro | Model: Qwen/Qwen3-14B-GGUF:Q4_K_M | Serwer: http://127.0.0.1:8080 | Kontekst RFC: false
  Próba 1: Zestaw A (ekstrakcja) 8/8 (błędy JSON: 0) | Zestaw B (RFC) 5/8 | śr. 754ms | 26.1 tok/s
  Próba 2: Zestaw A (ekstrakcja) 8/8 (błędy JSON: 0) | Zestaw B (RFC) 5/8 | śr. 705ms | 26.1 tok/s
  Próba 3: Zestaw A (ekstrakcja) 8/8 (błędy JSON: 0) | Zestaw B (RFC) 5/8 | śr. 705ms | 26.1 tok/s
  Zakres (3 próby): czas/zapytanie 705ms–754ms | szybkość 26.1–26.1 tok/s
  Pomyłki Zestawu A: brak
  Szczegóły Zestawu B: F1=8446(OK), F2=8999(BŁĄD), F3=9000(BŁĄD), F4=7519(OK), F5=8484(OK), F6=8949(OK), F7=7545(BŁĄD), F8=6749(OK)
  ```

### 5. Weryfikacja Ćwiczenia 2 (reguła słowna vs przykłady *few-shot* na `Qwen3-4B`)
- **Status:** `uruchomione` (w izolowanych kopiach `/tmp/test-cw3-l1` oraz `/tmp/test-cw3-fs`, usuniętych po teście)
- **Wariant 1 (dłuższa reguła słowna):** 3/3 próby nadal `7/8` (pomyłka `E7`, czas 243–264 ms).
- **Wariant 2 (dwa przykłady *few-shot*):** 3/3 próby **`8/8`** (`Pomyłki Zestawu A: brak`), zakres 244–269 ms, 72,5–73,5 tok/s.

## Weryfikacja mutacyjna testów

- **Celowo zepsuta linia:** `code/01-slm-vs-zadanie/main.go` (kopia w `/tmp/test-mut-01`): zamiana warunku `w.Kategoria != "zwrot"` na `false` (wyłączenie walidacji nieznanej kategorii).
- **Wynik testu po zepsuciu:** `padł zgodnie z oczekiwaniem`:
  ```text
  --- FAIL: TestParsujEkstrakcje (0.00s)
      main_test.go:45: oczekiwano błędu dla nieznanej kategorii
  ```
- **Wynik po cofnięciu zmiany:** `PASS`.

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty stan (`go test` + `go build` w `/tmp/clean-l1`):** `uruchomione` — `PASS` (`0.624s`) i poprawna binarka.
- **`narzedzia/sprawdz_lekcje.py`:** `uruchomione` — `OK: sprawdzono plików: 8, 0 błędów.`
- **Pozostałe procesy `llama-server`:** `brak uruchomionych llama-server`.

## Obserwacje i notatki techniczne

- Oficjalne repozytorium `Qwen/Qwen3-1.7B-GGUF` publikuje wyłącznie plik `Qwen3-1.7B-Q8_0.gguf` (1 749 MiB), bez kwantyzacji `Q4_K_M`. Dlatego jako domyślny model `Q4_K_M` dla profilu `neo` przyjęto `Qwen/Qwen3-4B-GGUF:Q4_K_M` (2 381 MiB, Apache 2.0).
- Domyślny port `llama-server` w `llama-cpp 1.1.1` to `9931` (nie `8080`), dlatego wszystkie polecenia jawnie przekazują `--host 127.0.0.1 --port 8080`.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-28: `Qwen/Qwen3-4B-GGUF` (API + `LICENSE`, Apache 2.0) — https://huggingface.co/Qwen/Qwen3-4B-GGUF
- 2026-12-28: `Qwen/Qwen3-14B-GGUF` (API + `LICENSE`, Apache 2.0) — https://huggingface.co/Qwen/Qwen3-14B-GGUF
- 2026-12-28: Numery RFC (IETF): TLS 1.3 (RFC 8446), QUIC (RFC 9000), HTTP/3 (RFC 9114), JWT (RFC 7519), DoH (RFC 8484), CBOR (RFC 8949 / starszy 7049), WebSocket (RFC 6455), OAuth 2.0 (RFC 6749).
