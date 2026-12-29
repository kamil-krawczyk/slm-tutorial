# Dziennik weryfikacji: Moduł 05, Lekcja 01 — Maszyny stanów (Workflows) i pętle samonaprawcze

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `05-workflow-i-context-engineering/01-maszyny-stanow-workflows.md`
- **Kod lekcji:** `05-workflow-i-context-engineering/code/01-workflow-maszyna-stanow/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`), model `Qwen/Qwen3-4B-GGUF:Q4_K_M`

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.344s` — `TestWorkflowSamonaprawa`, `TestWorkflowEskalacjaPoLimicie`).
- Test mutacyjny: zmiana `if d.KwotaPLN > 5000 && d.Priorytet != "WYSOKI" {` na `if false {` w `WalidujZgloszenie` spowodowała porażkę `TestWorkflowSamonaprawa` — mutacja zabita.

## 2. Uruchomienie na żywo (`Qwen3-4B-Q4_K_M`, `llama-server`)

- **Przypadek 1 (Reklamacja `7 800 PLN`, klient napisał „sprawa nie jest pilna”):**
  - Ścieżka: `[START KLASYFIKACJA EKSTRAKCJA WALIDACJA EKSTRAKCJA WALIDACJA GENERACJA GOTOWE]`
  - Stan końcowy: `GOTOWE (próby naprawy: 1)` — w 2. próbie po komunikacie walidatora model poprawił `Priorytet` na `WYSOKI` i wygenerował poprawny szkic odpowiedzi.
- **Przypadek 2 (Faktura `2026/889`, `450 PLN`):**
  - Ścieżka: `[START KLASYFIKACJA EKSTRAKCJA WALIDACJA GENERACJA GOTOWE]`
  - Stan końcowy: `GOTOWE (próby naprawy: 0)`, znormalizowany numer `ZAM-2026-889`.
