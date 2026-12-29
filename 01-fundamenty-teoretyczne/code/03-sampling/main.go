// plik: 03-sampling/main.go
package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

// Kandydat to pojedynczy token z surowym wynikiem (logitem) i prawdopodobieństwem.
type Kandydat struct {
	Token string
	Logit float64
	Prob  float64
}

// ZastosujRepeatPenalty obniża logity tokenów, które już wystąpiły w tekście.
// Zgodnie z llama.cpp: dodatni logit dzielimy przez karę, a ujemny mnożymy,
// dzięki czemu szansa powtórzonego tokenu zawsze spada.
func ZastosujRepeatPenalty(we []Kandydat, powtorzone map[string]bool, kara float64) ([]Kandydat, error) {
	if kara <= 0 {
		return nil, fmt.Errorf("repeat_penalty musi być dodatnie, podano %.2f", kara)
	}
	wynik := slices.Clone(we)
	if kara == 1.0 || len(powtorzone) == 0 {
		return wynik, nil
	}
	for i := range wynik {
		if !powtorzone[wynik[i].Token] {
			continue
		}
		if wynik[i].Logit > 0 {
			wynik[i].Logit /= kara
		} else {
			wynik[i].Logit *= kara
		}
	}
	return wynik, nil
}

// Softmax zamienia logity na prawdopodobieństwa z uwzględnieniem temperatury.
// Temperatura 0 oznacza wybór zachłanny (greedy): 100% na token z najwyższym logitem.
func Softmax(we []Kandydat, temperatura float64) ([]Kandydat, error) {
	if len(we) == 0 {
		return nil, fmt.Errorf("pusta lista kandydatów")
	}
	if temperatura < 0 {
		return nil, fmt.Errorf("temperatura nie może być ujemna: %.2f", temperatura)
	}
	wynik := slices.Clone(we)
	if temperatura == 0 {
		najlepszy := 0
		for i := 1; i < len(wynik); i++ {
			if wynik[i].Logit > wynik[najlepszy].Logit {
				najlepszy = i
			}
		}
		for i := range wynik {
			wynik[i].Prob = 0
		}
		wynik[najlepszy].Prob = 1.0
		return wynik, nil
	}

	// Odejmujemy maksimum przed exp(), żeby uniknąć przepełnienia float64.
	maks := wynik[0].Logit / temperatura
	for i := 1; i < len(wynik); i++ {
		if v := wynik[i].Logit / temperatura; v > maks {
			maks = v
		}
	}
	suma := 0.0
	for i := range wynik {
		e := math.Exp(wynik[i].Logit/temperatura - maks)
		wynik[i].Prob = e
		suma += e
	}
	for i := range wynik {
		wynik[i].Prob /= suma
	}
	return wynik, nil
}

func sortujIRenormalizuj(we []Kandydat) []Kandydat {
	wynik := slices.Clone(we)
	slices.SortFunc(wynik, func(a, b Kandydat) int {
		return cmp.Compare(b.Prob, a.Prob)
	})
	suma := 0.0
	for _, k := range wynik {
		suma += k.Prob
	}
	if suma > 0 {
		for i := range wynik {
			wynik[i].Prob /= suma
		}
	}
	return wynik
}

// FiltrTopK zostawia k najbardziej prawdopodobnych tokenów i renormalizuje rozkład.
func FiltrTopK(we []Kandydat, k int) []Kandydat {
	posortowane := sortujIRenormalizuj(we)
	if k <= 0 || k >= len(posortowane) {
		return posortowane
	}
	return sortujIRenormalizuj(posortowane[:k])
}

// FiltrTopP (nucleus sampling) zostawia najmniejszy zbiór tokenów o łącznej szansie >= p.
func FiltrTopP(we []Kandydat, p float64) []Kandydat {
	posortowane := sortujIRenormalizuj(we)
	if p >= 1.0 || len(posortowane) == 0 {
		return posortowane
	}
	if p <= 0 {
		return sortujIRenormalizuj(posortowane[:1])
	}
	var wybrane []Kandydat
	suma := 0.0
	for _, k := range posortowane {
		wybrane = append(wybrane, k)
		suma += k.Prob
		if suma >= p {
			break
		}
	}
	return sortujIRenormalizuj(wybrane)
}

// FiltrMinP odrzuca tokeny o szansie mniejszej niż minP * p_max.
func FiltrMinP(we []Kandydat, minP float64) []Kandydat {
	posortowane := sortujIRenormalizuj(we)
	if minP <= 0 || len(posortowane) == 0 {
		return posortowane
	}
	prog := minP * posortowane[0].Prob
	var wybrane []Kandydat
	for _, k := range posortowane {
		if k.Prob >= prog {
			wybrane = append(wybrane, k)
		}
	}
	if len(wybrane) == 0 {
		wybrane = posortowane[:1]
	}
	return sortujIRenormalizuj(wybrane)
}

func wypiszRozklad(etykieta string, lista []Kandydat) {
	fmt.Printf("%-34s", etykieta+":")
	for _, k := range lista {
		fmt.Printf("  %-11s %5.1f%%", k.Token, k.Prob*100)
	}
	fmt.Println()
}

