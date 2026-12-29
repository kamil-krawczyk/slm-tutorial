// plik: 01-vlm-ocr-faktura/main.go
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PozycjaFaktury reprezentuje pojedynczą linię odczytaną ze zdjęcia faktury/paragonu.
type PozycjaFaktury struct {
	Nazwa    string  `json:"nazwa"`
	Ilosc    int     `json:"ilosc"`
	BruttoPL float64 `json:"brutto_pln"`
}

// FakturaOCR to docelowy obiekt wyodrębniany ze zdjęcia przez lokalny model VLM + JSON Schema.
type FakturaOCR struct {
	Numer      string           `json:"numer"`
	Data       string           `json:"data"`
	Sprzedawca string           `json:"sprzedawca"`
	NIP        string           `json:"nip"`
	NettoPLN   float64          `json:"netto_pln"`
	VatPLN     float64          `json:"vat_pln"`
	BruttoPLN  float64          `json:"brutto_pln"`
	Pozycje    []PozycjaFaktury `json:"pozycje"`
}

// ZakodujObrazDataURL wczytuje plik PNG/JPEG i zamienia go na data URL (base64) dla API VLM.
func ZakodujObrazDataURL(sciezka string) (string, error) {
	dane, err := os.ReadFile(sciezka)
	if err != nil {
		return "", fmt.Errorf("odczyt obrazu %s: %w", sciezka, err)
	}
	if len(dane) == 0 {
		return "", fmt.Errorf("plik obrazu %s jest pusty", sciezka)
	}
	mime := "image/png"
	ext := strings.ToLower(filepath.Ext(sciezka))
	if ext == ".jpg" || ext == ".jpeg" {
		mime = "image/jpeg"
	} else if ext == ".webp" {
		mime = "image/webp"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(dane), nil
}

// WalidujFaktureOCR weryfikuje spójność sumy netto + VAT = brutto oraz sumy pozycji.
func WalidujFaktureOCR(f FakturaOCR) []string {
	var bledy []string
	if strings.TrimSpace(f.Numer) == "" {
		bledy = append(bledy, "brak numeru dokumentu")
	}
	if f.BruttoPLN <= 0 {
		bledy = append(bledy, "kwota brutto musi być dodatnia")
	}
	if math.Abs((f.NettoPLN+f.VatPLN)-f.BruttoPLN) > 0.05 {
		bledy = append(bledy, fmt.Sprintf("niespójna suma podatku: %.2f + %.2f != %.2f", f.NettoPLN, f.VatPLN, f.BruttoPLN))
	}
	if len(f.Pozycje) > 0 {
		sumaPoz := 0.0
		for _, p := range f.Pozycje {
			sumaPoz += p.BruttoPL
		}
		if math.Abs(sumaPoz-f.BruttoPLN) > 0.05 {
			bledy = append(bledy, fmt.Sprintf("suma pozycji (%.2f) różni się od kwoty brutto (%.2f)", sumaPoz, f.BruttoPLN))
		}
	}
	return bledy
}

func schematFakturyOCR() map[string]any {
	return map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "faktura_ocr",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"numer", "data", "sprzedawca", "nip", "netto_pln", "vat_pln", "brutto_pln", "pozycje"},
				"properties": map[string]any{
					"numer":      map[string]any{"type": "string"},
					"data":       map[string]any{"type": "string"},
					"sprzedawca": map[string]any{"type": "string"},
					"nip":        map[string]any{"type": "string"},
					"netto_pln":  map[string]any{"type": "number"},
					"vat_pln":    map[string]any{"type": "number"},
					"brutto_pln": map[string]any{"type": "number"},
					"pozycje": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"required":             []string{"nazwa", "ilosc", "brutto_pln"},
							"properties": map[string]any{
								"nazwa":      map[string]any{"type": "string"},
								"ilosc":      map[string]any{"type": "integer"},
								"brutto_pln": map[string]any{"type": "number"},
							},
						},
					},
				},
			},
		},
	}
}

