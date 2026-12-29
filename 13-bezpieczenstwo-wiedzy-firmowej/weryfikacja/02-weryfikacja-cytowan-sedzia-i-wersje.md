# Dziennik weryfikacji — Moduł 13, Lekcja 2: Weryfikacja cytowań, lokalny sędzia i wersjonowanie

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS (darwin/arm64)
- **Aktywny profil:** `neo` oraz `pro` (oba uruchomione i zmierzone)
- **Środowisko (`shell.nix`):** `go version go1.27.4 darwin/arm64`, `llama-server version 1.1.1 (build 12977, commit 1579b02)`

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / tag | Rewizja / digest | Rozmiar | Licencja i link |
|---|---|---|---|---|
| Qwen3-4B (NEO) | `Qwen/Qwen3-4B-GGUF` (`Qwen3-4B-Q4_K_M.gguf`) | rev `bc640142c66e1fdd12af0bd68f40445458f3869b`, SHA-256 `7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5` | ~2,5 GiB | Apache 2.0 (`https://huggingface.co/Qwen/Qwen3-4B-GGUF`) |
| Qwen3-14B (PRO) | `Qwen/Qwen3-14B-GGUF` (`Qwen3-14B-Q4_K_M.gguf`) | rev `530227a7d994db8eca5ab5ced2fb692b614357fd`, SHA-256 `500a8806e85ee9c83f3ae08420295592451379b4f8cf2d0f41c15dffeb6b81f0` | ~9,0 GiB | Apache 2.0 (`https://huggingface.co/Qwen/Qwen3-14B-GGUF`) |

## Przebieg weryfikacji poleceń i kodu

### 1. `go vet`, testy jednostkowe (5 testów) i `go run .`
- **Status:** `uruchomione`
- **Katalog roboczy:** `13-bezpieczenstwo-wiedzy-firmowej/code/02-cytowania-sedzia-wersje`
- **Polecenie:**
  ```console
  go vet ./... && go test -v ./... && go run .
  ```
- **Surowe wyjście:**
  ```text
  === RUN   TestWeryfikacjaCytowanPusteZrodlaWymuszaOdmowe
  --- PASS: TestWeryfikacjaCytowanPusteZrodlaWymuszaOdmowe (0.00s)
  === RUN   TestWeryfikacjaCytowanWykrywaZmysloneIndeksyIBrakPrzypisu
  --- PASS: TestWeryfikacjaCytowanWykrywaZmysloneIndeksyIBrakPrzypisu (0.00s)
  === RUN   TestWersjonowanieOdrzucaZastapioneIWykrywaKonflikt
  --- PASS: TestWersjonowanieOdrzucaZastapioneIWykrywaKonflikt (0.00s)
  === RUN   TestPoliczRaportSedziego
  --- PASS: TestPoliczRaportSedziego (0.00s)
  === RUN   TestOcenSemantyczniePrzezSerwerHTTP
  --- PASS: TestOcenSemantyczniePrzezSerwerHTTP (0.00s)
  PASS
  ok  	cytowania_sedzia_wersje	0.264s
  Aktywne dokumenty: 2 (odfiltrowano zastapione), wykryte konflikty: 1
    KONFLIKT: Wykryto konflikt wersji w grupie "urlopy": jednoczesnie obowiazuja REG-URL-2026A (v2.0, od 2026-01-01) oraz REG-URL-2026B (v2.1, od 2026-06-01).
  ```

### 2. Pomiar lokalnego sędziego semantycznego (Poziom 2) — NEO (`Qwen3-4B`) vs PRO (`Qwen3-14B`)
- **Status:** `uruchomione`
- **Katalog roboczy:** `13-bezpieczenstwo-wiedzy-firmowej/code/02-cytowania-sedzia-wersje`
- **Polecenie:** uruchomienie `llama-server -c 2048 -ngl 99` kolejno dla `Qwen3-4B-Q4_K_M.gguf` (port `18081`) i `Qwen3-14B-Q4_K_M.gguf` (port `18082`), następnie `go run . -url http://127.0.0.1:<port> -model <model>`.
- **Surowe wyjście (podsumowanie obu przebiegów):**
  ```text
  === START NEO (Qwen3-4B-Q4_K_M.gguf) ===
    [#01] oczekiwane=true sedzia=true
    [#02] oczekiwane=true sedzia=true
    [#03] oczekiwane=true sedzia=true
    [#04] oczekiwane=true sedzia=true
    [#05] oczekiwane=true sedzia=true
    [#06] oczekiwane=false sedzia=false
    [#07] oczekiwane=false sedzia=false
    [#08] oczekiwane=false sedzia=false
    [#09] oczekiwane=false sedzia=false
    [#10] oczekiwane=false sedzia=false
  Raport sedziego (Qwen3-4B-Q4_K_M.gguf, czas=12.13s): Accuracy=100.0% (TP=5 TN=5 FP=0 FN=0, Precision=100.0%, Recall=100.0%)

  === START PRO (Qwen3-14B-Q4_K_M.gguf) ===
    [#01] oczekiwane=true sedzia=true
    [#02] oczekiwane=true sedzia=false
    [#03] oczekiwane=true sedzia=true
    [#04] oczekiwane=true sedzia=false
    [#05] oczekiwane=true sedzia=false
    [#06] oczekiwane=false sedzia=false
    [#07] oczekiwane=false sedzia=false
    [#08] oczekiwane=false sedzia=false
    [#09] oczekiwane=false sedzia=false
    [#10] oczekiwane=false sedzia=false
  Raport sedziego (Qwen3-14B-Q4_K_M.gguf, czas=32.137s): Accuracy=70.0% (TP=2 TN=5 FP=0 FN=3, Precision=100.0%, Recall=40.0%)
  ```

## Weryfikacja mutacyjna testów

- **Celowo zepsuta linia:** `code/02-cytowania-sedzia-wersje/main.go`: zmiana `if len(nieprawidlowe) > 0 {` na `if false && len(nieprawidlowe) > 0 {`
- **Wynik testu po zepsuciu:** `padł zgodnie z oczekiwaniem` (`TestWeryfikacjaCytowanWykrywaZmysloneIndeksyIBrakPrzypisu`: `zmyslone cytowanie [2] musi zostac wykryte`)
- **Wynik po cofnięciu zmiany:** `przeszedł` (5/5 PASS)

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty katalog / `.venv`:** `uruchomione`
- **`narzedzia/sprawdz_lekcje.py`:** wynik `0 błędów` (`OK: sprawdzono plików: 102, 0 błędów.`)

## Obserwacje i notatki techniczne

- Istotne odkrycie empiryczne: przy wyłączonym trybie myślenia (`/no_think`) i słowie „rygorystycznym” w prompcie, większy model `Qwen3-14B-Q4_K_M` okazał się nadmiernie surowy (3 fałszywe odrzucenia parafraz, `Accuracy=70,0%`), podczas gdy mniejszy `Qwen3-4B-Q4_K_M` osiągnął `100,0%` w `12,13 s`. Wynik opisano uczciwie w lekcji bez dopasowywania do intuicji.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-29: `Qwen/Qwen3-4B-GGUF` i `Qwen/Qwen3-14B-GGUF` — licencja Apache 2.0, lokalny cache HF zweryfikowany po SHA-256 blobów.
