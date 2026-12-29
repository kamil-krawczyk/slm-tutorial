---
id: "02"
title: "Kwantyzacja bez tajemnic: FP16, Q8_0, Q5_K_M, Q4_K_M, Q2_K i IQ-quants"
difficulty: "intermediate"
section: "02-sprzet-i-kwantyzacja"
prerequisites:
  - "02-sprzet-i-kwantyzacja/01-matematyka-pamieci-i-przepustowosci.md"
---

# 2. Kwantyzacja bez tajemnic: FP16, Q8_0, Q5_K_M, Q4_K_M, Q2_K i IQ-quants

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Matematyka pamięci, przepustowość RAM, TTFT i `tok/s`](01-matematyka-pamieci-i-przepustowosci.md) oraz podstawy Go. Znajomość arytmetyki niskopoziomowej GPU nie jest potrzebna.
- **Cele nauki:**
  1. Policzyć ręcznie kwantyzację blokową wag z `FP16` do 8, 4 i 2 bitów oraz wyjaśnić, dlaczego pojedyncza waga odstająca (*outlier*) niszczy prostą kwantyzację.
  2. Rozróżniać oznaczenia `FP16`/`BF16`, `Q8_0`, `Q5_K_M`, `Q4_K_M`, `Q2_K` oraz `IQ-quants` (z macierzą ważności *imatrix*).
  3. Zmierzyć empirycznie na 12-zadaniowym zestawie testowym różnice między `Q8_0`, `Q4_K_M` i `Q2_K` na tym samym modelu (`Qwen3-4B`) oraz porównać w budżecie PRO modele `8B (Q8_0)`, `14B (Q4_K_M)` i `32B (Q4_K_M)`.
  4. Świadomie wybrać między mniejszym modelem w `Q8_0` a większym modelem w `Q4_K_M` przy tym samym limicie pamięci RAM/VRAM.

---

W poprzedniej lekcji widziałeś, że prędkość generowania zależy wprost od tego, ile gigabajtów wag GPU musi przeczytać z pamięci na każdy wygenerowany token. Model czternastomiliardowy zapisany w swojej natywnej, 16-bitowej precyzji treningowej (`BF16`) zajmuje blisko 30 GiB — nie zmieści się na żadnej karcie konsumenckiej 24 GiB i na MacBooku Pro M4 Pro generowałby ledwie 8–9 tokenów na sekundę. Ten sam model skwantyzowany do `Q4_K_M` zajmuje **8,38 GiB** i generuje **27,2 tokenu na sekundę**.

Kwantyzacja nie jest jednak darmowa. Zbyt agresywne przycięcie bitów potrafi po cichu zniszczyć składnię JSON, logikę kodu albo zrozumienie niuansów języka polskiego — a przy 2 bitach bywa wręcz wolniejsze od 4 bitów. W tej lekcji zobaczysz pod spodem, jak działa kwantyzacja blokowa, policzysz błąd na małym bloku wag w Go, a potem porównasz na realnych pomiarach sześć konfiguracji modeli z rodziny `Qwen3` (`4B` w `Q8`/`Q4`/`Q2` oraz `8B Q8` vs `14B Q4` vs `32B Q4`).

Wszystkie polecenia wykonujesz w katalogu `slm-tutorial/02-sprzet-i-kwantyzacja/` wewnątrz `nix-shell`.

## 1. Jak działa kwantyzacja blokowa i dlaczego psują ją wartości odstające

Podczas treningu wagi sieci neuronowej przechowuje się zazwyczaj jako liczby zmiennoprzecinkowe 16-bitowe: **FP16** (ang. *half-precision float*) albo **BF16** (ang. *Brain Float 16*, format o takim samym zakresie wykładnika jak 32-bitowy `float32`, ale mniejszej precyzji mantysy — standard w treningu współczesnych modeli). Każda waga zajmuje więc **2 bajty** (16 bitów).

**Kwantyzacja** (ang. *quantization*) polega na zastąpieniu tych 16-bitowych liczb zmiennoprzecinkowych małymi liczbami całkowitymi (8-, 5-, 4- albo 2-bitowymi). Zamiast skalować cały milionowy tensor jedną liczbą, tnie się go na krótkie **bloki** (np. 32 wagi w `Q8_0` albo superbloki po 256 wag z podblokami w *K-quants*). Dla każdego bloku zapisuje się wspólną **skalę** (ang. *scale*):

$$s = \frac{\max_i |w_i|}{q_{\max}}, \qquad q_i = \operatorname{round}\left(\frac{w_i}{s}\right), \qquad \hat{w}_i = q_i \cdot s$$

Dla 8 bitów ze znakiem $q_{\max} = 127$ (zakres od `-127` do `+127`), dla 4 bitów $q_{\max} = 7$, a dla 2 bitów zostaje zaledwie $q_{\max} = 1$ (trzy poziomy: `-1`, `0`, `+1`).

Przeliczmy to na ośmiu wagach: `[0,12, -0,45, 0,31, -0,08, 0,22, -0,19, 0,05, 0,38]`. Największa wartość bezwzględna to `0,45`:
- **8 bitów ($q_{\max}=127$):** krok siatki to $s = 0{,}45 / 127 = 0{,}00354$. Waga `0,12` trafia na $q = \text{round}(33{,}9) = 34$, a po odtworzeniu daje $34 \times 0{,}00354 = \mathbf{0{,}1204}$ — błąd wynosi zaledwie `0,0004`.
- **4 bity ($q_{\max}=7$):** krok siatki rośnie osiemnastokrotnie do $s = 0{,}45 / 7 = 0{,}0643$. Waga `0,12` daje $q = 2 \implies 0{,}1286$, błąd `0,0086`. Nadal bardzo blisko.
- **2 bity ($q_{\max}=1$):** krok siatki wynosi `0,45`. Wagi `0,12`, `-0,08`, `0,22`, `-0,19` i `0,05` są mniejsze niż połowa kroku (`0,225`), więc **pięć z ośmiu wag zaokrągla się do zera**!

