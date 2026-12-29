# Dziennik weryfikacji — Moduł 15, Lekcja 2: Awarie, backup, migracje i SLO

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM, macOS (`darwin/arm64`)
- **Środowisko (`15-day2-operations-on-premise/shell.nix`):** `go version go1.27.4 darwin/arm64`

## Przebieg weryfikacji poleceń i kodu

### 1. Testy jednostkowe `code/02-backup-migracje-slo`
- **Status:** `uruchomione`
- **Polecenie:** `go test -v ./...`
- **Surowe wyjście:**
  ```text
  === RUN   TestBackupOdtwarzanieIMigracjaV1DoV2
  --- PASS: TestBackupOdtwarzanieIMigracjaV1DoV2 (0.00s)
  === RUN   TestPoliczBudzetBledow
  --- PASS: TestPoliczBudzetBledow (0.00s)
  PASS
  ok  	backup_migracje_slo	0.210s
  ```

### 2. Weryfikacja mutacyjna
- **Status:** `uruchomione`
- **Celowa mutacja:** wyłączenie sprawdzania SHA-256 w `OdtworzZBackupu` przy podmianie `"26 dni"` → `"96 dni"` (z zachowaniem poprawnego JSON-a) → `FAIL` (`TestBackupOdtwarzanieIMigracjaV1DoV2`). Po cofnięciu zmiany: `PASS`.

### 3. Walidator `narzedzia/sprawdz_lekcje.py`
- **Status:** `uruchomione` — `0 błędów`.

## Źródła faktów i licencji (sprawdzono 2026-12-29)
- 2026-12-29: Biblioteka standardowa Go (`BSD-3-Clause`) — https://go.dev/LICENSE
- 2026-12-29: Pomiary RSS `llama-server 1.1.1` (`3,04 → 3,06 GiB`) — `weryfikacja/01-load-test-kolejki-i-degradacja.md`.
