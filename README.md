# Małe Lokalne Modele Językowe (SLM) & Sovereign Air-Gapped AI — od teorii do produkcji

Kompleksowa, praktyczna seria tutoriali (**Moduły 00–20**) o lokalnych modelach językowych (SLM) oraz systemach **100% offline / on-premise / air-gapped** — od tokenizacji, KV Cache, kwantyzacji, lokalnego RAG, multimodalności i fine-tuningu, przez aplikacje w **Go** i **Dart / Flutter**, aż po wymagania sektorów regulowanych, niejawnych i obronnych (**MLS Bell-LaPadula**, **Push-Based Air-Gap**, **Dioda Danych**, **SIEM CEF**, **Linux + NVIDIA GPU / K3s** oraz taktyczny edge **SWaP-C / DIL**).

> **Informacja o sposobie powstania materiału:** Ten tutorial został przygotowany z asystą AI pod nadzorem merytorycznym autora. Wszystkie przykłady kodu, testy oraz pomiary zostały uruchomione i zweryfikowane w praktyce.

## Dwa profile sprzętowe i zasada Commercial-Safe

- **Profil `neo` (domyślny, 8 GB RAM):** budżet na model ok. 3–4,5 GiB — modele 0,5B–4B (kwantyzacja 4-bit), poligon dla aplikacji offline-first i taktycznego edge.
- **Profil `pro` (48 GB RAM):** budżet na model ok. 32–36 GiB — modele 7B–32B, lokalny fine-tuning w MLX, destylacja i automatyczna ocena jakości (*LLM-as-a-Judge*).
- **100% Commercial-Safe:** wszystkie przykłady, wagi modeli, głosy TTS i silniki korzystają wyłącznie z licencji permisywnych (**Apache 2.0 / MIT / BSD / CC0**).

## Słownik pojęć

Wszystkie kluczowe skróty i terminy używane w kursie (m.in. BPE, GQA, KV Cache, TTFT, GGUF, LoRA, RRF, MLS, SWaP-C) są zebrane w [Słowniku terminów SLM](SLOWNIK_SLM.md).

## Spis modułów

### Część I — Fundamenty, lokalny stack i inżynieria aplikacji (00–12)

| Nr | Moduł | Zakres |
|---:|---|---|
| 0 | [Przygotowanie środowiska](00-przygotowanie-srodowiska.md) | `shell.nix`, Metal w `llama.cpp`, `uv` + MLX, Dual-Tier (`SLM_PROFILE`), cache wag, zasady Commercial-Safe. |
| 1 | [Fundamenty teoretyczne SLM](01-fundamenty-teoretyczne/README.md) | SLM vs frontier, Transformer, tokenizacja BPE (język polski), GQA, KV Cache, sampling. |
| 2 | [Sprzęt, formaty modeli i kwantyzacja](02-sprzet-i-kwantyzacja/README.md) | Matematyka pamięci, przepustowość pamięci, TTFT i tok/s, GGUF/MLX/ONNX, Q8/Q4/IQ. |
| 3 | [Ekosystem modeli, silniki i optymalizacja](03-ekosystem-i-optymalizacja/README.md) | Rodziny Commercial-Safe, `llama.cpp`, Ollama, MLX, vLLM, Prefix Caching, Speculative Decoding. |
| 4 | [Inżynieria wyjścia, Tool Use i bezpieczeństwo](04-inzynieria-wyjscia-i-bezpieczenstwo/README.md) | Prompting dla SLM, Thinking Budget, JSON Schema/GBNF, MCP, Prompt Injection, Guardrails, PII. |
| 5 | [Wzorce Workflow i Context Engineering](05-workflow-i-context-engineering/README.md) | Maszyny stanów zamiast wolnych agentów, pętle samonaprawcze, budżet okna 4k–8k. |
| 6 | [Lokalny RAG (Wiedza własna)](06-lokalny-rag/README.md) | Polskie embeddingi, chunking, BM25 + wektory, rerankery, `sqlite-vec`, cytowanie źródeł. |
| 7 | [Multimodalność lokalna — Vision i Audio](07-multimodalnosc-vision-audio/README.md) | Lokalne VLM/OCR do JSON, STT offline (`whisper.cpp`), pipeline Voice-to-Action, przegląd TTS. |
| 8 | [Fine-tuning i destylacja (PRO → NEO)](08-finetuning-i-destylacja/README.md) | Drzewo decyzyjne, LoRA/QLoRA w MLX, destylacja 14B → 4B, GGUF, Multi-LoRA, DPO/GRPO. |
| 9 | [Praktyka w Go (Backend / On-Premise)](09-praktyka-go/README.md) | SSE, `context.Context`, in-process vs sidecar `llama-server`, multi-user, worker pools, projekt on-premise. |
| 10 | [Praktyka w Dart i Flutter (Offline-first)](10-praktyka-dart-flutter/README.md) | Serwer LAN/localhost, on-device FFI, `Isolate`, auto-detekcja RAM, pobieranie GGUF z SHA-256, projekt Notatnika AI. |
| 11 | [Jakość, Evals i Routing (Lokalny i Hybrydowy)](11-ewaluacja-i-architektura-hybrydowa/README.md) | Golden dataset (50 testów), LLM-as-a-Judge (`32B → 4B`), **routing 100% lokalny bez chmury (Air-Gap)** i hybryda, obserwowalność. |
| 12 | [Komercjalizacja, Licencje, TCO i Moat](12-komercjalizacja-tco-licencje/README.md) | Licencje, RODO/AI Act, kalkulator TCO/ROI w Go, dystrybucja offline i ochrona przewagi produktowej. |

