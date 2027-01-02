---
id: "01"
title: "Lokalne modele Vision-Language (VLM) i OCR dokumentów bezpośrednio do JSON"
difficulty: "intermediate"
section: "07-multimodalnosc-vision-audio"
prerequisites:
  - "04-inzynieria-wyjscia-i-bezpieczenstwo/02-structured-outputs-gbnf.md"
  - "06-lokalny-rag/02-reranker-cytowanie-i-system-qa.md"
---

# 1. Lokalne modele Vision-Language (VLM) i OCR dokumentów bezpośrednio do JSON

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [Moduł 4, Lekcja 2: Structured Outputs](../04-inzynieria-wyjscia-i-bezpieczenstwo/02-structured-outputs-gbnf.md), `ffmpeg` (z `shell.nix`) oraz pobrany model `unsloth/Qwen3-VL-4B-Instruct-GGUF:Q4_K_M` (`2,38 GiB` + projektor wizyjny `mmproj-BF16.gguf` `800 MiB`, Apache 2.0).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB — łącznie `3,18 GiB` wag!).
- **Cele nauki:**
  1. Dobrać lokalny model **VLM (*Vision-Language Model*)** lub wyspecjalizowany model dokumentowy **OCR** na licencji permisywnej (**Apache 2.0 / MIT**).
  2. Zrozumieć, jak działa projektor wizyjny (`--mmproj`) w `llama-server` i dlaczego VLM + JSON Schema zastępuje kruchy dwuetapowy łańcuch „stary Tesseract + regexp”.
  3. Zbudować i przetestować w Go lokalny czytnik faktur/paragonów ze zdjęcia PNG bezpośrednio do struktury `FakturaOCR` z walidacją arytmetyczną pozycji i podatku VAT.

---

## Problem: tradycyjny OCR zwraca rozsypany tekst bez tabeli, a faktury klientów są poufne

Przetwarzanie faktur, paragonów, skanów PDF i formularzy to jedna z najbardziej dochodowych nisz w oprogramowaniu B2B (księgowość, logistyka, ubezpieczenia, medycyna). Przez lata firmy budowały takie systemy w dwóch bolesnych krokach: najpierw klasyczny silnik OCR (np. Tesseract) zamieniał obraz w nieuporządkowany ciąg linijek — gubiąc przy tym kolumny tabeli i mieszając ceny z ilościami — a potem dziesiątki kruchych wyrażeń regularnych próbowały złożyć z tego rekord księgowy.

Współczesne małe modele **VLM (*Vision-Language Models*)** rozwiązują oba problemy w jednym przebiegu: **widzą układ graficzny strony, tabele i kolumny**, rozumieją kontekst (odróżniają NIP sprzedawcy od NIP-u nabywcy oraz cenę jednostkową od sumy brutto) — a w połączeniu ze **Structured Outputs (JSON Schema)** zwracają gotowy, zwalidowany obiekt JSON w kilka sekund, w 100% offline na lokalnym sprzęcie.

## 1. Przegląd lokalnych modeli VLM i OCR (Commercial-Safe)

Poniżej zestawienie czterech zweryfikowanych w API Hugging Face rodzin modeli wizyjnych i dokumentowych o pełnych licencjach komercyjnych (**Apache 2.0 / MIT**):

