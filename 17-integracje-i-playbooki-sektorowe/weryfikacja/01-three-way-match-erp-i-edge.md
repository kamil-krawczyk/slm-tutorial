# Dziennik weryfikacji — Moduł 17, Lekcja 1: 3-way match, ERP i edge

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM, macOS (`darwin/arm64`)
- **Środowisko (`17-integracje-i-playbooki-sektorowe/shell.nix`):** `go version go1.27.4 darwin/arm64`

## Przebieg weryfikacji poleceń i kodu

### 1. Testy jednostkowe `code/01-three-way-match-erp`
- **Status:** `uruchomione`
- **Polecenie:** `go test -v ./...`
- **Surowe wyjście:**
  ```text
  === RUN   TestZestawPrzypadkowThreeWayMatch
  --- PASS: TestZestawPrzypadkowThreeWayMatch (0.00s)
  === RUN   TestKolejkaERPIdempotencjaIPonowienia
  --- PASS: TestKolejkaERPIdempotencjaIPonowienia (0.00s)
  === RUN   TestSynchronizacjaEdgeWykrywaKonflikt
  --- PASS: TestSynchronizacjaEdgeWykrywaKonflikt (0.00s)
  PASS
  ok  	three_way_match_erp	0.210s
  ```

### 2. Weryfikacja mutacyjna
- **Status:** `uruchomione`
- **Celowa mutacja:** wyłączenie reguły `if pozFV.Ilosc > odebrano` w `WykonajThreeWayMatch` → `FAIL` (`TestZestawPrzypadkowThreeWayMatch`: przypadek `zafakturowano_wiecej_niz_odebrano_na_WZ`, trafność spadła z `5/5` do `4/5`). Po cofnięciu zmiany: `PASS`.

### 3. Walidator `narzedzia/sprawdz_lekcje.py`
- **Status:** `uruchomione` — `0 błędów`.

## Źródła faktów i licencji (sprawdzono 2026-12-29)
- 2026-12-29: Biblioteka standardowa Go (`BSD-3-Clause`) — https://go.dev/LICENSE
- 2026-12-29: Wzorzec ekstrakcji VLM/OCR do JSON Schema — `../07-multimodalnosc-vision-audio/weryfikacja/01-lokalny-vlm-ocr-do-json.md`.
