---
id: "03"
title: "Optymalizacja latencji: Prefix Caching i Speculative Decoding"
difficulty: "intermediate"
section: "03-ekosystem-i-optymalizacja"
prerequisites:
  - "03-ekosystem-i-optymalizacja/02-silniki-inferencji.md"
---

# 3. Optymalizacja latencji: Prefix Caching i Speculative Decoding

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [2. Silniki inferencji](02-silniki-inferencji.md); w cache: `Qwen3-4B-Q4_K_M` (2,32 GiB), a na profilu PRO dodatkowo `Qwen3-14B-Q4_K_M` (8,38 GiB), `Qwen3-32B-Q4_K_M` (18,40 GiB) oraz `Qwen3-0.6B-Q8_0` (609 MiB).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Zastosować **Prefix Caching** (ponowne użycie KV Cache) i skrócić TTFT dla długich dokumentów z kilkunastu sekund do ~100–300 ms.
  2. Unikać błędów unieważniających Prefix Cache (zmienne metadane na początku promptu systemowego).
  3. Uruchomić **Speculative Decoding** (`--spec-type draft-simple`) w `llama-server` na dużych modelach 14B–32B z mikro-modelem `0.6B`.
  4. Świadomie ocenić na podstawie akceptacji draftu (`mean len`), kiedy Speculative Decoding przyspiesza model (kod/JSON: +24% do +57%), a kiedy powoduje regresję (polska proza: −28% do −34%).

---

## Problem: dwie ściany wydajności w prawdziwych aplikacjach

W poprzednich lekcjach rozdzieliliśmy zapytanie do modelu na dwie fazy: **prefill** (przeliczenie całego promptu, mierzone przez **TTFT**) oraz **decode** (generowanie odpowiedzi po jednym tokenie, mierzone w **`tok/s`**). W prawdziwych aplikacjach komercyjnych niemal zawsze uderzasz w jedną z dwóch ścian:

1. **Ściana TTFT (długi wspólny kontekst).** Tworzysz asystenta do regulaminów firmy, bazy wiedzy albo wieloturowego czatu. Do każdego zapytania dołączasz 2 500 tokenów instrukcji systemowej i tekstu regulaminu. Na `Qwen3-14B` przeliczenie takiego promptu za każdym razem trwa ponad **13 sekund** zanim użytkownik zobaczy pierwszą literę! Nawet jeśli odpowiedź ma jedno zdanie, aplikacja sprawia wrażenie zepsutej.
2. **Ściana *decode* (duży, mądry model na laptopie).** Na profilu `pro` (48 GB) uruchamiasz `Qwen3-32B-Q4_K_M` (18,40 GiB), bo zależy ci na najwyższej jakości kodu i analizy. Przepustowość pamięci M4 Pro (273 GB/s) zamyka go jednak na ok. **12 tok/s** — wygenerowanie 180 tokenów kodu trwa prawie **15–16 sekund**.

Dobra wiadomość jest taka, że obie ściany można przełamać algorytmicznie, zachowując **dokładnie tę samą jakość modelu**. Pierwszą rozbija **Prefix Caching**, drugą — **Speculative Decoding**.

## 1. Prefix Caching (KV Cache reuse): jak zejść z 13,7 s do 0,3 s

Przypomnij sobie mechanizm **KV Cache** z Modułu 1: podczas fazy *prefill* model liczy dla każdego tokenu promptu wektory klucza `K` i wartości `V` w każdej warstwie i odkłada je w pamięci. Ponieważ mechanizm uwagi jest **przyczynowy** (*causal attention* — token na pozycji `i` patrzy wyłącznie na tokeny `0..i`, nigdy w przyszłość), macierze `K` i `V` pierwszych `P` tokenów promptu są **identyczne bit po bicie** za każdym razem, gdy dwa kolejne zapytania zaczynają się od dokładnie tego samego ciągu tokenów.

Jeśli więc wysyłasz do `llama-server` cztery pytania o ten sam 2 300-tokenowy regulamin umieszczony w wiadomości `system`:
- **Zapytanie 1 (zimne, *cache miss*):** serwer liczy `K` i `V` dla wszystkich `2 320` tokenów (`2 300` regulaminu + `20` pytania) i zostawia je w slocie KV.
- **Zapytania 2, 3 i 4 (ciepłe, *cache hit*):** `llama-server` porównuje początek nowego ciągu tokenów z zawartością slotu (*Longest Common Prefix*, LCP), widzi dopasowanie pierwszych `2 300` tokenów i liczy *prefill* **wyłącznie dla `20` nowych tokenów pytania**!