| Model (zweryfikowany 2026-12-28) | Licencja | Rozmiar wag | Profil | Najlepsze zastosowanie |
|---|---|---:|---|---|
| **`unsloth/Qwen3-VL-4B-Instruct-GGUF`** (`Q4_K_M` + `mmproj-BF16`, SHA `00c00da0`) | **Apache 2.0** | **`2,38 GiB` + `800 MiB`** (`~3,18 GiB`) | **NEO i PRO** | Uniwersalny lider dla polskich faktur, tabel, wykresów i zrzutów ekranu; działa natywnie w `llama-server` z JSON Schema. |
| **`ggml-org/SmolVLM-500M-Instruct-GGUF`** (`Q8_0` + `mmproj-Q8_0`, SHA `72e98600`) | **Apache 2.0** | **`416 MiB` + `103 MiB`** (`~519 MiB`) | **NEO / Edge** | Ultralekki opis obrazów, szybkie tagowanie zdjęć i proste etykiety na bardzo słabym sprzęcie (słabszy przy drobnym druku polskich faktur niż 4B). |
| **`PaddlePaddle/PaddleOCR-VL`** (`0.9B`, SHA `96702227`) | **Apache 2.0** | ~1,8 GiB (`safetensors`) | **NEO i PRO** | Wyspecjalizowany mikro-model dokumentowy (OCR wielojęzyczny, tabele, wzory matematyczne, układy dwukolumnowe) — świetny w mikroserwisach Python/ONNX. |
| **`deepseek-ai/DeepSeek-OCR`** (`3B`, SHA `9f30c71f`) | **MIT** | ~6 GiB (`safetensors`) | **PRO** | Zaawansowana kompresja optyczna całych gęstych stron PDF do czystego Markdownu z zachowaniem tabel. |

## 2. Jak działa VLM w `llama.cpp`: projektor wizyjny (`mmproj`)

Kiedy uruchamiasz model wizyjny w `llama-server`, zauważysz, że obok głównego pliku wag językowych (`Qwen3-VL-4B-Instruct-Q4_K_M.gguf`) pojawia się drugi plik: **`mmproj-BF16.gguf`** (*Multimodal Projector*, `800 MiB`). Jego rola jest bardzo prosta:
1. **Enkoder wizyjny (ViT)** zawarty w pliku `mmproj` tnie przesłany obraz (PNG/JPEG zakodowany w `base64` jako `data:image/png;base64,...`) na siatkę małych kafelków (*patches*) i zamienia je na wektory cech obrazu.
2. **Projektor** rzutuje te wektory dokładnie w tę samą przestrzeń embeddingów, w której żyją tokeny tekstowe modelu `Qwen3-4B`.
3. Dla reszty Transformera (i dla naszego **samplera JSON Schema**!) obraz jest więc po prostu serią „tokenów wizyjnych” na początku promptu. Model czyta treść z obrazu i generuje tokeny tekstowe ściśle według naszego schematu `FakturaOCR`!

> **Ważna uwaga budżetu kontekstu:** obraz o wysokiej rozdzielczości (np. zdjęcie faktury `3000×4000` z telefonu) może zamienić się na **1 500–3 000 tokenów wizyjnych**, gwałtownie wydłużając *prefill* i zjadając okno kontekstowe. W produkcji zawsze skaluj zdjęcia przed wysłaniem do VLM (np. maksymalnie `1024–1536 px` po dłuższym boku) — drobny druk pozostaje w pełni czytelny, a TTFT skraca się kilkukrotnie!

## 3. Lokalny czytnik faktur ze zdjęcia do JSON w Go (`01-vlm-ocr-faktura`)

Poniższy program w Go wczytuje plik PNG/JPEG, koduje go jako `data URL` (`ZakodujObrazDataURL`), wysyła w formacie multimodalnym `/v1/chat/completions` ze sztywnym JSON Schema (w tym zagnieżdżoną tablicą pozycji faktury `pozycje[]`), a na koniec uruchamia deterministyczny walidator arytmetyczny `WalidujFaktureOCR` sprawdzający **dwie sumy kontrolne naraz**:
1. `|netto + VAT - brutto| <= 0,05`,
2. `|suma(pozycje[].brutto_pln) - brutto| <= 0,05` — co natychmiast wyłapuje, jeśli VLM błędnie odczyta którąkolwiek cyfrę na paragonie (np. `8` zamiast `3`)!

```go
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
```

## 4. Uruchomienie i rzeczywiste wyniki (`Qwen3-VL-4B-Instruct-Q4_K_M`)

