// plik: 01-scenopis-json/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ScenopisOdcinka to sztywny kontrakt JSON (Structured Output) sterujący całą fabryką wideo.
type ScenopisOdcinka struct {
	TytulOdcinka string  `json:"tytul_odcinka"`
	OpisYouTube  string  `json:"opis_youtube"`
	PomyslMiniat string  `json:"pomysl_miniatury"`
	Sceny        []Scena `json:"sceny"`
}

// Scena opisuje pojedynczy, niezależny segment filmu (audio + wizualizacja + animacja).
type Scena struct {
	ID             string   `json:"id"`
	Narration      string   `json:"narration"`
	Headline       string   `json:"headline"`
	BulletPoints   []string `json:"bullet_points"`
	VisualType     string   `json:"visual_type"`     // slide | diagram | illustration
	SvgOrPrompt    string   `json:"svg_or_prompt"`   // opis elementu SVG/Manim lub prompt FLUX
	AnimationStyle string   `json:"animation_style"` // fade | slide_up | ken_burns
}

// WalidujScenopis sprawdza twarde reguły biznesowe scenopisu przed uruchomieniem TTS i renderu.
func WalidujScenopis(s ScenopisOdcinka) error {
	if strings.TrimSpace(s.TytulOdcinka) == "" {
		return errors.New("brak tytułu odcinka")
	}
	if len(s.Sceny) < 2 || len(s.Sceny) > 12 {
		return fmt.Errorf("niepoprawna liczba scen: %d (wymagane 2..12)", len(s.Sceny))
	}
	dozwTyp := map[string]bool{"slide": true, "diagram": true, "illustration": true}
	dozwAnim := map[string]bool{"fade": true, "slide_up": true, "ken_burns": true}
	widzianeID := map[string]bool{}

	for i, sc := range s.Sceny {
		if strings.TrimSpace(sc.ID) == "" {
			return fmt.Errorf("scena #%d: puste ID", i+1)
		}
		if widzianeID[sc.ID] {
			return fmt.Errorf("zduplikowane ID sceny: %s", sc.ID)
		}
		widzianeID[sc.ID] = true

		if len(strings.Fields(sc.Narration)) < 5 {
			return fmt.Errorf("scena %s: narracja za krótka (< 5 słów)", sc.ID)
		}
		if strings.TrimSpace(sc.Headline) == "" {
			return fmt.Errorf("scena %s: pusty nagłówek (headline)", sc.ID)
		}
		if !dozwTyp[sc.VisualType] {
			return fmt.Errorf("scena %s: niedozwolony visual_type=%q", sc.ID, sc.VisualType)
		}
		if !dozwAnim[sc.AnimationStyle] {
			return fmt.Errorf("scena %s: niedozwolony animation_style=%q", sc.ID, sc.AnimationStyle)
		}
		if len(sc.BulletPoints) > 4 {
			return fmt.Errorf("scena %s: za dużo punktów na slajdzie (%d > 4)", sc.ID, len(sc.BulletPoints))
		}
	}
	return nil
}

// SchematJSONScenopisu zwraca ścisły JSON Schema (strict: true) dla llama-server.
func SchematJSONScenopisu() map[string]any {
	return map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "scenopis_odcinka_youtube",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"tytul_odcinka", "opis_youtube", "pomysl_miniatury", "sceny"},
				"properties": map[string]any{
					"tytul_odcinka":    map[string]any{"type": "string"},
					"opis_youtube":     map[string]any{"type": "string"},
					"pomysl_miniatury": map[string]any{"type": "string"},
					"sceny": map[string]any{
						"type":     "array",
						"minItems": 3,
						"maxItems": 6,
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"required": []string{
								"id", "narration", "headline", "bullet_points",
								"visual_type", "svg_or_prompt", "animation_style",
							},
							"properties": map[string]any{
								"id":              map[string]any{"type": "string"},
								"narration":       map[string]any{"type": "string"},
								"headline":        map[string]any{"type": "string"},
								"bullet_points":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 3},
								"visual_type":     map[string]any{"type": "string", "enum": []string{"slide", "diagram", "illustration"}},
								"svg_or_prompt":   map[string]any{"type": "string"},
								"animation_style": map[string]any{"type": "string", "enum": []string{"fade", "slide_up", "ken_burns"}},
							},
						},
					},
				},
			},
		},
	}
}

func generujScenopisSLM(ctx context.Context, url, model, temat string) (ScenopisOdcinka, error) {
	system := strings.Join([]string{
		"Jesteś reżyserem merytorycznych filmów edukacyjnych na YouTube po polsku.",
		"Wygeneruj dokładnie 3 zwięzłe, konkretne sceny (id: s01, s02, s03).",
		"Każda narracja ma mieć 12-22 słowa naturalnej polszczyzny (gotowej dla lektora TTS).",
		"Każdy slajd ma mieć krótki headline (max 5 słów) oraz 2-3 krótkie bullet_points.",
		"Zwróć wyłącznie poprawny JSON zgodny ze schematem.",
	}, "\n")

	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": "Temat i notatki odcinka: " + temat},
		},
		"temperature":          0.2,
		"seed":                 42,
		"max_tokens":           1200,
		"response_format":      SchematJSONScenopisu(),
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return ScenopisOdcinka{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return ScenopisOdcinka{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	klient := &http.Client{Timeout: 90 * time.Second}
	resp, err := klient.Do(req)
	if err != nil {
		return ScenopisOdcinka{}, err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return ScenopisOdcinka{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return ScenopisOdcinka{}, fmt.Errorf("llama-server HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var odp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return ScenopisOdcinka{}, err
	}
	if len(odp.Choices) == 0 {
		return ScenopisOdcinka{}, errors.New("pusta odpowiedź modelu")
	}
	var scenopis ScenopisOdcinka
	if err := json.Unmarshal([]byte(odp.Choices[0].Message.Content), &scenopis); err != nil {
		return ScenopisOdcinka{}, fmt.Errorf("błąd parsowania scenopisu JSON: %w", err)
	}
	if err := WalidujScenopis(scenopis); err != nil {
		return ScenopisOdcinka{}, err
	}
	return scenopis, nil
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
	slmURL := flag.String("slm-url", "http://127.0.0.1:8080", "adres lokalnego llama-server (Qwen3-4B / Qwen3-14B)")
	model := flag.String("model", domyslnyModelDualTier("Qwen3-4B", "Qwen3-14B"), "nazwa modelu SLM (SLM_PROFILE/SLM_MODEL)")
	temat := flag.String("temat", "Dlaczego małe modele językowe SLM działają prywatnie na laptopie: 1) brak wysyłki danych, 2) kwantyzacja Q4_K_M, 3) zero kosztów API.", "temat i notatki odcinka")
	wyjscie := flag.String("wyjscie", "/tmp/m14_studio/scenopis.json", "ścieżka wynikowego pliku scenopis.json")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	scenopis, err := generujScenopisSLM(ctx, *slmURL, *model, *temat)
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd generacji scenopisu: %v\n", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(*wyjscie), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	b, err := json.MarshalIndent(scenopis, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*wyjscie, b, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "zapis %s: %v\n", *wyjscie, err)
		os.Exit(1)
	}
	fmt.Printf("Wygenerowano poprawny scenopis (%d scen) -> %s\n", len(scenopis.Sceny), *wyjscie)
	fmt.Printf("Tytuł: %s\n", scenopis.TytulOdcinka)
	for _, sc := range scenopis.Sceny {
		fmt.Printf("  [%s] (%s/%s) %s — %q\n", sc.ID, sc.VisualType, sc.AnimationStyle, sc.Headline, sc.Narration)
	}
}
