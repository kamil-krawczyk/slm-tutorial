# Moduł 18: Projekt flagowy — „Bezpieczny Procesor Dokumentów On-Premise”

Projekt końcowy całej serii `slm-tutorial` (Faza B2B), łączący w jednym serwisie w **Go** (zero zewnętrznych zależności + klient HTTP do sidecara `llama-server` z konfiguracją Dual-Tier `SLM_PROFILE`/`SLM_MODEL`) wszystkie warstwy kontrolne z Modułów 1–18: przyjęcie dokumentów (z zewnętrznego ekstraktora VLM/OCR z Modułu 7) → maskowanie PII → walidacja deterministyczna (*3-way match* w groszach `int64`) → RAG z pre-filteringiem ACL, klientem `llama-server` i walidacją cytowań `[n]` → kolejka HITL z opcjonalną autoryzacją HMAC-SHA256 → idempotentny eksport do ERP → niezmienny log audytowy SHA-256 → kontrola przyjęć `429` → atomowy backup z SHA-256 → weryfikacja integralności wag i rollback.

## Architektura systemu

```mermaid
flowchart TD
    IN["Paczka dokumentów (PDF / skany / e-maile)"] --> OCR["Lokalny VLM/OCR + JSON Schema"]
    OCR --> PII["PIIVault (PESEL / NIP / e-mail)"]
    PII --> VAL["Walidacja deterministyczna (grosze int64)"]
    VAL -->|"Zgodne"| IDX["Lokalny indeks + RAG z ACL (pre-filtering)"]
    VAL -->|"Niezgodne"| HITL["Kolejka zatwierdzeń człowieka (HITL)"]
    HITL -->|"Zatwierdzono"| ERP["Idempotentny eksport do ERP"]
    IDX -->|"Cytowania [n] + odmowa"| OUT["Odpowiedź dla pracownika"]
    IDX -.-> AUD["Niezmienny log audytowy SHA-256"]
    VAL -.-> AUD
    ERP -.-> AUD
    GATE["Brama 429 + /metrics (Prometheus)"] --> IDX
    REG["Rejestr modeli (SHA-256, Commercial-Safe, Rollback)"] --> OCR
```

## Decyzje architektoniczne (ADR)

- **ADR-01 (Go + sidecar `llama-server` zamiast CGo in-process):** jeden statyczny plik binarny Go odpowiada za ACL, PII, audyt, HITL i kolejkę `429`; ewentualny OOM lub restart `llama-server` nie zamyka procesu backendu ani nie traci kolejki.
- **ADR-02 (Pre-filtering ACL + maskowanie PII przed indeksacją):** dane wrażliwe nie leżą otwartym tekstem w indeksie ani w logach; role i `tenant_id` pochodzą wyłącznie z uwierzytelnionej sesji.
- **ADR-03 (Arytmetyka w `int64` groszach i HITL dla anomalii):** SLM nigdy nie podejmuje decyzji księgowej; niezgodność z limitem PO zawsze blokuje eksport do ERP do czasu zatwierdzenia przez człowieka.
- **ADR-04 (Weryfikacja SHA-256 przy starcie i atomowy rollback):** żadna waga nie startuje bez zgodnego SHA-256 i permisywnej licencji Commercial-Safe; `RollbackModelu()` przywraca jednym wywołaniem poprzednią krotkę `(model + adapter + prompt)`.

## Raporty odbiorowe (z prawdziwych pomiarów serii)