// OdczytajFaktureZObrazu wysyła obraz zakodowany w base64 do lokalnego serwera VLM (llama-server).
func OdczytajFaktureZObrazu(ctx context.Context, klient *http.Client, url, model, dataURL string) (FakturaOCR, string, time.Duration, error) {
	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]any{
			{
				"role":    "system",
				"content": "Odczytaj dokładnie wszystkie dane z obrazu faktury do JSON. Kwoty podaj jako liczby dziesiętne (kropka zamiast przecinka). Nie zgaduj brakujących pól.",
			},
			{
				"role": "user",
				"content": []map[string]any{
					{"type": "text", "text": "Wyodrębnij dane tej faktury do schematu JSON."},
					{"type": "image_url", "image_url": map[string]string{"url": dataURL}},
				},
			},
		},
		"temperature":     0,
		"seed":            42,
		"max_tokens":      384,
		"response_format": schematFakturyOCR(),
	})
	if err != nil {
		return FakturaOCR{}, "", 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return FakturaOCR{}, "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := klient.Do(req)
	if err != nil {
		return FakturaOCR{}, "", 0, err
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return FakturaOCR{}, "", 0, err
	}
	czas := time.Since(start)
	if resp.StatusCode != http.StatusOK {
		return FakturaOCR{}, "", czas, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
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
		return FakturaOCR{}, "", czas, err
	}
	if len(odp.Choices) == 0 {
		return FakturaOCR{}, "", czas, fmt.Errorf("pusta lista choices")
	}
	if odp.Choices[0].FinishReason == "length" {
		return FakturaOCR{}, odp.Choices[0].Message.Content, czas, fmt.Errorf("odpowiedź VLM ucięta (finish_reason=length)")
	}
	surowy := strings.TrimSpace(odp.Choices[0].Message.Content)
	var f FakturaOCR
	if err := json.Unmarshal([]byte(surowy), &f); err != nil {
		return FakturaOCR{}, surowy, czas, fmt.Errorf("błąd dekodowania JSON: %w", err)
	}
	return f, surowy, czas, nil
}

// domyslnyModelDualTier dobiera model z SLM_MODEL lub SLM_PROFILE (domyslnie neo).
func domyslnyModelDualTier(modelNeo, modelPro string) string {
	if m := strings.TrimSpace(os.Getenv("SLM_MODEL")); m != "" {
		return m
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("SLM_PROFILE")), "pro") {
		return modelPro
	}
	return modelNeo
}

func main() {
	obraz := flag.String("obraz", "", "ścieżka do pliku PNG/JPG z fakturą lub paragonem")
	url := flag.String("url", "http://127.0.0.1:8084", "adres serwera VLM (llama-server z --mmproj)")
	model := flag.String("model", domyslnyModelDualTier("Qwen3-VL-4B-Instruct", "Qwen3-VL-8B-Instruct"), "nazwa modelu VLM (SLM_PROFILE/SLM_MODEL)")
	flag.Parse()

	if strings.TrimSpace(*obraz) == "" {
		fmt.Fprintln(os.Stderr, "użycie: go run . -obraz sciezka/do/faktury.png [-url http://127.0.0.1:8084]")
		os.Exit(1)
	}

	dataURL, err := ZakodujObrazDataURL(*obraz)
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd obrazu: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	klient := &http.Client{Timeout: 90 * time.Second}

	f, surowy, czas, err := OdczytajFaktureZObrazu(ctx, klient, *url, *model, dataURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd OCR VLM: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Czas przetwarzania VLM: %v\n", czas.Round(time.Millisecond))
	fmt.Printf("Surowy JSON:\n%s\n", surowy)
	if bledy := WalidujFaktureOCR(f); len(bledy) > 0 {
		fmt.Printf("Walidacja arytmetyczna: ODRZUCONO (%s)\n", strings.Join(bledy, "; "))
		os.Exit(2)
	}
	fmt.Printf("Walidacja arytmetyczna: OK (FV=%s | Sprzedawca=%s | Brutto=%.2f PLN | Pozycji=%d)\n",
		f.Numer, f.Sprzedawca, f.BruttoPLN, len(f.Pozycje))
}
