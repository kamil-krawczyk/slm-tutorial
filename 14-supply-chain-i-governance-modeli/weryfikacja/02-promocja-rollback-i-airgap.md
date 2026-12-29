# Dziennik weryfikacji — Moduł 14, Lekcja 2: Promocja, rollback i air-gap (`modelctl`)

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM, macOS (darwin/arm64)
- **Aktywny profil:** `neo` (kod deterministyczny Go)
- **Środowisko (`shell.nix`):** `go version go1.27.4 darwin/arm64`

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / tag | Rewizja / digest | Rozmiar | Licencja i link |
|---|---|---|---|---|
| symulowane pliki wag w testach jednostkowych | — | — | < 1 KiB | Standardowa biblioteka Go (BSD-3-Clause) |

## Przebieg weryfikacji poleceń i kodu

### 1. `go vet`, `go test -v ./...` (4 testy) i `go run .`
- **Status:** `uruchomione`
- **Katalog roboczy:** `14-supply-chain-i-governance-modeli/code/02-modelctl-promocja-airgap`
- **Surowe wyjście:** `PASS` (4/4 testów, `0.268s`), `modelctl demo OK: prod=2026.12.1 (accuracy=94%), paczka=qwen3-4b-neo (1 plikow)`.

## Weryfikacja mutacyjna testów

- **Mutacja A (bramka ewaluacyjna):** `if kandydat.Ewaluacja.Accuracy < minAccuracy` → `if false && ...` → padł `TestBramkaEwaluacyjnaBlokujeSlabyModel`.
- **Mutacja B (blokada Air-Gap):** `if ip == nil || !ip.IsLoopback()` → `if false && ...` → padł `TestTransportAirGappedBlokujeTelemetrieIZewnetrznePobieranie`.
- **Wynik po cofnięciu obu zmian:** `przeszedł` (4/4 PASS).

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty katalog:** `uruchomione`
- **`narzedzia/sprawdz_lekcje.py`:** wynik `0 błędów`

## Obserwacje i notatki techniczne

- Brak.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-29: Go standard library (`net`, `net/http`, `crypto/sha256`) — zweryfikowane lokalnie w `go 1.27.4`.