- **Raport ewaluacji:**
  - *3-way match* (Moduł 17): `5/5` (`100%`) na zestawie przypadków brzegowych.
  - Lokalny sędzia cytowań (Moduł 13/02, 10 par): `Qwen3-4B-Q4_K_M` = **`100,0%` Accuracy** (`TP=5, TN=5, FP=0, FN=0`, `12,13 s`); `Qwen3-14B-Q4_K_M` = `70,0%` (`FP=0, FN=3`, `32,14 s`).
  - Testy akceptacyjne Modułu 18: **`54/54 PASS`** (`ACL`, `PII`, `Audyt/RODO`, `Supply-Chain/Rollback`, `3-way match/HITL/ERP`, `Degradacja 429/Backup/TCO`, `HTTP HITL`, `Dual-Tier`, `Klient llama-server`, `HMAC-SHA256`, **Sovereign MLS + SIEM CEF + Air-Gap Egress**) + **`6/6` mutacji ochronnych wykrytych** (`ACL`, `PII`, `AUDYT`, `MODEL_SHA256`, `DEGRADACJA_429`, `BACKUP_SHA256`).
- **Raport wydajności (`llama-server 1.1.1`, `Qwen3-4B-Q4_K_M`, `-c 4096 -np 4`, Apple M4 Pro — z Modułu 15/01):**
  - `1` użytkownik: `TTFT p50 = 63,6 ms`, `tok/s p50 = 79,3`.
  - `10` użytkowników: `TTFT p50 = 806,5 ms`, `p95 = 1323,5 ms`, `tok/s p50 = 47,2`.
  - `25` użytkowników: `TTFT p50 = 1638,4 ms`, `p95 = 2681,0 ms`, `p99 = 3132,5 ms`.
  - `50` użytkowników: `TTFT p50 = 3192,1 ms`, `p95 = 5776,3 ms`, `p99 = 6261,1 ms`; RSS stabilny (`3,04 → 3,06 GiB`).
- **Policzony raport TCO vs API chmurowe (`PoliczTCOMiesiecznePLN`):**
  - Stacja on-premise (np. Mac Studio / MacBook Pro 48 GB): `18 000 PLN` amortyzowane przez `36 mies.` (`500 PLN/mies.`) + prąd i utrzymanie `350 PLN/mies.` = **`850 PLN/mies.` TCO**.
  - Przy wolumenie przetwarzania kosztującym w API chmurowym `2 850 PLN/mies.` (miesięczna oszczędność operacyjna `2 500 PLN`), punkt zwrotu (**break-even**) następuje po **`7,2 miesiąca`**.
- **Pakiet offline i rollback:** paczka budowana i weryfikowana przez `modelctl` z [Modułu 14](../14-supply-chain-i-governance-modeli/02-promocja-rollback-i-airgap.md); rollback jednym wywołaniem `RollbackModelu()`.

## Spis lekcji i zakres projektu

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Bezpieczny Procesor Dokumentów On-Premise — implementacja i 54 testy akceptacyjne](01-bezpieczny-procesor-dokumentow-on-premise.md) | `code/procesor-dokumentow/` | [weryfikacja/01-bezpieczny-procesor-dokumentow-on-premise.md](weryfikacja/01-bezpieczny-procesor-dokumentow-on-premise.md) |
| 2 | [2. Panel zatwierdzeń HITL we Flutterze podpięty do backendu Go](02-panel-zatwierdzen-hitl-flutter.md) | `code/panel_hitl_flutter/` | [weryfikacja/02-panel-zatwierdzen-hitl-flutter.md](weryfikacja/02-panel-zatwierdzen-hitl-flutter.md) |

| Zakres | Realizacja |
|---|---|
| Pełny przepływ (przyjęcie → PII → walidacja → RAG z ACL i cytowaniami → HITL → eksport ERP) | `code/procesor-dokumentow/main.go` + Lekcja 1 |
| Artefakty: architektura, ADR-y, raport ewaluacji, wydajności p50/p95/p99, TCO, pakiet offline, rollback | Sekcje powyżej w tym `README.md` + Lekcja 1 |
| Test akceptacyjny ≥ 40 testów + celowe zepsucie wszystkich mechanizmów ochronnych | `54` testy (`main_test.go` + `sovereign_mls_siem_test.go`) + `6/6` mutacji w dzienniku weryfikacji |
