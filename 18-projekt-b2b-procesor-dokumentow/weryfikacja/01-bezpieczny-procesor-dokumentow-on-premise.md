# Dziennik weryfikacji — Moduł 18, Lekcja 1: Bezpieczny Procesor Dokumentów On-Premise

- **Data:** 2026-12-30 (aktualizacja Sovereign / Air-Gap v2)
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM, macOS (`darwin/arm64`)
- **Środowisko (`18-projekt-b2b-procesor-dokumentow/shell.nix`):**
  - `go version go1.27.4 darwin/arm64`
  - `SLM_PROFILE=neo` (domyślny), `SLM_MODEL=Qwen/Qwen3-4B-GGUF:Q4_K_M` (`pro`: `Qwen/Qwen3-14B-GGUF:Q4_K_M`)
  - Licencje modeli (Commercial-Safe): `Apache-2.0` — https://huggingface.co/Qwen/Qwen3-4B-GGUF/raw/main/LICENSE oraz https://huggingface.co/Qwen/Qwen3-14B-GGUF/raw/main/LICENSE

## Przebieg weryfikacji poleceń i kodu

### 1. Statyczna analiza `go vet ./...` oraz 54 testy akceptacyjne `go test -v ./...`
- **Status:** `uruchomione`
- **Katalog roboczy:** `18-projekt-b2b-procesor-dokumentow/code/procesor-dokumentow`
- **Polecenie:** `nix-shell ../../shell.nix --run 'go vet ./... && go test -v ./... && go run .'`
- **Surowe wyjście (skrót przebiegu):**
  ```text
  === RUN   Test01_ACLPodstawowyDostepDlaUprawnionejRoli
  --- PASS: Test01_ACLPodstawowyDostepDlaUprawnionejRoli (0.00s)
  ...
  === RUN   Test51_HTTPAutoryzacjaHMACPoprawnyToken
  --- PASS: Test51_HTTPAutoryzacjaHMACPoprawnyToken (0.00s)
  === RUN   Test52_HTTPAutoryzacjaHMACOdrzucaSfalszowaneNaglowki
  --- PASS: Test52_HTTPAutoryzacjaHMACOdrzucaSfalszowaneNaglowki (0.00s)
  === RUN   TestFlagowySovereignMLSNoReadUpIKompartmenty
  --- PASS: TestFlagowySovereignMLSNoReadUpIKompartmenty (0.00s)
  === RUN   TestFlagowySIEMCEFIBlokadaAirGapEgress
  --- PASS: TestFlagowySIEMCEFIBlokadaAirGapEgress (0.00s)
  PASS
  ok  	procesor_dokumentow	0.184s
  Bezpieczny Procesor Dokumentow B2B gotowy (profil=neo, model=Qwen/Qwen3-4B-GGUF:Q4_K_M). TCO=850 PLN/mies, break-even=7.2 mies.
  ```
- **Uwaga o profilu PRO / żywym `llama-server`:** w testach jednostkowych `Test48`–`Test50` sidecar `llama-server` jest symulowany deterministycznie przez `httptest.Server` (wzorzec z Modułów 1–18), natomiast pomiary wydajności żywego `llama-server 1.1.1` na `Qwen3-4B-Q4_K_M` pochodzą z Modułu 15 (`weryfikacja/01-load-test-kolejki-i-degradacja.md`).

### 2. Weryfikacja mutacyjna (6 celowo zepsutych mechanizmów ochronnych)
- **Status:** `uruchomione`
- **Wyniki:**
  1. **ACL** (wyłączenie warunku `d.TenantID != t.TenantID || !maRole(...)`) → `FAIL` (4 testy: `Test02`, `Test03`, `Test04`, `Test05`).
  2. **PII** (pominięcie `maskujPIILocked` przy przyjmowaniu dokumentu) → `FAIL` (3 testy: `Test09`, `Test10`, `Test12`).
  3. **Audyt SHA-256** (pominięcie porównania `policzHashWpisu(w) != w.Hash`) → `FAIL` (`Test16`).
  4. **Integralność wag SHA-256** (pominięcie sprawdzenia `actual != w.SHA256`) → `FAIL` (`Test21`).
  5. **Kontrola przyjęć `429`** (pominięcie progu `akt > p.limitKolejki`) → `FAIL` (`Test35`).
  6. **Backup SHA-256** (podmiana wartości przy zachowaniu poprawnego JSON-a z wyłączonym sprawdzeniem skrótu) → `FAIL` (`Test38`).
- Po cofnięciu wszystkich 6 mutacji: `52/52 PASS`.

### 3. Walidator `sprawdz_lekcje.py`
- **Status:** `uruchomione` — `0 błędów` (zgodność bloków kodu z `code/procesor-dokumentow/` co do bajtu).

## Źródła faktów i licencji (sprawdzono 2026-12-29)
- 2026-12-29: `Qwen/Qwen3-4B-GGUF` (Apache 2.0) — https://huggingface.co/Qwen/Qwen3-4B-GGUF/raw/main/LICENSE
- 2026-12-29: `Qwen/Qwen3-14B-GGUF` (Apache 2.0) — https://huggingface.co/Qwen/Qwen3-14B-GGUF/raw/main/LICENSE
- 2026-12-29: Pomiary p50/p95/p99 `llama-server 1.1.1` — `../15-day2-operations-on-premise/weryfikacja/01-load-test-kolejki-i-degradacja.md`.
