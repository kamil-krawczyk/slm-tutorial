# Dziennik weryfikacji: Moduł 09, Lekcja 02 — Projekt końcowy (Go: Asystent on-premise)

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `09-praktyka-go/02-projekt-asystent-onpremise-go.md`
- **Kod lekcji:** `09-praktyka-go/code/01-asystent-onpremise/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`), model `Qwen/Qwen3-4B-GGUF:Q4_K_M`

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.323s` — `TestIndeksDokumentow`, `TestPulaInferencjiBackpressure`).
- Test mutacyjny: zmiana `return WynikInferencji{}, ErrKolejkaPelna` na `return WynikInferencji{}, nil` spowodowała porażkę `TestPulaInferencjiBackpressure` — mutacja zabita.

## 2. Uruchomienie na żywo (wbudowany sidecar `llama-server`, `-sloty 2`, `-bench-klientow 6`)

- Indeksowanie: 8 fragmentów z `06-lokalny-rag/code/02-lokalny-rag-qa/baza_wiedzy`.
- Sidecar `llama-server` uruchomiony automatycznie na `127.0.0.1:8089` (`-np 2 -c 4096`), zdrowy na `/health`, zamknięty czysto przez `SIGINT` po zakończeniu.
- Czasy 6 równoległych pracowników:
  - Fala 1: `kolejka=0ms` (`LLM=1200ms`, `1557ms`)
  - Fala 2: `kolejka=1200ms`, `1557ms` (`LLM=1236ms`, `1531ms`)
  - Fala 3: `kolejka=2436ms`, `3088ms` (`LLM=1042ms`, `931ms`)
- **Łączny czas:** **`4.02 s`** (`obsłużone=6, odrzucone=0`), wszystkie 6 odpowiedzi poprawne merytorycznie.
