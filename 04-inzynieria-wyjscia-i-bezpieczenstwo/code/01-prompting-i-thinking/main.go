// plik: 01-prompting-i-thinking/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type wiadomosc struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type zadanieChat struct {
	Model              string         `json:"model"`
	Messages           []wiadomosc    `json:"messages"`
	Temperature        float64        `json:"temperature"`
	Seed               int            `json:"seed"`
	MaxTokens          int            `json:"max_tokens"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type odpowiedzChat struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// WynikWywolania zbiera treść odpowiedzi, reasoning oraz metryki czasu i tokenów.
type WynikWywolania struct {
	Tresc        string
	Reasoning    string
	FinishReason string
	TokWejscia   int
	TokWyjscia   int
	Czas         time.Duration
}

// PrzypadekKlasyfikacji to pojedyncze zgłoszenie testowe z oczekiwaną etykietą.
type PrzypadekKlasyfikacji struct {
	Tekst      string
	Oczekiwana string
}

// WyciagnijEtykiete normalizuje odpowiedź modelu do jednej z dozwolonych klas.
func WyciagnijEtykiete(odp string) string {
	g := strings.ToUpper(strings.TrimSpace(odp))
	dozwolone := []string{"FAKTURA", "AWARIA", "REKLAMACJA", "INNE"}
	for _, klasa := range dozwolone {
		if g == klasa {
			return klasa
		}
	}
	for _, klasa := range dozwolone {
		if strings.Contains(g, klasa) {
			return klasa
		}
	}
	return "NIEPOPRAWNY_FORMAT"
}

// WyslijChat wysyła pojedyncze żądanie do /v1/chat/completions z kontrolą trybu myślenia.
func WyslijChat(ctx context.Context, klient *http.Client, url, model string, wiadomosci []wiadomosc, maxTok int, thinking bool) (WynikWywolania, error) {
	// Dla trybu thinking w Qwen3 temperatura 0 (greedy) sprzyja zapętlaniu <think>;
	// zgodnie z kartą modelu przy włączonym myśleniu stosujemy temperature=0.6.
	temp := 0.0
	if thinking {
		temp = 0.6
	}
	cialo, err := json.Marshal(zadanieChat{
		Model:              model,
		Messages:           wiadomosci,
		Temperature:        temp,
		Seed:               42,
		MaxTokens:          maxTok,
		ChatTemplateKwargs: map[string]any{"enable_thinking": thinking},
	})
	if err != nil {
		return WynikWywolania{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return WynikWywolania{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := klient.Do(req)
	if err != nil {
		return WynikWywolania{}, fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return WynikWywolania{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return WynikWywolania{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var odp odpowiedzChat
	if err := json.Unmarshal(dane, &odp); err != nil {
		return WynikWywolania{}, fmt.Errorf("błąd dekodowania JSON: %w", err)
	}
	if len(odp.Choices) == 0 {
		return WynikWywolania{}, fmt.Errorf("pusta lista choices w odpowiedzi")
	}

	c := odp.Choices[0]
	return WynikWywolania{
		Tresc:        strings.TrimSpace(c.Message.Content),
		Reasoning:    strings.TrimSpace(c.Message.ReasoningContent),
		FinishReason: c.FinishReason,
		TokWejscia:   odp.Usage.PromptTokens,
		TokWyjscia:   odp.Usage.CompletionTokens,
		Czas:         time.Since(start),
	}, nil
}

func testKlasyfikacji(ctx context.Context, klient *http.Client, url, model string) error {
	przypadki := []PrzypadekKlasyfikacji{
		{Tekst: "Proszę o korektę danych nabywcy na FV/2026/118, błędny NIP.", Oczekiwana: "FAKTURA"},
		{Tekst: "Od 9:00 nie działa logowanie przez SSO, zwraca błąd 502.", Oczekiwana: "AWARIA"},
		{Tekst: "Przesyłka dotarła z pękniętą obudową, żądam wymiany towaru.", Oczekiwana: "REKLAMACJA"},
		{Tekst: "Kiedy planujecie otwarcie biura w Gdańsku?", Oczekiwana: "INNE"},
		{Tekst: "Nie mogę pobrać duplikatu dokumentu księgowego za marzec.", Oczekiwana: "FAKTURA"},
		{Tekst: "Usługa działa, ale naliczono podwójną opłatę i proszę o zwrot.", Oczekiwana: "REKLAMACJA"},
	}

	// 1. Prompt opisowy zero-shot (często rozwlekły w małych modelach).
	systemZeroShot := "Jesteś pomocnym konsultantem obsługi klienta. Przeczytaj zgłoszenie i przypisz je do właściwej kategorii: FAKTURA, AWARIA, REKLAMACJA albo INNE."

	// 2. Prompt skondensowany z przykładami few-shot (konkretny wzorzec dla SLM).
	systemFewShot := strings.Join([]string{
		"Klasyfikujesz zgłoszenia do dokładnie jednej etykiety: FAKTURA, AWARIA, REKLAMACJA, INNE.",
		"Zwróć wyłącznie samo słowo etykiety bez kropki ani komentarza.",
		"Przykłady:",
		"Zgłoszenie: Brakuje pozycji VAT na dokumencie nr 44. -> FAKTURA",
		"Zgłoszenie: Aplikacja zawiesza się przy eksporcie PDF. -> AWARIA",
		"Zgłoszenie: Produkt jest porysowany, chcę zwrot pieniędzy. -> REKLAMACJA",
		"Zgłoszenie: Jakie są godziny pracy infolinii? -> INNE",
	}, "\n")

	uruchomWariant := func(nazwa, system string, thinking bool, maxTok int) error {
		trafienia := 0
		dokladnyFormat := 0
		var sumaCzas time.Duration
		sumaTok := 0
		for _, p := range przypadki {
			w, err := WyslijChat(ctx, klient, url, model, []wiadomosc{
				{Role: "system", Content: system},
				{Role: "user", Content: "Zgłoszenie: " + p.Tekst},
			}, maxTok, thinking)
			if err != nil {
				return err
			}
			sumaCzas += w.Czas
			sumaTok += w.TokWyjscia
			etykieta := WyciagnijEtykiete(w.Tresc)
			if etykieta == p.Oczekiwana {
				trafienia++
			}
			if strings.TrimSpace(w.Tresc) == p.Oczekiwana {
				dokladnyFormat++
			}
		}
		fmt.Printf("%-34s | trafność %d/%d | czysty format %d/%d | tok_wyj=%4d | czas=%v\n",
			nazwa, trafienia, len(przypadki), dokladnyFormat, len(przypadki), sumaTok, sumaCzas.Round(time.Millisecond))
		return nil
	}

	fmt.Printf("=== Eksperyment 1: Klasyfikacja 6 zgłoszeń (model: %s) ===\n", model)
	if err := uruchomWariant("Zero-shot (thinking=false)", systemZeroShot, false, 64); err != nil {
		return err
	}
	if err := uruchomWariant("Few-shot  (thinking=false)", systemFewShot, false, 16); err != nil {
		return err
	}
	if err := uruchomWariant("Few-shot  (thinking=true, 512)", systemFewShot, true, 512); err != nil {
		return err
	}
	return nil
}

func testBudzetuMyslenia(ctx context.Context, klient *http.Client, url, model string) error {
	// Zadanie wieloetapowe z pułapką arytmetyczno-logiczną.
	pytanie := "Firma ma 3 serwery. Każdy przetwarza 120 zapytań na minutę. W nocy jeden serwer jest wyłączany, a pozostałe zwalniają o 25% przez kopie zapasowe. Ile zapytań obsłuży cały system w 10 minut w nocy? Podaj na końcu samą liczbę całkowitą."

	fmt.Printf("\n=== Eksperyment 2: Thinking Budget na zadaniu wieloetapowym (oczekiwane: 1800) ===\n")
	warianty := []struct {
		nazwa    string
		thinking bool
		maxTok   int
	}{
		{"thinking=false (max=256)", false, 256},
		{"thinking=true  (max=192 — za mały budżet)", true, 192},
		{"thinking=true  (max=1024 — pełny budżet)", true, 1024},
	}

	for _, war := range warianty {
		w, err := WyslijChat(ctx, klient, url, model, []wiadomosc{
			{Role: "user", Content: pytanie},
		}, war.maxTok, war.thinking)
		if err != nil {
			return err
		}
		trescSkrot := strings.ReplaceAll(w.Tresc, "\n", " ")
		if len([]rune(trescSkrot)) > 75 {
			trescSkrot = string([]rune(trescSkrot)[:75]) + "..."
		}
		if trescSkrot == "" {
			trescSkrot = "(PUSTE content — ucięto w fazie <think>!)"
		}
		fmt.Printf("%-42s | finish=%-6s | tok=%4d | %6v | %s\n",
			war.nazwa, w.FinishReason, w.TokWyjscia, w.Czas.Round(time.Millisecond), trescSkrot)
	}
	return nil
}

func main() {
	urlFlag := flag.String("url", "", "adres serwera (domyślnie SLM_URL lub http://127.0.0.1:8080)")
	modelFlag := flag.String("model", "", "nazwa modelu")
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
		if strings.EqualFold(os.Getenv("SLM_PROFILE"), "pro") {
			model = "Qwen/Qwen3-14B-GGUF:Q4_K_M"
		} else {
			model = "Qwen/Qwen3-4B-GGUF:Q4_K_M"
		}
	}

	klient := &http.Client{Timeout: 120 * time.Second}
	ctx := context.Background()

	if err := testKlasyfikacji(ctx, klient, url, model); err != nil {
		fmt.Fprintf(os.Stderr, "błąd eksperymentu 1: %v\n", err)
		os.Exit(1)
	}
	if err := testBudzetuMyslenia(ctx, klient, url, model); err != nil {
		fmt.Fprintf(os.Stderr, "błąd eksperymentu 2: %v\n", err)
		os.Exit(1)
	}
}
