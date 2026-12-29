# Moduł 9: Praktyka w Go — backendy, CLI, współbieżność i usługi on-premise

Celem tego modułu jest wykorzystanie największych atutów języka **Go** (jeden plik wykonywalny, znikomy narzut pamięci RAM, natywna współbieżność przez goroutines i `context.Context`) do budowy produkcyjnych usług lokalnego AI dla firm B2B/on-premise.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 5 (Workflows)](../05-workflow-i-context-engineering/README.md) i [Modułu 6 (Lokalny RAG)](../06-lokalny-rag/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `sqlite 3.54.0`, `jq`, `curl`).

Wejście do środowiska modułu (z katalogu `09-praktyka-go/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Architektura Go dla lokalnych SLM: SSE, biblioteki, in-process vs sidecar i Multi-user](01-architektura-go-sidecar-i-multiuser.md) | *(architektura + wzorce)* | [weryfikacja/01-architektura-go-sidecar-i-multiuser.md](weryfikacja/01-architektura-go-sidecar-i-multiuser.md) |
| 2 | [2. Projekt końcowy (Go): jednobinarkowy asystent dokumentów on-premise](02-projekt-asystent-onpremise-go.md) | `code/01-asystent-onpremise/` | [weryfikacja/02-projekt-asystent-onpremise-go.md](weryfikacja/02-projekt-asystent-onpremise-go.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Komunikacja z serwerem inferencji (`llama-server`/Ollama/vLLM): SSE, `context.Context`, timeouty, Structured Outputs, biblioteki (`ollama/api`, `openai-go`, `langchaingo`, Firebase Genkit for Go) | [01-architektura-go-sidecar-i-multiuser.md — sekcja 1](01-architektura-go-sidecar-i-multiuser.md#1-komunikacja-z-serwerem-inferencji-i-ekosystem-bibliotek-go) |
| Model wbudowany (*in-process*: CGo/`purego`, `onnxruntime_go`) vs *sidecar* (`llama-server`) | [01-architektura-go-sidecar-i-multiuser.md — sekcja 2](01-architektura-go-sidecar-i-multiuser.md#2-architektura-in-process-cgo--purego--onnx-kontra-sidecar) |
| Współbieżność i skalowanie w B2B (Multi-user: 10–50 pracowników, sloty KV `-np`, vLLM, worker pools, backpressure) | [01-architektura-go-sidecar-i-multiuser.md — sekcja 3](01-architektura-go-sidecar-i-multiuser.md#3-współbieżność-i-skalowanie-b2b-1050-pracowników-na-jednym-serwerze) |
| Projekt końcowy: jednobinarkowy asystent dokumentów on-premise w Go z testem współbieżności | [02-projekt-asystent-onpremise-go.md — sekcje 1–3](02-projekt-asystent-onpremise-go.md#1-architektura-jednobinarkowego-asystenta-on-premise) |
