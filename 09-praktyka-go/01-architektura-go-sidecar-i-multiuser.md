---
id: "01"
title: "Architektura Go dla lokalnych SLM: SSE, biblioteki, in-process vs sidecar i Multi-user"
difficulty: "intermediate"
section: "09-praktyka-go"
prerequisites:
  - "08-finetuning-i-destylacja/02-lora-mlx-multi-lora-i-dpo.md"
---

# 1. Architektura Go dla lokalnych SLM: SSE, biblioteki, *in-process* vs *sidecar* i Multi-user

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [Moduł 8: Fine-tuning i destylacja](../08-finetuning-i-destylacja/README.md), podstawy współbieżności w Go (`goroutines`, `chan`, `context.Context`).
- **Profile sprzętowe:** oba (NEO 8 GB dla CLI / desktopu, PRO 48 GB dla serwerów biurowych B2B).
- **Cele nauki:**
  1. Dobrać właściwą warstwę komunikacji w Go (`net/http` + SSE vs oficjalne biblioteki `ollama/api`, `openai-go`, `langchaingo`, **Firebase Genkit for Go**) i poprawnie propagować anulowanie przez `context.Context`.
  2. Świadomie zdecydować między modelem osadzonym w procesie (**in-process**: CGo/`purego` + `onnxruntime_go`) a wzorcem **sidecar** (`llama-server` jako nadzorowany proces potomny).
  3. Zaprojektować bezpieczną architekturę **Multi-user (10–50 pracowników)** na jednym lokalnym serwerze: dopasowanie liczby workerów Go do slotów KV (`-np`), kolejkowanie z *backpressure* (`HTTP 429`) i moment przejścia na `vLLM`.

---

## Problem: prototyp w Pythonie działał dla jednej osoby, a w biurze u klienta wybuchła pamięć i kolejki

Większość demonstracji lokalnego AI powstaje w Pythonie jako skrypt dla jednego użytkownika. Kiedy jednak dostajesz zlecenie komercyjne od firmy B2B (np. 30-osobowej kancelarii, biura księgowego albo fabryki działającej bez dostępu do internetu), wymagania zmieniają się dramatycznie:
- Administrator klienta nie chce instalować Condy, `pip` ani 300 paczek Pythona na serwerze bez dostępu do sieci — oczekuje **jednego pliku binarnego** (albo czystego serwisu `systemd` / kontenera).
- Narzut samego backendu powinien wynosić kilkanaście megabajtów RAM (nie gigabajt!), żeby maksymalnie dużo pamięci zostało na wagi modelu i KV Cache.
- Gdy dziesięciu pracowników kliknie „Zapytaj bazę wiedzy” w tej samej sekundzie, serwer **nie może się zawiesić, wywalić OOM ani pozwolić, żeby odwołane zapytanie z przeglądarki dalej blokowało GPU przez 30 sekund**.

Właśnie dlatego **Go** jest dziś jednym z najlepszych języków do produkcyjnych backendów i narzędzi CLI wokół lokalnych SLM. Rozbierzmy trzy kluczowe decyzje architektoniczne, zanim w Lekcji 2 zbudujemy działającego asystenta on-premise.

## 1. Komunikacja z serwerem inferencji i ekosystem bibliotek Go

We wszystkich wcześniejszych modułach używaliśmy wyłącznie biblioteki standardowej Go (`net/http` + `encoding/json` + `bufio.Scanner`). W większym projekcie warto znać zarówno fundamenty tej komunikacji, jak i gotowe biblioteki ekosystemu Go — wraz z ich realnymi plusami i minusami:

### Trzy żelazne zasady klienta HTTP w Go dla SLM

1. **Zawsze propaguj `context.Context` ze strumieniowaniem SSE.** Gdy użytkownik zamknie kartę w przeglądarce albo kliknie *Stop*, `r.Context()` w handlerze HTTP Go zostaje anulowany. Jeśli przekazałeś ten kontekst do `http.NewRequestWithContext`, Go natychmiast zamknie gniazdo TCP do `llama-server`, a serwer **przerwie generowanie tokenów i w ułamku milisekundy zwolni cenny slot KV dla kolejnego pracownika**! Bez `stream: true` i bez propagacji kontekstu GPU będzie bezsensownie liczyło kolejne 500 tokenów do kosza.
2. **Dwa osobne timeouty zamiast jednego `http.Client.Timeout`.** Dla zapytań strumieniowych SSE ogólny `http.Client.Timeout` zabije długą, zdrową odpowiedź po np. 30 sekundach nawet wtedy, gdy tokeny płyną płynnie! W produkcji lepiej ustawiać `ResponseHeaderTimeout` (limit na **TTFT** — np. 15 s) w `http.Transport` oraz zewnętrzny deadline w `context.WithTimeout` dla całego żądania.
3. **Structured Outputs wprost na `struct`.** Zamiast operować na `map[string]any`, każda umowa między SLM a logiką biznesową Go powinna kończyć się silnie typowaną strukturą z tagami `json:"..."` i deterministyczną metodą `Waliduj()` (dokładnie tak jak w Modułach 4 i 5).

