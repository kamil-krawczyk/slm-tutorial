# Moduł 5: Wzorce Workflow i Context Engineering dla SLM

Celem tego modułu jest zastąpienie zawodnych, otwartych „wolnych agentów” niezawodnymi, deterministycznymi **maszynami stanów (Workflows)** (implementowanymi w przykładach w Go) z pętlą samonaprawczą (*retry with error feedback*) oraz nauczenie się **Context Engineeringu** dla ciasnych okien kontekstowych `4k–8k` (kluczowych na Profilu NEO 8 GB).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 4: Inżynieria wyjścia, Tool Use i Bezpieczeństwo](../04-inzynieria-wyjscia-i-bezpieczenstwo/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `sqlite 3.54.0`, `jq`, `curl`).

Wejście do środowiska modułu (z katalogu `05-workflow-i-context-engineering/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Maszyny stanów (Workflows) zamiast wolnych agentów i pętle samonaprawcze](01-maszyny-stanow-workflows.md) | `code/01-workflow-maszyna-stanow/` | [weryfikacja/01-maszyny-stanow-workflows.md](weryfikacja/01-maszyny-stanow-workflows.md) |
| 2 | [2. Context Engineering w ciasnym oknie `4k–8k`: budżet tokenów, streszczanie i pamięć SQLite](02-context-engineering.md) | `code/02-context-engineering/` | [weryfikacja/02-context-engineering.md](weryfikacja/02-context-engineering.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Dlaczego otwarta autonomia słabo działa na modelach `1B–8B` (pętle, gubienie celu) | [01-maszyny-stanow-workflows.md — sekcja 1](01-maszyny-stanow-workflows.md#1-dlaczego-wolne-agenty-zawodzą-na-modelach-1b8b) |
| Wzorce produkcyjne: **Router → Ekstraktor → Walidator → Generator** sterowane kodem aplikacji | [01-maszyny-stanow-workflows.md — sekcje 2 i 3](01-maszyny-stanow-workflows.md#2-wzorzec-produkcyjny-router--ekstraktor--walidator--generator) |
| Pętle samonaprawcze (*retry with error feedback*) — przekazywanie błędów walidacji do modelu | [01-maszyny-stanow-workflows.md — sekcje 2, 3 i 4](01-maszyny-stanow-workflows.md#4-uruchomienie-na-żywym-qwen3-4b-i-obserwacja-samonaprawy) |
| Zarządzanie budżetem tokenów w ciasnym oknie `4k–8k` (Profil NEO 8 GB) | [02-context-engineering.md — sekcja 1](02-context-engineering.md#1-dlaczego-okno-4k8k-to-twardy-budżet-a-nie-ograniczenie-do-obejścia) |
| Strategie pamięci długoterminowej: okna przesuwne, okresowe streszczanie historii, baza lokalna SQLite | [02-context-engineering.md — sekcje 2, 3 i 4](02-context-engineering.md#2-trzy-warstwy-pamięci-w-ciasnym-oknie-kontekstowym) |