func uruchomDemo() error {
	// Przykładowe logity po fragmencie: "W fakturze brakuje numeru "
	bazowe := []Kandydat{
		{Token: "NIP", Logit: 4.2},
		{Token: "konta", Logit: 3.5},
		{Token: "zamówienia", Logit: 2.1},
		{Token: "telefonu", Logit: 0.8},
		{Token: "smoka", Logit: -1.5},
	}

	fmt.Println("Symulacja samplingu na 5 kandydatach (surowe logity: NIP=4.2, konta=3.5, zamówienia=2.1, telefonu=0.8, smoka=-1.5)")
	for _, t := range []float64{0.0, 0.2, 1.0, 1.5} {
		r, err := Softmax(bazowe, t)
		if err != nil {
			return err
		}
		wypiszRozklad(fmt.Sprintf("Softmax T=%.1f", t), r)
	}

	fmt.Println()
	r1, err := Softmax(bazowe, 1.0)
	if err != nil {
		return err
	}
	wypiszRozklad("T=1.0 -> top_k=3", FiltrTopK(r1, 3))
	wypiszRozklad("T=1.0 -> top_p=0.90", FiltrTopP(r1, 0.90))
	wypiszRozklad("T=1.0 -> min_p=0.05", FiltrMinP(r1, 0.05))

	fmt.Println()
	poKarze, err := ZastosujRepeatPenalty(bazowe, map[string]bool{"NIP": true}, 1.3)
	if err != nil {
		return err
	}
	rKara, err := Softmax(poKarze, 1.0)
	if err != nil {
		return err
	}
	wypiszRozklad("repeat_penalty=1.3 na 'NIP' (T=1)", rKara)
	return nil
}

type preset struct {
	Nazwa         string
	Temperature   float64
	TopK          int
	TopP          float64
	MinP          float64
	RepeatPenalty float64
	Proby         int
	StalySeed     bool
	SeedBazowy    int
}

