# Weryfikacja — Moduł 16, Lekcja 1 (`01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md`)

- **Data weryfikacji:** 2026-12-30
- **Środowisko:** macOS (`darwin/arm64`), `nix-shell shell.nix`
- **Narzędzia:** `go vet`, `go test -v ./...`

## Przebieg uruchomień (100% na żywo)

1. **`go vet ./...`:** 0 ostrzeżeń.
2. **`go test -v ./...`:** `2 passed in 0.221s` (`TestPoliczPojemnoscGPUDlaQwen32BFP8NaL40S` dla FP8 i FP16 + `TestGenerujIAudytujManifestK3sAirGap` z odrzuceniem tagu `:latest` i pełnym audytem reguł air-gap).