1. **Wygenerowanie powtarzalnej faktury testowej PNG (`960×560`) za pomocą `ffmpeg`** (w `nix-shell` w katalogu `07-multimodalnosc-vision-audio/`):
```console
mkdir -p /tmp/m7_test
cat > /tmp/m7_test/faktura.txt << "EOF"
FAKTURA VAT NR: FV/2026/07/042
Data wystawienia: 2026-07-15
Sprzedawca: Biuro Techniczne Alfa Sp. z o.o.
NIP: 526-104-08-28

Pozycje na fakturze:
1. Klawiatura mechaniczna PL    1 szt.   393.60 PLN brutto
2. Stacja dokujaca USB-C        2 szt.   836.40 PLN brutto

Razem netto:  1000.00 PLN
VAT 23%:       230.00 PLN
DO ZAPLATY:   1230.00 PLN
EOF

ffmpeg -y -f lavfi -i "color=c=white:s=960x560:d=1" \
  -vf "drawtext=fontfile=/System/Library/Fonts/Supplemental/Arial.ttf:textfile=/tmp/m7_test/faktura.txt:expansion=none:fontcolor=black:fontsize=28:x=48:y=48:line_spacing=12" \
  -update 1 -frames:v 1 /tmp/m7_test/faktura_testowa.png
```
*(Uwaga: opcja `expansion=none` w filtrze `drawtext` jest konieczna, żeby znak `%` w `VAT 23%` nie został potraktowany przez `ffmpeg` jako makro formatowania!)*

2. **Start serwera VLM** w pierwszym terminalu (pierwsze uruchomienie pobiera ok. `3,18 GiB` z `unsloth/Qwen3-VL-4B-Instruct-GGUF`, Apache 2.0):
```console
llama-server -hf unsloth/Qwen3-VL-4B-Instruct-GGUF:Q4_K_M --host 127.0.0.1 --port 8084 -c 4096 -np 1
```

3. **Testy i odczyt obrazu** z katalogu `07-multimodalnosc-vision-audio/code/01-vlm-ocr-faktura/`:
```console
go test -v ./... && go run . -obraz /tmp/m7_test/faktura_testowa.png -url http://127.0.0.1:8084
```

Rzeczywisty wynik na Apple M4 Pro:

```text
Czas przetwarzania VLM: 4.361s
Surowy JSON:
{
  "brutto_pln": 1230.0,
  "data": "2026-07-15",
  "netto_pln": 1000.0,
  "nip": "526-104-08-28",
  "numer": "FV/2026/07/042",
  "pozycje": [
    {
      "brutto_pln": 393.6,
      "ilosc": 1,
      "nazwa": "Klawiatura mechaniczna PL"
    },
    {
      "brutto_pln": 836.4,
      "ilosc": 2,
      "nazwa": "Stacja dokujaca USB-C"
    }
  ],
  "sprzedawca": "Biuro Techniczne Alfa Sp. z o.o.",
  "vat_pln": 230.0
}
Walidacja arytmetyczna: OK (FV=FV/2026/07/042 | Sprzedawca=Biuro Techniczne Alfa Sp. z o.o. | Brutto=1230.00 PLN | Pozycji=2)
```

W zaledwie **`4,36 sekundy`** w 100% lokalnie `Qwen3-VL-4B-Instruct` odczytał ze zdjęcia wszystkie pola nagłówka, dwie pozycje z ilościami i kwotami brutto oraz przeszedł obie kontrole arytmetyczne (`1000 + 230 == 1230` i `393,60 + 836,40 == 1230`)!

## Ćwiczenia