Jeszcze gorzej dzieje się, gdy w takim samym 8-elementowym bloku jedna jedyna waga jest duża — to tzw. **wartość odstająca** (ang. *outlier*), np. zamieniamy `0,38` na **`2,40`**. Przy 4 bitach skala rośnie natychmiast z `0,064` do $2{,}40 / 7 = \mathbf{0{,}343}$. W efekcie średni błąd bezwzględny (MAE) dla małych wag skacze niemal **ośmiokrotnie** (z `0,0107` do `0,0832`), a przy 2 bitach (`s = 2,40`) **wszystkie siedem mniejszych wag zamienia się w zero**.

## 2. Alfabet kwantyzacji GGUF: Q8_0, Q5_K_M, Q4_K_M, Q2_K i IQ-quants

Dokładnie z powodu problemu wartości odstających i różnej wrażliwości warstw powstały nowoczesne schematy w `llama.cpp`. Nie wszystkie wagi w modelu są równie ważne: tablica embeddingów, warstwa wyjściowa oraz wektory wartości w Attention znacznie gorzej znoszą szum niż wielkie macierze warstw MLP.

| Oznaczenie | Efektywne bity / parametr | Jak działa pod spodem | Kiedy wybierać |
|---|---:|---|---|
| **FP16 / BF16** | 16,0 | Oryginalne wagi bez kwantyzacji | Punkt odniesienia, fine-tuning, rzadko do samej inferencji lokalnej |
| **Q8_0** | ok. 8,5–8,7 | Bloki 32 wag w `int8` + 2-bajtowa skala FP16 (`34/32` B) | Niemal bezstratna jakość na profilu PRO, gdy masz duży zapas pamięci |
| **Q5_K_M** | ok. 5,6–5,8 | *K-quant* (superbloki 256 wag z osobnymi skalami dla podbloków), mieszana precyzja: wrażliwe tensory w `Q6_K` | Świetny kompromis dla kodu i logiki, gdy `Q4_K_M` zostawia zapas RAM |
| **Q4_K_M** | ok. 4,85–5,0 | Najpopularniejszy *K-quant*: większość tensorów w `Q4_K`, wybrane wrażliwe warstwy w `Q6_K` | **Domyślny wybór produkcyjny** dla profili NEO i PRO |
| **IQ4_XS / IQ3 / IQ2** | ok. 2,3–4,3 | **IQ-quants** (*Importance-matrix Quantization*): używają **macierzy ważności** (*imatrix*) policzonej na zestawie kalibracyjnym i nieliniowych tablic kodowych, żeby zachować najistotniejsze wagi kosztem mniej ważnych | Gdy model jest o krok za duży na 8 GB RAM (`IQ4_XS` potrafi uratować ~10% pamięci przy jakości bliskiej `Q4_K_M`); poniżej 3 bitów ryzyko degradacji nadal jest wysokie |
| **Q2_K** | ok. 3,0–3,3 | 2-bitowe superbloki z wyższą precyzją dla części warstw | Zwykle **niezalecane** — w pomiarach poniżej zobaczysz zarówno spadek jakości i błędy JSON, jak i niższą prędkość niż `Q4_K_M` |

Litery na końcu nazw *K-quants* oznaczają profil mieszania precyzji między warstwami: **`S`** (*small* — agresywniej ścięte), **`M`** (*medium* — zbalansowane, domyślne), **`L`** (*large* — więcej warstw w wyższej precyzji).

## 3. Symulator błędu kwantyzacji i 12-zadaniowy benchmark w Go

Żeby nie opierać się na ogólnikach, program `code/02-test-kwantyzacji/main.go` zawiera dwie części:
- `-tryb symulacja` uruchamia czystą funkcję `KwantyzujBlok` na bloku jednorodnym i bloku z wartością odstającą `2,40`, licząc skalę, `MAE`, `RMSE` i maksymalny błąd dla 8, 4 i 2 bitów.
- `-tryb jakosc` odpytuje lokalny `llama-server` zestawem **12 deterministycznych zadań** (`temperature=0`, `seed=42`, `enable_thinking=false`, 3 pełne próby po rozgrzewce): 4 z arytmetyki i logiki (`L1`–`L4`), 4 z kodu Go i zagnieżdżonego JSON-a (`K1`–`K4`) oraz 4 z rozumienia polskich reguł i negacji (`P1`–`P4`).

Fragment symulatora kwantyzacji blokowej:

```go nocheck
qmax := float64((int(1) << (bity - 1)) - 1) // 8b -> 127, 4b -> 7, 2b -> 1
skala := maksAbs / qmax
for i, w := range wagi {
	q := math.Round(w / skala)
	odtw[i] = q * skala
	roznica := math.Abs(w - odtw[i])
	sumaAbs += roznica
	sumaKw += roznica * roznica
}
```

<details><summary>Pełny plik: <code>02-test-kwantyzacji/main.go</code> (364 linie)</summary>

