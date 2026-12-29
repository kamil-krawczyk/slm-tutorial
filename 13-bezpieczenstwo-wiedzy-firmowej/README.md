# Moduł 13: Bezpieczeństwo wiedzy firmowej — ACL, audyt, PII i prawo do usunięcia

Celem tego modułu jest przekształcenie lokalnego RAG z [Modułu 6](../06-lokalny-rag/README.md) w bezpieczny system klasy B2B on-premise: pracownik widzi wyłącznie dokumenty, do których ma uprawnienia, każda odpowiedź przechodzi weryfikację cytowań i wersji dokumentów, dane wrażliwe (PII) są maskowane przed indeksowaniem i w logach, log audytowy chroni łańcuch skrótów SHA-256, a usunięcie dokumentu naprawdę czyści indeks wektorowy, FTS i cache.

> [!NOTE]
> Wszystkie przykłady w tym module wykorzystują wyłącznie zmyślone dane. Moduł uczy **mechanizmów technicznych** (ACL, minimalizacja i maskowanie danych, log audytowy, usuwanie z indeksów); ocena zgodności prawnej z RODO czy AI Act należy zawsze do prawnika lub inspektora ochrony danych (IOD).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 6: Lokalny RAG](../06-lokalny-rag/README.md), [Modułu 9: Praktyka w Go](../09-praktyka-go/README.md) oraz [Modułu 11: Jakość i Evals](../11-ewaluacja-i-architektura-hybrydowa/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `sqlite 3.54.1`, `jq`, `curl`, `python3 3.14.10`).
- Modele użyte do pomiaru lokalnego sędziego w Lekcji 2 (oba **Apache 2.0**, z cache Hugging Face):
  - profil **NEO**: `Qwen/Qwen3-4B-GGUF` (`Qwen3-4B-Q4_K_M.gguf`),
  - profil **PRO**: `Qwen/Qwen3-14B-GGUF` (`Qwen3-14B-Q4_K_M.gguf`).

Wejście do środowiska i uruchomienie całego pakietu **23 testów bezpieczeństwa** (z katalogu `13-bezpieczenstwo-wiedzy-firmowej/`):

