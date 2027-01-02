---
id: 14-01-architektura-i-scenopis-json
title: "Architektura Fabryki Wideo YouTube (100% Free & Commercial-Safe) i Scenopis JSON"
difficulty: zaawansowany
section: "Moduł 20: Projekt praktyczny — Lokalna Fabryka Wideo na YouTube (100% Free & Commercial-Safe)"
prerequisites:
  - "Moduł 4 (Structured Outputs i JSON Schema)"
  - "Moduł 12 (Licencje Commercial-Safe)"
  - "Moduł 19 (Lokalny TTS oparty na SLM)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Zaprojektować w 100% darmowy, działający lokalnie i w pełni bezpieczny do komercyjnej monetyzacji (JDG / YouTube Partner Program) stos **„Scenopis → Audio → Animacja → MP4”** oraz zbudować w Go **generator i walidator scenopisu JSON** (`01-scenopis-json/`) sterowany przez lokalnego SLM (`Qwen3-4B`, `strict: true`).
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** pełna praca ze Ścieżką A (100% wektor/kod — deterministyczne SVG / HTML / Manim CE + `ffmpeg` + `Qwen3-4B` + `whisper-cli` + lokalny TTS).
  - **PRO (48 GB):** wszystko co wyżej + opcjonalna Ścieżka B z ilustracjami generowanymi lokalnie przez **FLUX.2 [klein] 4B** (`mflux`, Apache 2.0) oraz wyższej klasy scenopis z `Qwen3-14B`/`32B`.
- **Czas realizacji:** ~40 minut.

## Problem: jak produkować spójne filmy na YouTube za 0 zł miesięcznie i bez ryzyka licencyjnego?

Tworzenie technicznych lub edukacyjnych filmów prezentacyjnych w chmurze potrafi błyskawicznie zamienić się w kosztowny labirynt abonamentów: osobny abonament za LLM do scenariusza, osobny za syntezator głosu (gdzie darmowe plany zabraniają monetyzacji!), osobny za narzędzie do generowania slajdów/animacji oraz ryzyko, że w środku roku dostawca zmieni regulamin lub zablokuje licencję komercyjną.

W tym finałowym module całej serii połączysz niemal wszystkie umiejętności z Modułów 1–13 w jeden spójny, w 100% lokalny system produkcyjny **„SLM Video Studio”**:

```
Twoje notatki / temat
         │
         ▼  [Lekcja 1: Go + Qwen3-4B + JSON Schema]
   scenopis.json  (tytuł, opis YT, pomysł miniatury, lista scen: narration/headline/bullets/visual)
         │
         ├──► [Lekcja 2: Lokalny TTS + ffprobe + ffmpeg loudnorm (-14 LUFS) + Whisper (.srt)]
         │         scena_01.wav .. scena_N.wav  +  napisy.srt (word/segment timestamps)
         │
         ├──► [Lekcja 3: Ścieżka A (SVG/Manim CE + samonaprawa) | Ścieżka B (FLUX.2 klein 4B + Ken Burns)]
         │         scena_01.mp4 .. scena_N.mp4  (spójny szablon marki 1080p)
         │
         └──► [Lekcja 4 & 5: ffmpeg (xfade + audio ducking + napisy) + Go cache scen (SHA-256)]
                   odcinek_16x9.mp4 (YouTube 1080p)  +  shorts_9x16.mp4 (YouTube Shorts)
```

## Stos 100% Commercial-Safe (zweryfikowany w API HF / PyPI)

Każdy komponent naszego stosu został zweryfikowany pod kątem braku ograniczeń komercyjnych (zero limitów przychodów, zero wymogu oddawania praw, zero klauzul zakazujących monetyzacji na YouTube):

| Warstwa pipeline'u | Narzędzie / Model | Zweryfikowana licencja | Rola w projekcie |
|---|---|---|---|
| **Scenariusz, opis, rozdziały, naprawa kodu** | `Qwen3-4B` / `Qwen3-14B` / `Bielik v3` (`llama-server`) | **Apache 2.0** | Generowanie `scenopis.json` (`strict: true`) i pętla samonaprawcza |
| **Lektor TTS** | `Qwen3-TTS` (Apache 2.0) / `Chatterbox Multilingual` (MIT) / systemowy fallback | **Apache 2.0 / MIT** | Ścieżka lektorska dla każdej sceny osobno |
| **Transkrypcja i napisy `.srt`** | `whisper-cpp 1.9.5` + `ggml-large-v3-turbo-q5_0.bin` | **MIT** | Dokładne znaczniki czasowe napisów `.srt` z wygenerowanego audio |
| **Grafika i animacje (Ścieżka A — NEO & PRO)** | Deterministyczny **SVG/Canvas** + **Manim CE `0.22.1`** / **Motion Canvas** | **MIT** | Slajdy, wykresy, diagramy wektorowe w jednym stałym szablonie marki |
| **Ilustracje (Ścieżka B — opcjonalnie PRO)** | `black-forest-labs/FLUX.2-klein-4B` (SHA `e7b7dc27`) + `mflux 0.25.0` | **Apache 2.0 + MIT** | Spójne rysunki (*flat vector / whiteboard*) + ruch kamery Ken Burns |
| **Audio `-14 LUFS`, ducking i montaż MP4** | `ffmpeg 9.0.2` (`loudnorm`, `xfade`, `sidechaincompress`, `zoompan`, `subtitles`) | **LGPL / GPL** *(narzędzie CLI)* | Montaż końcowego filmu 16:9 i 9:16 bez znaków wodnych |

