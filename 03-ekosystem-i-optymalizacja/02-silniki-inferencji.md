---
id: "02"
title: "Silniki inferencji: llama.cpp, Ollama, MLX i vLLM"
difficulty: "intermediate"
section: "03-ekosystem-i-optymalizacja"
prerequisites:
  - "03-ekosystem-i-optymalizacja/01-rodziny-modeli-i-karty-hf.md"
---

# 2. Silniki inferencji: `llama.cpp`, Ollama, MLX i vLLM

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Rodziny modeli open-weight i karty Hugging Face](01-rodziny-modeli-i-karty-hf.md), środowisko MLX z Modułu 2 oraz pobrane w cache `Qwen/Qwen3-4B-GGUF` (2,32 GiB) i `mlx-community/Qwen3-4B-4bit` (2,11 GiB).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Rozróżniać architekturę i zastosowania czterech kluczowych silników: **`llama.cpp`**, **Ollama**, **MLX** oraz **vLLM**.
  2. Zmierzyć czystą wydajność *prefill* i *decode* przez `llama-bench` oraz uruchomić lokalne serwery `llama-server` i `mlx_lm.server`.
  3. Zbudować w Go wspólnego klienta SSE (`/v1/chat/completions`), który bez zmian w kodzie mierzy TTFT i szybkość strumieniowania na różnych silnikach.
  4. Zrozumieć, jak **Continuous Batching** i **PagedAttention** w vLLM rozwiązują problem wielu równoległych użytkowników na serwerach GPU.

---

## Problem: ten sam model, cztery różne narzędzia — które wybrać do produkcji?

Plik wag modelu (`.gguf` albo `safetensors`) sam w sobie jest martwym zbiorem macierzy liczb. Dopiero **silnik inferencji** (*inference engine*) ładuje te wagi do pamięci RAM lub VRAM, zarządza buforem KV Cache, obsługuje równoległe zapytania, stosuje szablony rozmowy (*chat template*) i wystawia interfejs HTTP lub C API dla twojej aplikacji.

W praktyce wielu programistów zaczyna od narzędzia najwygodniejszego w instalacji (najczęściej Ollama), a po kilku tygodniach odkrywa ograniczenia: trudniej kontrolować flagi kwantyzacji KV Cache, nie da się łatwo spakować silnika jako pojedynczej binarki *sidecar* dla klienta desktopowego, albo przy dziesięciu równoległych użytkownikach w firmie czasy odpowiedzi nagle rosną pięciokrotnie. Z drugiej strony sięgnięcie od razu po wielki serwer GPU typu vLLM na laptopie z macOS nie ma sensu, bo vLLM jest projektowany przede wszystkim pod serwerowe karty NVIDIA/AMD z systemem Linux.

Rozbierzmy więc każdy z czterech silników na czynniki pierwsze — bez marketingu, za to z konkretnymi komendami, mechaniką kolejkowania i realnymi pomiarami na Apple M4 Pro.

## 1. `llama.cpp` — fundament lokalnego ekosystemu

`llama.cpp` (napisany w C/C++ na bazie biblioteki tensorowej `ggml`, licencja **MIT**) jest fundamentem większości dzisiejszych narzędzi lokalnego AI — korzysta z niego pośrednio także Ollama, wiele aplikacji desktopowych oraz wiązania FFI dla Go i Dart/Flutter.

W paczce `llama-cpp` (w naszym `shell.nix` zweryfikowana wersja `1.1.1`, build `12977`, z natywnym backendem Metal) dostajesz cztery podstawowe narzędzia:

- **`llama-cli`** — szybkie uruchamianie promptu z linii poleceń (dobre do jednorazowych skryptów i diagnozy szablonów).
- **`llama-server`** — lekki serwer HTTP w C++ wystawiający API kompatybilne z OpenAI (`/v1/chat/completions`, `/v1/embeddings`), natywne endpointy (`/tokenize`, `/health`, `/slots`, `/props`) oraz wbudowany panel WWW.
- **`llama-bench`** — narzędzie do czystych, powtarzalnych mikrobenchmarków fazy *prefill* (`pp512`) i *decode* (`tg128`) bez narzutu HTTP ani szablonu czatu.
- **`llama-quantize`** i **`llama-perplexity`** — kwantyzacja wag do GGUF oraz pomiar perpleksji (jakości rozkładu prawdopodobieństwa po kompresji).