Policzmy to z góry dla `Qwen3-14B` (zmierzone `pp ≈ 240 tok/s` przy 512 tok, nieco wolniej przy 2 300 tok z powodu kwadratowego kosztu uwagi):
- Zimny *prefill* (`~2 300` tok): ok. `10–14 s`.
- Ciepły *prefill* (`~20–30` nowych tok pytania): `30 / 240 ≈ 0,13–0,3 s`!

**Złota zasada projektowania promptów pod Prefix Caching:** zawsze układaj wiadomości od **najbardziej stałych** na początku do **najbardziej zmiennych** na końcu:

```text
[1. Stały prompt systemowy] -> [2. Stały dokument / definicje narzędzi] -> [3. Historia rozmowy] -> [4. Zmienne pytanie + znacznik czasu]
```

> **Pułapka produkcyjna:** wystarczy wkleić zmienny znacznik czasu (`"Aktualna godzina: 14:32:07"`) albo losowe `request_id` w pierwszej linijce promptu systemowego, a **cały Prefix Cache przestanie trafiać** (0% dopasowania od tokenu nr 1)! Zawsze przenoś zmienne metadane na sam koniec, do ostatniej wiadomości `user`.

## 2. Speculative Decoding: mikro-model zgaduje, duży model weryfikuje naraz

Dlaczego generowanie tokenów w dużym modelu (`32B`) jest wolne? Jak policzyliśmy w Module 2, faza *decode* jest **ograniczona przepustowością pamięci** (*memory-bandwidth bound*): żeby wygenerować **jeden** token, GPU musi wczytać z RAM całe **18,4 GiB** wag `Qwen3-32B`. Tymczasem obliczeniowo (FLOPS) GPU nudzi się niemal tak samo przy policzeniu 1 tokenu, jak przy zweryfikowaniu **8 tokenów naraz w jednym przebiegu** (*batch verification*) — bo wagi wczytuje z pamięci tylko **raz**!

Na tej asymetrii opiera się **Speculative Decoding** (dekodowanie spekulatywne):
1. Obok głównego modelu docelowego (**target model**, np. `Qwen3-32B-Q4_K_M`, 18,4 GiB) ładujemy malutki, błyskawiczny model pomocniczy (**draft model**) z **tej samej rodziny i z dokładnie tym samym tokenizerem** (np. `Qwen3-0.6B-Q8_0`, 609 MiB — 30× mniejszy!).
2. Mikro-model `0.6B` w ułamku czasu generuje `K` kolejnych tokenów „na brudno” (np. `K = 8` za pomocą flagi `--spec-draft-n-max 8`).
3. Duży model `32B` uruchamia **jedno** równoległe przejście w przód (*forward pass*) dla wszystkich `K` proponowanych tokenów naraz — kosztujące niemal tyle samo czasu co 1 zwykły token!
4. Algorytm porównuje rozkłady prawdopodobieństwa obu modeli token po tokenie: akceptuje najdłuższy zgodny prefiks (np. `4` tokeny) i dodaje `1` własny poprawiony token. Przy spekulatywnym próbkowaniu z odrzucaniem (*rejection sampling*) wynikowy rozkład statystyczny jest **matematycznie identyczny** z samym dużym modelem — **zero utraty jakości**.

### Prosty rachunek zysku i ryzyka (kiedy to przyspiesza, a kiedy zwalnia!)

Nie traktuj Speculative Decoding jak magicznej flagi „zawsze szybciej”. Zysk zależy wprost od trzech liczb:
- $t_{\text{target}}$ — czas jednego kroku dużego modelu (dla `32B` na M4 Pro: `~82 ms`; dla `14B`: `~37 ms`),
- $t_{\text{draft}}(K)$ — łączny czas wygenerowania $K$ tokenów szkicu przez model draft (dla `Qwen3-0.6B-Q8_0` i $K=8$: zmierzone ok. `~40 ms`),
- $L$ — średnia liczba zaakceptowanych tokenów w jednym cyklu (`mean len`, w tym 1 gwarantowany token z modelu target).

Średni czas jednego tokenu ze Speculative Decoding wynosi w przybliżeniu:

$$\bar{t}_{\text{spec}} \approx \frac{t_{\text{draft}}(K) + t_{\text{verify}}(K)}{L}$$

