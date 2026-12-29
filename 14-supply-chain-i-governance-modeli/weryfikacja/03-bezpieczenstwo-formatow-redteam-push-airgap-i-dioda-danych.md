# Weryfikacja — Moduł 14, Lekcja 3 (`03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md`)

- **Data weryfikacji:** 2026-12-30
- **Środowisko:** macOS (`darwin/arm64`), `nix-shell shell.nix`
- **Narzędzia:** `go vet`, `go test -v ./...`

## Przebieg uruchomień (100% na żywo)

1. **`go vet ./...`:** 0 ostrzeżeń.
2. **`go test -v ./...`:** `4 passed in 0.305s`:
   - `TestAudytFormatuBlokujePickleIAkceptujeGGUFISafetensors` (PASS — w tym detekcja `HIDDEN_PICKLE` ukrytego pod `.gguf`),
   - `TestAudytChatTemplateWykrywaSSTIIWstrzykniecia` (PASS),
   - `TestOfflineRedTeamWykrywaSleeperBackdoor` (PASS),
   - `TestPushAirGapWalidacjaIDiodaDanych` (PASS — w tym wykrycie zagubionego pakietu oraz błędu HMAC na diodzie danych).