### Przegląd bibliotek Go dla lokalnego AI

| Biblioteka / podejście | Licencja | Z czym współpracuje? | Kiedy warto wybrać? |
|---|---|---|---|
| **Czyste `net/http` (stdlib)** | BSD-3 | `llama-server`, Ollama `/v1`, `mlx_lm.server`, `vLLM` | **Zero zależności zewnętrznych**, pełna kontrola nad specyficznymi polami (`cache_prompt`, `chat_template_kwargs`, `grammar`, `timings`), minimalny rozmiar binarki. |
| **Oficjalny klient `github.com/ollama/ollama/api`** | MIT | Wyłącznie Ollama (`:11434`) | Gdy standaryzujesz wdrożenie na Ollamie i chcesz wygodnie zarządzać pobieraniem modeli (`Pull`), `keep_alive` i natywnym `/api/chat`. |
| **Oficjalny `github.com/openai/openai-go`** | Apache 2.0 | Wszystko zgodne z OpenAI API (`llama-server`, Ollama `/v1`, `vLLM`, chmura) | Bardzo dobry wybór do architektur hybrydowych (Moduł 11), gdzie ten sam kod przełącza `BaseURL` między lokalnym serwerem a API chmurowym. |
| **`langchaingo`** (`tmc/langchaingo`) | MIT | Wiele backendów i baz wektorowych | Szybkie prototypowanie, gdy potrzebujesz gotowych loaderów PDF/HTML; w produkcji na SLM często wprowadza zbyt ciężkie abstrakcje utrudniające precyzyjną kontrolę promptów i błędów. |
| **Firebase Genkit for Go** (`firebase/genkit/go`) | Apache 2.0 | Pluginy dla modeli lokalnych (Ollama / OpenAI-compatible) i chmurowych | Świetny wybór, gdy chcesz mieć w Go ujednolicone **Flows** (typowane przepływy z walidacją JSON Schema), definicje narzędzi oraz wbudowane lokalne narzędzia deweloperskie i ślady wykonania (*tracing*). |

## 2. Architektura *In-Process* (CGo / `purego` / ONNX) kontra *Sidecar*

Drugą fundamentalną decyzją architektoniczną jest pytanie: **czy biblioteka inferencji (`llama.cpp` / ONNX Runtime) ma żyć wewnątrz procesu Go, czy jako osobny proces potomny (*sidecar*)?**

### Podejście A: Model wbudowany (*in-process*)
Ładujesz bibliotekę współdzieloną (`libllama.dylib` / `.so` / `.dll` albo `libonnxruntime`) prosto do przestrzeni adresowej programu Go za pomocą:
- **CGo** (klasyczne wiązania C, wymagające kompilatora C/C++ i cross-kompilacji na każdą platformę docelową),
- **`purego`** (np. `yzma` lub własne wywołania `dlopen`/`dlsym` bez włączania CGo — zachowujesz szybki `CGO_ENABLED=0` build w Go!),
- **`onnxruntime_go`** (świetny wybór dla małych modeli wyspecjalizowanych: klasyfikatory `Bielik-Guard`, modele embeddingowe ONNX, VAD wykrywające mowę czy syntezator `Piper`!).

**Zalety *in-process*:** brak narzutu serializacji HTTP/JSON, pełna kontrola pamięci z jednego procesu, łatwe pakowanie modeli stałowymiarowych (embeddingi, klasyfikatory).
**Wady *in-process*:** jeśli sterownik GPU (Metal/CUDA/Vulkan) lub uszkodzony plik GGUF wywoła błąd pamięci (`SIGSEGV` w C++), **zabija cały twój serwer backendowy Go naraz!** Dodatkowo trudniejsze aktualizacje `llama.cpp` (musisz przebudować binarkę Go) i brak natywnego wsparcia wieloslotowego kolejkowania z pudełka.

### Podejście B: Proces potomny ***sidecar*** (`llama-server`)
Twoja aplikacja w Go uruchamia binarkę `llama-server` (spakowaną obok w instalatorze lub kontenerze) na lokalnym adresie pętli zwrotnej `127.0.0.1:<port>`, monitoruje jej stan przez `GET /health`, rozmawia po lokalnym HTTP/SSE (narzut `< 0,5 ms`!), a przy wyjściu zamyka proces sygnałem `SIGINT` (*graceful shutdown*).