*(Uwaga na alternatywy: jeśli budujesz zespół wideo w TypeScript/React, **Remotion** jest również popularną opcją darmową dla firm zatrudniających do 3 osób — powyżej 3 osób wymaga jednak płatnej licencji komercyjnej. Nasz główny stos z Go, SVG, Manim CE i `ffmpeg` pozostaje w 100% darmowy niezależnie od wielkości firmy i przychodów kanału!)*

## Projektowanie sztywnego kontraktu scenopisu (`scenopis.json`)

Dlaczego cały pipeline zaczyna się od **jednego sztywnego pliku `scenopis.json`**? Bo dzięki niemu:
1. **Oddzielasz redakcję merytoryczną od renderowania** — możesz ręcznie poprawić zdanie lektora lub nagłówek w pliku JSON (*human-in-the-loop* z Lekcji 5!) zanim cokolwiek się wyrenderuje.
2. **Możesz liczyć hash SHA-256 każdej sceny osobno** — zmiana jednego punktu na slajdzie nr 2 nie wymusza ponownego renderowania scen nr 1 i nr 3!
3. **Eliminujesz błędy parsowania** — `llama-server` wymusza strukturę na poziomie gramatyki GBNF (`strict: true` z Modułu 4), a nasz walidator w Go (`WalidujScenopis`) dodatkowo sprawdza unikalność ID, minimalną długość narracji, dopuszczalne typy `visual_type` (`slide`, `diagram`, `illustration`) i `animation_style` (`fade`, `slide_up`, `ken_burns`) oraz limit punktów na slajdzie (max 4, żeby tekst nigdy nie wylewał się poza kadr!).

### Dlaczego gramatyka JSON Schema to za mało i potrzebujesz walidatora domenowego?

Gramatyka `response_format` (`strict: true`) w `llama-server` gwarantuje poprawność **składniową i typową** (każde pole ma właściwy typ `string` lub `array`, a nawiasy klamrowe zawsze się domykają). Nie chroni jednak przed błędami **semantycznymi i kompozycyjnymi**, które psują gotowy film wideo:
- model może wygenerować 7 długich punktów (`bullet_points`) na jednym slajdzie, przez co dolne wiersze wyjdą poza krawędź ekranu `1920×1080` lub zostaną zasłonięte przez napisy `.srt`;
- model może nadać dwóm różnym scenom ten sam identyfikator `"s01"`, co spowodowałoby nadpisanie pliku `s01.wav` i `s01.mp4` w katalogu roboczym;
- model może wygenerować pustą narrację (`""`) albo jedno słowo, przez co scena trwałaby `0,4 s` — krócej niż samo przejście `xfade` w Lekcji 4!

Dlatego w naszym generatorze `01-scenopis-json/main.go` łączymy dwie warstwy: `llama-server` pilnuje schematu JSON na poziomie samplera, a funkcja `WalidujScenopis` w Go natychmiast weryfikuje niezmienniki domenowe zanim plik `scenopis.json` trafi do syntezy mowy i renderowania. Dodatkowo dobór modelu odbywa się przez `domyslnyModelDualTier` (`SLM_PROFILE=neo` → `Qwen3-4B`, `SLM_PROFILE=pro` → `Qwen3-14B`, z opcjonalnym nadpisaniem `SLM_MODEL`), więc ten sam program działa bez zmian na obu maszynach.

> **Pułapka:** Nie proś małego modelu `4B` o wygenerowanie naraz 25-minutowego odcinka z 40 scenami w jednym wywołaniu. Przy długim wyjściu JSON rośnie ryzyko ucięcia odpowiedzi przez `max_tokens` (co łamie JSON nawet przy gramatyce GBNF!) oraz spada zwięzłość punktów na slajdach. Lepiej podzielić długi materiał na 3–5 sekcji po 4–6 scen i scalić zwalidowane obiekty `Scena` w kodzie aplikacji.

