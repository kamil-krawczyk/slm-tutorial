# Moduł 16: Infrastruktura Air-Gapped — Serwery Linux + NVIDIA GPU (`vLLM` / K3s) i Taktyczny Edge (SWaP-C / DIL)

Dotychczasowe moduły wykorzystywały Apple Silicon (`Metal` / `MLX` / `llama.cpp`) jako wygodny poligon lokalny. W realnych serwerowniach wojskowych, bankowych i przemysłowych standardem są jednak **serwery Linux (RHEL / Ubuntu hardened) z kartami NVIDIA GPU (L40S / A100 / H100)** zarządzane przez **Podman / K3s w trybie całkowicie offline** oraz **wzmacniane moduły taktyczne edge** (np. NVIDIA Jetson Orin) pracujące w reżimie **SWaP-C** (*Size, Weight, Power and Cost*) i sieci **DIL** (*Disconnected, Intermittent, Limited*).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 3: Silniki inferencji](../03-ekosystem-i-optymalizacja/02-silniki-inferencji.md), [Modułu 14: Supply-chain i Air-Gap](../14-supply-chain-i-governance-modeli/README.md) oraz [Modułu 15: Day-2 Operations](../15-day2-operations-on-premise/README.md).
- Środowisko: [shell.nix](shell.nix) (`go`, `jq`, `python3`).

Uruchomienie testów modułu (z katalogu `16-infrastruktura-linux-gpu-k3s-edge/`):

```console
nix-shell --run 'for d in 01-linux-gpu-k3s-airgap 02-tactical-edge-swap-c; do (cd code/$d && go vet ./... && go test -v ./...); done'
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Serwerownie Air-Gapped: Linux + NVIDIA GPU (`vLLM` / TensorRT-LLM), sizing VRAM/FP8 i manifesty Podman/K3s](01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md) | `code/01-linux-gpu-k3s-airgap/` | [weryfikacja/01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md](weryfikacja/01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md) |
| 2 | [2. Taktyczny Edge: budżet SWaP-C (waty / bateria / Jetson), środowisko DIL i routing 100% lokalny bez chmury](02-taktyczny-edge-swap-c-dil-i-routing-lokalny.md) | `code/02-tactical-edge-swap-c/` | [weryfikacja/02-taktyczny-edge-swap-c-dil-i-routing-lokalny.md](weryfikacja/02-taktyczny-edge-swap-c-dil-i-routing-lokalny.md) |

---

**Poprzedni moduł:** [Moduł 15: Day-2 Operations on-premise](../15-day2-operations-on-premise/README.md) · **Następny moduł:** [Moduł 17: Integracje ERP, Edge i Playbooki Sektorowe](../17-integracje-i-playbooki-sektorowe/README.md) · [Spis treści serii](../README.md)
