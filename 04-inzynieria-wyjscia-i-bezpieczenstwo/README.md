# Moduł 4: Inżynieria wyjścia, Tool Use i Bezpieczeństwo

Celem tego modułu jest przekształcenie lokalnego SLM z „rozmownego czatu” w przewidywalny, deterministyczny i bezpieczny komponent oprogramowania: odporny na błędy składni JSON, połączony z lokalnymi narzędziami przez **MCP** oraz chroniony przed **Prompt Injection** i wyciekiem danych osobowych (**PII**).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 3: Ekosystem modeli, silniki inferencji i optymalizacja](../03-ekosystem-i-optymalizacja/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `python3`, `uv`, `jq`, `curl`).

Wejście do środowiska modułu (z katalogu `04-inzynieria-wyjscia-i-bezpieczenstwo/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Prompt engineering dla SLM i kontrola budżetu myślenia (*Thinking Budget*)](01-prompting-i-thinking-budget.md) | `code/01-prompting-i-thinking/` | [weryfikacja/01-prompting-i-thinking-budget.md](weryfikacja/01-prompting-i-thinking-budget.md) |
| 2 | [2. Structured Outputs: JSON Schema, gramatyki GBNF i walidacja biznesowa](02-structured-outputs-gbnf.md) | `code/02-structured-outputs/` | [weryfikacja/02-structured-outputs-gbnf.md](weryfikacja/02-structured-outputs-gbnf.md) |
| 3 | [3. Function Calling / Tool Use i lokalny serwer MCP w Go](03-tool-use-i-lokalny-mcp.md) | `code/03-tool-use-i-mcp/` | [weryfikacja/03-tool-use-i-lokalny-mcp.md](weryfikacja/03-tool-use-i-lokalny-mcp.md) |
| 4 | [4. Bezpieczeństwo SLM: Prompt Injection, Guardrails i lokalny Privacy Proxy (PII)](04-bezpieczenstwo-guardrails-pii.md) | `code/04-bezpieczenstwo-i-pii/` | [weryfikacja/04-bezpieczenstwo-guardrails-pii.md](weryfikacja/04-bezpieczenstwo-guardrails-pii.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Prompt engineering specyficzny dla SLM (dlaczego prompty pod wielkie modele zawodzą, dekompozycja, *few-shot*) | [01-prompting-i-thinking-budget.md — sekcje 1 i 3](01-prompting-i-thinking-budget.md#1-dlaczego-prompty-pisane-pod-wielkie-modele-zawodzą-na-slm) |
| Kontrola trybu myślenia (*Thinking Budget*: wyłączanie `<think>` vs limitowanie budżetu) | [01-prompting-i-thinking-budget.md — sekcje 2 i 4](01-prompting-i-thinking-budget.md#2-kontrola-trybu-myślenia-thinking-budget) |
| Structured Outputs (Grammar / GBNF / JSON Schema) + ekstrakcja z faktur/maili i przypadek brzegowy ucięcia `max_tokens` | [02-structured-outputs-gbnf.md — sekcje 1–4](02-structured-outputs-gbnf.md#1-jak-działa-wymuszanie-struktury-na-poziomie-samplera) |
| Function Calling / Tool Use + lokalny MCP (Model Context Protocol) w Go | [03-tool-use-i-lokalny-mcp.md — sekcje 1–4](03-tool-use-i-lokalny-mcp.md#1-jak-działa-tool-use-i-czym-jest-lokalny-mcp) |
| Prompt Injection przy Tool Use (izolacja danych i walidacja po stronie kodu aplikacji) | [04-bezpieczenstwo-guardrails-pii.md — sekcja 1](04-bezpieczenstwo-guardrails-pii.md#1-prompt-injection-przy-tool-use-i-obrona-warstwowa) |
| Guardrails i mikro-klasyfikatory (`Bielik Guard 0.1B / 0.5B`, Apache 2.0) | [04-bezpieczenstwo-guardrails-pii.md — sekcja 2](04-bezpieczenstwo-guardrails-pii.md#2-guardrails-i-polski-bielik-guard-01b--05b) |
| Lokalny „Privacy Proxy” / PII Redaction (anonimizacja + de-anonimizacja odpowiedzi) | [04-bezpieczenstwo-guardrails-pii.md — sekcje 3 i 4](04-bezpieczenstwo-guardrails-pii.md#3-lokalny-privacy-proxy--pii-redaction-wzorzec-b2b) |