```go
// plik: 02-test-kwantyzacji/main.go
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
	"slices"
	"strings"
	"time"
)

// WynikKwantyzacji opisuje błąd rekonstrukcji bloku wag po kwantyzacji symetrycznej.
type WynikKwantyzacji struct {
	Bity         int
	Skala        float64
	Zrekonstruow []float64
	MAE          float64
	RMSE         float64
	MaxBlad      float64
}

// KwantyzujBlok symuluje symetryczną kwantyzację blokową do zadanej liczby bitów (np. 8, 4, 2).
func KwantyzujBlok(wagi []float64, bity int) (WynikKwantyzacji, error) {
	if len(wagi) == 0 {
		return WynikKwantyzacji{}, fmt.Errorf("pusty blok wag")
	}
	if bity < 2 || bity > 8 {
		return WynikKwantyzacji{}, fmt.Errorf("nieobsługiwana liczba bitów %d (dozwolone 2–8)", bity)
	}
	qmax := float64((int(1) << (bity - 1)) - 1) // 8b -> 127, 4b -> 7, 2b -> 1
	maksAbs := 0.0
	for _, w := range wagi {
		if a := math.Abs(w); a > maksAbs {
			maksAbs = a
		}
	}
	if maksAbs == 0 {
		return WynikKwantyzacji{Bity: bity, Zrekonstruow: make([]float64, len(wagi))}, nil
	}

	skala := maksAbs / qmax
	odtw := make([]float64, len(wagi))
	sumaAbs, sumaKw, maksBlad := 0.0, 0.0, 0.0
	for i, w := range wagi {
		q := math.Round(w / skala)
		if q > qmax {
			q = qmax
		}
		if q < -qmax {
			q = -qmax
		}
		odtw[i] = q * skala
		roznica := math.Abs(w - odtw[i])
		sumaAbs += roznica
		sumaKw += roznica * roznica
		if roznica > maksBlad {
			maksBlad = roznica
		}
	}
	n := float64(len(wagi))
	return WynikKwantyzacji{
		Bity:         bity,
		Skala:        skala,
		Zrekonstruow: odtw,
		MAE:          sumaAbs / n,
		RMSE:         math.Sqrt(sumaKw / n),
		MaxBlad:      maksBlad,
	}, nil
}

func uruchomSymulacje() error {
	zwykly := []float64{0.12, -0.45, 0.31, -0.08, 0.22, -0.19, 0.05, 0.38}
	zOutlierem := []float64{0.12, -0.45, 0.31, -0.08, 0.22, -0.19, 0.05, 2.40}

	for _, zestaw := range []struct {
		nazwa string
		wagi  []float64
	}{
		{"Blok jednorodny (max=0.45)", zwykly},
		{"Blok z jedną wagą odstającą (outlier=2.40)", zOutlierem},
	} {
		fmt.Printf("=== %s ===\n", zestaw.nazwa)
		fmt.Printf("%-6s %9s %9s %9s %9s\n", "Bity", "Skala", "MAE", "RMSE", "MaxBłąd")
		for _, b := range []int{8, 4, 2} {
			w, err := KwantyzujBlok(zestaw.wagi, b)
			if err != nil {
				return err
			}
			fmt.Printf("%-6d %9.5f %9.5f %9.5f %9.5f\n", w.Bity, w.Skala, w.MAE, w.RMSE, w.MaxBlad)
		}
		fmt.Println()
	}
	return nil
}

// Zadanie opisuje pojedynczy test w benchmarku jakości kwantyzacji.
type Zadanie struct {
	ID        string
	Kategoria string // "logika" | "kod" | "polski"
	System    string
	Prompt    string
	Sprawdz   func(odpowiedz string) (ok bool, bladJSON bool)
}

var wzorzecThink = regexp.MustCompile(`(?s)<think>.*?</think>`)
var wzorzecLiczba = regexp.MustCompile(`-?\d+(?:[.,]\d+)?`)

// Oczysc usuwa ewentualny blok <think> i ogrodzenie Markdown.
func Oczysc(s string) string {
	s = strings.TrimSpace(wzorzecThink.ReplaceAllString(s, ""))
	if strings.HasPrefix(s, "```") {
		linie := strings.Split(s, "\n")
		if len(linie) >= 3 && strings.TrimSpace(linie[len(linie)-1]) == "```" {
			s = strings.Join(linie[1:len(linie)-1], "\n")
		}
	}
	return strings.TrimSpace(s)
}

func wyciagnijJSON(s string) (string, bool) {
	c := Oczysc(s)
	a := strings.IndexByte(c, '{')
	b := strings.LastIndexByte(c, '}')
	if a == -1 || b == -1 || b < a {
		return "", false
	}
	return c[a : b+1], true
}

func dopasujOstatniaLiczbe(odp string, oczekiwane ...string) bool {
	znalezione := wzorzecLiczba.FindAllString(Oczysc(odp), -1)
	if len(znalezione) == 0 {
		return false
	}
	ostatnia := strings.ReplaceAll(znalezione[len(znalezione)-1], ",", ".")
	return slices.Contains(oczekiwane, ostatnia)
}

