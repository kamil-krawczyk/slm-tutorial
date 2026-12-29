# Moduł 11: Jakość, Ewaluacja (Evals) i Architektura Hybrydowa

Celem tego modułu jest odejście od oceniania modeli „na oko” na rzecz zautomatyzowanego pomiaru jakości: **50-przypadkowego *Golden Dataset***, lokalnego sędziego **LLM-as-a-Judge (`Qwen3-32B` na PRO oceniającego `Qwen3-4B` klasy NEO)**, **routera hybrydowego** opartego o pewność `logprobs` oraz lokalnej obserwowalności ***Privacy-first Observability***.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 8 (Fine-tuning)](../08-finetuning-i-destylacja/README.md) oraz [Modułu 9 (Praktyka w Go)](../09-praktyka-go/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `jq`, `curl`).
- Modele w cache (oba **Apache 2.0**): `Qwen/Qwen3-4B-GGUF:Q4_K_M` (`2,32 GiB`, NEO) oraz `Qwen/Qwen3-32B-GGUF:Q4_K_M` (`18,40 GiB`, PRO).

Wejście do środowiska modułu (z katalogu `11-ewaluacja-i-architektura-hybrydowa/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Ewaluacja (50 testów + LLM-as-a-Judge 32B), Routing Hybrydowy i Privacy-first Observability](01-evals-sedzia-i-routing.md) | `code/01-evals-i-routing/` | [weryfikacja/01-evals-sedzia-i-routing.md](weryfikacja/01-evals-sedzia-i-routing.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Budowa zestawu testów regresyjnych (*Golden Dataset* — 50 przypadków biznesowych) | [01-evals-sedzia-i-routing.md — Golden Dataset i Go](01-evals-sedzia-i-routing.md#dlaczego-ocena-na-oko-niszczy-produkcyjne-systemy-slm) |
| **LLM-as-a-Judge lokalnie:** `Qwen3-32B` (PRO) oceniający `Qwen3-4B` (NEO) | [01-evals-sedzia-i-routing.md — LLM-as-a-Judge i wyniki](01-evals-sedzia-i-routing.md#kiedy-warto-uruchomić-lokalnego-llm-as-a-judge) |
| **Architektura hybrydowa (Model Routing):** NEO obsługuje większość prostych zapytań, trudne/niepewne trafiają do PRO/chmury | [01-evals-sedzia-i-routing.md — Router pewności `logprobs`](01-evals-sedzia-i-routing.md#jak-działa-pewność-z-logprobs-i-gdzie-kryje-się-pułapka-nadmiernej-pewności) |
| **Lokalna obserwowalność (*Privacy-first Observability*):** metryki bez wycieku danych użytkownika | [01-evals-sedzia-i-routing.md — Privacy-first Observability](01-evals-sedzia-i-routing.md#privacy-first-observability-metryki-bez-wycieku-danych) |
