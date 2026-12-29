# Moduł 15: Day-2 Operations — utrzymanie on-premise i SLA

Celem tego modułu jest utrzymanie serwera z lokalnym SLM po wdrożeniu: pomiar percentyli **p50/p95/p99** TTFT i `tok/s` pod realnym obciążeniem (`1, 10, 25, 50` użytkowników), kontrola przyjęć (*admission control*) z kodem `429 + Retry-After` i degradacją, rozróżnienie rezerwacji RAM od wycieku oraz *thermal throttlingu*, atomowy backup i migracje schematu, metryki Prometheus oraz policzony budżet błędów SLO.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 9](../09-praktyka-go/README.md) i [Modułu 14](../14-supply-chain-i-governance-modeli/README.md).
- Środowisko: [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `sqlite 3.54.1`, `curl`, `jq`).

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Pomiar pod obciążeniem (p50/p95/p99), kolejki, degradacja i metryki Prometheus](01-load-test-kolejki-i-degradacja.md) | `code/01-serwer-pod-ostrzalem/` | [weryfikacja/01-load-test-kolejki-i-degradacja.md](weryfikacja/01-load-test-kolejki-i-degradacja.md) |
| 2 | [2. Awarie zasobowe, backup i odtwarzanie indeksu, runbook oraz SLO](02-awarie-backup-monitoring-i-slo.md) | `code/02-backup-migracje-slo/` | [weryfikacja/02-awarie-backup-monitoring-i-slo.md](weryfikacja/02-awarie-backup-monitoring-i-slo.md) |
| 3 | [3. Integracja lokalnego AI z SOC / SIEM (format CEF) i alertowanie incydentów](03-integracja-soc-siem-cef-i-alerty-ai.md) | `code/03-siem-cef-exporter/` | [weryfikacja/03-integracja-soc-siem-cef-i-alerty-ai.md](weryfikacja/03-integracja-soc-siem-cef-i-alerty-ai.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Pomiar pod obciążeniem (`1/10/25/50` użytkowników, p50/p95/p99 TTFT i tok/s z prawdziwych uruchomień) | [01-load-test-kolejki-i-degradacja.md — sekcja 1](01-load-test-kolejki-i-degradacja.md#1-percentyle-p50p95p99-pod-obciążeniem--prawdziwe-pomiary) |
| Kolejki, admission control, degradacja i `HTTP 429 + Retry-After` + metryki Prometheus | [01-load-test-kolejki-i-degradacja.md — sekcje 2 i 3](01-load-test-kolejki-i-degradacja.md#2-kontrola-przyjęć-admission-control-degradacja-i-http-429) |
| Awarie zasobowe (*thermal throttling*, RSS rezerwacja vs wyciek, OOM, restart sidecara) | [02-awarie-backup-monitoring-i-slo.md — sekcja 1](02-awarie-backup-monitoring-i-slo.md#1-awarie-zasobowe-pamięć-rezerwacja-vs-wyciek-thermal-throttling-i-restart-sidecara) |
| Backup i odtwarzanie indeksu (SHA-256), reindeksacja i migracje schematu | [02-awarie-backup-monitoring-i-slo.md — sekcja 2](02-awarie-backup-monitoring-i-slo.md#2-atomowy-backup-odtwarzanie-z-sha-256-i-migracje-schematu) |
| Monitoring, runbook, SLO i policzony budżet błędów | [02-awarie-backup-monitoring-i-slo.md — sekcja 3](02-awarie-backup-monitoring-i-slo.md#3-slo-policzony-budżet-błędów-i-krótki-runbook) |
| Eksport incydentów AI do SOC/SIEM (CEF bez surowych promptów, ochrona przed CRLF *log injection*) | [03-integracja-soc-siem-cef-i-alerty-ai.md](03-integracja-soc-siem-cef-i-alerty-ai.md) |
