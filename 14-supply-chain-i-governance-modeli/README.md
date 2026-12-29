# Moduł 14: Supply-chain security i governance modeli

Celem tego modułu jest pełna kontrola nad tym, **jakie dokładnie wagi, adaptery i zależności działają u klienta on-premise**: weryfikacja SHA-256 przy starcie, pinowanie commitów Hugging Face, podpisany rejestr modeli (Ed25519) z automatyczną kontrolą licencji Commercial-Safe, generator SBOM i skan podatności (`govulncheck`), promocja `dev → staging → prod` z bramką ewaluacyjną, atomowy rollback oraz paczki instalacyjne *air-gapped* z testowalnym brakiem telemetrii.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 11: Evals](../11-ewaluacja-i-architektura-hybrydowa/README.md) i [Modułu 12: Komercjalizacja i Licencje](../12-komercjalizacja-tco-licencje/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `govulncheck 1.11.0`, `llama-cpp 1.1.1`, `gnutar 1.35`, `jq 1.8.2`).

Uruchomienie testów i skanu podatności (z katalogu `14-supply-chain-i-governance-modeli/`):

```console
nix-shell --run 'for d in 01-modelctl-rejestr 02-modelctl-promocja-airgap 03-intake-airgap-diode; do (cd code/$d && go vet ./... && go test -v ./... && govulncheck ./...); done'
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Integralność wag, rejestr modeli, podpisy i kontrola zależności (SBOM)](01-integralnosci-rejestr-i-zaleznosci.md) | `code/01-modelctl-rejestr/` | [weryfikacja/01-integralnosci-rejestr-i-zaleznosci.md](weryfikacja/01-integralnosci-rejestr-i-zaleznosci.md) |
| 2 | [2. Środowiska dev/staging/prod, atomowy rollback i wdrożenia air-gapped (`modelctl`)](02-promocja-rollback-i-airgap.md) | `code/02-modelctl-promocja-airgap/` | [weryfikacja/02-promocja-rollback-i-airgap.md](weryfikacja/02-promocja-rollback-i-airgap.md) |
| 3 | [3. Bezpieczeństwo formatów (`pickle` vs `safetensors`/GGUF), Offline Red-Teaming, Push Air-Gap i Dioda Danych](03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md) | `code/03-intake-airgap-diode/` | [weryfikacja/03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md](weryfikacja/03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Integralność wag (SHA-256), pinowanie rewizji HF (commit, nie `main`), weryfikacja przy starcie, podpisy Ed25519 i ich granice | [01-integralnosci-rejestr-i-zaleznosci.md — sekcja 1](01-integralnosci-rejestr-i-zaleznosci.md#1-integralność-wag-pinowanie-rewizji-i-granice-podpisów-kryptograficznych) |
| Rejestr modeli i adapterów LoRA (licencja, data, właściciel, status, powiązanie ze zbiorem ewaluacyjnym) + kontrola Commercial-Safe | [01-integralnosci-rejestr-i-zaleznosci.md — sekcja 2](01-integralnosci-rejestr-i-zaleznosci.md#2-rejestr-modeli-i-adapterów-lora-z-automatyczną-kontrolą-licencji) |
| Pinowanie zależności, skan podatności (`govulncheck`), SBOM i zakaz pobierania w runtime | [01-integralnosci-rejestr-i-zaleznosci.md — sekcja 3](01-integralnosci-rejestr-i-zaleznosci.md#3-zależności-skan-podatności-govulncheck-i-generator-sbom) |
| Środowiska `dev → staging → prod`, bramka ewaluacyjna i atomowy rollback jednym poleceniem | [02-promocja-rollback-i-airgap.md — sekcja 1](02-promocja-rollback-i-airgap.md#1-niezmienna-krotka-wydania-i-bramka-ewaluacyjna-dev--staging--prod) |
| Wdrożenia *air-gapped* (paczka offline + weryfikacja bez sieci) i brak telemetrii jako testowalna własność | [02-promocja-rollback-i-airgap.md — sekcja 2](02-promocja-rollback-i-airgap.md#2-paczki-instalacyjne-air-gapped-i-testowalny-brak-telemetrii) |
| Ćwiczenie praktyczne: narzędzie `modelctl` + celowa podmiana 1 bajtu wag blokująca start | [01](01-integralnosci-rejestr-i-zaleznosci.md#4-implementacja-i-weryfikacja), [02](02-promocja-rollback-i-airgap.md#3-kompletny-kod-modelctl-i-weryfikacja) |
| Model Intake Gate (`pickle` RCE vs `safetensors`/GGUF, skan `chat_template`), Offline Red-Team, Push Air-Gap i Dioda Danych | [03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md](03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md) |
