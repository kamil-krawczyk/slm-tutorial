// plik: 02-structured-outputs/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// Faktura to sztywna struktura biznesowa wyodrębniana z nieustrukturyzowanego tekstu.
type Faktura struct {
	Numer      string  `json:"numer"`
	Data       string  `json:"data"`
	Sprzedawca string  `json:"sprzedawca"`
	NIP        string  `json:"nip"`
	NettoPLN   float64 `json:"netto_pln"`
	VatPLN     float64 `json:"vat_pln"`
	BruttoPLN  float64 `json:"brutto_pln"`
	Kategoria  string  `json:"kategoria"`
}

var (
	wzórDaty = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	wzórNIP  = regexp.MustCompile(`^\d{10}$`)
)

// WalidujFakture sprawdza reguły biznesowe, których nie gwarantuje sam schemat JSON:
// format daty, 10 cyfr NIP, dodatnie kwoty oraz spójność netto + VAT = brutto.
func WalidujFakture(f Faktura) []string {
	var bledy []string
	if strings.TrimSpace(f.Numer) == "" {
		bledy = append(bledy, "brak numeru faktury")
	}
	if !wzórDaty.MatchString(f.Data) {
		bledy = append(bledy, fmt.Sprintf("niepoprawny format daty %q (wymagany YYYY-MM-DD)", f.Data))
	}
	cyfryNIP := strings.ReplaceAll(strings.ReplaceAll(f.NIP, "-", ""), " ", "")
	if !wzórNIP.MatchString(cyfryNIP) {
		bledy = append(bledy, fmt.Sprintf("niepoprawny NIP %q (wymagane 10 cyfr)", f.NIP))
	}
	if f.NettoPLN <= 0 || f.BruttoPLN <= 0 || f.VatPLN < 0 {
		bledy = append(bledy, "kwoty netto i brutto muszą być dodatnie, a VAT nieujemny")
	}
	if math.Abs((f.NettoPLN+f.VatPLN)-f.BruttoPLN) > 0.02 {
		bledy = append(bledy, fmt.Sprintf("niespójna suma: %.2f + %.2f != %.2f", f.NettoPLN, f.VatPLN, f.BruttoPLN))
	}
	return bledy
}

// SchematFaktury zwraca definicję JSON Schema wymuszaną na poziomie samplera w llama-server.
func SchematFaktury() map[string]any {
	return map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "faktura",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"numer", "data", "sprzedawca", "nip", "netto_pln", "vat_pln", "brutto_pln", "kategoria"},
				"properties": map[string]any{
					"numer":      map[string]any{"type": "string"},
					"data":       map[string]any{"type": "string", "pattern": `^\d{4}-\d{2}-\d{2}$`},
					"sprzedawca": map[string]any{"type": "string"},
					"nip":        map[string]any{"type": "string", "pattern": `^\d{10}$`},
					"netto_pln":  map[string]any{"type": "number"},
					"vat_pln":    map[string]any{"type": "number"},
					"brutto_pln": map[string]any{"type": "number"},
					"kategoria":  map[string]any{"type": "string", "enum": []string{"IT", "BIURO", "TRANSPORT", "USLUGI"}},
				},
			},
		},
	}
}

