# Weryfikacja — Moduł 15, Lekcja 3 (`03-integracja-soc-siem-cef-i-alerty-ai.md`)

- **Data weryfikacji:** 2026-12-30
- **Środowisko:** macOS (`darwin/arm64`), `nix-shell shell.nix`
- **Narzędzia:** `go vet`, `go test -v ./...`

## Przebieg uruchomień (100% na żywo)

1. **`go vet ./...`:** 0 ostrzeżeń.
2. **`go test -v ./...`:** `1 passed in 0.331s` (`TestFormatujZdarzenieCEFNieUjawniaPromptuIBlokujeLogInjection` — potwierdzony poprawny nagłówek CEF, brak wycieku tajnego promptu, obecność `PromptSHA256` oraz neutralizacja CRLF *log injection*).
