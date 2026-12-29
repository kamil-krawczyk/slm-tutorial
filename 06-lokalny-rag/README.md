# Moduł 6: Lokalny RAG (Wiedza własna)

Celem tego modułu jest połączenie małego modelu językowego (SLM) z prywatnymi dokumentami firmy w 100% offline: od lokalnych wielojęzycznych embeddingów (`Qwen3-Embedding-0.6B`, Apache 2.0), chunkingu i wyszukiwania hybrydowego (**BM25 + wektory RRF**), przez **lokalny reranker** (`bge-reranker-v2-m3`, Apache 2.0), aż po działający w Go system Q&A na plikach Markdown z **obowiązkowym cytowaniem źródeł** i twardą ochroną przed halucynacjami („Nie wiem”).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 5: Wzorce Workflow i Context Engineering](../05-workflow-i-context-engineering/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `sqlite 3.54.0`, `jq`, `curl`).
- Dodatkowe modele w cache HF (oba **Apache 2.0**, łącznie ~1,0 GiB):
  - `Qwen/Qwen3-Embedding-0.6B-GGUF:Q8_0` (`609 MiB`, wymiar wektora `1024`),
  - `gpustack/bge-reranker-v2-m3-GGUF:Q4_K_M` (`418 MiB`).

Wejście do środowiska modułu (z katalogu `06-lokalny-rag/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Embeddingi po polsku, chunking, wyszukiwanie hybrydowe (BM25 + wektory) i bazy wektorowe](01-embeddingi-chunking-hybryda.md) | `code/01-indeks-hybrydowy/` | [weryfikacja/01-embeddingi-chunking-hybryda.md](weryfikacja/01-embeddingi-chunking-hybryda.md) |
| 2 | [2. Lokalny reranker, walka z halucynacjami i kompletny system Q&A w Go](02-reranker-cytowanie-i-system-qa.md) | `code/02-lokalny-rag-qa/` | [weryfikacja/02-reranker-cytowanie-i-system-qa.md](weryfikacja/02-reranker-cytowanie-i-system-qa.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Dlaczego RAG + SLM to kluczowa przewaga komercyjna lokalnego AI | [01-embeddingi-chunking-hybryda.md — sekcja 1](01-embeddingi-chunking-hybryda.md#1-dlaczego-rag--slm-to-kluczowa-przewaga-komercyjna-lokalnego-ai) |
| Lokalne modele embeddingowe pod język polski + strategie chunkingu | [01-embeddingi-chunking-hybryda.md — sekcje 2 i 3](01-embeddingi-chunking-hybryda.md#2-lokalne-modele-embeddingowe-dla-języka-polskiego-i-chunking) |
| Wyszukiwanie hybrydowe (**BM25 + wektory RRF**) i lekkie bazy wektorowe (`sqlite-vec`, DuckDB, Qdrant) | [01-embeddingi-chunking-hybryda.md — sekcje 3, 4 i 5](01-embeddingi-chunking-hybryda.md#3-wyszukiwanie-hybrydowe-bm25--wektory-rrf-i-osadzane-bazy-wektorowe) |
| Lokalne rerankery (`bge-reranker-v2-m3`) — mierzalna poprawa precyzji | [02-reranker-cytowanie-i-system-qa.md — sekcje 1 i 4](02-reranker-cytowanie-i-system-qa.md#1-dlaczego-lokalny-reranker-drastycznie-poprawia-trafność) |
| Walka z halucynacjami: cytowanie źródeł, audyt przypisów i wymuszanie „nie wiem” | [02-reranker-cytowanie-i-system-qa.md — sekcje 2, 3 i 4](02-reranker-cytowanie-i-system-qa.md#2-walka-z-halucynacjami-bramka-rerankera-cytowanie-i-nie-wiem) |
