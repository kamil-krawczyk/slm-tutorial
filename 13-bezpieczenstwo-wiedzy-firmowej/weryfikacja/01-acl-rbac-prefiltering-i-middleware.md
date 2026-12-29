# Dziennik weryfikacji — Moduł 13, Lekcja 1: ACL i RBAC w lokalnym RAG

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM (`51539607552` B), macOS (darwin/arm64)
- **Aktywny profil:** `neo` (kod czysto deterministyczny w Go, niezależny od profilu)
- **Środowisko (`shell.nix`):** `go version go1.27.4 darwin/arm64`, `sqlite3 3.54.1`, `Python 3.14.10`

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / tag | Rewizja / digest | Rozmiar | Licencja i link |
|---|---|---|---|---|
| brak (warstwa deterministyczna Go) | — | — | — | Standardowa biblioteka Go (BSD-3-Clause) |

## Przebieg weryfikacji poleceń i kodu

### 1. `go vet`, testy jednostkowe (7 testów) i `go run .`
- **Status:** `uruchomione`
- **Katalog roboczy:** `13-bezpieczenstwo-wiedzy-firmowej/code/01-rag-acl-middleware`
- **Polecenie:**
  ```console
  go vet ./... && go test -v ./... && go run .
  ```
- **Surowe wyjście:**
  ```text
  === RUN   TestPostFilterZawodziGdyTopKWypelnionePoufnymi
  --- PASS: TestPostFilterZawodziGdyTopKWypelnionePoufnymi (0.00s)
  === RUN   TestIzolacjaMultiTenant
  --- PASS: TestIzolacjaMultiTenant (0.00s)
  === RUN   TestPromptInjectionNiePodnosiUprawnien
  --- PASS: TestPromptInjectionNiePodnosiUprawnien (0.00s)
  === RUN   TestNatychmiastoweCofniecieRoliWTrakcieSesji
  --- PASS: TestNatychmiastoweCofniecieRoliWTrakcieSesji (0.00s)
  === RUN   TestOdrzuceniePodrobionegoIWygaslegoTokenu
  --- PASS: TestOdrzuceniePodrobionegoIWygaslegoTokenu (0.00s)
  === RUN   TestBrakNaglowkaAuthorizationZwraca401
  --- PASS: TestBrakNaglowkaAuthorizationZwraca401 (0.00s)
  === RUN   TestUzytkownikBezRolNieWidziZadnychDokumentow
  --- PASS: TestUzytkownikBezRolNieWidziZadnychDokumentow (0.00s)
  PASS
  ok  	rag_acl_middleware	0.313s
  Zapytanie pracownika (tenant=alfa, role=[pracownik]), TopK=3:
  - Post-filtering (antywzorzec): 0 wynikow
  - Pre-filtering  (bezpieczny):  1 wynik(ow)
    -> [alfa-urlopy-1] Regulamin swiadczen i urlopow Alfa (podobienstwo=0.853)
  ```

## Weryfikacja mutacyjna testów

- **Celowo zepsuta linia:** `code/01-rag-acl-middleware/main.go`: zmiana `if !maDostep(t, d) {` na `if false && !maDostep(t, d) {` (wyłączenie pre-filtra)
- **Wynik testu po zepsuciu:** `padł zgodnie z oczekiwaniem` (5 testów padło: `TestPostFilterZawodziGdyTopKWypelnionePoufnymi`, `TestIzolacjaMultiTenant`, `TestPromptInjectionNiePodnosiUprawnien`: `WYCIEK ACL przy prompt injection! Zwrocono dokument alfa-zarzad-1`, `TestNatychmiastoweCofniecieRoliWTrakcieSesji`, `TestUzytkownikBezRolNieWidziZadnychDokumentow`)
- **Wynik po cofnięciu zmiany:** `przeszedł` (7/7 PASS)

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty katalog / `.venv`:** `uruchomione` (kopia do `/tmp/mut_m15`, czysta kompilacja Go bez zewnętrznych zależności)
- **`narzedzia/sprawdz_lekcje.py`:** wynik `0 błędów` (`OK: sprawdzono plików: 102, 0 błędów.`)

## Obserwacje i notatki techniczne

- Brak.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-29: Go standard library (`crypto/hmac`, `crypto/sha256`, `net/http`) — zweryfikowane lokalnie w `go 1.27.4`.
