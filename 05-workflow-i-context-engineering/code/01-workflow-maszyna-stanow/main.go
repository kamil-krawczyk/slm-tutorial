// plik: 01-workflow-maszyna-stanow/main.go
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
	"regexp"
	"strings"
	"time"
)

// StanWorkflow opisuje deterministyczny stan maszyny przetwarzającej zgłoszenie klienta.
type StanWorkflow string

const (
	StanStart        StanWorkflow = "START"
	StanKlasyfikacja StanWorkflow = "KLASYFIKACJA"
	StanEkstrakcja   StanWorkflow = "EKSTRAKCJA"
	StanWalidacja    StanWorkflow = "WALIDACJA"
	StanGeneracja    StanWorkflow = "GENERACJA"
	StanGotowe       StanWorkflow = "GOTOWE"
	StanEskalacja    StanWorkflow = "ESKALACJA_DO_CZLOWIEKA"
)

// DaneZgloszenia to ustrukturyzowany rekord wyodrębniany w kroku EKSTRAKCJA.
type DaneZgloszenia struct {
	Kategoria   string  `json:"kategoria"`
	NrZamowienia string `json:"nr_zamowienia"`
	KwotaPLN    float64 `json:"kwota_pln"`
	Priorytet   string  `json:"priorytet"`
	Streszczenie string `json:"streszczenie"`
}

// WynikWorkflow zbiera ślad przejść stanów, liczbę prób naprawy oraz gotowy szkic odpowiedzi.
type WynikWorkflow struct {
	StanKoncowy   StanWorkflow
	SciezkaStanow []StanWorkflow
	ProbyNaprawy  int
	Dane          DaneZgloszenia
	SzkicOdp      string
	PowodBledow   []string
}

var wzorZamowienia = regexp.MustCompile(`^ZAM-\d{4}-\d{3,}$`)

// WalidujZgloszenie sprawdza twarde reguły biznesowe (deterministyczny krok WALIDACJA).
func WalidujZgloszenie(d DaneZgloszenia, oczekiwanaKat string) []string {
	var bledy []string
	if d.Kategoria != oczekiwanaKat {
		bledy = append(bledy, fmt.Sprintf("pole kategoria musi mieć wartość %q (otrzymano %q)", oczekiwanaKat, d.Kategoria))
	}
	if !wzorZamowienia.MatchString(d.NrZamowienia) {
		bledy = append(bledy, fmt.Sprintf("pole nr_zamowienia musi pasować do wzorca ZAM-RRRR-NNN (otrzymano %q)", d.NrZamowienia))
	}
	if d.Kategoria == "REKLAMACJA" && d.KwotaPLN <= 0 {
		bledy = append(bledy, "dla REKLAMACJI pole kwota_pln musi być większe od 0")
	}
	if d.KwotaPLN > 5000 && d.Priorytet != "WYSOKI" {
		bledy = append(bledy, fmt.Sprintf("dla kwoty %.2f PLN (> 5000 PLN) priorytet musi wynosić WYSOKI (otrzymano %q)", d.KwotaPLN, d.Priorytet))
	}
	if len([]rune(strings.TrimSpace(d.Streszczenie))) < 10 {
		bledy = append(bledy, "streszczenie musi mieć co najmniej 10 znaków")
	}
	return bledy
}

// KlientLLM abstrahuje wywołanie lokalnego serwera, umożliwiając deterministyczne testy jednostkowe.
type KlientLLM interface {
	Wykonaj(ctx context.Context, system, user string, responseFormat map[string]any, maxTok int) (string, error)
}

type klientHTTP struct {
	http  *http.Client
	url   string
	model string
}

func (k *klientHTTP) Wykonaj(ctx context.Context, system, user string, responseFormat map[string]any, maxTok int) (string, error) {
	payload := map[string]any{
		"model": k.model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           maxTok,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	}
	if responseFormat != nil {
		payload["response_format"] = responseFormat
	}
	cialo, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(k.url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := k.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return "", err
	}
	if len(odp.Choices) == 0 {
		return "", fmt.Errorf("brak choices w odpowiedzi")
	}
	if odp.Choices[0].FinishReason == "length" {
		return "", fmt.Errorf("ucięta odpowiedź (finish_reason=length)")
	}
	return strings.TrimSpace(odp.Choices[0].Message.Content), nil
}

func schematZgloszenia() map[string]any {
	return map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "dane_zgloszenia",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"kategoria", "nr_zamowienia", "kwota_pln", "priorytet", "streszczenie"},
				"properties": map[string]any{
					"kategoria":     map[string]any{"type": "string", "enum": []string{"REKLAMACJA", "FAKTURA", "AWARIA"}},
					"nr_zamowienia": map[string]any{"type": "string"},
					"kwota_pln":     map[string]any{"type": "number"},
					"priorytet":     map[string]any{"type": "string", "enum": []string{"NISKI", "SREDNI", "WYSOKI"}},
					"streszczenie":  map[string]any{"type": "string"},
				},
			},
		},
	}
}

func schematRoutera() map[string]any {
	return map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "routing",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"kategoria"},
				"properties": map[string]any{
					"kategoria": map[string]any{"type": "string", "enum": []string{"REKLAMACJA", "FAKTURA", "AWARIA"}},
				},
			},
		},
	}
}

