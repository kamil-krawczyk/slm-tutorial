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