### Część II — Produkcja On-Premise, Sovereign & Defense Air-Gap (13–17)

| Nr | Moduł | Zakres |
|---:|---|---|
| 13 | [Bezpieczeństwo wiedzy (ACL, MLS i Szyfrowanie)](13-bezpieczenstwo-wiedzy-firmowej/README.md) | ACL/RBAC pre-filtering, cytowania + lokalny sędzia, PII Vault, log audytowy SHA-256, **Multi-Level Security (Bell-LaPadula + *high-watermark*), AES-256-GCM + AAD i *crypto-shredding***. |
| 14 | [Supply-chain, Audyt Wag i Air-Gap](14-supply-chain-i-governance-modeli/README.md) | SHA-256, Ed25519, SBOM + `govulncheck`, promocja i rollback (`modelctl`), **zakaz `pickle` vs `safetensors`/GGUF + skan Jinja `chat_template`, Offline Red-Teaming, Push-Based Air-Gap (OCI/vendor/mTLS) i Dioda Danych**. |
| 15 | [Day-2 Operations, SIEM/SOC i SLA](15-day2-operations-on-premise/README.md) | Load test p50/p95/p99 (`1/10/25/50` użytkowników), kolejki i `HTTP 429`, Prometheus, backup SHA-256, SLO, **eksport incydentów AI do SOC/SIEM (CEF bez surowych promptów)**. |
| 16 | [Infrastruktura Air-Gapped: Linux + NVIDIA GPU, K3s i Taktyczny Edge](16-infrastruktura-linux-gpu-k3s-edge/README.md) | **`vLLM` / TensorRT-LLM / CUDA**, sizing VRAM/FP8/AWQ z HA `N+1`, utwardzone manifesty **Podman/K3s Air-Gapped (`egress: []`, zero-telemetry)**, budżet **SWaP-C** (waty/bateria/Jetson) i routing **DIL** bez chmury. |
| 17 | [Integracje ERP, Edge i 6 Playbooków Sektorowych](17-integracje-i-playbooki-sektorowe/README.md) | *3-way match* w groszach `int64`, kolejka ERP z idempotencją i HITL, synchronizacja *edge*, Voice B2B oraz **6 playbooków (w tym Playbook 6: Obronność, służby i infrastruktura krytyczna NATO/NIS2)**. |

### Część III — Finał: Projekt Flagowy On-Premise / Sovereign AI (18)

| Nr | Moduł | Zakres |
|---:|---|---|
| 18 | [Projekt flagowy: Procesor Dokumentów On-Premise / Sovereign AI](18-projekt-b2b-procesor-dokumentow/README.md) | Kompletny serwis on-premise w Go (sidecar `llama-server`, HMAC-SHA256, Dual-Tier, ACL/PII/audyt/HITL, **rozszerzenie Sovereign MLS + SIEM CEF + `TransportAirGapped`**) + panel HITL we Flutterze, ADR-y, **54 testy akceptacyjne** i 6 mutacji. |

### Część IV — Ścieżka Kreatywna / Projekty Dodatkowe (19–20)

| Nr | Moduł | Zakres |
|---:|---|---|
| 19 | [Projekt dodatkowy: Lokalny TTS (SLM) + Aplikacja Flutter](19-projekt-lokalny-tts-slm/README.md) | LLM-TTS, Qwen3-TTS (MLX), serwer streamingowy w Go, aplikacja Flutter, klonowanie i LoRA PL. |
| 20 | [Projekt dodatkowy: Lokalna Fabryka Wideo YouTube](20-projekt-fabryka-wideo-youtube/README.md) | Scenopis JSON, TTS `-14 LUFS`, Whisper `.srt`, Manim/SVG/FLUX, montaż 16:9 + Shorts 9:16 w `ffmpeg`, cache scen. |

---

## Utrzymanie repozytorium (dla kontrybutorów)

Automatyczny walidator spójności kodu w lekcjach z katalogami `code/` oraz poprawności linków lokalnych:

```console
nix-shell --run "python3 narzedzia/sprawdz_lekcje.py"
```

Surowe dzienniki benchmarków, testów i weryfikacji licencji modeli użytych w kursie znajdują się w podkatalogach `weryfikacja/` poszczególnych modułów.