func zbudujZestawZadan() []Zadanie {
	const sysLiczba = "Podaj wyłącznie końcową liczbę (bez jednostek i bez wyjaśnienia)."
	const sysSlowo = "Odpowiedz dokładnie jednym słowem bez kropki i bez wyjaśnienia."
	const sysJSON = "Zwróć WYŁĄCZNIE poprawny obiekt JSON bez dodatkowego tekstu."

	return []Zadanie{
		// --- LOGIKA I ARYTMETYKA (4) ---
		{
			ID: "L1", Kategoria: "logika", System: sysLiczba,
			Prompt: "Faktura netto wynosi 1200 zł, stawka VAT to 23%. Ile wynosi kwota brutto w złotych?",
			Sprawdz: func(s string) (bool, bool) { return dopasujOstatniaLiczbe(s, "1476", "1476.0", "1476.00"), false },
		},
		{
			ID: "L2", Kategoria: "logika", System: sysLiczba,
			Prompt: "Serwer obsługuje 15 zapytań na sekundę. Ile minut zajmie przetworzenie dokładnie 2700 zapytań?",
			Sprawdz: func(s string) (bool, bool) { return dopasujOstatniaLiczbe(s, "3", "3.0"), false },
		},
		{
			ID: "L3", Kategoria: "logika", System: sysSlowo,
			Prompt: "Anna jest starsza od Bartka, a Celina jest młodsza od Bartka. Kto jest najmłodszy: Anna, Bartek czy Celina?",
			Sprawdz: func(s string) (bool, bool) { return strings.EqualFold(Oczysc(s), "Celina"), false },
		},
		{
			ID: "L4", Kategoria: "logika", System: sysLiczba,
			Prompt: "Produkt kosztował 250 zł. Najpierw podniesiono jego cenę o 20%, a potem obniżono nową cenę o 10%. Ile kosztuje teraz?",
			Sprawdz: func(s string) (bool, bool) { return dopasujOstatniaLiczbe(s, "270", "270.0", "270.00"), false },
		},

		// --- KOD I JSON (4) ---
		{
			ID: "K1", Kategoria: "kod", System: sysJSON,
			Prompt: `Wyciągnij dane do JSON {"numer":"...","pozycje":[{"nazwa":"...","kwota":0}],"suma":0} z tekstu: "Faktura FV/9/2026: hosting 120 zł oraz domena 80 zł."`,
			Sprawdz: func(s string) (bool, bool) {
				raw, ok := wyciagnijJSON(s)
				if !ok {
					return false, true
				}
				var w struct {
					Numer   string `json:"numer"`
					Pozycje []struct {
						Nazwa string `json:"nazwa"`
						Kwota int    `json:"kwota"`
					} `json:"pozycje"`
					Suma int `json:"suma"`
				}
				if err := json.Unmarshal([]byte(raw), &w); err != nil {
					return false, true
				}
				return w.Numer == "FV/9/2026" && len(w.Pozycje) == 2 && w.Suma == 200, false
			},
		},
		{
			ID: "K2", Kategoria: "kod", System: sysLiczba,
			Prompt: "Co wypisze ten kod w Go?\n```go\nx := []int{10, 20, 30, 40}\ny := x[1:3]\ny[0] = 99\nfmt.Println(x[1] + len(y))\n```",
			Sprawdz: func(s string) (bool, bool) { return dopasujOstatniaLiczbe(s, "101"), false },
		},
		{
			ID: "K3", Kategoria: "kod", System: sysJSON,
			Prompt: `Zamień linię CSV na JSON {"miasto":"...","kod":"...","aktywny":true}: "Gdańsk,80-001,tak"`,
			Sprawdz: func(s string) (bool, bool) {
				raw, ok := wyciagnijJSON(s)
				if !ok {
					return false, true
				}
				var w struct {
					Miasto  string `json:"miasto"`
					Kod     string `json:"kod"`
					Aktywny bool   `json:"aktywny"`
				}
				if err := json.Unmarshal([]byte(raw), &w); err != nil {
					return false, true
				}
				return w.Miasto == "Gdańsk" && w.Kod == "80-001" && w.Aktywny, false
			},
		},
		{
			ID: "K4", Kategoria: "kod", System: sysSlowo,
			Prompt: "W Go funkcja `go f()` uruchamia goroutine. Które słowo kluczowe służy do czekania na wiele kanałów jednocześnie?",
			Sprawdz: func(s string) (bool, bool) { return strings.EqualFold(strings.Trim(Oczysc(s), "`"), "select"), false },
		},

		// --- JĘZYK POLSKI I REGUŁY Z KONTEKSTU (4) ---
		{
			ID: "P1", Kategoria: "polski", System: sysSlowo,
			Prompt: "Regulamin: zwrot przysługuje w ciągu 14 dni, z wyjątkiem oprogramowania po rozpakowaniu klucza licencyjnego. Klient kupił klucz licencyjny 3 dni temu i go aktywował. Czy przysługuje zwrot? Odpowiedz: TAK albo NIE.",
			Sprawdz: func(s string) (bool, bool) { return strings.EqualFold(Oczysc(s), "NIE"), false },
		},
		{
			ID: "P2", Kategoria: "polski", System: sysJSON,
			Prompt: `Oceń zgłoszenie i zwróć JSON {"dzial":"ksiegowosc|it|sprzedaz","priorytet":"niski|wysoki"} dla tekstu: "Nie mogę zalogować się do panelu VPN od godziny, a za chwilę mam spotkanie z zarządem."`,
			Sprawdz: func(s string) (bool, bool) {
				raw, ok := wyciagnijJSON(s)
				if !ok {
					return false, true
				}
				var w struct {
					Dzial     string `json:"dzial"`
					Priorytet string `json:"priorytet"`
				}
				if err := json.Unmarshal([]byte(raw), &w); err != nil {
					return false, true
				}
				return strings.EqualFold(w.Dzial, "it") && strings.EqualFold(w.Priorytet, "wysoki"), false
			},
		},
		{
			ID: "P3", Kategoria: "polski", System: sysLiczba,
			Prompt: "W magazynie było 18 monitorów. W poniedziałek wydano 5, we wtorek zwrócono 2 sprawne, a w środę wydano 4. Ile monitorów zostało w magazynie?",
			Sprawdz: func(s string) (bool, bool) { return dopasujOstatniaLiczbe(s, "11"), false },
		},
		{
			ID: "P4", Kategoria: "polski", System: sysSlowo,
			Prompt: "Notatka: \"Spotkanie projektowe przeniesiono z wtorku na czwartek, ale zespół QA nie musi być obecny w czwartek.\" Czy zespół QA musi przyjść w czwartek? Odpowiedz: TAK albo NIE.",
			Sprawdz: func(s string) (bool, bool) { return strings.EqualFold(Oczysc(s), "NIE"), false },
		},
	}
}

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
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Timings struct {
		PredictedPerSecond float64 `json:"predicted_per_second"`
	} `json:"timings"`
}

