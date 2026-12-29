# Moduł 3: Ekosystem modeli, silniki inferencji i optymalizacja szybkości

Celem tego modułu jest sprawne poruszanie się po ekosystemie modeli open-weight na licencjach Commercial-Safe, świadomy wybór silnika inferencji (`llama.cpp`, Ollama, MLX, vLLM) oraz praktyczne wyciskanie maksymalnej responsywności z lokalnego sprzętu dzięki **Prefix Caching** i **Speculative Decoding**.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 2: Sprzęt, formaty modeli i kwantyzacja](../02-sprzet-i-kwantyzacja/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (zweryfikowane na `nixpkgs 27.05pre-git`: `go 1.27.4`, `llama-cpp 1.1.1`, `ollama 0.40.21`, `uv 0.13.10`, `python3 3.14.10`, `jq 1.8.2`, `curl 8.23.0`).

Wejście do środowiska modułu (z katalogu `03-ekosystem-i-optymalizacja/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Rodziny modeli open-weight, licencje Commercial-Safe i karty Hugging Face](01-rodziny-modeli-i-karty-hf.md) | `code/01-audyt-hf/` | [weryfikacja/01-rodziny-modeli-i-karty-hf.md](weryfikacja/01-rodziny-modeli-i-karty-hf.md) |
| 2 | [2. Silniki inferencji: `llama.cpp`, Ollama, MLX i vLLM](02-silniki-inferencji.md) | `code/02-porownanie-silnikow/` | [weryfikacja/02-silniki-inferencji.md](weryfikacja/02-silniki-inferencji.md) |
| 3 | [3. Optymalizacja latencji: Prefix Caching i Speculative Decoding](03-prefix-caching-i-speculative-decoding.md) | `code/03-optymalizacja-latencji/` | [weryfikacja/03-prefix-caching-i-speculative-decoding.md](weryfikacja/03-prefix-caching-i-speculative-decoding.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Rodziny modeli Commercial-Safe (Qwen3/3.5, Phi-4, SmolLM3, Ministral 3, IBM Granite 4, OLMo 2, Bielik v3) + powody pomijania Llama/Gemma | [01-rodziny-modeli-i-karty-hf.md — sekcja 1](01-rodziny-modeli-i-karty-hf.md#1-przegląd-rodzin-modeli-commercial-safe-apache-20--mit) |
| Modele bazowe (*base*) vs instrukcyjne (*instruct*) vs rozumujące (*reasoning/thinking*) | [01-rodziny-modeli-i-karty-hf.md — sekcja 2](01-rodziny-modeli-i-karty-hf.md#2-modele-bazowe-base-instrukcyjne-instruct-i-rozumujące-thinking) |
| Czytanie kart modeli na Hugging Face i pułapki benchmarków + audytor licencji w Go | [01-rodziny-modeli-i-karty-hf.md — sekcje 3 i 4](01-rodziny-modeli-i-karty-hf.md#3-jak-czytać-kartę-modelu-na-hugging-face-i-nie-dać-się-nabrać-na-benchmarki) |
| Silniki inferencji: `llama.cpp` (`llama-cli`, `llama-server`, `llama-bench`), Ollama, MLX (`mlx_lm.server`), vLLM (*continuous batching*, *PagedAttention*) | [02-silniki-inferencji.md — sekcje 1–5](02-silniki-inferencji.md#1-llamacpp--fundament-lokalnego-ekosystemu) |
| Prompt / Prefix Caching (KV Cache reuse) — pomiary NEO i PRO | [03-prefix-caching-i-speculative-decoding.md — sekcje 1, 3 i 4](03-prefix-caching-i-speculative-decoding.md#1-prefix-caching-kv-cache-reuse-jak-zejść-z-137-s-do-03-s) |
| Speculative Decoding (draft `0.6B` na `14B`/`32B`, analiza zysku i regresji) | [03-prefix-caching-i-speculative-decoding.md — sekcje 2, 3 i 5](03-prefix-caching-i-speculative-decoding.md#2-speculative-decoding-mikro-model-zgaduje-duży-model-weryfikuje-naraz) |