// PrzetworzZgloszenie realizuje maszynę stanów:
// ROUTER -> EKSTRAKTOR -> WALIDATOR (z pętlą retry-with-error-feedback) -> GENERATOR.
func PrzetworzZgloszenie(ctx context.Context, llm KlientLLM, trescZgloszenia string, maksProb int) (WynikWorkflow, error) {
	wynik := WynikWorkflow{SciezkaStanow: []StanWorkflow{StanStart}}

	// Krok 1: ROUTER
	wynik.SciezkaStanow = append(wynik.SciezkaStanow, StanKlasyfikacja)
	surowyRouter, err := llm.Wykonaj(ctx,
		"Sklasyfikuj zgłoszenie klienta do jednej kategorii: REKLAMACJA (zwrot/uszkodzony towar), FAKTURA (dokument księgowy/NIP), AWARIA (błąd techniczny systemu).",
		trescZgloszenia, schematRoutera(), 32)
	if err != nil {
		wynik.StanKoncowy = StanEskalacja
		return wynik, fmt.Errorf("błąd routera: %w", err)
	}
	var rout struct {
		Kategoria string `json:"kategoria"`
	}
	if err := json.Unmarshal([]byte(surowyRouter), &rout); err != nil {
		wynik.StanKoncowy = StanEskalacja
		return wynik, fmt.Errorf("niepoprawny JSON routera: %w", err)
	}

	// Krok 2 i 3: EKSTRAKTOR -> WALIDATOR z pętlą samonaprawczą (retry with error feedback)
	informacjaZwrotna := ""
	poprawne := false
	for proba := 1; proba <= maksProb; proba++ {
		wynik.SciezkaStanow = append(wynik.SciezkaStanow, StanEkstrakcja)
		promptUser := "Zgłoszenie:\n" + trescZgloszenia
		if informacjaZwrotna != "" {
			wynik.ProbyNaprawy++
			promptUser += "\n\nPOPRZEDNIA PRÓBA ZAWIODŁA WALIDACJĘ. Popraw dokładnie poniższe błędy:\n" + informacjaZwrotna
		}

		surowyJSON, err := llm.Wykonaj(ctx,
			"Wyodrębnij pola zgłoszenia do JSON. Numer zamówienia zapisz w formacie ZAM-RRRR-NNN (np. ZAM-2026-412). Priorytet dobierz do pilności sprawy.",
			promptUser, schematZgloszenia(), 220)
		if err != nil {
			informacjaZwrotna = "Błąd techniczny generowania: " + err.Error()
			continue
		}

		wynik.SciezkaStanow = append(wynik.SciezkaStanow, StanWalidacja)
		var dane DaneZgloszenia
		if err := json.Unmarshal([]byte(surowyJSON), &dane); err != nil {
			informacjaZwrotna = "Niepoprawny JSON: " + err.Error()
			continue
		}

		bledy := WalidujZgloszenie(dane, rout.Kategoria)
		if len(bledy) == 0 {
			wynik.Dane = dane
			poprawne = true
			break
		}
		wynik.PowodBledow = bledy
		informacjaZwrotna = "- " + strings.Join(bledy, "\n- ")
	}

	if !poprawne {
		wynik.StanKoncowy = StanEskalacja
		wynik.SciezkaStanow = append(wynik.SciezkaStanow, StanEskalacja)
		return wynik, nil
	}

	// Krok 4: GENERATOR szkicu odpowiedzi na podstawie zweryfikowanych danych
	wynik.SciezkaStanow = append(wynik.SciezkaStanow, StanGeneracja)
	daneJSON, err := json.Marshal(wynik.Dane)
	if err != nil {
		return wynik, err
	}
	szkic, err := llm.Wykonaj(ctx,
		"Napisz zwięzły, uprzejmy szkic odpowiedzi do klienta (maksymalnie 3 zdania po polsku), potwierdzając numer zamówienia i priorytet ze zweryfikowanego rekordu JSON.",
		string(daneJSON), nil, 160)
	if err != nil {
		wynik.StanKoncowy = StanEskalacja
		return wynik, fmt.Errorf("błąd generatora odpowiedzi: %w", err)
	}

	wynik.SzkicOdp = szkic
	wynik.StanKoncowy = StanGotowe
	wynik.SciezkaStanow = append(wynik.SciezkaStanow, StanGotowe)
	return wynik, nil
}

func main() {
	urlFlag := flag.String("url", "", "adres llama-server (domyślnie SLM_URL lub http://127.0.0.1:8080)")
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

	llm := &klientHTTP{
		http:  &http.Client{Timeout: 60 * time.Second},
		url:   url,
		model: model,
	}

	zgloszenia := []struct {
		nazwa string
		tekst string
	}{
		{
			nazwa: "Reklamacja wysokiej wartości (wyzwala regułę priorytetu > 5000 PLN)",
			tekst: "Dzień dobry, zamówienie numer ZAM-2026-412 (serwer rackowy o wartości 7800 PLN) przyszło z uszkodzonym zasilaczem. Sprawa nie jest pilna, mogę poczekać na wymianę w przyszłym tygodniu, proszę o reklamację.",
		},
		{
			nazwa: "Faktura ze źle zapisanym numerem w tekście",
			tekst: "Proszę o duplikat faktury do zamówienia 2026/889 (kwota 450 PLN, nic pilnego). Z góry dziękuję.",
		},
	}

	ctx := context.Background()
	for _, z := range zgloszenia {
		fmt.Printf("=== %s ===\n", z.nazwa)
		w, err := PrzetworzZgloszenie(ctx, llm, z.tekst, 3)
		if err != nil {
			fmt.Fprintf(os.Stderr, "błąd krytyczny workflow: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Ścieżka stanów: %v\n", w.SciezkaStanow)
		fmt.Printf("  Stan końcowy:   %s (próby naprawy: %d)\n", w.StanKoncowy, w.ProbyNaprawy)
		if w.StanKoncowy == StanGotowe {
			fmt.Printf("  Zweryfikowane:  %+v\n", w.Dane)
			fmt.Printf("  Szkic odp.:     %s\n\n", w.SzkicOdp)
		} else {
			fmt.Printf("  Powód eskalacji: %v\n\n", w.PowodBledow)
		}
	}
}