Zobaczmy najpierw czysty punkt odniesienia z **`llama-bench`** na naszej maszynie Apple M4 Pro (48 GiB, przepustowość 273 GB/s) dla modelu klasy `neo` (`Qwen3-4B-Q4_K_M`, 2,32 GiB) oraz `pro` (`Qwen3-14B-Q4_K_M`, 8,38 GiB). Polecenie (z katalogu `03-ekosystem-i-optymalizacja/` wewnątrz `nix-shell`):

```console
# katalog: 03-ekosystem-i-optymalizacja (wymaga pobranych w cache 4B 2,32 GiB oraz 14B 8,38 GiB)
M4=$(ls ~/.cache/huggingface/hub/models--Qwen--Qwen3-4B-GGUF/snapshots/*/Qwen3-4B-Q4_K_M.gguf)
M14=$(ls ~/.cache/huggingface/hub/models--Qwen--Qwen3-14B-GGUF/snapshots/*/Qwen3-14B-Q4_K_M.gguf)
llama-bench -m "$M4" -m "$M14" -p 512 -n 128 -r 3
```

Rzeczywisty wynik na Apple M4 Pro:

```text
| model                          |       size |     params | backend    | ngl |            test |                  t/s |
| ------------------------------ | ---------: | ---------: | ---------- | --: | --------------: | -------------------: |
| qwen3 4B Q4_K - Medium         |   2.32 GiB |     4.02 B | MTL        |  -1 |           pp512 |        835.54 ± 0.35 |
| qwen3 4B Q4_K - Medium         |   2.32 GiB |     4.02 B | MTL        |  -1 |           tg128 |         75.81 ± 1.60 |
| qwen3 14B Q4_K - Medium        |   8.38 GiB |    14.77 B | MTL        |  -1 |           pp512 |        240.96 ± 0.33 |
| qwen3 14B Q4_K - Medium        |   8.38 GiB |    14.77 B | MTL        |  -1 |           tg128 |         27.05 ± 0.04 |
```

Zwróć uwagę na stabilność odchyleń (`±0.04 tok/s` dla `14B tg128`) oraz relację rozmiarów: `14B` zajmuje **3,61× więcej pamięci** niż `4B` (`8,38` vs `2,32 GiB`), a generuje tokeny **2,80× wolniej** (`27,05` vs `75,81 tok/s`) — bo w przypadku mniejszego modelu stały narzut wywołań kerneli GPU stanowi nieco większy procent czasu kroku.

> **Pułapka w `llama-cpp 1.1.1`:** w nowej wersji domyślny port `llama-server` to **`9931`** (a nie `8080` jak w starszych poradnikach z internetu), a pobrane modele `-hf` trafiają bezpośrednio do `~/.cache/huggingface/hub/`. W skryptach i aplikacjach **zawsze podawaj jawnie** `--host 127.0.0.1 --port 8080` oraz rozmiar kontekstu `-c` i liczbę slotów `-np`.

## 2. Ollama — wygoda deweloperska i szybkie zarządzanie modelami

**Ollama** (licencja **MIT**, napisana w Go jako warstwa orkiestracji nad silnikami inferencji — głównie `llama.cpp` oraz rosnącym wsparciem backendu MLX na macOS; w naszym `shell.nix` dostępna w wersji `0.40.21`) jest dla modeli językowych tym, czym Docker był dla kontenerów: zamienia zarządzanie ścieżkami plików `.gguf`, flagami kontekstu i szablonami czatu w jedno polecenie.

Jak wygląda typowy cykl pracy w Ollamie:
1. Daemon serwera startuje na porcie `11434` poleceniem `ollama serve` (zmienna `OLLAMA_HOST=127.0.0.1:11434`).
2. Pobieranie i uruchomienie modelu z rejestru: `ollama run qwen3:4b` (uwaga: pobiera ok. 2,5 GB do `~/.ollama/models`, nie dzieląc cache z `~/.cache/huggingface/hub`!).
3. Własne profile (prompt systemowy, temperatura, rozmiar okna kontekstowego) zapisujesz w pliku **`Modelfile`** i budujesz poleceniem `ollama create nazwa -f Modelfile`:

```text
FROM qwen3:4b
PARAMETER num_ctx 8192
PARAMETER temperature 0
SYSTEM "Odpowiadaj zwięźle po polsku. Zwracaj wyłącznie fakty z podanego tekstu."
```

4. Ollama wystawia dwa API: własne (`/api/chat`, `/api/generate`, przydatne z oficjalnym klientem Go — wrócimy do niego w Module 9) oraz **API kompatybilne z OpenAI** pod adresem `http://127.0.0.1:11434/v1/chat/completions`.

Kiedy Ollama błyszczy, a kiedy lepiej sięgnąć bezpośrednio po `llama-server`?
- **Siła Ollamy:** błyskawiczny start zespołu deweloperskiego, automatyczne ładowanie i wyładowywanie modeli z pamięci po okresie bezczynności (`OLLAMA_KEEP_ALIVE`, domyślnie 5 minut — bezcenne, gdy na jednym komputerze korzystasz na zmianę z modelu czatowego i modelu embeddingów).
- **Ograniczenia w produkcji:** domyślne okno kontekstowe bywa obcięte (zawsze sprawdzaj i ustawiaj `num_ctx` jawnie!), cache modeli jest zdublowany względem Hugging Face, a przy pakowaniu aplikacji komercyjnej dla użytkownika końcowego (desktop/CLI) często nie chcesz zmuszać klienta do instalacji osobnego daemona Ollamy — prościej dołączyć pojedynczy plik `llama-server` jako proces *sidecar* (Moduł 9).

## 3. MLX (`mlx-lm`) — natywna wydajność na Apple Silicon

**MLX** (licencja **MIT**, rozwijana przez Apple) to framework tablicowy zaprojektowany od zera pod pamięć zunifikowaną Apple Silicon (M1/M2/M3/M4). Zamiast przenosić ogólny kod C++ na wiele platform, `mlx-lm` (w naszym środowisku z Modułu 2: `mlx 0.33.0`, `mlx-lm 0.32.2`) wykorzystuje leniwe obliczanie grafów (*lazy evaluation*) oraz natywne kernele Metal.

Podobnie jak `llama-server`, pakiet `mlx-lm` zawiera gotowy serwer HTTP kompatybilny z OpenAI — **`mlx_lm.server`**:

```console
# katalog: 02-sprzet-i-kwantyzacja/code/03-gguf-vs-mlx/mlx_bench
# wymaga pobranego mlx-community/Qwen3-4B-4bit (~2,11 GiB w cache HF)
.venv/bin/mlx_lm.server --model mlx-community/Qwen3-4B-4bit --host 127.0.0.1 --port 8081
```

W Module 2 widzieliśmy już w czystym skrypcie Pythona, że MLX potrafi być szybszy w fazie *decode* i dynamicznie alokuje KV Cache. Za chwilę zmierzymy, jak wypada **przez prawdziwe API HTTP + SSE** w bezpośrednim starciu z `llama-server` na tym samym modelu 4B i tym samym kliencie w Go.

## 4. vLLM — standard dla serwerów firmowych z wieloma użytkownikami

Dlaczego w firmie obsługującej naraz 30 lub 100 pracowników na serwerze z kartą NVIDIA (np. RTX 4090 24 GB, L40S 48 GB albo A100/H100 80 GB) nie stawia się zazwyczaj Ollamy ani pojedynczego `llama-server`, tylko **vLLM** (licencja **Apache 2.0**)? Odpowiedź kryje się w dwóch mechanizmach zarządzania pamięcią i kolejkowaniem:

1. **Continuous Batching (ciągłe grupowanie zapytań).** W prostym serwerze z tradycyjnym *static batchingiem* jeśli grupa 4 zapytań dostaje odpowiedzi długości 20, 40, 60 i 400 tokenów, trzy pierwsze sloty stoją puste przez kolejne 340 kroków, czekając aż najdłuższe zapytanie skończy generować. **vLLM** na poziomie pojedynczego kroku (*iteration-level scheduling*) natychmiast zwalnia zakończone zapytanie i wstawia nowe z kolejki w dokładnie kolejnym przebiegu GPU. Dzięki temu przy 16–64 równoległych klientach całkowita przepustowość serwera rośnie wielokrotnie (bo jeden odczyt wag z VRAM obsługuje kilkadziesiąt tokenów naraz — model przestaje być ograniczony przepustowością pamięci!).
2. **PagedAttention.** W `llama-server` bufor KV Cache dla każdego slotu (`-np`) jest rezerwowany z góry jako ciągły blok pamięci pod pełny `--ctx-size` (co powoduje marnowanie pamięci, gdy większość zapytań ma 500 tokenów, a limit wynosi 8 192). **vLLM** dzieli KV Cache na małe, nieciągłe strony pamięci (analogicznie do pamięci wirtualnej w systemie operacyjnym) i przydziela je na bieżąco, osiągając niemal zerową fragmentację oraz współdzieląc strony identycznych prefiksów systemowych między użytkownikami (*Automatic Prefix Caching*).

*Uwaga uczciwości sprzętowej:* vLLM nie ma natywnego backendu Metal dla Apple Silicon (na tej maszynie macOS go nie uruchamiamy; służy do wdrożeń na serwerach Linux + CUDA/ROCm). W kolejnych modułach (szczególnie w Module 9) pokażemy natomiast, jak osiągnąć kontrolowaną wielodostępność na lokalnym `llama-server` za pomocą flagi `-np` (równoległe sloty KV) oraz puli workerów w Go.

### A gdzie w tym krajobrazie stoją nakładki GUI (LM Studio, Jan, Open WebUI)?

Jeśli słyszałeś wcześniej o **LM Studio**, **Jan** albo **Open WebUI**, warto jasno oddzielić **silnik inferencji** od **aplikacji okienkowej/webowej (GUI)**:
- **LM Studio** i **Jan** to aplikacje desktopowe dające wygodny interfejs czatu i wyszukiwarkę plików z Hugging Face jednym kliknięciem — **pod spodem używają dokładnie tych samych silników (`llama.cpp` oraz Apple MLX)** i również potrafią wystawić lokalny serwer `/v1/chat/completions`.
- **Open WebUI** (dawniej *Ollama WebUI*) to samo-hostowany interfejs przeglądarkowy przypominający ChatGPT, który podłącza się do uruchomionej obok **Ollamy**, `llama-server` lub `vLLM`.
- **Kiedy używać GUI, a kiedy gołego silnika:** nakładki GUI są świetne do szybkich, ręcznych eksperymentów z promptami na własnym komputerze. Natomiast gdy budujesz własną aplikację produkcyjną (np. serwis B2B z twardym RBAC, PII Vault, MLS i testami automatycznymi), pomijasz nakładki GUI i rozmawiasz bezpośrednio z silnikiem (`llama-server`, `mlx_lm.server`, `vLLM`), aby kontrolować każdą flagę pamięci, limit kolejki i ścieżkę audytu.

## 5. Wspólny klient SSE w Go: `llama-server` kontra `mlx_lm.server`

Jedną z najlepszych cech dzisiejszego ekosystemu SLM jest wspólny nieformalny standard API: **`POST /v1/chat/completions`** z przesyłaniem strumieniowym **SSE** (*Server-Sent Events*, `stream: true`). Ten sam klient w Go zadziała bez zmiany ani jednej linii kodu z `llama-server`, `mlx_lm.server`, Ollamą (`:11434`) oraz `vLLM` — wystarczy podmienić adres `-url` i nazwę `-model`.

Napiszmy w Go narzędzie `02-porownanie-silnikow`, które wysyła żądanie SSE z `temperature: 0` i wyłączonym trybem myślenia (`enable_thinking: false`), mierzy dokładny czas od wysłania żądania do pierwszego niepustego fragmentu tekstu (**TTFT**) oraz czas całkowity i efektywną liczbę tokenów na sekundę w fazie *decode*.

