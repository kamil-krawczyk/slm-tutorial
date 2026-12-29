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
