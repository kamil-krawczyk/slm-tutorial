# Moduł 17: Integracje dokumentowe/ERP i playbooki sektorowe

Celem tego modułu jest połączenie lokalnego SLM z deterministycznymi regułami biznesowymi (wzorzec **3-way match** w groszach `int64`), niezawodnymi kolejkami integracyjnymi (ponowienia, idempotencja, HITL), synchronizacją *edge*, budżetem opóźnień **Voice B2B** oraz technicznymi playbookami dla pięciu sektorów gospodarki.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 7](../07-multimodalnosc-vision-audio/README.md), [Modułu 19](../19-projekt-lokalny-tts-slm/README.md) i [Modułu 15](../15-day2-operations-on-premise/README.md).
- Środowisko: [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `sqlite 3.54.1`, `jq`).

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. SLM + reguły deterministyczne (*3-way match*), integracje ERP i praca na brzegu (*edge*)](01-three-way-match-erp-i-edge.md) | `code/01-three-way-match-erp/` | [weryfikacja/01-three-way-match-erp-i-edge.md](weryfikacja/01-three-way-match-erp-i-edge.md) |
| 2 | [2. Voice B2B (contact center) i techniczne playbooki sektorowe](02-voice-b2b-i-playbooki-sektorowe.md) | — | [weryfikacja/02-voice-b2b-i-playbooki-sektorowe.md](weryfikacja/02-voice-b2b-i-playbooki-sektorowe.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| SLM + reguły deterministyczne (*3-way match*, arytmetyka w kodzie, walidacja sum) | [01-three-way-match-erp-i-edge.md — sekcja 1](01-three-way-match-erp-i-edge.md#1-wzorzec-3-way-match-w-go-arytmetyka-w-groszach-int64) |
| Integracje ERP (kolejka z ponowieniami, idempotencja, HITL) + praca na brzegu (*edge*, synchronizacja, konflikty) | [01-three-way-match-erp-i-edge.md — sekcja 2](01-three-way-match-erp-i-edge.md#2-kolejka-erp-idempotencja--ponowienia-hitl-i-synchronizacja-edge) |
| Voice B2B (budżet opóźnień *audio → STT → SLM → akcja*, maskowanie w locie, *barge-in*) | [02-voice-b2b-i-playbooki-sektorowe.md — sekcja 1](02-voice-b2b-i-playbooki-sektorowe.md#1-voice-b2b-contact-center--budżet-opóźnień-maskowanie-w-locie-i-barge-in) |
| Playbooki sektorowe (przemysł, prawo, finanse, medycyna, administracja, **obronność i infrastruktura krytyczna**) | [02-voice-b2b-i-playbooki-sektorowe.md — sekcja 2](02-voice-b2b-i-playbooki-sektorowe.md#2-techniczne-playbooki-sektorowe) |