> **W produkcji:** Zawsze zachowuj `scenopis.json` w kontroli wersji (np. Git) obok gotowego filmu. Gdy po miesiącu zechcesz zaktualizować jedną liczbę w scenie nr 3 albo wygenerować wersję anglojęzyczną tego samego odcinka, masz kompletne, tekstowe źródło prawdy bez ponownego montażu ręcznego.

## Implementacja generatora i walidatora scenopisu w Go (`01-scenopis-json/`)

```go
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
```

Testy jednostkowe walidatora scenopisu:

```go
// plik: 01-scenopis-json/main_test.go
package main

import (
	"testing"
)

func przykladowyScenopis() ScenopisOdcinka {
	return ScenopisOdcinka{
		TytulOdcinka: "Prywatne SLM w 60 sekund",
		OpisYouTube:  "Jak małe modele działają offline.",
		PomyslMiniat: "Laptop + kłódka + 0 PLN",
		Sceny: []Scena{
			{
				ID:             "s01",
				Narration:      "Małe modele językowe działają w całości na twoim laptopie bez chmury.",
				Headline:       "SLM w 100% offline",
				BulletPoints:   []string{"Zero chmury", "Pełna prywatność"},
				VisualType:     "slide",
				SvgOrPrompt:    "Ikona laptopa z tarczą prywatności",
				AnimationStyle: "fade",
			},
			{
				ID:             "s02",
				Narration:      "Kwantyzacja czterobitowa zmniejsza pamięć modelu nawet czterokrotnie bez dużej straty.",
				Headline:       "Kwantyzacja Q4_K_M",
				BulletPoints:   []string{"2.3 GiB dla 4B", "Szybkość Metal GPU"},
				VisualType:     "diagram",
				SvgOrPrompt:    "Porównanie słupków FP16 vs Q4_K_M",
				AnimationStyle: "slide_up",
			},
		},
	}
}

func TestWalidujScenopisPoprawny(t *testing.T) {
	if err := WalidujScenopis(przykladowyScenopis()); err != nil {
		t.Fatalf("oczekiwano poprawnego scenopisu, błąd: %v", err)
	}
}

func TestWalidujScenopisOdrzucaBledy(t *testing.T) {
	zly := przykladowyScenopis()
	zly.Sceny[1].ID = "s01" // duplikat ID
	if err := WalidujScenopis(zly); err == nil {
		t.Errorf("duplikat ID sceny powinien zostać odrzucony")
	}

	zlyTyp := przykladowyScenopis()
	zlyTyp.Sceny[0].VisualType = "hologram"
	if err := WalidujScenopis(zlyTyp); err == nil {
		t.Errorf("niedozwolony visual_type powinien zostać odrzucony")
	}

	zaKrotka := przykladowyScenopis()
	zaKrotka.Sceny[0].Narration = "Za krótko."
	if err := WalidujScenopis(zaKrotka); err == nil {
		t.Errorf("narracja poniżej 5 słów powinna zostać odrzucona")
	}
}
```

## Uruchomienie na żywo (`Qwen3-4B` → `scenopis.json`)

```console
# terminal 1: lokalny serwer SLM
llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 -c 4096

# terminal 2 (katalog: 20-projekt-fabryka-wideo-youtube/code/01-scenopis-json)
go test -v ./... && go run . -wyjscie /tmp/m14_studio/scenopis.json
```

Rzeczywisty wynik uruchomienia na żywo (`Qwen3-4B-Q4_K_M`, Apache 2.0):

```text
Wygenerowano poprawny scenopis (3 scen) -> /tmp/m14_studio/scenopis.json
Tytuł: Dlaczego małe modele językowe SLM działają prywatnie na laptopie
  [s01] (slide/ken_burns) Dlaczego SLM działają prywatnie — "Dlaczego małe modele językowe SLM działają prywatnie na laptopie? Brak wysyłki danych, kwantyzacja Q4_K_M i zero kosztów API umożliwiają ich uruchomienie bez internetu."
  [s02] (slide/ken_burns) Kwantyzacja Q4_K_M — "Kwantyzacja Q4_K_M pozwala na uruchomienie SLM na laptopie, zwiększając wydajność i przepustowość bez potrzeby internetu."
  [s03] (slide/ken_burns) Zero kosztów API — "Zero kosztów API umożliwia testowanie i eksplorację modeli SLM bez ograniczeń, niezależnie od formatu i dostępności."
```

Zwróć uwagę na **wartość naszej uczciwej obserwacji z prawdziwego przebiegu**: `Qwen3-4B` bezbłędnie wypełnił strukturę JSON (0 błędów parsowania, przeszedł `WalidujScenopis`), ale w jednym punkcie slajdu `s02` napisał niezgrabną kalkę językową (*„mniejszy zanieczyszczenie”*) i powtórzył podobny opis `svg_or_prompt`. To właśnie dlatego w Lekcji 5 projektujemy etap szybkiej redakcji przez człowieka (*human-in-the-loop*) nad plikiem `scenopis.json` przed finalnym renderem (lub używamy na PRO mocniejszego `Qwen3-14B`/`32B` albo polskiego `Bielik v3`)!