Podstawmy dwa prawdziwe scenariusze dla `Qwen3-32B` ($t_{\text{target}} \approx 82\text{ ms}$, $t_{\text{draft}}(8) \approx 40\text{ ms}$, $t_{\text{verify}}(8) \approx 180\text{ ms}$ przy `K=8`):
- **Kod Go / JSON** (wysoka przewidywalność, $L \approx 4{,}71$): $\bar{t}_{\text{spec}} \approx (40 + 180)/4{,}71 \approx 47\text{ ms/tok}$ → ok. **`19–21 tok/s`** zamiast `12 tok/s` (**duży zysk!**).
- **Swobodna proza po polsku** (mały model `0.6B` słabo zgaduje polską stylistykę modelu `32B`, $L \approx 2{,}16$): $\bar{t}_{\text{spec}} \approx (40 + 180)/2{,}16 \approx 102\text{ ms/tok}$ → ok. **`9–10 tok/s`** zamiast `12 tok/s` (**regresja!**).

Zaraz zweryfikujemy tę hipotezę naszym programem w Go na prawdziwych modelach.

## 3. Narzędzie pomiarowe w Go (`03-optymalizacja-latencji`)

Napiszmy w Go jedno narzędzie obsługujące dwa tryby:
- `-tryb prefix-cache`: buduje powtarzalny polski regulamin (~9 200 znaków, ~2 300 tokenów), wysyła cztery różne pytania z flagą `"cache_prompt": true` i porównuje zimny TTFT pierwszego zapytania z ciepłym TTFT zapytań 2–4.
- `-tryb speculative`: wysyła po 3 próby dla dwóch kontrastowych zadań — **kodu Go + JSON** oraz **polskiej prozy technicznej** — i odczytuje rzeczywistą szybkość `tok/s` z metryk serwera (`timings.predicted_per_second`) oraz całkowity czas odpowiedzi.

```go
// plik: 03-optymalizacja-latencji/main.go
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

type wiadomosc struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type zadanieStream struct {
	Model              string         `json:"model"`
	Messages           []wiadomosc    `json:"messages"`
	Temperature        float64        `json:"temperature"`
	Seed               int            `json:"seed"`
	MaxTokens          int            `json:"max_tokens"`
	Stream             bool           `json:"stream"`
	CachePrompt        bool           `json:"cache_prompt"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type wynikZapytania struct {
	TTFT       time.Duration
	CzasRazem  time.Duration
	Fragmenty  int
	TokNaS     float64
	Tekst      string
}

type chunkSSE struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
	Timings struct {
		PredictedPerSecond float64 `json:"predicted_per_second"`
	} `json:"timings"`
}

// ZbudujDokument tworzy powtarzalny długi dokument (~2000 tokenów) o polityce firmy
// do testowania Prefix Caching (KV Cache reuse).
func ZbudujDokument(powtorzenia int) string {
	var b strings.Builder
	b.WriteString("REGULAMIN WEWNĘTRZNY PRZETWARZANIA DOKUMENTÓW (WERSJA 2026):\n")
	for i := 1; i <= powtorzenia; i++ {
		fmt.Fprintf(&b, "Paragraf %d: Każdy dokument księgowy i umowa z kontrahentem podlega archiwizacji w lokalnym repozytorium przez pięć lat. Dostęp do plików mają wyłącznie pracownicy działu finansowego i prawnego po uwierzytelnieniu sprzętowym.\n", i)
	}
	b.WriteString("Wyjątek specjalny §99: Dla faktur powyżej 50 000 PLN wymagana jest dodatkowa akceptacja dyrektora finansowego w ciągu 48 godzin roboczych.\n")
	return b.String()
}