func zapytajSerwer(ctx context.Context, klient *http.Client, url, model, sysP, usrP string) (string, float64, error) {
	cialo, err := json.Marshal(zadanieChat{
		Model: model,
		Messages: []wiadomosc{
			{Role: "system", Content: sysP},
			{Role: "user", Content: usrP},
		},
		Temperature:        0,
		Seed:               42,
		MaxTokens:          128,
		ChatTemplateKwargs: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := klient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp odpowiedzChat
	if err := json.Unmarshal(dane, &odp); err != nil {
		return "", 0, err
	}
	if len(odp.Choices) == 0 {
		return "", 0, fmt.Errorf("pusta lista choices")
	}
	return odp.Choices[0].Message.Content, odp.Timings.PredictedPerSecond, nil
}

func uruchomBenchmarkJakosci(ctx context.Context, proby int, szczegoly bool) error {
	profil := strings.ToLower(strings.TrimSpace(os.Getenv("SLM_PROFILE")))
	if profil == "" {
		profil = "neo"
	}
	url := strings.TrimSpace(os.Getenv("SLM_URL"))
	if url == "" {
		url = "http://127.0.0.1:8080"
	}
	model := strings.TrimSpace(os.Getenv("SLM_MODEL"))
	if model == "" {
		if profil == "pro" {
			model = "Qwen/Qwen3-14B-GGUF:Q4_K_M"
		} else {
			model = "Qwen/Qwen3-4B-GGUF:Q4_K_M"
		}
	}

	klient := &http.Client{Timeout: 90 * time.Second}
	zadania := zbudujZestawZadan()

	fmt.Printf("Benchmark jakości | Profil: %s | Model: %s | Serwer: %s\n", profil, model, url)
	// Rozgrzewka
	if _, _, err := zapytajSerwer(ctx, klient, url, model, "Odpowiedz jedną liczbą.", "1+1="); err != nil {
		return fmt.Errorf("rozgrzewka: %w", err)
	}

	var tpsZakres []float64
	var bledne []string

	for p := 1; p <= proby; p++ {
		wynikiKat := map[string]int{"logika": 0, "kod": 0, "polski": 0}
		bledyJSON := 0
		sumaTPS, liczTPS := 0.0, 0
		bledne = nil

		for _, z := range zadania {
			tekst, tps, err := zapytajSerwer(ctx, klient, url, model, z.System, z.Prompt)
			if err != nil {
				return fmt.Errorf("próba %d zadanie %s: %w", p, z.ID, err)
			}
			if tps > 0 {
				sumaTPS += tps
				liczTPS++
			}
			ok, bJSON := z.Sprawdz(tekst)
			if bJSON {
				bledyJSON++
			}
			if ok {
				wynikiKat[z.Kategoria]++
			} else {
				bledne = append(bledne, fmt.Sprintf("%s=%q", z.ID, strings.ReplaceAll(Oczysc(tekst), "\n", " ")))
			}
		}
		razem := wynikiKat["logika"] + wynikiKat["kod"] + wynikiKat["polski"]
		srTPS := 0.0
		if liczTPS > 0 {
			srTPS = sumaTPS / float64(liczTPS)
		}
		tpsZakres = append(tpsZakres, srTPS)
		fmt.Printf("Próba %d: Razem %2d/12 (Logika %d/4, Kod/JSON %d/4, Polski %d/4) | błędy JSON: %d | %.1f tok/s\n",
			p, razem, wynikiKat["logika"], wynikiKat["kod"], wynikiKat["polski"], bledyJSON, srTPS)
	}

	slices.Sort(tpsZakres)
	fmt.Printf("Zakres szybkości (%d próby): %.1f–%.1f tok/s\n", proby, tpsZakres[0], tpsZakres[len(tpsZakres)-1])
	if szczegoly {
		if len(bledne) == 0 {
			fmt.Println("Pomyłki: brak")
		} else {
			fmt.Println("Pomyłki:", strings.Join(bledne, " | "))
		}
	}
	return nil
}

func main() {
	tryb := flag.String("tryb", "symulacja", "tryb działania: symulacja | jakosc")
	proby := flag.Int("proby", 3, "liczba pełnych prób w trybie jakosc")
	szczegoly := flag.Bool("szczegoly", false, "wypisz błędne odpowiedzi w trybie jakosc")
	flag.Parse()

	var err error
	switch *tryb {
	case "symulacja":
		err = uruchomSymulacje()
	case "jakosc":
		if *proby < 1 {
			fmt.Fprintln(os.Stderr, "parametr -proby musi wynosić co najmniej 1")
			os.Exit(1)
		}
		err = uruchomBenchmarkJakosci(context.Background(), *proby, *szczegoly)
	default:
		err = fmt.Errorf("nieznany tryb %q (dozwolone: symulacja, jakosc)", *tryb)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd: %v\n", err)
		os.Exit(1)
	}
}
```

</details>

<details><summary>Pełny plik testów: <code>02-test-kwantyzacji/main_test.go</code> (66 linii)</summary>

```go
// plik: 02-test-kwantyzacji/main_test.go
package main

import (
	"testing"
)

func TestKwantyzujBlok(t *testing.T) {
	wagi := []float64{0.12, -0.45, 0.31, -0.08, 0.22, -0.19, 0.05, 0.38}

	w8, err := KwantyzujBlok(wagi, 8)
	if err != nil {
		t.Fatalf("błąd dla 8 bitów: %v", err)
	}
	w4, err := KwantyzujBlok(wagi, 4)
	if err != nil {
		t.Fatalf("błąd dla 4 bitów: %v", err)
	}
	w2, err := KwantyzujBlok(wagi, 2)
	if err != nil {
		t.Fatalf("błąd dla 2 bitów: %v", err)
	}

	if !(w8.RMSE < w4.RMSE && w4.RMSE < w2.RMSE) {
		t.Errorf("błąd RMSE powinien rosnąć przy mniejszej liczbie bitów: 8b=%.5f, 4b=%.5f, 2b=%.5f",
			w8.RMSE, w4.RMSE, w2.RMSE)
	}

	// Outlier 2.40 musi zwiększyć błąd kwantyzacji 4-bitowej wobec bloku jednorodnego.
	zOutlierem := []float64{0.12, -0.45, 0.31, -0.08, 0.22, -0.19, 0.05, 2.40}
	w4Out, err := KwantyzujBlok(zOutlierem, 4)
	if err != nil {
		t.Fatalf("błąd dla outliera: %v", err)
	}
	if w4Out.MAE <= w4.MAE*3 {
		t.Errorf("outlier powinien wielokrotnie podnieść MAE (zwykły=%.5f, outlier=%.5f)", w4.MAE, w4Out.MAE)
	}

	if _, err := KwantyzujBlok(wagi, 1); err == nil {
		t.Errorf("oczekiwano błędu dla 1 bitu")
	}
}

func TestWalidatoryZadan(t *testing.T) {
	zadania := zbudujZestawZadan()
	if len(zadania) != 12 {
		t.Fatalf("oczekiwano 12 zadań, jest %d", len(zadania))
	}

	// K1: poprawny i błędny JSON
	ok, bJSON := zadania[4].Sprawdz(`{"numer":"FV/9/2026","pozycje":[{"nazwa":"hosting","kwota":120},{"nazwa":"domena","kwota":80}],"suma":200}`)
	if !ok || bJSON {
		t.Errorf("K1 powinno przejść dla poprawnego JSON (ok=%v, bJSON=%v)", ok, bJSON)
	}
	ok, bJSON = zadania[4].Sprawdz(`to nie jest json`)
	if ok || !bJSON {
		t.Errorf("K1 powinno zgłosić błąd JSON (ok=%v, bJSON=%v)", ok, bJSON)
	}

	// L1: kwota z przecinkiem i kropką
	if ok, _ := zadania[0].Sprawdz("1476,00"); !ok {
		t.Errorf("L1 powinno zaakceptować 1476,00")
	}
	if ok, _ := zadania[0].Sprawdz("1400"); ok {
		t.Errorf("L1 powinno odrzucić błędną kwotę")
	}
}
```

</details>

### Pobranie dodatkowych wariantów do porównania (wszystkie Apache 2.0)

Wszystkie poniższe pliki trafiają do wspólnego cache `~/.cache/huggingface/hub`:
- **Dla porównania kwantyzacji NEO (`unsloth/Qwen3-4B-GGUF`, Apache 2.0):** `Qwen3-4B-Q8_0.gguf` (**3,98 GiB**, RSS ~4,7 GiB) oraz `Qwen3-4B-Q2_K.gguf` (**1,55 GiB**, RSS ~2,3 GiB). Wariant `Q4_K_M` (2,32 GiB) masz już z Modułu 1.
- **Dla porównania PRO (`Qwen/Qwen3-8B-GGUF` i `Qwen/Qwen3-32B-GGUF`, Apache 2.0 — nie uruchamiaj na 8 GB RAM):** `Qwen3-8B-Q8_0.gguf` (**8,11 GiB**, RSS ~8,8 GiB) oraz `Qwen3-32B-Q4_K_M.gguf` (**18,40 GiB**, RSS ~19,6 GiB). Wariant `14B Q4_K_M` (8,38 GiB) masz już z Modułu 1.

```console
uvx --from huggingface-hub hf download unsloth/Qwen3-4B-GGUF Qwen3-4B-Q8_0.gguf Qwen3-4B-Q2_K.gguf
# Poniższe dwa modele wyłącznie dla profilu PRO (48 GB RAM):
uvx --from huggingface-hub hf download Qwen/Qwen3-8B-GGUF Qwen3-8B-Q8_0.gguf
uvx --from huggingface-hub hf download Qwen/Qwen3-32B-GGUF Qwen3-32B-Q4_K_M.gguf
```

Uruchamianie testu jakości dla wybranego pliku (w pierwszym terminalu `llama-server`, w drugim `code/02-test-kwantyzacji/`):

```console
# Terminal 1: przykład dla Qwen3-4B-Q2_K
llama-server -m "$(find ~/.cache/huggingface/hub -name 'Qwen3-4B-Q2_K.gguf' | head -n 1)" --host 127.0.0.1 --port 8080 --ctx-size 4096 -np 1

# Terminal 2 (katalog code/02-test-kwantyzacji):
go test -v ./...
go run . -tryb symulacja
SLM_PROFILE=neo SLM_MODEL="Qwen3-4B-Q2_K" go run . -tryb jakosc -proby 3 -szczegoly
```

## 4. Prawdziwe wyniki: `Q8` vs `Q4` vs `Q2` oraz `8B Q8` vs `14B Q4` vs `32B Q4`

Wszystkie poniższe liczby pochodzą z pomiarów na Apple M4 Pro (48 GiB, `llama-cpp 1.1.1`, `--ctx-size 4096 -np 1`, `temperature=0`, `seed=42`, `enable_thinking=false`, 3 próby każda).

### Eksperyment 1 (klasa NEO): ten sam `Qwen3-4B` w `Q8_0`, `Q4_K_M` i `Q2_K`

| Wariant `Qwen3-4B` | Plik GGUF | Zmierzony RSS | `pp512` | `tg128` (`llama-bench`) | Jakość (3 próby) | Błędy JSON |
|---|---:|---:|---:|---:|---:|---:|
| **`Q8_0`** | 3,98 GiB | **4,69 GiB** | 870,6 ± 2,2 t/s | 52,54 ± 0,47 t/s | **10/12** (L 4/4, K 3/4, P 3/4) | 0 |
| **`Q4_K_M`** | 2,32 GiB | **3,02 GiB** | 834,0 ± 1,1 t/s | **79,63 ± 0,98 t/s** | **9/12** (L 4/4, K 3/4, P 2/4) | 0 |
| **`Q2_K`** | 1,55 GiB | **2,26 GiB** | 823,0 ± 1,7 t/s | **73,97 ± 0,06 t/s** | **7/12** (L 4/4, K 2/4, P 1/4) | **1** |

Ten eksperyment obala dwa częste mity:

1. **Mit „mniejsza kwantyzacja jest zawsze szybsza”.** Na Apple M4 Pro `Q2_K` (1,55 GiB) okazał się **wolniejszy (`73,97 tok/s`) niż `Q4_K_M` (`79,63 tok/s`, 2,32 GiB)**! Rozpakowywanie 2-bitowych superbloków w kernelu Metal kosztuje więcej operacji bitowych niż zysk z mniejszej liczby bajtów przy małym modelu. Jednocześnie jakość spadła z 10/12 do 7/12: w `K1` `Q2_K` **zepsuł nawiasy JSON** (`"kwota":80]}` zamiast `}]}`), w `P2` przepisał dosłownie wzorzec `"niski|wysoki"`, a w `P3` odjął zwrócone monitory zamiast je dodać.
2. **Granica 8 GB RAM (`Q8_0` vs `Q4_K_M`).** `Q8_0` zyskał 1 punkt jakości nad `Q4_K_M` (poprawnie odmówił zwrotu rozpakowanego klucza w `P1`), ale jego RSS przy `ctx=4096` wyniósł **4,69 GiB** (przekraczając bezpieczny budżet 4,5 GiB na 8 GB RAM) i był o jedną trzecią wolniejszy (`52,5` wobec `79,6 tok/s`). Dlatego na 8 GB `Q4_K_M` (lub `Q5_K_M` przy krótszym oknie) jest wyraźnym złotym środkiem.

### Eksperyment 2 (klasa PRO): `8B (Q8_0)` kontra `14B (Q4_K_M)` kontra `32B (Q4_K_M)`

| Model (profil PRO) | Plik GGUF | Zmierzony RSS | `pp512` | `tg128` (`llama-bench`) | Efektywne GB/s | Jakość (3 próby) |
|---|---:|---:|---:|---:|---:|---:|
| **`Qwen3-8B (Q8_0)`** | 8,11 GiB | 8,82 GiB | **472,4 ± 0,6 t/s** | **29,83 ± 0,10 t/s** | 260 GB/s (95%) | **8/12** (L 2/4, K 3/4, P 3/4) |
| **`Qwen3-14B (Q4_K_M)`** | 8,38 GiB | 9,03 GiB | 239,2 ± 3,8 t/s | 27,17 ± 0,01 t/s | 244 GB/s (89%) | **9/12** (L 2/4, K 3/4, P **4/4**) |
| **`Qwen3-32B (Q4_K_M)`** | 18,40 GiB | 19,55 GiB | 101,0 ± 1,1 t/s | **12,28 ± 0,02 t/s** | 243 GB/s (89%) | **11/12** (L **4/4**, K 3/4, P **4/4**) |

Z tej tabeli płyną trzy konkretne wnioski produkcyjne:

1. **W tym samym budżecie pamięci (~9 GiB) większy model w `Q4_K_M` wygrywa jakością z mniejszym w `Q8_0`**, ale ma o połowę wolniejszy *prefill*. `Qwen3-14B (Q4_K_M)` zdobył `9/12` (w tym **4/4** w zadaniach z języka polskiego) wobec `8/12` w `Qwen3-8B (Q8_0)` przy niemal tej samej prędkości generowania (`27,2` vs `29,8 tok/s`). Jeśli jednak twoja usługa ma bardzo długie prompty i krótkie odpowiedzi, `8B Q8_0` będzie miał **2× krótszy TTFT** (`472` vs `239 tok/s`).
2. **`Qwen3-32B (Q4_K_M)` daje wyraźny skok jakości (`11/12`, Logika 4/4, Polski 4/4, 0 błędów JSON)** kosztem prędkości `12,3 tok/s` i `19,55 GiB` RAM. Przy 12 tok/s nadal da się go czytać na żywo, a w roli lokalnego „sędziego” (*LLM-as-a-Judge* w Module 11) albo „nauczyciela” do destylacji (Moduł 8) jakość jest ważniejsza niż prędkość.
3. **Uczciwa obserwacja z pomiaru (`K2` i wyłączony tryb `<think>`):** zauważ, że w zadaniu `K2` (śledzenie współdzielonego slice'a w Go `y := x[1:3]; y[0] = 99; fmt.Println(x[1] + len(y))`) **wszystkie sześć modeli pomyliło się**, gdy wymusiliśmy podanie samej końcowej liczby z wyłączonym trybem myślenia (`enable_thinking=false`) — a `8B` i `14B` potknęły się też na dwukrokowej arytmetyce (`L1`/`L4`). To pokazuje granicę, której nie naprawi sama zmiana kwantyzacji z `Q4` na `Q8`: zadania wymagające kroków pośrednich potrzebują albo rozpisania rozumowania (`<think>`, Moduł 4), albo przeniesienia obliczeń do kodu narzędzia (*Tool Use*).

> **W produkcji:** nie schodź poniżej `Q4_K_M` (ewentualnie `IQ4_XS`), jeśli model generuje JSON, SQL albo kod. Gdy mieścisz się w budżecie pamięci i masz wybór między 8B w `Q8_0` a 14B w `Q4_K_M`, niemal zawsze zacznij od większego modelu w `Q4_K_M` — i sprawdź oba na własnym zestawie testowym.

## Ćwiczenia

1. **Siła wartości odstającej w symulatorze.** Uruchom `go run . -tryb symulacja` w katalogu `code/02-test-kwantyzacji/`. O ile razy rośnie `MAE` dla 4 bitów, gdy jedna z ośmiu wag zmienia się z `0,38` na `2,40`? Następnie w `KwantyzujBlok` sprawdź (lub policz na kartce), jaką wartość odtworzoną `odtw[i]` dostają wagi `0,12` i `-0,08` przy 4 bitach z outlierem `2,40`.
2. **Weryfikacja degradacji na własnym modelu.** Jeśli masz profil `neo` (8 GB), uruchom benchmark `-tryb jakosc -proby 3 -szczegoly` dla `Qwen3-4B-Q4_K_M` oraz `Qwen3-4B-Q2_K` i przyjrzyj się polu `Pomyłki`. Które z trzech kategorii (`Logika`, `Kod/JSON`, `Polski`) najmocniej ucierpiały przy przejściu z 4 bitów na 2 bity?
3. **Wybór modelu dla klienta (decyzja budżetowa).** Klient chce lokalny serwer do analizy polskich regulaminów i ekstrakcji JSON na komputerze z **16 GiB RAM** (bezpieczny budżet na model + KV + narzut: **11 GiB**). Rozważa `Qwen3-8B (Q8_0)`, `Qwen3-14B (Q4_K_M)` oraz `Qwen3-32B (Q4_K_M)` przy `--ctx-size 4096 -np 1`. Który wariant odrzucisz od razu i dlaczego, a między którymi dwoma wybierzesz — oraz jaki argument przemawia za każdym z nich?

<details><summary>Rozwiązania referencyjne</summary>

1. **Wyliczenie i wynik z `-tryb symulacja`:**
   - W bloku jednorodnym `MAE` przy 4 bitach wynosi `0,01071`, a z outlierem `2,40` rośnie do `0,08321` — czyli **7,77 razy więcej**.
   - Przy 4 bitach i outlierze `2,40` skala wynosi $s = 2{,}40 / 7 = 0{,}34286$. Dla `0,12`: $0{,}12 / 0{,}34286 = 0{,}35 \xrightarrow{\text{round}} 0 \implies \mathbf{0{,}0}$. Dla `-0,08`: $-0{,}08 / 0{,}34286 = -0{,}23 \xrightarrow{\text{round}} 0 \implies \mathbf{0{,}0}$. Obie małe wagi zostają wyzerowane!
2. **Oczekiwany wynik (zweryfikowany w sekcji 4):** wynik spada z `9/12` (`Q4_K_M`, 0 błędów JSON) do `7/12` (`Q2_K`, 1 błąd JSON). Najmocniej ucierpiały **Kod/JSON** (3/4 → 2/4, uszkodzone zamykanie nawiasów tablicy w `K1`) oraz **Polski** (2/4 → 1/4, odwrócenie sensu słowa „zwrócono” w `P3` i przepisanie dosłownego `"niski|wysoki"` w `P2`).
3. **Decyzja:**
   - **`Qwen3-32B (Q4_K_M)` odrzucamy od razu** — jego RSS przy `ctx=4096` to `19,55 GiB`, niemal dwa razy więcej niż budżet 11 GiB.
   - Zostają `Qwen3-8B (Q8_0)` (`8,82 GiB` RSS) i `Qwen3-14B (Q4_K_M)` (`9,03 GiB` RSS) — oba mieszczą się w 11 GiB.
   - Do **polskich regulaminów** mocniejszym kandydatem jest **`Qwen3-14B (Q4_K_M)`** (4/4 w kategorii Polski wobec 3/4 w `8B Q8_0`), chyba że prompty są bardzo długie (kilka tysięcy tokenów) i kluczowy jest jak najkrótszy TTFT — wtedy `8B Q8_0` daje dwukrotnie szybszy *prefill* (`472` vs `239 tok/s`).

</details>

## Ściągawka

| Sytuacja | Zalecana kwantyzacja | Dlaczego |
|---|---|---|
| Domyślny wybór produkcyjny (NEO 8 GB i PRO 48 GB) | **`Q4_K_M`** | Najlepszy stosunek jakości, szybkości i RAM; 0 błędów JSON w naszych testach |
| Kod / niuanse logiczne z zapasem RAM | **`Q5_K_M`** lub **`Q6_K`** | Minimalnie większy rozmiar, wyższa precyzja wrażliwych warstw |
| Model na styk z limitem 8 GB RAM | **`IQ4_XS`** | Oszczędza ok. 10% RAM wobec `Q4_K_M` dzięki macierzy ważności *imatrix* |
| Maksymalna wierność wag na PRO | **`Q8_0`** | Niemal bezstratne, ale przy tym samym RAM większy model w `Q4_K_M` zwykle daje lepszą jakość |
| Czego unikać w produkcji | **`Q2_K`** | Wyraźna degradacja JSON/polskiego i w pomiarze wolniejszy od `Q4_K_M` |

## Podsumowanie

1. Kwantyzacja blokowa zamienia 16-bitowe wagi na małe liczby całkowite ze wspólną skalą na blok; jedna waga odstająca (*outlier*) potrafi podnieść błąd 4-bitowej kwantyzacji blisko 8-krotnie.
2. Nowoczesne schematy *K-quants* (`Q4_K_M`, `Q5_K_M`) i *IQ-quants* (`IQ4_XS`) chronią najwrażliwsze warstwy i stosują małe podbloki, dlatego w praktyce `Q4_K_M` jest domyślnym punktem startowym.
3. Na `Qwen3-4B` przejście z `Q8_0` na `Q4_K_M` zmniejszyło RSS z `4,69` do `3,02 GiB` i przyspieszyło generowanie z `52,5` do `79,6 tok/s` przy stracie jednego punktu jakości (`10/12` → `9/12`), natomiast `Q2_K` zepsuł składnię JSON (`7/12`) i okazał się wolniejszy (`74,0 tok/s`) od `Q4_K_M`.
4. W tym samym budżecie ~9 GiB większy `Qwen3-14B (Q4_K_M)` pobił mniejszy `Qwen3-8B (Q8_0)` w zadaniach z języka polskiego (`4/4` vs `3/4`), choć `8B Q8_0` miał 2× szybszy *prefill*.
5. `Qwen3-32B (Q4_K_M)` osiągnął najwyższy wynik `11/12` kosztem `19,55 GiB` RAM i prędkości `12,3 tok/s`.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Matematyka pamięci, przepustowość RAM, TTFT i `tok/s`](01-matematyka-pamieci-i-przepustowosci.md) · **Następna lekcja:** [3. Formaty modeli i środowiska sprzętowe](03-formaty-i-srodowiska-sprzetowe.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
