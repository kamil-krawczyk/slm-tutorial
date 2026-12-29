# Dziennik weryfikacji — Moduł 14, Lekcja 1: Integralność wag, rejestr i SBOM

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM, macOS (darwin/arm64)
- **Aktywny profil:** `neo` (kod deterministyczny Go)
- **Środowisko (`shell.nix`):** `go version go1.27.4 darwin/arm64`, `govulncheck@1.11.0`, `gnutar 1.35`, `jq 1.8.2`

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / tag | Rewizja / digest | Rozmiar | Licencja i link |
|---|---|---|---|---|
| Qwen3-4B (metadane w rejestrze/SBOM) | `Qwen/Qwen3-4B-GGUF` (`Qwen3-4B-Q4_K_M.gguf`) | `bc640142c66e1fdd12af0bd68f40445458f3869b`, SHA-256 `7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5` | ~2,5 GiB | Apache 2.0 (`https://huggingface.co/Qwen/Qwen3-4B-GGUF`) |

## Przebieg weryfikacji poleceń i kodu

### 1. `go vet`, `go test -v ./...` (5 testów) i `go run .`
- **Status:** `uruchomione`
- **Katalog roboczy:** `14-supply-chain-i-governance-modeli/code/01-modelctl-rejestr`
- **Surowe wyjście:** `PASS` (5/5 testów, `0.219s`), wygenerowany poprawny JSON SBOM z wpisem `application` oraz `machine-learning-model`.

### 2. Skan podatności `govulncheck ./...`
- **Status:** `uruchomione`
- **Katalog roboczy:** `14-supply-chain-i-governance-modeli/code/01-modelctl-rejestr`
- **Surowe wyjście:** wykryto `GO-2026-7038` w bibliotece standardowej `encoding/json@go1.27.4` (poprawka w `go1.27.5`), kod wyjścia `3`. Opisano w lekcji jako rzeczywisty przykład działania skanera.

## Weryfikacja mutacyjna testów

- **Celowo zepsuta linia:** `code/01-modelctl-rejestr/main.go`: `if aktualny != m.SHA256` → `if false && aktualny != m.SHA256`
- **Wynik po zepsuciu:** `padł zgodnie z oczekiwaniem` (`TestPodmianaJednegoBajtuWagBlokujeStartAplikacji`)
- **Wynik po cofnięciu:** `przeszedł` (5/5 PASS)

## Weryfikacja od czystego stanu i `sprawdz_lekcje.py`

- **Czysty katalog:** `uruchomione`
- **`narzedzia/sprawdz_lekcje.py`:** wynik `0 błędów`

## Obserwacje i notatki techniczne

- `pip-audit` nie był potrzebny w tym module, ponieważ cały kod Modułu 14 zrealizowano w czystym Go bez Pythona; `govulncheck@1.11.0` zweryfikowano bezpośrednio w `shell.nix`.

## Źródła faktów i licencji (z datą sprawdzenia)

- 2026-12-29: `govulncheck@1.11.0` (`https://pkg.go.dev/vuln/GO-2026-7038`), baza `https://vuln.go.dev`.