func wyslijStream(ctx context.Context, klient *http.Client, url string, z zadanieStream) (wynikZapytania, error) {
	cialo, err := json.Marshal(z)
	if err != nil {
		return wynikZapytania{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return wynikZapytania{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := klient.Do(req)
	if err != nil {
		return wynikZapytania{}, fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		dane, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return wynikZapytania{}, fmt.Errorf("status %d (błąd odczytu treści: %v)", resp.StatusCode, readErr)
		}
		return wynikZapytania{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var w wynikZapytania
	var tresc strings.Builder
	skaner := bufio.NewScanner(resp.Body)
	skaner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for skaner.Scan() {
		linia := strings.TrimSpace(skaner.Text())
		payload, ok := strings.CutPrefix(linia, "data:")
		if !ok {
			continue
		}
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			break
		}
		var c chunkSSE
		if err := json.Unmarshal([]byte(payload), &c); err != nil {
			return wynikZapytania{}, fmt.Errorf("błąd dekodowania chunku SSE: %w", err)
		}
		if c.Timings.PredictedPerSecond > 0 {
			w.TokNaS = c.Timings.PredictedPerSecond
		}
		if len(c.Choices) > 0 && c.Choices[0].Delta.Content != "" {
			if w.Fragmenty == 0 {
				w.TTFT = time.Since(start)
			}
			w.Fragmenty++
			tresc.WriteString(c.Choices[0].Delta.Content)
		}
	}
	if err := skaner.Err(); err != nil {
		return wynikZapytania{}, err
	}
	w.CzasRazem = time.Since(start)
	if w.TokNaS == 0 && w.Fragmenty > 1 {
		decodeS := (w.CzasRazem - w.TTFT).Seconds()
		if decodeS > 0 {
			w.TokNaS = float64(w.Fragmenty-1) / decodeS
		}
	}
	w.Tekst = strings.TrimSpace(tresc.String())
	return w, nil
}

func uruchomPrefixCache(ctx context.Context, klient *http.Client, url, model string) error {
	dokument := ZbudujDokument(40) // ok. 2200–2500 tokenów wspólnego prefiksu
	pytania := []string{
		"Ile lat należy archiwizować umowy z kontrahentami? Odpowiedz jednym zdaniem.",
		"Od jakiej kwoty w PLN wymagana jest akceptacja dyrektora finansowego? Odpowiedz jednym zdaniem.",
		"Ile godzin roboczych ma dyrektor finansowy na akceptację z paragrafu 99? Odpowiedz jednym zdaniem.",
		"Które dwa działy mają dostęp do archiwum dokumentów? Odpowiedz jednym zdaniem.",
	}

	fmt.Printf("Test Prefix Caching | Serwer: %s | Model: %s | Długość dokumentu: %d znaków\n",
		url, model, len([]rune(dokument)))

	var ciepleTTFT []time.Duration
	var zimnyTTFT time.Duration

	for i, pyt := range pytania {
		w, err := wyslijStream(ctx, klient, url, zadanieStream{
			Model: model,
			Messages: []wiadomosc{
				{Role: "system", Content: "Odpowiadaj wyłącznie na podstawie poniższego regulaminu.\n\n" + dokument},
				{Role: "user", Content: pyt},
			},
			Temperature:        0,
			Seed:               42,
			MaxTokens:          48,
			Stream:             true,
			CachePrompt:        true,
			ChatTemplateKwargs: map[string]any{"enable_thinking": false},
		})
		if err != nil {
			return fmt.Errorf("pytanie %d: %w", i+1, err)
		}
		etykieta := "CIEPŁY (cache hit)"
		if i == 0 {
			etykieta = "ZIMNY  (pełny prefill)"
			zimnyTTFT = w.TTFT
		} else {
			ciepleTTFT = append(ciepleTTFT, w.TTFT)
		}
		fmt.Printf("Zapytanie %d [%s]: TTFT %6v | razem %6v | %s\n",
			i+1, etykieta, w.TTFT.Round(time.Millisecond), w.CzasRazem.Round(time.Millisecond), w.Tekst)
	}

	slices.Sort(ciepleTTFT)
	przyspieszenie := float64(zimnyTTFT) / float64(ciepleTTFT[len(ciepleTTFT)/2])
	fmt.Printf("Podsumowanie: zimny TTFT=%v | ciepły TTFT=%v–%v | przyspieszenie TTFT: %.1fx\n",
		zimnyTTFT.Round(time.Millisecond),
		ciepleTTFT[0].Round(time.Millisecond),
		ciepleTTFT[len(ciepleTTFT)-1].Round(time.Millisecond),
		przyspieszenie)
	return nil
}

func uruchomSpeculative(ctx context.Context, klient *http.Client, url, model string, proby int) error {
	// Dwa różne typy zadań: przewidywalny kod/JSON (wysoka akceptacja draftu) vs proza polska.
	zadania := []struct {
		nazwa  string
		prompt string
	}{
		{
			nazwa:  "Kod Go + JSON",
			prompt: "Napisz kompletną, krótką funkcję w Go `ParsujFaktury(dane []byte) ([]Faktura, error)` wraz z definicją struktury `Faktura` (pola Numer, KwotaPLN, Oplacona) i prostą walidacją ujemnej kwoty.",
		},
		{
			nazwa:  "Proza techniczna PL",
			prompt: "Wyjaśnij w sześciu zwięzłych zdaniach po polsku, dlaczego lokalne modele językowe dobrze sprawdzają się w firmach przetwarzających poufne dokumenty.",
		},
	}

	fmt.Printf("Benchmark dekodowania (Speculative vs Bazowe) | Serwer: %s | Model: %s\n", url, model)
	// Rozgrzewka
	if _, err := wyslijStream(ctx, klient, url, zadanieStream{
		Model:              model,
		Messages:           []wiadomosc{{Role: "user", Content: "Napisz jedno słowo: start."}},
		Temperature:        0,
		Seed:               42,
		MaxTokens:          8,
		Stream:             true,
		CachePrompt:        false,
		ChatTemplateKwargs: map[string]any{"enable_thinking": false},
	}); err != nil {
		return fmt.Errorf("rozgrzewka: %w", err)
	}

	for _, zad := range zadania {
		var tpsLista []float64
		var czasy []time.Duration
		for i := 1; i <= proby; i++ {
			w, err := wyslijStream(ctx, klient, url, zadanieStream{
				Model:              model,
				Messages:           []wiadomosc{{Role: "user", Content: zad.prompt}},
				Temperature:        0,
				Seed:               42,
				MaxTokens:          180,
				Stream:             true,
				CachePrompt:        false,
				ChatTemplateKwargs: map[string]any{"enable_thinking": false},
			})
			if err != nil {
				return fmt.Errorf("%s próba %d: %w", zad.nazwa, i, err)
			}
			tpsLista = append(tpsLista, w.TokNaS)
			czasy = append(czasy, w.CzasRazem)
		}
		slices.Sort(tpsLista)
		slices.Sort(czasy)
		fmt.Printf("  %-20s | szybkość: %.1f–%.1f tok/s | czas całkowity: %v–%v\n",
			zad.nazwa, tpsLista[0], tpsLista[len(tpsLista)-1],
			czasy[0].Round(time.Millisecond), czasy[len(czasy)-1].Round(time.Millisecond))
	}
	return nil
}

func main() {
	tryb := flag.String("tryb", "prefix-cache", "tryb działania: prefix-cache | speculative")
	urlFlag := flag.String("url", "", "adres serwera (domyślnie SLM_URL lub http://127.0.0.1:8080)")
	modelFlag := flag.String("model", "", "nazwa modelu (domyślnie SLM_MODEL lub wg SLM_PROFILE)")
	proby := flag.Int("proby", 3, "liczba prób w trybie speculative")
	flag.Parse()

	url := strings.TrimSpace(*urlFlag)
	if url == "" {
		url = strings.TrimSpace(os.Getenv("SLM_URL"))
	}
	if url == "" {
		url = "http://127.0.0.1:8080"
	}
	model := strings.TrimSpace(*modelFlag)
	if model == "" {
		model = strings.TrimSpace(os.Getenv("SLM_MODEL"))
	}
	if model == "" {
		if strings.EqualFold(os.Getenv("SLM_PROFILE"), "pro") {
			model = "Qwen/Qwen3-14B-GGUF:Q4_K_M"
		} else {
			model = "Qwen/Qwen3-4B-GGUF:Q4_K_M"
		}
	}

	klient := &http.Client{Timeout: 120 * time.Second}
	ctx := context.Background()

	var err error
	switch *tryb {
	case "prefix-cache":
		err = uruchomPrefixCache(ctx, klient, url, model)
	case "speculative":
		err = uruchomSpeculative(ctx, klient, url, model, *proby)
	default:
		err = fmt.Errorf("nieznany tryb %q (dozwolone: prefix-cache, speculative)", *tryb)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd: %v\n", err)
		os.Exit(1)
	}
}
```

## 4. Rzeczywiste pomiary: Prefix Caching (NEO i PRO)

### Uruchomienie testu Prefix Caching

Testy jednostkowe i test Prefix Caching na modelu klasy `neo` (`Qwen3-4B-Q4_K_M`, 2,32 GiB):

```console
# terminal 1 (katalog: 03-ekosystem-i-optymalizacja, wewnątrz nix-shell)
llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 -c 4096 -np 1
```

```console
# terminal 2 (katalog: 03-ekosystem-i-optymalizacja/code/03-optymalizacja-latencji)
go test -v ./... && go run . -tryb prefix-cache
```

Na profilu `pro` powtarzamy to samo z `-hf Qwen/Qwen3-14B-GGUF:Q4_K_M` (8,38 GiB) i `SLM_PROFILE=pro go run . -tryb prefix-cache`.

### Zmierzone wyniki Prefix Caching (regulamin 9 231 znaków, Apple M4 Pro)

| Model | Zapytanie 1 (zimny *prefill*) | Zapytania 2–4 (ciepły *cache hit*) | Przyspieszenie TTFT |
|---|---:|---:|---:|
| **`Qwen3-4B-Q4_K_M`** (klasa NEO, 2,32 GiB) | **`4,233 s`** | **`105–109 ms`** | **`39,2×` szybciej** |
| **`Qwen3-14B-Q4_K_M`** (klasa PRO, 8,38 GiB) | **`13,679 s`** | **`308–312 ms`** | **`43,9×` szybciej** |

Różnica w odczuciu użytkownika jest kolosalna: zamiast 13,7 sekundy patrzenia na kręcący się wskaźnik ładowania przy każdym kolejnym pytaniu do dokumentu, odpowiedź na `Qwen3-14B` zaczyna się pojawiać po **0,3 sekundy** — a na `Qwen3-4B` po **0,1 sekundy**!

## 5. Rzeczywiste pomiary: Speculative Decoding (PRO 14B i 32B) i ważna pułapka

### Pobranie modelu *draft* i uruchomienie `llama-server`

Do Speculative Decoding pobieramy malutki model z dokładnie tej samej rodziny `Qwen3` (`Qwen/Qwen3-0.6B-GGUF`, plik `Qwen3-0.6B-Q8_0.gguf`, **609 MiB**, licencja **Apache 2.0**, wymagane < 1 GiB RAM):

```console
# pobranie draftu (609 MiB) do cache HF
llama-cli -hf Qwen/Qwen3-0.6B-GGUF:Q8_0 -p "OK" -n 1 --no-display-prompt
```

> **Krytyczna uwaga dla `llama-cpp 1.1.1`:** starsze flagi `--draft-max` i `--draft-min` zostały usunięte, a samo podanie `--spec-draft-model` bez `--spec-type draft-simple` ładuje plik draftu do pamięci, ale **nie aktywuje dekodowania spekulatywnego** (daje 0% przyspieszenia!). W `llama-cpp 1.1.1` musisz podać jawnie **`--spec-type draft-simple`** wraz z `--spec-draft-model` oraz `--spec-draft-n-max`.

Uruchomienie serwera dla `Qwen3-32B-Q4_K_M` (18,40 GiB) + `Qwen3-0.6B-Q8_0` (0,61 GiB, łącznie ~19,5 GiB w RAM — tylko profil `pro`!):

```console
# terminal 1 (katalog: 03-ekosystem-i-optymalizacja, wewnątrz nix-shell)
M32=$(ls ~/.cache/huggingface/hub/models--Qwen--Qwen3-32B-GGUF/snapshots/*/Qwen3-32B-Q4_K_M.gguf)
DRAFT=$(ls ~/.cache/huggingface/hub/models--Qwen--Qwen3-0.6B-GGUF/snapshots/*/Qwen3-0.6B-Q8_0.gguf)

llama-server -m "$M32" \
  --spec-type draft-simple \
  --spec-draft-model "$DRAFT" \
  --spec-draft-n-max 8 \
  --host 127.0.0.1 --port 8080 -c 4096 -np 1
```

```console
# terminal 2 (katalog: 03-ekosystem-i-optymalizacja/code/03-optymalizacja-latencji)
go run . -tryb speculative -model Qwen3-32B -proby 3
```

### Zmierzone wyniki Speculative Decoding (3 próby, `max_tokens=180`, Apple M4 Pro)

| Model docelowy | Zadanie | Bazowo (bez draftu) | Ze Speculative (`0.6B-Q8_0`, `n_max=8`) | Akceptacja draftu (`mean len`) | Efekt netto |
|---|---|---:|---:|---:|---:|
| **`Qwen3-14B-Q4_K_M`** | **Kod Go + JSON** | `27,0 tok/s` (`7,05–7,06 s`) | **`33,1–33,7 tok/s`** (`5,72–5,83 s`) | `44,6%` (`4,56` tok) | **`+24%` (`1,24×` szybciej)** |
| **`Qwen3-14B-Q4_K_M`** | **Proza techniczna PL** | `26,7–27,1 tok/s` (`5,58–5,65 s`) | `17,5–17,8 tok/s` (`8,27–8,39 s`) | `17,6%` (`2,41` tok) | **`−34%` (wolniej!)** |
| **`Qwen3-32B-Q4_K_M`** | **Kod Go + JSON** | `12,1–12,2 tok/s` (`15,61–15,78 s`) | **`19,1 tok/s`** (`10,32–10,35 s`) | `47,6%` (`4,71` tok) | **`+57%` (`1,57×` szybciej)** |
| **`Qwen3-32B-Q4_K_M`** | **Proza techniczna PL** | `12,2 tok/s` (`14,44–14,46 s`) | `8,8 tok/s` (`20,97 s`) | `14,9%` (`2,16` tok) | **`−28%` (wolniej!)** |

Spójrz na tę tabelę — to najlepszy dowód, dlaczego w inżynierii AI **zawsze mierzy się na własnym typie zadań zamiast ufać ogólnym hasłom**:

1. **Na kodzie Go i JSON Speculative Decoding działa znakomicie:** na `Qwen3-32B` czas generowania 180 tokenów spadł z **`15,7 s` do `10,3 s`** (**`1,57×` szybciej**, z `12,2` do `19,1 tok/s`), a na `Qwen3-14B` z `7,05 s` do `5,77 s` (**`1,24×` szybciej**). Pierwszy token draftu był akceptowany aż w **82–83%** przypadków (`mean len = 4,71`).
2. **Na swobodnej prozie po polsku ta sama konfiguracja spowolniła oba modele o 28–34%!** Dlaczego? Malutki `Qwen3-0.6B` jest znacznie słabszy w polskiej fleksji i doborze słów niż `14B`/`32B`, więc akceptacja spadła do `14,9–17,6%` (`mean len = 2,16–2,41`). Przy agresywnym `--spec-draft-n-max 8` model draft tracił ok. 40 ms na generowanie 8 propozycji, z których średnio prawie 7 lądowało w koszu.
3. **Co z tym zrobić w produkcji?**
   - Włączaj `draft-simple` z `n_max=6–8` dla zadań o wysokiej przewidywalności składniowej: **generowanie kodu, JSON, SQL, refaktoryzacja, ekstrakcja pól**.
   - Dla zadań mieszanych (w tym tekstów po polsku) **zmniejsz `--spec-draft-n-max` do `3–4`** lub ustaw próg pewności `--spec-draft-p-min 0.5` (draft przestaje zgadywać kolejne tokeny, gdy sam nie jest pewien), albo przy zadaniach typu edycja/podsumowanie długiego tekstu wypróbuj bezmodelowy tryb **`--spec-type ngram-simple`** (kopiuje n-gramy bezpośrednio z promptu bez narzutu drugiego modelu!).
   - Na profilu **`neo` (8 GB)** z modelem `1.5B–4B` zysk ze Speculative Decoding jest zazwyczaj znikomy lub ujemny (stosunek rozmiarów `4B` do `0.6B` jest za mały, a dodatkowy model `0.6B` zabiera cenny RAM) — na NEO główną dźwignią optymalizacji latencji jest **Prefix Caching** oraz wyłączanie zbędnego trybu `<think>`.

## Ćwiczenia

1. **Zniszczenie Prefix Cache jedną linijką.** W `03-optymalizacja-latencji/main.go` (w funkcji `uruchomPrefixCache`) dopisz w treści wiadomości `system` zmienny licznik zapytania na samym początku, np. `fmt.Sprintf("Zapytanie #%d\n\n%s", i+1, dokument)`. Uruchom test ponownie i zmierz TTFT zapytań 2–4. Następnie przywróć pierwotny kod (albo przenieś numer zapytania do wiadomości `user`). Ile razy wolniejszy był wariant ze zmiennym prefiksem?
2. **Strojenie `--spec-draft-n-max` i `--spec-draft-p-min` na prozie polskiej (profil PRO).** Uruchom `llama-server` z `Qwen3-32B-Q4_K_M` + `Qwen3-0.6B-Q8_0`, ale zamiast `--spec-draft-n-max 8` użyj `--spec-draft-n-max 3 --spec-draft-p-min 0.6`. Sprawdź w naszym benchmarku (`go run . -tryb speculative`), czy regresja na polskiej prozie znika albo zamienia się w niewielki zysk i jak zachowuje się kod Go.
3. **Analiza budżetu RAM przy Prefix Caching dla wielu użytkowników.** Masz serwer z `Qwen3-4B-Q4_K_M` i `-c 8192` z jednym slotem (`-np 1`), obsługujący na zmianę dwóch klientów z zupełnie innymi 3 000-tokenowymi dokumentami (A, B, A, B...). Co dzieje się z trafieniami w Prefix Cache przy `-np 1` i jak zachowa się serwer, gdy zwiększysz liczbę slotów do `-np 2` (zgodnie z matematyką KV Cache z Modułu 2)?

<details><summary>Rozwiązania referencyjne</summary>

1. **Obserwacja:** umieszczenie zmiennego `Zapytanie #2`, `#3`, `#4` na początku wiadomości `system` powoduje natychmiastowe **0% trafień w Prefix Cache** — każde z czterech zapytań wykonuje pełny zimny *prefill* (~`4,2 s` na `Qwen3-4B` lub ~`13,7 s` na `Qwen3-14B`), czyli **~40× wolniej** niż z niezmiennym prefiksem.
2. **Mechanizm strojenia:** zmniejszenie `n_max` do `3` skraca koszt fazy draftu z ~40 ms do ~15 ms, a ustawienie `--spec-draft-p-min 0.6` przerywa generowanie kolejnych kandydatów draftu, gdy mikro-model ma niską pewność (co często zachodzi przy wolnej prozie polskiej). Eliminuje to większość marnowanej pracy na odrzucanych tokenach, przy zachowaniu przyspieszenia na przewidywalnych fragmentach kodu.
3. **Analiza slotów KV (`-np`):** przy `-np 1` naprzemienne zapytania A → B → A → B powodują ciągłe wypychanie (*thrashing*) aktywnego slotu KV, chyba że serwer zapisze stan do dodatkowego bufora `--cache-ram` (w `llama-server 1.1.1` domyślnie włączonego z `--cache-idle-slots`, o ile wystarczy pamięci). Zwiększenie liczby slotów do `-np 2` (z `-c 16384`, po `8192` na slot) pozwala trzymać oba prefiksy aktywne równolegle i dopasowywać zapytania po podobieństwie LCP, kosztem podwojenia pamięci KV Cache (dla `Qwen3-4B` dodatkowe `~1,13 GiB` w `f16` lub `~0,56 GiB` w `q8_0`).

</details>

## Ściągawka

| Technika | Co przyspiesza? | Kiedy włączać? | Najczęstsza pułapka |
|---|---|---|---|
| **Prefix Caching** (`cache_prompt: true`) | **TTFT** (`39–44×` szybciej w naszych pomiarach) | Niemal zawsze: RAG, długie prompty systemowe, wieloturowy czat (NEO i PRO) | Zmienny timestamp lub `request_id` na początku promptu systemowego |
| **Speculative Decoding** (`--spec-type draft-simple`) | **`tok/s` (*decode*)** (`1,24–1,57×` szybciej w kodzie/JSON) | Profil PRO (`14B–32B`) dla kodu, JSON, SQL, refaktoryzacji z draftem z tej samej rodziny (`0.6B`) | Brak `--spec-type draft-simple` (0% efektu) albo zbyt duże `n_max` dla wolnej polskiej prozy (regresja!) |

## Podsumowanie

1. **Prefix Caching** na wspólnym 9 231-znakowym regulaminie skrócił TTFT **`39,2×`** na `Qwen3-4B` (`4,23 s → 105–109 ms`) i **`43,9×`** na `Qwen3-14B` (`13,68 s → 308–312 ms`) — pod warunkiem trzymania niezmiennego tekstu na początku promptu.
2. **Speculative Decoding** (`--spec-type draft-simple` z `Qwen3-0.6B-Q8_0`) przyspieszył generowanie kodu Go + JSON o **`1,57×`** na `Qwen3-32B` (`12,2 → 19,1 tok/s`) i o **`1,24×`** na `Qwen3-14B` (`27,0 → 33,4 tok/s`) bez utraty jakości.
3. Na swobodnej prozie po polsku ta sama agresywna konfiguracja (`n_max=8`) spowodowała regresję **`−28%` do `−34%`** z powodu niskiej akceptacji draftu (`14,9–17,6%`) — dlatego Speculative Decoding zawsze weryfikuj na własnym rozkładzie promptów.
4. Kończąc Moduł 3, masz pełną mapę modeli Commercial-Safe, silników inferencji i optymalizacji szybkości. W **Module 4** sprawisz, że lokalny model stanie się przewidywalnym, bezpiecznym komponentem oprogramowania: z gwarancją poprawnego JSON (Structured Outputs), wywoływaniem narzędzi (MCP) oraz lokalną ochroną przed Prompt Injection i wyciekiem danych osobowych (PII).

<!-- nawigacja -->

---

**Poprzednia lekcja:** [2. Silniki inferencji: `llama.cpp`, Ollama, MLX i vLLM](02-silniki-inferencji.md) · **Następny moduł:** [Moduł 4: Inżynieria wyjścia, Tool Use i Bezpieczeństwo](../04-inzynieria-wyjscia-i-bezpieczenstwo/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