**Dlaczego *sidecar* jest domyślnym wyborem produkcyjnym dla 90% backendów Go?**
1. **Izolacja awarii (*fault isolation*):** jeśli `llama-server` się wyłoży (np. OOM przy zbyt długim kontekście), twój proces Go żyje dalej, loguje błąd, zwraca czysty kod HTTP `503` i automatycznie restartuje *sidecara* w 2 sekundy.
2. **Błyskawiczne aktualizacje silnika:** wyszła nowa wersja `llama.cpp` przyspieszająca Qwen3 o 20%? Podmieniasz pojedynczy plik `llama-server` bez rekompilacji aplikacji Go!
3. **Gotowe funkcje produkcyjne gratis:** wieloslotowy KV Cache (`-np`), Prefix Caching, JSON Schema / GBNF, Speculative Decoding, Multi-LoRA (`POST /lora-adapters`) i `/metrics` dla Prometheusa.

## 3. Współbieżność i skalowanie B2B (10–50 pracowników na jednym serwerze)

Jak policzyć, ilu pracowników w biurze obsłuży jeden lokalny komputer (np. Mac Studio / MacBook Pro 48 GB z `Qwen3-14B-Q4_K_M` albo serwer GPU)?

Kluczowym błędem jest mylenie **liczby wszystkich pracowników w firmie** z **liczbą równoczesnych generowań w tej samej sekundzie** (*concurrency*). W 30-osobowym biurze pracownik wysyła średnio 1 zapytanie co 2–3 minuty, a pojedyncza odpowiedź trwa ok. `2–4 s`. Rzeczywiste obciążenie w szczycie to zwykle **`2` do `6` równoległych zapytań**!

### Jak dobierać sloty KV (`-np`) i pulę workerów w Go?

1. **Liczba workerów w Go == liczba slotów `-np` w `llama-server`.** Jeśli uruchomisz `llama-server -np 2 -c 4096` (po `2 048` tokenów kontekstu na slot), to serwer może wydajnie przetwarzać `2` zapytania równolegle. Nasza pula workerów w Go (`NowaPulaInferencji`) uruchamia dokładnie `2` goroutines robocze i utrzymuje ograniczoną kolejkę buforową (np. `8–16` oczekujących zadań).
2. **Twardy *backpressure* (`HTTP 429 Too Many Requests`).** Gdy kolejka w Go się zapełni (np. ktoś puścił skrypt wsadowy z 500 zapytaniami naraz), `select { case p.kolejka <- zad: default: return ErrKolejkaPelna }` **natychmiast odrzuca nadmiarowe żądania w 1 mikrosekundę** zamiast zamrażać serwer i zużywać tysiące goroutines!
3. **Pamięć rośnie z `-np`, a przepustowość dzieli się między aktywne sloty:** pamiętaj z Modułu 2, że na Apple Silicon z 2 aktywnymi slotami w `llama-server` oba zapytania dzielą wspólną przepustowość pamięci (choć korzystają ze wspólnego odczytu wag w batchu — w Lekcji 2 zmierzysz dokładnie, ile trwa 6 równoległych zapytań na `-np 2`!).
4. **Kiedy przesiadka z `llama-server` na `vLLM`?** Gdy stała równoczesność przekracza **8–15 jednoczesnych aktywnych strumieni** (np. 100+ pracowników lub publiczne API z ruchem ciągłym) i masz serwer Linux z dyskretnym GPU NVIDIA (L40S / A100 / H100) — tam *PagedAttention* i *Continuous Batching* w `vLLM` bezkonkurencyjnie skalują przepustowość zbiorczą, a twój kod puli i klienta Go pozostaje **identyczny**!

## Ćwiczenia