```go
// plik: 02-porownanie-silnikow/main.go
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

// PomiarStrumienia zapisuje TTFT, całkowity czas i liczbę odebranych fragmentów SSE.
type PomiarStrumienia struct {
	TTFT       time.Duration
	CzasRazem  time.Duration
	Fragmenty  int
	DlugoscZn  int
	Poczatek   string
}

type zadanieStream struct {
	Model              string         `json:"model"`
	Messages           []wiadomosc    `json:"messages"`
	Temperature        float64        `json:"temperature"`
	MaxTokens          int            `json:"max_tokens"`
	Stream             bool           `json:"stream"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type wiadomosc struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chunkSSE struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

// ParsujLinieSSE wyciąga tekst z pojedynczej linii zdarzenia SSE (`data: {...}`).
func ParsujLinieSSE(linia string) (tekst string, koniec bool, err error) {
	linia = strings.TrimSpace(linia)
	if linia == "" || strings.HasPrefix(linia, ":") {
		return "", false, nil
	}
	payload, ok := strings.CutPrefix(linia, "data:")
	if !ok {
		return "", false, nil
	}
	payload = strings.TrimSpace(payload)
	if payload == "[DONE]" {
		return "", true, nil
	}
	var c chunkSSE
	if err := json.Unmarshal([]byte(payload), &c); err != nil {
		return "", false, err
	}
	if len(c.Choices) == 0 {
		return "", false, nil
	}
	return c.Choices[0].Delta.Content, false, nil
}

