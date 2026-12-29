# Moduł 2: Sprzęt, formaty modeli i kwantyzacja

Celem tego modułu jest nauczenie się twardej matematyki sprzętu pod lokalne modele językowe: liczenia budżetu RAM/VRAM, rozumienia ograniczenia przepustowością pamięci, świadomego doboru kwantyzacji (Q8 / Q5 / Q4 / Q2 / IQ) oraz wyboru właściwego formatu i akceleratora (GGUF, MLX, ONNX/LiteRT, AWQ/EXL2).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 1: Fundamenty teoretyczne SLM](../01-fundamenty-teoretyczne/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (zweryfikowane na `nixpkgs 27.05pre-git`: `go 1.27.4`, `llama-cpp 1.1.1` z `llama-bench`, `uv 0.13.10`, `python3 3.14.10`, `jq 1.8.2`, `curl 8.23.0`).

Wejście do środowiska modułu (z katalogu `02-sprzet-i-kwantyzacja/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Matematyka pamięci, przepustowość RAM, TTFT i `tok/s`](01-matematyka-pamieci-i-przepustowosci.md) | `code/01-kalkulator-sprzetu/` | [weryfikacja/01-matematyka-pamieci-i-przepustowosci.md](weryfikacja/01-matematyka-pamieci-i-przepustowosci.md) |
| 2 | [2. Kwantyzacja bez tajemnic: FP16, Q8_0, Q5_K_M, Q4_K_M, Q2_K i IQ-quants](02-kwantyzacja-bez-tajemnic.md) | `code/02-test-kwantyzacji/` | [weryfikacja/02-kwantyzacja-bez-tajemnic.md](weryfikacja/02-kwantyzacja-bez-tajemnic.md) |
| 3 | [3. Formaty modeli (GGUF, MLX, ONNX/LiteRT, AWQ/EXL2) i środowiska sprzętowe](03-formaty-i-srodowiska-sprzetowe.md) | `code/03-gguf-vs-mlx/` | [weryfikacja/03-formaty-i-srodowiska-sprzetowe.md](weryfikacja/03-formaty-i-srodowiska-sprzetowe.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Wzór na zapotrzebowanie na pamięć: wagi modelu + kwantyzacja + KV Cache + narzut silnika | [01-matematyka-pamieci-i-przepustowosci.md — sekcje 1 i 4](01-matematyka-pamieci-i-przepustowosci.md#1-matematyka-pamięci-ram--vram) |
| Dlaczego w generowaniu tokenów wąskim gardłem jest przepustowość pamięci (*memory bandwidth*) | [01-matematyka-pamieci-i-przepustowosci.md — sekcja 2](01-matematyka-pamieci-i-przepustowosci.md#2-dlaczego-wąskim-gardłem-jest-przepustowość-pamięci-a-nie-moc-gpu) |
| Dwie kluczowe metryki: TTFT i `tok/s` | [01-matematyka-pamieci-i-przepustowosci.md — sekcje 3 i 4](01-matematyka-pamieci-i-przepustowosci.md#3-dwie-kluczowe-metryki-ttft-i-toks) |
| Kalkulator wymagań sprzętowych dla obu profili (8 GB vs 48 GB) | [01-matematyka-pamieci-i-przepustowosci.md — sekcja 4](01-matematyka-pamieci-i-przepustowosci.md#4-kalkulator-w-go-i-porównanie-teorii-z-llama-bench) |
| Różnice między FP16/BF16, Q8_0, Q5_K_M, Q4_K_M i IQ-quants oraz kiedy kwantyzacja psuje jakość | [02-kwantyzacja-bez-tajemnic.md — sekcje 1, 2 i 4](02-kwantyzacja-bez-tajemnic.md#1-jak-działa-kwantyzacja-blokowa-i-dlaczego-psują-ją-wartości-odstające) |
| Porównania praktyczne: NEO (Q8 vs Q4 vs Q2) i PRO (8B Q8 vs 14B/32B Q4) | [02-kwantyzacja-bez-tajemnic.md — sekcja 4](02-kwantyzacja-bez-tajemnic.md#4-prawdziwe-wyniki-q8-vs-q4-vs-q2-oraz-8b-q8-vs-14b-q4-vs-32b-q4) |
| Formaty GGUF, MLX, ONNX/LiteRT, AWQ/EXL2 oraz CPU vs GPU vs Unified Memory vs NPU | [03-formaty-i-srodowiska-sprzetowe.md — sekcje 1–4](03-formaty-i-srodowiska-sprzetowe.md#1-format-gguf-pod-maską-i-parser-nagłówka-w-go) |