type zadanieJSON struct {
	Model              string         `json:"model"`
	Messages           []map[string]string `json:"messages"`
	Temperature        float64        `json:"temperature"`
	Seed               int            `json:"seed"`
	MaxTokens          int            `json:"max_tokens"`
	ResponseFormat     map[string]any `json:"response_format,omitempty"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type odpowiedzJSON struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// WyodrebnijFakture wysyła tekst do serwera ze sztywnym JSON Schema i dekoduje wynik do Faktura.
func WyodrebnijFakture(ctx context.Context, klient *http.Client, url, model, tekst string, maxTok int) (Faktura, string, string, error) {
	cialo, err := json.Marshal(zadanieJSON{
		Model: model,
		Messages: []map[string]string{
			{"role": "system", "content": "Wyodrębnij dane faktury z podanego maila do JSON. NIP zapisz jako 10 cyfr bez myślników. Datę zapisz jako YYYY-MM-DD."},
			{"role": "user", "content": tekst},
		},
		Temperature:        0,
		Seed:               42,
		MaxTokens:          maxTok,
		ResponseFormat:     SchematFaktury(),
		ChatTemplateKwargs: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return Faktura{}, "", "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return Faktura{}, "", "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := klient.Do(req)
	if err != nil {
		return Faktura{}, "", "", fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return Faktura{}, "", "", err
	}
	if resp.StatusCode != http.StatusOK {
		return Faktura{}, "", "", fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var odp odpowiedzJSON
	if err := json.Unmarshal(dane, &odp); err != nil {
		return Faktura{}, "", "", err
	}
	if len(odp.Choices) == 0 {
		return Faktura{}, "", "", fmt.Errorf("brak choices w odpowiedzi")
	}

	surowy := strings.TrimSpace(odp.Choices[0].Message.Content)
	finish := odp.Choices[0].FinishReason

	// Krytyczna kontrola: nawet z gramatyką JSON Schema ucięcie przez max_tokens psuje JSON!
	if finish == "length" {
		return Faktura{}, surowy, finish, fmt.Errorf("odpowiedź ucięta przez limit max_tokens (finish_reason=length)")
	}

	var f Faktura
	if err := json.Unmarshal([]byte(surowy), &f); err != nil {
		return Faktura{}, surowy, finish, fmt.Errorf("błąd dekodowania JSON: %w", err)
	}
	return f, surowy, finish, nil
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

	dokumenty := []struct {
		nazwa string
		tekst string
	}{
		{
			nazwa: "Mail z fakturą IT (poprawny)",
			tekst: "Cześć, przesyłam rozliczenie za hosting serwerów. Faktura nr FV/2026/04/112 wystawiona 14 kwietnia 2026 przez Chmura Lokalna Sp. z o.o. (NIP 521-304-98-12). Kwota netto 2000,00 zł, VAT 23% wynosi 460,00 zł, razem do zapłaty 2460,00 zł.",
		},
		{
			nazwa: "Notatka z błędną arytmetyką w źródle",
			tekst: "Faktura FV/2026/04/205 z dnia 2026-04-18 od Kurier Szybki S.A., NIP 7792014455, usługa przewozu paczek. Netto: 500 PLN, VAT: 115 PLN, do zapłaty wpisano błędnie 650 PLN.",
		},
	}

	klient := &http.Client{Timeout: 60 * time.Second}
	ctx := context.Background()

	fmt.Printf("=== 1. Ekstrakcja przez JSON Schema (model: %s) ===\n", model)
	for _, dok := range dokumenty {
		f, surowy, finish, err := WyodrebnijFakture(ctx, klient, url, model, dok.tekst, 256)
		fmt.Printf("\n[%s] finish_reason=%s\n", dok.nazwa, finish)
		if err != nil {
			fmt.Printf("  BŁĄD: %v\n  Surowy: %s\n", err, surowy)
			continue
		}
		fmt.Printf("  JSON: %s\n", surowy)
		if bledy := WalidujFakture(f); len(bledy) > 0 {
			fmt.Printf("  WALIDACJA BIZNESOWA: ODRZUCONO (%s)\n", strings.Join(bledy, "; "))
		} else {
			fmt.Printf("  WALIDACJA BIZNESOWA: OK (FV=%s, NIP=%s, brutto=%.2f PLN, kat=%s)\n",
				f.Numer, f.NIP, f.BruttoPLN, f.Kategoria)
		}
	}

	fmt.Printf("\n=== 2. Przypadek brzegowy: JSON Schema + zbyt niski max_tokens=24 ===\n")
	_, surowy, finish, err := WyodrebnijFakture(ctx, klient, url, model, dokumenty[0].tekst, 24)
	fmt.Printf("  finish_reason=%s | err=%v\n  Ucięty bufor: %s\n", finish, err, surowy)
}
