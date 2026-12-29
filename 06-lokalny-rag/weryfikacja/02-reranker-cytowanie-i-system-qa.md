# Dziennik weryfikacji: Moduł 06, Lekcja 02 — Reranker, walka z halucynacjami i lokalny system Q&A

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `06-lokalny-rag/02-reranker-cytowanie-i-system-qa.md`
- **Kod lekcji:** `06-lokalny-rag/code/02-lokalny-rag-qa/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`)

## 1. Zweryfikowane modele (wszystkie Apache 2.0)

- Generator: `Qwen/Qwen3-4B-GGUF:Q4_K_M` (`2,32 GiB`)
- Embeddingi: `Qwen/Qwen3-Embedding-0.6B-GGUF:Q8_0` (`609 MiB`, SHA `370f27d7`)
- Reranker: `gpustack/bge-reranker-v2-m3-GGUF:Q4_K_M` (`418 MiB`, SHA `3093af03`, baza `BAAI/bge-reranker-v2-m3`)

## 2. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.235s` — `TestWczytajMarkdowny`, `TestZweryfikujCytowania`).
- Test mutacyjny: zmiana `if !dozwoloneID[id] {` na `if false {` w `ZweryfikujCytowania` spowodowała porażkę `TestZweryfikujCytowania` — mutacja zabita.

## 3. Uruchomienie pełnego 3-serwerowego stosu RAG na żywo

- **Pytanie 1 (urlopy + urlop na żądanie):** Top-2 `urlopy#2 (+1.803)`, `urlopy#1 (-1.003)` → odpowiedź: 26 dni `[urlopy#1]` + przed 9:00 `[urlopy#2]`; audyt cytowań: `znalezione=[urlopy#1 urlopy#2]`, `spoza kontekstu=[]`.
- **Pytanie 2 (ERR-4092):** Top-2 `sla_kody_bledow#1 (+3.644)`, `sla_kody_bledow#2 (-7.024)` → odpowiedź: restart PgBouncer + eskalacja L2 w 15 min `[sla_kody_bledow#1]`; audyt cytowań: `spoza kontekstu=[]`.
- **Pytanie 3 (okulary — spoza bazy):** Top-2 `delegacje#1 (-10.714)`, `urlopy#1 (-10.784)` → bramka rerankera (`< 0.0`) zablokowała LLM i zwróciła `Nie wiem — brak tej informacji w dostarczonych dokumentach.`
