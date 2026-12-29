# Moduł 1: Fundamenty teoretyczne SLM

Celem tego modułu jest zrozumienie, co dzieje się wewnątrz małego modelu językowego — od tego, dlaczego rozmiar wag decyduje o szybkości i rodzaju zadań, przez tokenizację BPE, mechanizm Attention/GQA i pamięć KV Cache, aż po zamianę logitów w konkretny tekst podczas samplingu.

## Wymagania wstępne i środowisko

- Przejście rozdziału [0. Przygotowanie środowiska](../00-przygotowanie-srodowiska.md).
- Podstawy programowania w Go (do uruchamiania i czytania krótkich programów pomiarowych).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (zweryfikowane na `nixpkgs 27.05pre-git`: `go 1.27.4`, `llama-cpp 1.1.1`, `python3 3.14.10`, `jq 1.8.2`, `curl 8.23.0`).

Wejście do środowiska modułu (z katalogu `01-fundamenty-teoretyczne/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Czym jest SLM i kiedy „mały” wygrywa z „dużym”](01-czym-jest-slm.md) | `code/01-slm-vs-zadanie/` | [weryfikacja/01-czym-jest-slm.md](weryfikacja/01-czym-jest-slm.md) |
| 2 | [2. Architektura Transformera w pigułce praktyka: tokeny, Attention, GQA i KV Cache](02-transformer-tokeny-kv-cache.md) | `code/02-tokeny-i-kv/` | [weryfikacja/02-transformer-tokeny-kv-cache.md](weryfikacja/02-transformer-tokeny-kv-cache.md) |
| 3 | [3. Proces generowania tekstu: logity, prawdopodobieństwa i sampling](03-sampling-generowanie-tekstu.md) | `code/03-sampling/` | [weryfikacja/03-sampling-generowanie-tekstu.md](weryfikacja/03-sampling-generowanie-tekstu.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Różnice między modelami frontier (chmurowymi) a SLM (0.5B–14B) i lokalnymi modelami średnimi (24B–32B+) | [01-czym-jest-slm.md — sekcja 1](01-czym-jest-slm.md#1-mapa-rozmiarów-modele-frontier-średnie-lokalne-i-slm) |
| Specjalizacja vs wiedza ogólna: dlaczego mały model do jednego zadania (ekstrakcja, klasyfikacja, RAG) dorównuje wielkim modelom | [01-czym-jest-slm.md — sekcje 2, 3, 4 i 5](01-czym-jest-slm.md#2-przetwarzanie-kontekstu-kontra-wiedza-z-pamięci) |
| Tokenizacja (BPE) i dlaczego język polski zużywa więcej tokenów niż angielski | [02-transformer-tokeny-kv-cache.md — sekcje 1 i 2](02-transformer-tokeny-kv-cache.md#1-tokenizacja-bpe-jak-tekst-staje-się-liczbami) |
| Embeddingi i mechanizm Attention (w tym GQA) | [02-transformer-tokeny-kv-cache.md — sekcja 3](02-transformer-tokeny-kv-cache.md#3-embeddingi-i-mechanizm-attention-w-tym-gqa) |
| Okno kontekstowe i KV Cache (alokacja pamięci i zarządzanie kontekstem) | [02-transformer-tokeny-kv-cache.md — sekcja 4](02-transformer-tokeny-kv-cache.md#4-okno-kontekstowe-i-kv-cache-wzór-pomiar-i-alokacja-z-góry) |
| Logity, prawdopodobieństwa i parametry samplingu (`temperature`, `top_p`, `top_k`, `min_p`, `repeat_penalty`) | [03-sampling-generowanie-tekstu.md — sekcje 1, 2 i 3](03-sampling-generowanie-tekstu.md#1-od-logitów-do-prawdopodobieństw-softmax-i-temperature) |
| Dobór parametrów pod kod/JSON (determinizm) vs kreatywny tekst | [03-sampling-generowanie-tekstu.md — sekcje 4 i 5](03-sampling-generowanie-tekstu.md#5-jak-dobierać-parametry-i-dlaczego-t0-nie-daje-100-determinizmu) |
| Ćwiczenie praktyczne: analiza tokenizacji polskich tekstów oraz eksperymenty z parametrami samplingu | [02-transformer-tokeny-kv-cache.md](02-transformer-tokeny-kv-cache.md#2-dlaczego-język-polski-zużywa-więcej-tokenów-i-jak-wypada-bielik-v3) i [03-sampling-generowanie-tekstu.md](03-sampling-generowanie-tekstu.md#4-kod-symulatora-i-eksperyment-na-żywym-llama-server) |