// ZmierzStrumien wysyła żądanie SSE na /v1/chat/completions i mierzy TTFT oraz czas całkowity.
func ZmierzStrumien(ctx context.Context, klient *http.Client, url, model, prompt string, maxTokens int) (PomiarStrumienia, error) {
	cialo, err := json.Marshal(zadanieStream{
		Model:              model,
		Messages:           []wiadomosc{{Role: "user", Content: prompt}},
		Temperature:        0,
		MaxTokens:          maxTokens,
		Stream:             true,
		ChatTemplateKwargs: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return PomiarStrumienia{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return PomiarStrumienia{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := klient.Do(req)
	if err != nil {
		return PomiarStrumienia{}, fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		dane, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return PomiarStrumienia{}, fmt.Errorf("status %d (błąd odczytu: %v)", resp.StatusCode, readErr)
		}
		return PomiarStrumienia{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var pomiar PomiarStrumienia
	var tresc strings.Builder
	skaner := bufio.NewScanner(resp.Body)
	// Zwiększamy bufor linii SSE na wypadek dłuższych metadanych w odpowiedzi.
	skaner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for skaner.Scan() {
		frag, koniec, err := ParsujLinieSSE(skaner.Text())
		if err != nil {
			return PomiarStrumienia{}, fmt.Errorf("błąd parsowania SSE: %w", err)
		}
		if koniec {
			break
		}
		if frag != "" {
			if pomiar.Fragmenty == 0 {
				pomiar.TTFT = time.Since(start)
			}
			pomiar.Fragmenty++
			tresc.WriteString(frag)
		}
	}
	if err := skaner.Err(); err != nil {
		return PomiarStrumienia{}, fmt.Errorf("błąd odczytu strumienia: %w", err)
	}
	pomiar.CzasRazem = time.Since(start)
	pelny := strings.TrimSpace(tresc.String())
	pomiar.DlugoscZn = len([]rune(pelny))
	if len(pelny) > 70 {
		pomiar.Poczatek = string([]rune(pelny)[:70]) + "..."
	} else {
		pomiar.Poczatek = pelny
	}
	return pomiar, nil
}

func main() {
	url := flag.String("url", "", "adres serwera (domyślnie SLM_URL lub http://127.0.0.1:8080)")
	model := flag.String("model", "", "identyfikator modelu (domyślnie SLM_MODEL lub wg SLM_PROFILE)")
	proby := flag.Int("proby", 3, "liczba prób pomiarowych po rozgrzewce")
	maxTok := flag.Int("max-tokens", 96, "maksymalna liczba tokenów odpowiedzi")
	flag.Parse()

	adres := strings.TrimSpace(*url)
	if adres == "" {
		adres = strings.TrimSpace(os.Getenv("SLM_URL"))
	}
	if adres == "" {
		adres = "http://127.0.0.1:8080"
	}

	nazwaModelu := strings.TrimSpace(*model)
	if nazwaModelu == "" {
		nazwaModelu = strings.TrimSpace(os.Getenv("SLM_MODEL"))
	}
	if nazwaModelu == "" {
		if strings.EqualFold(os.Getenv("SLM_PROFILE"), "pro") {
			nazwaModelu = "Qwen/Qwen3-14B-GGUF:Q4_K_M"
		} else {
			nazwaModelu = "Qwen/Qwen3-4B-GGUF:Q4_K_M"
		}
	}

	prompt := "Wymień krótko 3 zalety uruchamiania małych modeli językowych lokalnie w firmie."
	klient := &http.Client{Timeout: 90 * time.Second}
	ctx := context.Background()

	fmt.Printf("Serwer: %s | Model: %s | max_tokens=%d\n", adres, nazwaModelu, *maxTok)
	// Rozgrzewka
	if _, err := ZmierzStrumien(ctx, klient, adres, nazwaModelu, "Napisz jedno słowo: OK.", 8); err != nil {
		fmt.Fprintf(os.Stderr, "rozgrzewka nie powiodła się: %v\n", err)
		os.Exit(1)
	}

	var ttftLista, calkLista []time.Duration
	for i := 1; i <= *proby; i++ {
		p, err := ZmierzStrumien(ctx, klient, adres, nazwaModelu, prompt, *maxTok)
		if err != nil {
			fmt.Fprintf(os.Stderr, "próba %d nie powiodła się: %v\n", i, err)
			os.Exit(1)
		}
		ttftLista = append(ttftLista, p.TTFT)
		calkLista = append(calkLista, p.CzasRazem)
		decodeS := (p.CzasRazem - p.TTFT).Seconds()
		fragNaS := 0.0
		if decodeS > 0 && p.Fragmenty > 1 {
			fragNaS = float64(p.Fragmenty-1) / decodeS
		}
		fmt.Printf("Próba %d: TTFT %5v | razem %6v | fragmenty %3d (~%.1f tok/s)\n",
			i, p.TTFT.Round(time.Millisecond), p.CzasRazem.Round(time.Millisecond), p.Fragmenty, fragNaS)
	}
	slices.Sort(ttftLista)
	slices.Sort(calkLista)
	fmt.Printf("Zakres (%d próby): TTFT %v–%v | razem %v–%v\n",
		*proby,
		ttftLista[0].Round(time.Millisecond), ttftLista[len(ttftLista)-1].Round(time.Millisecond),
		calkLista[0].Round(time.Millisecond), calkLista[len(calkLista)-1].Round(time.Millisecond))
}
```

### Jak uruchomić porównanie lokalnie

1. **Testy jednostkowe klienta SSE** (z katalogu `03-ekosystem-i-optymalizacja/code/02-porownanie-silnikow/`):
```console
go test -v ./...
```

2. **Pomiar na `llama-server`** — w pierwszym terminalu (w `nix-shell`):
```console
llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 -c 4096 -np 1
```
W drugim terminalu (`03-ekosystem-i-optymalizacja/code/02-porownanie-silnikow/`):
```console
go run . -url http://127.0.0.1:8080 -model Qwen/Qwen3-4B-GGUF:Q4_K_M -proby 3 -max-tokens 96
```

3. **Pomiar na `mlx_lm.server`** — zatrzymaj `llama-server` (`Ctrl+C`), uruchom serwer MLX w środowisku `.venv` z Modułu 2:
```console
# katalog: 02-sprzet-i-kwantyzacja/code/03-gguf-vs-mlx/mlx_bench
.venv/bin/mlx_lm.server --model mlx-community/Qwen3-4B-4bit --host 127.0.0.1 --port 8081
```
I wywołaj ten sam program Go na porcie `8081`:
```console
# katalog: 03-ekosystem-i-optymalizacja/code/02-porownanie-silnikow
go run . -url http://127.0.0.1:8081 -model mlx-community/Qwen3-4B-4bit -proby 3 -max-tokens 96
```

### Rzeczywiste wyniki porównania (`Qwen3-4B`, 4-bit, `max_tokens=96`, Apple M4 Pro)

| Silnik | Próba 1 (pierwsze wywołanie promptu) | Próby 2–3 (ciepłe / z cache) | Czas całkowity (96 tok) | Szybkość *decode* |
|---|---|---|---|---|
| **`llama-server` 1.1.1** (C++ / Metal, `Q4_K_M` 2,32 GiB) | TTFT **`88 ms`** | TTFT **`13–14 ms`** | `1,219–1,295 s` | `78,7–78,8 tok/s` |
| **`mlx_lm.server` 0.32.2** (Python / Metal, `4bit` 2,11 GiB) | TTFT **`129 ms`** | TTFT **`32–74 ms`** | **`1,156–1,259 s`** | **`84,1–84,5 tok/s`** |

Zwróć uwagę na fascynujący detal w tych liczbach — oba silniki wygrały w innej kategorii:
- **`llama-server`** miał **krótszy TTFT** (`88 ms` na zimno i zaledwie `13–14 ms` przy ponownym użyciu tego samego promptu) — bo jest napisany w natywnym C++, bez narzutu serializacji JSON i pętli HTTP w Pythonie, a dodatkowo domyślnie włącza agresywny *prompt cache*.
- **`mlx_lm.server`** miał **wyższą prędkość generowania** (`84,1–84,5 tok/s` vs `78,7–78,8 tok/s`, ok. **+7% szybciej** przez HTTP) i krótszy czas całkowity dla 96 tokenów, a przy dłuższych odpowiedziach (np. 500 tokenów) przewaga w *decode* jeszcze bardziej zniweluje kilkadziesiąt milisekund różnicy na starcie.

> **W produkcji:** spójrz na to, jak płynnie przeszliśmy z `llama-server` na `mlx_lm.server` — nie zmieniliśmy ani jednej linijki kodu w Go, tylko flagi `-url` i `-model`. W prawdziwych aplikacjach **zawsze opieraj integrację o warstwę abstrakcji `/v1/chat/completions`** (własny interfejs klienta w aplikacji): dzięki temu podczas developmentu możesz korzystać z Ollamy lub MLX, na desktopie klienta wbudować `llama-server`, a na serwerze GPU firmy przełączyć się na `vLLM` samą zmianą konfiguracji!

## Ćwiczenia

1. **Test tego samego klienta na Ollamie lub większym modelu PRO.** Jeśli masz uruchomioną Ollamę (`ollama serve`) albo `llama-server` z modelem `Qwen/Qwen3-14B-GGUF:Q4_K_M` (profil `pro`, 8,38 GiB), uruchom `go run .` z katalogu `code/02-porownanie-silnikow/` ze zwiększonym `-max-tokens 200`. Jak zmienia się udział TTFT w całkowitym czasie zapytania przy dłuższej odpowiedzi?
2. **Obsługa pola `reasoning_content` w parserze SSE.** Zauważ, że `chunkSSE` w `main.go` odczytuje tylko `delta.content`. Co się stanie, jeśli usuniesz `ChatTemplateKwargs: map[string]any{"enable_thinking": false}` i wyślesz żądanie do `Qwen3-4B`? Dopisz pole `ReasoningContent string` (`json:"reasoning_content"`) do `Delta` i zmierz osobno czas do pierwszego tokenu myślenia oraz czas do pierwszego tokenu właściwej odpowiedzi.
3. **Wybór silnika do architektury (4 przypadki).** Przypisz najlepszy silnik (`llama.cpp`, Ollama, MLX, vLLM) do każdego z poniższych wymagań i uzasadnij w jednym zdaniu:
   - *(a)* pojedynczy serwer firmowy z 2× NVIDIA L40S obsługujący 80 równoległych pracowników działu obsługi klienta,
   - *(b)* aplikacja desktopowa w Go dystrybuowana jako instalator offline na Windows i macOS,
   - *(c)* szybkie eksperymenty i lokalny fine-tuning LoRA na MacBooku Pro M4 Pro 48 GB,
   - *(d)* stanowisko dewelopera, który chce jednym poleceniem przełączać się między 5 różnymi modelami bez zarządzania ścieżkami plików.

<details><summary>Rozwiązania referencyjne</summary>

1. **Obserwacja (zweryfikowana):** przy krótkim prompcie (`~20` tokenów) i długiej odpowiedzi (`200` tokenów) TTFT pozostaje rzędu kilkudziesięciu milisekund (`< 0,1 s`), natomiast faza *decode* dla `Qwen3-14B` przy ~`27 tok/s` trwa ok. `7,4 s` — więc udział TTFT spada poniżej 1,5% całkowitego czasu. Odwrotnie jest w RAG z długim dokumentem (co zoptymalizujemy w Lekcji 3!).
2. **Wyjaśnienie:** bez `enable_thinking: false` `Qwen3` najpierw wysyła dziesiątki lub setki chunków z pustym `delta.content == ""` i wypełnionym `delta.reasoning_content`. Nasz obecny pomiar TTFT (czekający na `frag != ""` w `content`) odnotuje wtedy bardzo długi „TTFT” obejmujący całą fazę myślenia. Rozdzielenie obu pól pozwala wyświetlić użytkownikowi wskaźnik „Myśli...” natychmiast po pierwszym tokenie `reasoning_content`.
3. **Dobór silników:**
   - *(a)* **vLLM** — *continuous batching* i *PagedAttention* na GPU NVIDIA zapewniają wysoką przepustowość przy 80 równoległych użytkownikach.
   - *(b)* **`llama.cpp` (`llama-server` jako sidecar)** — jedna przenośna binarka C++ + jeden plik GGUF, działa na Windows (Vulkan/CUDA/CPU) i macOS (Metal) bez zewnętrznych daemonów.
   - *(c)* **MLX (`mlx-lm`)** — najwyższa szybkość *decode* na Apple Silicon i natywny fine-tuning LoRA/QLoRA.
   - *(d)* **Ollama** — najwygodniejsze CLI (`ollama run`, `Modelfile`, automatyczne wyładowywanie z RAM przez `OLLAMA_KEEP_ALIVE`).

</details>

## Ściągawka

| Silnik | Licencja | Domyślny port | Najmocniejszy scenariusz | Uwaga produkcyjna |
|---|---|---|---|---|
| **`llama-server`** | MIT | `9931` *(zawsze podawaj `--port`)* | Wieloplatformowe wdrożenia (Go, Flutter, CLI), pełna kontrola flag | Statyczne sloty KV (`-np`), wbudowany prompt cache |
| **Ollama** | MIT | `11434` | Praca deweloperska, szybkie przełączanie modeli, `Modelfile` | Ustawiaj jawnie `num_ctx`; oddzielny cache od HF |
| **`mlx_lm.server`** | MIT | `8080` *(podawaj `--port`)* | Maksymalna szybkość i fine-tuning na Apple Silicon | Wyłącznie macOS ARM64 |
| **vLLM** | Apache 2.0 | `8000` | Serwery firmowe z GPU NVIDIA dla dziesiątek użytkowników naraz | *Continuous batching* + *PagedAttention* |

## Podsumowanie

1. **`llama.cpp`** (`llama-server`, `llama-bench`) to przenośny fundament lokalnych aplikacji w C++; na naszym M4 Pro osiągnął `75,8 tok/s` (`tg128`) dla `Qwen3-4B` i `27,05 tok/s` dla `Qwen3-14B`.
2. **Ollama** upraszcza zarządzanie modelami w środowisku deweloperskim przez `Modelfile` i automatyczne zwalnianie pamięci, ale w dystrybucji aplikacji końcowych częściej osadza się bezpośrednio `llama-server`.
3. W bezpośrednim teście HTTP/SSE na tym samym kliencie w Go (`Qwen3-4B`, 4-bit) **`llama-server`** wygrał w **TTFT** (`13–14 ms` ciepły vs `32–74 ms`), natomiast **`mlx_lm.server`** wygrał w szybkości generowania (**`84,1–84,5 tok/s`** vs `78,7–78,8 tok/s`).
4. **vLLM** rozwiązuje problem wielu równoległych użytkowników na serwerach GPU dzięki *continuous batching* i *PagedAttention*, a wspólne API `/v1/chat/completions` pozwala przełączać się między wszystkimi czterema silnikami bez przepisywania klienta.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Rodziny modeli open-weight, licencje Commercial-Safe i karty Hugging Face](01-rodziny-modeli-i-karty-hf.md) · **Następna lekcja:** [3. Optymalizacja latencji: Prefix Caching i Speculative Decoding](03-prefix-caching-i-speculative-decoding.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