```console
nix-shell --run 'for d in 01-rag-acl-middleware 02-cytowania-sedzia-wersje 03-pii-audyt-usuniecie 04-mls-i-szyfrowanie; do (cd code/$d && go vet ./... && go test -v ./...); done'
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. ACL i RBAC w lokalnym RAG — pre-filtering, izolacja najemców i middleware w Go](01-acl-rbac-prefiltering-i-middleware.md) | `code/01-rag-acl-middleware/` | [weryfikacja/01-acl-rbac-prefiltering-i-middleware.md](weryfikacja/01-acl-rbac-prefiltering-i-middleware.md) |
| 2 | [2. Weryfikacja cytowań, lokalny sędzia i wersjonowanie dokumentów w RAG](02-weryfikacja-cytowan-sedzia-i-wersje.md) | `code/02-cytowania-sedzia-wersje/` | [weryfikacja/02-weryfikacja-cytowan-sedzia-i-wersje.md](weryfikacja/02-weryfikacja-cytowan-sedzia-i-wersje.md) |
| 3 | [3. PII Vault, niezmienny log audytowy i prawo do usunięcia w lokalnym RAG](03-pii-vault-audyt-i-prawo-do-usuniecia.md) | `code/03-pii-audyt-usuniecie/` | [weryfikacja/03-pii-vault-audyt-i-prawo-do-usuniecia.md](weryfikacja/03-pii-vault-audyt-i-prawo-do-usuniecia.md) |
| 4 | [4. Multi-Level Security (Bell-LaPadula), zasada *high-watermark*, AES-256-GCM i *crypto-shredding*](04-mls-klauzule-tajnosci-szyfrowanie-i-crypto-shredding.md) | `code/04-mls-i-szyfrowanie/` | [weryfikacja/04-mls-klauzule-tajnosci-szyfrowanie-i-crypto-shredding.md](weryfikacja/04-mls-klauzule-tajnosci-szyfrowanie-i-crypto-shredding.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Dlaczego *post-filtering* zawodzi (policzony przykład Top-K + realne zepsucie) | [01-acl-rbac-prefiltering-i-middleware.md — sekcja 1](01-acl-rbac-prefiltering-i-middleware.md#1-dlaczego-post-filtering-uprawnień-zawodzi--policzony-przykład) |
| **Pre-filtering** uprawnień (`sqlite-vec`/DuckDB/Qdrant/Go), tożsamość z sesji/tokenu (nigdy z promptu), izolacja *multi-tenant* | [01-acl-rbac-prefiltering-i-middleware.md — sekcje 2 i 3](01-acl-rbac-prefiltering-i-middleware.md#2-pre-filtering-rbacacl-i-izolacja-najemców-multi-tenant) |
| Middleware uwierzytelniający w Go + testy obejścia ACL (prompt injection, zmiana/cofnięcie ról) | [01-acl-rbac-prefiltering-i-middleware.md — sekcje 3 i 4](01-acl-rbac-prefiltering-i-middleware.md#3-tożsamość-z-podpisanego-tokenu-nigdy-z-promptu--middleware-w-go) |
| Weryfikacja cytowań Poziom 1 (deterministyczna + wymuszona odmowa przy pustym kontekście) | [02-weryfikacja-cytowan-sedzia-i-wersje.md — sekcja 1](02-weryfikacja-cytowan-sedzia-i-wersje.md#1-poziom-1-deterministyczny-indeksy-cytowań-i-twarda-odmowa) |
| Weryfikacja cytowań Poziom 2 (semantyczna: lokalny sędzia + policzona miara trafności) | [02-weryfikacja-cytowan-sedzia-i-wersje.md — sekcja 2](02-weryfikacja-cytowan-sedzia-i-wersje.md#2-poziom-2-semantyczny-lokalny-sędzia-i-prawdziwy-pomiar-trafności) |
| Wersjonowanie dokumentów (`obowiazuje`/`zastapiony`, data, jawne wykrywanie konfliktów) | [02-weryfikacja-cytowan-sedzia-i-wersje.md — sekcja 3](02-weryfikacja-cytowan-sedzia-i-wersje.md#3-wersjonowanie-dokumentów-i-jawne-zgłaszanie-sprzeczności) |
| PII i dane wrażliwe: maskowanie przed indeksowaniem i w logach, vault z odtwarzaniem dla uprawnionych | [03-pii-vault-audyt-i-prawo-do-usuniecia.md — sekcja 1](03-pii-vault-audyt-i-prawo-do-usuniecia.md#1-pii-vault-z-sumami-kontrolnymi-i-kontrolą-ról-przy-odtwarzaniu) |
| Niezmienny log audytowy (*append-only*, łańcuch skrótów SHA-256) + wykrywanie modyfikacji | [03-pii-vault-audyt-i-prawo-do-usuniecia.md — sekcja 2](03-pii-vault-audyt-i-prawo-do-usuniecia.md#2-niezmienny-log-audytowy-łańcuch-skrótów-sha-256) |
| Prawo do usunięcia (indeks, FTS, cache, logi pochodne) + idempotentna reindeksacja po SHA-256 | [03-pii-vault-audyt-i-prawo-do-usuniecia.md — sekcja 3](03-pii-vault-audyt-i-prawo-do-usuniecia.md#3-prawo-do-usunięcia-i-idempotentna-reindeksacja-przyrostowa) |
| Ćwiczenie praktyczne: ≥ 20 testów bezpieczeństwa w Go (23 testy) + testy mutacyjne | [01](01-acl-rbac-prefiltering-i-middleware.md#4-implementacja-w-go-i-weryfikacja-na-żywo), [02](02-weryfikacja-cytowan-sedzia-i-wersje.md#4-kompletny-kod-w-go-i-weryfikacja), [03](03-pii-vault-audyt-i-prawo-do-usuniecia.md#4-kompletny-kod-w-go-23-testy-bezpieczeństwa-i-testy-mutacyjne) |
| Multi-Level Security (Bell-LaPadula), *high-watermark*, AES-256-GCM + AAD i *crypto-shredding* | [04-mls-klauzule-tajnosci-szyfrowanie-i-crypto-shredding.md](04-mls-klauzule-tajnosci-szyfrowanie-i-crypto-shredding.md) |