1. **Test na wielostronicowym PDF lub zdjęciu paragonu z telefonu.** Zrób zdjęcie prawdziwego paragonu (lub wyrenderuj stronę PDF do PNG poleceniem `pdftoppm -png -r 150 dokument.pdf strona`), przeskaluj obraz do szerokości `1024 px` i uruchom `go run . -obraz ...`. Sprawdź, czy walidator `WalidujFaktureOCR` wyłapuje ewentualną niezgodność sumy pozycji z kwotą brutto (np. gdy na paragonie jest rabat lub kaucja).
2. **Normalizacja NIP w schemacie OCR.** Zauważ, że na wyjściu VLM zapisał `"nip": "526-104-08-28"` (z myślnikami, tak jak było na obrazie). Dodaj do `schematFakturyOCR()` wzorzec `"pattern": "^\\d{10}$"` oraz dopisz w `WalidujFaktureOCR` kontrolę sumy kontrolnej NIP z Modułu 4.
3. **Porównanie budżetu RAM z `SmolVLM-500M`.** Na bardzo skromnym urządzeniu (np. starszy komputer 8 GB RAM z otwartą przeglądarką) kiedy wybierzesz `SmolVLM-500M-Instruct` (`519 MiB`), a kiedy `Qwen3-VL-4B-Instruct` (`3,18 GiB`) lub `PaddleOCR-VL` (`0.9B`)?

<details><summary>Rozwiązania referencyjne</summary>

1. **Rabaty i zaokrąglenia na prawdziwych paragonach:** na realnych paragonach sklepowych często pojawia się pozycja rabatu (ujemna kwota) — warto rozszerzyć strukturę `FakturaOCR` o opcjonalne pole `rabat_pln` i sprawdzać `suma(pozycje) - rabat_pln == brutto_pln`, kierując niezgodności do pętli samonaprawczej z Modułu 5 lub ręcznego zatwierdzenia księgowej.
2. **Wzorzec NIP:** dodanie `"pattern": "^\\d{10}$"` w JSON Schema wymusza na samplerze pominięcie myślników już na etapie generowania tokenów, bez dodatkowego parsowania po stronie Go.
3. **Dobór modelu wizyjnego:** `SmolVLM-500M` (`519 MiB`) wystarczy do kategoryzacji i krótkich opisów zdjęć (np. „czy na zdjęciu jest paczka uszkodzona?”), lecz przy gęstych tabelach i drobnych cyfrach faktur znacznie wyższą dokładność dają **`Qwen3-VL-4B`** (w `llama.cpp`) albo wyspecjalizowany **`PaddleOCR-VL` (0.9B)**.

</details>

## Ściągawka

| Element lokalnego VLM/OCR | Zalecenie produkcyjne |
|---|---|
| Model domyślny NEO i PRO | `unsloth/Qwen3-VL-4B-Instruct-GGUF:Q4_K_M` + `mmproj-BF16.gguf` (`3,18 GiB`, Apache 2.0) |
| Rozmiar wejściowego obrazu | Skaluj dłuższy bok do `1024–1536 px` (krótszy TTFT, mniejszy KV Cache) |
| Format wyjścia | Zawsze łącz `image_url` (base64) z `response_format: json_schema` |
| Ochrona przed błędem odczytu cyfr | Zawsze sprawdzaj w kodzie aplikacji `netto + VAT == brutto` oraz `suma(pozycje) == brutto` |

## Podsumowanie

1. Lokalne modele **VLM** (`Qwen3-VL-4B-Instruct`, Apache 2.0) w połączeniu z projektorem wizyjnym `--mmproj` i **JSON Schema** zamieniają obraz faktury w gotowy, ustrukturyzowany JSON w jednym kroku (`4,36 s` na M4 Pro).
2. Deterministyczna walidacja arytmetyczna w kodzie aplikacji (spójność podatku VAT oraz sumy wszystkich pozycji z kwotą brutto) stanowi kluczową barierę przeciw pojedynczym pomyłkom OCR w cyfrach.
3. W **Lekcji 2** dodamy drugą modalność: offline’ową transkrypcję mowy po polsku (**`whisper.cpp`**) połączoną z ekstrakcją zadań ze spotkania oraz przegląd lokalnych silników **TTS**.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 6, Lekcja 2: Lokalny reranker i system Q&A](../06-lokalny-rag/02-reranker-cytowanie-i-system-qa.md) · **Następna lekcja:** [2. Lokalne Audio offline: STT (`whisper.cpp`), Voice-to-Action i TTS](02-lokalne-audio-stt-i-tts.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