type zadanieChat struct {
	Model              string         `json:"model"`
	Messages           []wiadomosc    `json:"messages"`
	Temperature        float64        `json:"temperature"`
	TopK               int            `json:"top_k"`
	TopP               float64        `json:"top_p"`
	MinP               float64        `json:"min_p"`
	RepeatPenalty      float64        `json:"repeat_penalty"`
	Seed               int            `json:"seed"`
	MaxTokens          int            `json:"max_tokens"`
	Logprobs           bool           `json:"logprobs,omitempty"`
	TopLogprobs        int            `json:"top_logprobs,omitempty"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type wiadomosc struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type wpisLogprob struct {
	Token   string  `json:"token"`
	Logprob float64 `json:"logprob"`
}

type odpowiedzChat struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Logprobs struct {
			Content []struct {
				Token       string        `json:"token"`
				Logprob     float64       `json:"logprob"`
				TopLogprobs []wpisLogprob `json:"top_logprobs"`
			} `json:"content"`
		} `json:"logprobs"`
	} `json:"choices"`
}

func wyslijZapytanie(ctx context.Context, klient *http.Client, url string, z zadanieChat) (odpowiedzChat, error) {
	cialo, err := json.Marshal(z)
	if err != nil {
		return odpowiedzChat{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return odpowiedzChat{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := klient.Do(req)
	if err != nil {
		return odpowiedzChat{}, fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return odpowiedzChat{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return odpowiedzChat{}, fmt.Errorf("serwer zwrócił status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp odpowiedzChat
	if err := json.Unmarshal(dane, &odp); err != nil {
		return odpowiedzChat{}, fmt.Errorf("błąd dekodowania odpowiedzi: %w", err)
	}
	if len(odp.Choices) == 0 {
		return odpowiedzChat{}, fmt.Errorf("pusta lista choices")
	}
	return odp, nil
}

func wczytajKonfiguracje() (string, string, string, error) {
	profil := strings.ToLower(strings.TrimSpace(os.Getenv("SLM_PROFILE")))
	if profil == "" {
		profil = "neo"
	}
	domyslne := map[string]string{
		"neo": "Qwen/Qwen3-4B-GGUF:Q4_K_M",
		"pro": "Qwen/Qwen3-14B-GGUF:Q4_K_M",
	}
	modelDom, ok := domyslne[profil]
	if !ok {
		return "", "", "", fmt.Errorf("nieznany SLM_PROFILE=%q (dozwolone: neo, pro)", profil)
	}
	url := strings.TrimSpace(os.Getenv("SLM_URL"))
	if url == "" {
		url = "http://127.0.0.1:8080"
	}
	model := strings.TrimSpace(os.Getenv("SLM_MODEL"))
	if model == "" {
		model = modelDom
	}
	return profil, url, model, nil
}

func uruchomSerwer(ctx context.Context) error {
	profil, url, model, err := wczytajKonfiguracje()
	if err != nil {
		return err
	}
	klient := &http.Client{Timeout: 60 * time.Second}
	prompt := "Napisz dokładnie dwa zdania opisu małej kawiarni ukrytej w starej kamienicy."

	presety := []preset{
		{Nazwa: "deterministyczny (T=0)", Temperature: 0.0, TopK: 1, TopP: 1.0, MinP: 0.0, RepeatPenalty: 1.0, Proby: 3, StalySeed: true, SeedBazowy: 42},
		{Nazwa: "zrownowazony (T=0.6, min_p=0.05)", Temperature: 0.6, TopK: 20, TopP: 0.95, MinP: 0.05, RepeatPenalty: 1.05, Proby: 3, StalySeed: false, SeedBazowy: 100},
		{Nazwa: "kreatywny (T=1.2, min_p=0.08)", Temperature: 1.2, TopK: 0, TopP: 1.0, MinP: 0.08, RepeatPenalty: 1.05, Proby: 3, StalySeed: false, SeedBazowy: 100},
		{Nazwa: "bez filtrow (T=2.0, min_p=0)", Temperature: 2.0, TopK: 0, TopP: 1.0, MinP: 0.0, RepeatPenalty: 1.0, Proby: 1, StalySeed: true, SeedBazowy: 7},
	}

	fmt.Printf("Profil: %s | Model: %s | Serwer: %s\n", profil, model, url)
	fmt.Printf("Prompt: %q\n", prompt)

	for _, pr := range presety {
		fmt.Printf("\n=== Preset: %s ===\n", pr.Nazwa)
		for i := 1; i <= pr.Proby; i++ {
			seed := pr.SeedBazowy
			if !pr.StalySeed {
				seed = pr.SeedBazowy + i
			}
			topLP := 0
			if i == 1 {
				topLP = 4
			}
			odp, err := wyslijZapytanie(ctx, klient, url, zadanieChat{
				Model:              model,
				Messages:           []wiadomosc{{Role: "user", Content: prompt}},
				Temperature:        pr.Temperature,
				TopK:               pr.TopK,
				TopP:               pr.TopP,
				MinP:               pr.MinP,
				RepeatPenalty:      pr.RepeatPenalty,
				Seed:               seed,
				MaxTokens:          80,
				Logprobs:           i == 1,
				TopLogprobs:        topLP,
				ChatTemplateKwargs: map[string]any{"enable_thinking": false},
			})
			if err != nil {
				return err
			}
			tekst := strings.ReplaceAll(strings.TrimSpace(odp.Choices[0].Message.Content), "\n", " ")
			fmt.Printf("  [próba %d, seed=%d] %s\n", i, seed, tekst)
			if i == 1 && len(odp.Choices[0].Logprobs.Content) > 0 {
				pierwszy := odp.Choices[0].Logprobs.Content[0]
				var czesci []string
				for _, tp := range pierwszy.TopLogprobs {
					czesci = append(czesci, fmt.Sprintf("%q=%.1f%%", tp.Token, math.Exp(tp.Logprob)*100))
				}
				fmt.Printf("    top-4 dla 1. tokenu: %s\n", strings.Join(czesci, ", "))
			}
		}
	}
	return nil
}

func uruchomTestJSONKara(ctx context.Context) error {
	profil, url, model, err := wczytajKonfiguracje()
	if err != nil {
		return err
	}
	klient := &http.Client{Timeout: 60 * time.Second}
	prompt := `Wygeneruj WYŁĄCZNIE poprawną tablicę JSON z 6 obiektami o identycznym schemacie: [{"id":1,"status":"ok","retry":false}, ...] dla id od 1 do 6. Bez żadnego tekstu przed ani po JSON.`

	fmt.Printf("Test wpływu repeat_penalty na JSON (profil: %s, model: %s)\n", profil, model)
	for _, kara := range []float64{1.0, 1.8} {
		odp, err := wyslijZapytanie(ctx, klient, url, zadanieChat{
			Model:              model,
			Messages:           []wiadomosc{{Role: "user", Content: prompt}},
			Temperature:        0.0,
			TopK:               1,
			TopP:               1.0,
			MinP:               0.0,
			RepeatPenalty:      kara,
			Seed:               42,
			MaxTokens:          180,
			ChatTemplateKwargs: map[string]any{"enable_thinking": false},
		})
		if err != nil {
			return err
		}
		surowy := strings.TrimSpace(odp.Choices[0].Message.Content)
		poprawny := json.Valid([]byte(surowy))
		fmt.Printf("\nrepeat_penalty=%.1f | poprawny JSON: %v\n%s\n", kara, poprawny, surowy)
	}
	return nil
}

func main() {
	tryb := flag.String("tryb", "demo", "tryb działania: demo | serwer | json-kara")
	flag.Parse()

	ctx := context.Background()
	var err error
	switch *tryb {
	case "demo":
		err = uruchomDemo()
	case "serwer":
		err = uruchomSerwer(ctx)
	case "json-kara":
		err = uruchomTestJSONKara(ctx)
	default:
		err = fmt.Errorf("nieznany tryb %q (dozwolone: demo, serwer, json-kara)", *tryb)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd: %v\n", err)
		os.Exit(1)
	}
}