1. **Kalkulacja slotów KV dla biura 25-osobowego (PRO 48 GB).** Na serwerze Mac Studio / MacBook Pro 48 GB (budżet ~34 GiB) uruchamiasz `Qwen3-14B-Q4_K_M` (`8,38 GiB` wag; `1` token KV w `f16` zajmuje ~`160 KiB`, a w `q8_0` ~`80 KiB`). Policz, ile GiB zajmie KV Cache dla **`-np 4` slotów po `4 096` tokenów każdy** (`-c 16384`) w `f16` kontra `-ctk q8_0 -ctv q8_0`, i czy zmieści się to bezpiecznie w budżecie 34 GiB.
2. **Wybór architektury: *in-process* czy *sidecar* (3 przypadki).** Wybierz właściwe podejście dla: *(a)* mikroserwisu klasyfikującego toksyczność polskim modelem `Bielik-Guard-0.1B` skonwertowanym do ONNX (`onnxruntime_go`), *(b)* wewnętrznego serwera RAG dla 40 pracowników z `Qwen3-14B`, *(c)* prostego narzędzia CLI instalowanego u klienta na macOS i Windows.
3. **Dlaczego `http.Client.Timeout` psuje streaming SSE?** Wyjaśnij, co się stanie, gdy ustawisz `klient := &http.Client{Timeout: 10 * time.Second}` dla strumienia, w którym TTFT trwa `2 s`, a generowanie 400 tokenów `12 s` — oraz jak poprawnie rozdzielić limit czasu na TTFT i całkowity czas odpowiedzi w Go.

<details><summary>Rozwiązania referencyjne</summary>

1. **Kalkulacja KV Cache (`14B`, `-np 4`, `4 096` tok/slot = `16 384` tok łącznie):**
   - W `f16`: $16\thinspace 384 \times 160\text{ KiB} \approx 2\thinspace 560\text{ MiB} = \mathbf{2{,}50\text{ GiB}}$. Łącznie z wagami `8,38 GiB` + narzutem ~`1,2 GiB` to **`~12,1 GiB`** — mieści się w 34 GiB z ogromnym zapasem!
   - W `q8_0` (`-ctk q8_0 -ctv q8_0`): KV Cache spada do **`~1,25 GiB`** (pozwala bez problemu zwiększyć okno do `8 192` tok/slot albo dodać drugi model embeddingowy i reranker!).
2. **Wybór architektury:**
   - *(a)* **In-process (`onnxruntime_go`)** — malutki model klasyfikacji o stałej długości, zerowy narzut HTTP i latencja pojedynczych milisekund.
   - *(b)* **Sidecar (`llama-server`)** — izolacja awarii, sloty KV `-np`, Prefix Caching i prosta aktualizacja silnika bez rekompilacji Go.
   - *(c)* **Sidecar (`llama-server` obok binarki CLI)** — brak problemów z cross-kompilacją CGo/Metal/Vulkan na oba systemy OS.
3. **Timeout dla SSE:** `http.Client.Timeout` liczy czas od wysłania żądania aż do **całkowitego przeczytania `resp.Body`**, więc zabije zdrową, płynnie strumieniującą odpowiedź w 10. sekundzie (w połowie zdania!). Poprawnie ustawiasz `Transport: &http.Transport{ResponseHeaderTimeout: 15 * time.Second}` (pilnuje zawieszonego serwera / TTFT) oraz osobny deadline `context.WithTimeout` dobrany do maksymalnego czasu pełnej odpowiedzi (lub timeout bezczynności między kolejnymi chunkami SSE!).

</details>

## Ściągawka

| Decyzja w Go | Domyślny wybór produkcyjny |
|---|---|
| Klient API | `net/http` (zero zależności) lub `openai-go` / Genkit for Go (hybryda) |
| Anulowanie żądań | Zawsze `http.NewRequestWithContext` + `stream: true` (zwalnia slot KV!) |
| Model LLM w serwerze Go | **Sidecar `llama-server`** (izolacja awarii, szybkie aktualizacje, `-np`) |
| Małe klasyfikatory / VAD | **In-process** (`onnxruntime_go`) |
| Skalowanie 10–50 osób | Worker pool w Go (rozmiar = `-np`) + kolejka z *backpressure* (`429`) |

## Podsumowanie

1. Język Go idealnie nadaje się na warstwę produkcyjną wokół lokalnych SLM dzięki jednobinarkowej dystrybucji, mikroskopijnemu zużyciu RAM i ścisłej kontroli współbieżności przez `context.Context` oraz kanały.
2. Wzorzec **sidecar (`llama-server`)** izoluje awarie C++/GPU od procesu backendowego, a **worker pool** z twardym limitem kolejki chroni serwer przed przeciążeniem przy wielu równoległych użytkownikach.
3. W **Lekcji 2** zamienimy tę architekturę w działający, przetestowany projekt końcowy modułu — jednobinarkowego **asystenta dokumentów on-premise** w Go obsługującego równolegle 6 pracowników!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 8, Lekcja 2: Warsztat LoRA w MLX](../08-finetuning-i-destylacja/02-lora-mlx-multi-lora-i-dpo.md) · **Następna lekcja:** [2. Projekt końcowy (Go): jednobinarkowy asystent dokumentów on-premise](02-projekt-asystent-onpremise-go.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