## Ćwiczenia

1. **Porównanie jakości polskiej narracji: `Qwen3-4B` kontra `Qwen3-14B` (PRO).** Uruchom `01-scenopis-json` najpierw przeciwko `Qwen3-4B`, a potem `Qwen3-14B` na tym samym fladze `-temat` i porównaj naturalność polskich zdań w polu `narration` oraz różnorodność `visual_type` (`slide` vs `diagram`).
2. **Twardy limit znaków na slajdzie.** Rozszerz `WalidujScenopis` tak, aby odrzucało każdy punkt w `BulletPoints` dłuższy niż `60` znaków (gwarancja, że tekst na slajdzie 1080p i pionowym Shorts 9:16 zawsze pozostanie czytelny bez ucinania!) oraz dopisz na to test jednostkowy.
3. **Automatyczne rozdziały YouTube (*chapters*).** Wyjaśnij, w jaki sposób dysponując tablicą `Sceny` oraz czasem trwania audio każdej sceny (`duration_s` z `ffprobe` w Lekcji 2), wygenerujesz automatycznie gotowy blok rozdziałów `00:00 ...` do wklejenia w opis odcinka na YouTube.

<details><summary>Rozwiązania referencyjne</summary>

1. **Porównanie modeli:** uruchom `llama-server -hf Qwen/Qwen3-14B-GGUF:Q4_K_M --port 8080 -c 4096` i powtórz `go run .` — `14B` znacznie rzadziej popełnia kalki językowe i sam różnicuje `visual_type` między `slide` a `diagram`.
2. **Limit 60 znaków:** w pętli `WalidujScenopis` dodaj:
   ```go
   for _, bp := range sc.BulletPoints {
       if len([]rune(strings.TrimSpace(bp))) > 60 {
           return fmt.Errorf("scena %s: punkt slajdu przekracza 60 znaków", sc.ID)
       }
   }
   ```
   (Zwróć uwagę na `[]rune`, żeby polskie litery UTF-8 liczyły się jako 1 znak, a nie 2 bajty!)
3. **Rozdziały YouTube:** sumuj narastająco czasy scen (`t = 0.0`, potem `t += dlugoscSceny - czasCrossfade`), formatując `fmt.Sprintf("%02d:%02d %s", int(t)/60, int(t)%60, sc.Headline)` — pierwsza linia zawsze zaczyna się od `00:00`, co spełnia wymóg algorytmu rozdziałów YouTube.

</details>

## Ściągawka

| Pole w `scenopis.json` | Rola w kolejnych lekcjach Modułu 20 |
|---|---|
| `id` | Nazwa pliku i klucz cache sceny (`s01`, `s02`, ...) |
| `narration` | Tekst podawany do lokalnego TTS → `.wav` (`-14 LUFS`) → Whisper `.srt` |
| `headline` + `bullet_points` | Treść slajdu wektorowego (16:9 i 9:16) oraz tytuły rozdziałów YouTube |
| `visual_type` + `svg_or_prompt` | Wybór generatora (Ścieżka A: SVG/Manim CE vs Ścieżka B: FLUX.2 klein 4B) |
| `animation_style` | Dobór animacji (`fade`, `slide_up`, `ken_burns`) w renderze i montażu |

## Podsumowanie

1. Zaprojektowałeś w 100% bezpłatny, komercyjnie bezpieczny stos wideo (**Apache 2.0 / MIT / LGPL**) pozbawiony limitów przychodów i ryzyka licencyjnego.
2. Zbudowałeś, przetestowałeś (w tym mutacyjnie) i uruchomiłeś na żywo z `Qwen3-4B` generator i walidator scenopisu JSON (`01-scenopis-json/`), uzyskując gotowy plik `scenopis.json`.
3. W **Lekcji 2** zamienisz ten plik `scenopis.json` w zsynchronizowaną ścieżkę lektorską: osobny `.wav` na każdą scenę, pomiar czasu `ffprobe`, wyrównanie głośności do standardu YouTube (**`-14 LUFS`** przez `ffmpeg loudnorm`) oraz automatyczne napisy **`.srt`** przez lokalnego **Whispera (MIT)**!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 19, Lekcja 5: Klonowanie głosu i polski LoRA](../19-projekt-lokalny-tts-slm/05-klonowanie-i-polski-lora.md) · **Następna lekcja:** [2. Scenariusz, lektor -14 LUFS i napisy Whisper SRT](02-scenariusz-lektor-lufs-srt.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
