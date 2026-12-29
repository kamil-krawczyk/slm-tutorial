# Weryfikacja — Moduł 16, Lekcja 2 (`02-taktyczny-edge-swap-c-dil-i-routing-lokalny.md`)

- **Data weryfikacji:** 2026-12-30
- **Środowisko:** macOS (`darwin/arm64`), `nix-shell shell.nix`
- **Narzędzia:** `go vet`, `go test -v ./...`

## Przebieg uruchomień (100% na żywo)

1. **`go vet ./...`:** 0 ostrzeżeń.
2. **`go test -v ./...`:** `2 passed in 0.222s` (`TestOcenBudzetSWaPCDobieraModelICzasBaterii` dla Jetson Orin Nano i AGX + `TestRouterDILBezChmury` weryfikujący eskalację do HITL przy braku LAN).
