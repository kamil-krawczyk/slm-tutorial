# Dziennik weryfikacji: Moduł 06, Lekcja 01 — Embeddingi, chunking i wyszukiwanie hybrydowe

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `06-lokalny-rag/01-embeddingi-chunking-hybryda.md`
- **Kod lekcji:** `06-lokalny-rag/code/01-indeks-hybrydowy/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`, `sqlite 3.54.0`)

## 1. Zweryfikowany model embeddingowy (Commercial-Safe)

- `Qwen/Qwen3-Embedding-0.6B-GGUF`: plik `Qwen3-Embedding-0.6B-Q8_0.gguf` (`609 MiB`), SHA `370f27d7550e0def9b39c1f16d3fbaa13aa67728`, licencja `apache-2.0`, wymiar embeddingu `1024`.
- Alternatywa sprawdzona w API HF: `ggml-org/bge-m3-Q8_0-GGUF` (`605 MiB`, SHA `9eba04c5`, licencja `mit`).
- Zweryfikowano obsługę `FTS5` i `bm25()` w lokalnym `sqlite3 3.54.0`.

## 2. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.233s` — `TestPodzielNaChunki`, `TestSzukajBM25IRRF`, `TestPodobienstwoKosinusowe`).
- Test mutacyjny: po wzmocnieniu asercji w `TestSzukajBM25IRRF` (`rrf[0].Wynik <= rrf[1].Wynik`), zmiana `if r.Wynik > 0 {` na `if true {` w `PolaczRRF` spowodowała porażkę testu — mutacja zabita.

## 3. Uruchomienie na żywo (`llama-server --embeddings --pooling last`, port `8082`)

- Zaindeksowano 8 polskich fragmentów (`dim=1024`).
- Wyniki dla 4 kontrastowych zapytań:
  - Dokładny kod (`ERR-4092`): BM25 `#2`, Wektory `#1`, Hybryda `#1`
  - Synonim (dieta/wyżywienie): BM25 `#1`, Wektory `#1`, Hybryda `#1`
  - Parafraza bez słów kluczowych: BM25 `#3`, Wektory `#1`, Hybryda `#1`
  - Hybryda słów i sensu: BM25 `#1`, Wektory `#1`, Hybryda `#1`
- **MRR:** BM25 = `0.71` | Wektory = `1.00` | Hybryda RRF = `1.00`.
