# Dziennik weryfikacji — Moduł 13, Lekcja 3: PII Vault, log audytowy i prawo do usunięcia

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS (darwin/arm64)
- **Aktywny profil:** `neo` (kod czysto deterministyczny w Go)
- **Środowisko (`shell.nix`):** `go version go1.27.4 darwin/arm64`, `sqlite3 3.54.1`

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / tag | Rewizja / digest | Rozmiar | Licencja i link |
|---|---|---|---|---|
| brak (warstwa deterministyczna Go) | — | — | — | Standardowa biblioteka Go (BSD-3-Clause) |

## Przebieg weryfikacji poleceń i kodu

### 1. `go vet`, testy jednostkowe (11 testów; łącznie w Module 15: 23 testy bezpieczeństwa) i `go run .`
- **Status:** `uruchomione`
- **Katalog roboczy:** `13-bezpieczenstwo-wiedzy-firmowej/code/03-pii-audyt-usuniecie`
- **Polecenie:**
  ```console
  go vet ./... && go test -v ./... && go run .
  ```
- **Surowe wyjście:**
  ```text
  === RUN   TestWalidatorySumKontrolnychPII
  --- PASS: TestWalidatorySumKontrolnychPII (0.00s)
  === RUN   TestMaskowaniePIINieNiszczyZwyklychNumerowZamowien
  --- PASS: TestMaskowaniePIINieNiszczyZwyklychNumerowZamowien (0.00s)
  === RUN   TestOdtwarzaniePIITylkoDlaUprawnionychRol
  --- PASS: TestOdtwarzaniePIITylkoDlaUprawnionychRol (0.00s)
  === RUN   TestDeterministyczneTokenyDlaPowtarzajacegoSiePII
  --- PASS: TestDeterministyczneTokenyDlaPowtarzajacegoSiePII (0.00s)
  === RUN   TestLogAudytowyWykrywaRecznaModyfikacjeIUsuniecie
  --- PASS: TestLogAudytowyWykrywaRecznaModyfikacjeIUsuniecie (0.00s)
  === RUN   TestLogAudytowyWykrywaPodmianePoprzedniegoHasha
  --- PASS: TestLogAudytowyWykrywaPodmianePoprzedniegoHasha (0.00s)
  === RUN   TestIdempotentnaReindeksacjaPrzyrostowaPoSHA256
  --- PASS: TestIdempotentnaReindeksacjaPrzyrostowaPoSHA256 (0.00s)
  === RUN   TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu
  --- PASS: TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu (0.00s)
  === RUN   TestIzolacjaNajemcowIRolWMagazynieRODO
  --- PASS: TestIzolacjaNajemcowIRolWMagazynieRODO (0.00s)
  === RUN   TestAktualizacjaDokumentuUniewazniaStaryCache
  --- PASS: TestAktualizacjaDokumentuUniewazniaStaryCache (0.00s)
  === RUN   TestUsuniecieNieistniejacegoDokumentuZwracaBlad
  --- PASS: TestUsuniecieNieistniejacegoDokumentuZwracaBlad (0.00s)
  PASS
  ok  	pii_audyt_usuniecie	0.220s
  Indeksacja: dodano
  Odpowiedz (pracownik — zamaskowana): Kontrakt z firma NIP <PII_NIP_1>, opiekun <PII_EMAIL_1>, PESEL <PII_PESEL_1>.
  Odpowiedz (hr_rodo — odtworzona=true): Kontrakt z firma NIP 123-456-32-18, opiekun jan.nowak@alfa.example, PESEL 90010100122.
  Weryfikacja lancucha audytowego: <nil>
  ```

## Weryfikacja mutacyjna testów

- **Mutacja A (maskowanie PII):** `code/03-pii-audyt-usuniecie/main.go`: zmiana `zamaskowany.Tresc = m.vault.Zanonimizuj(doc.Tresc)` na `zamaskowany.Tresc = doc.Tresc`
  - **Wynik po zepsuciu:** `padł zgodnie z oczekiwaniem` (`TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu`: wykryty surowy PESEL `90010100122`)
- **Mutacja B (łańcuch audytowy):** `code/03-pii-audyt-usuniecie/main.go`: zmiana `if policzHashWpisu(w) != w.Hash {` na `if false && policzHashWpisu(w) != w.Hash {`
  - **Wynik po zepsuciu:** `padł zgodnie z oczekiwaniem` (`TestLogAudytowyWykrywaRecznaModyfikacjeIUsuniecie`: `weryfikator nie wykryl recznej modyfikacji wpisu w logu audytowym!`)
- **Wynik po cofnięciu obu zmian:** `przeszedł` (11/11 PASS)

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty katalog / `.venv`:** `uruchomione`
- **`narzedzia/sprawdz_lekcje.py`:** wynik `0 błędów` (`OK: sprawdzono plików: 102, 0 błędów.`)

## Obserwacje i notatki techniczne

- Brak.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-29: Algorytmy sum kontrolnych PESEL, NIP (mod 11), Luhn oraz IBAN/NRB (ISO 7064 mod 97-10) — zweryfikowane na zmyślonych danych w `main_test.go`.
