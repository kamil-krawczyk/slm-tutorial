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
