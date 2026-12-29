// plik: 02-cytowania-sedzia-wersje/main.go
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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// FrazaBrakuInformacji jest jedyna dozwolona odpowiedzia, gdy brak uprawnionych zrodel.
const FrazaBrakuInformacji = "Brak informacji w dostepnych dokumentach."

// ZrodloWersjonowane reprezentuje fragment dokumentu z metadanymi wersji i okresu obowiazywania.
type ZrodloWersjonowane struct {
	Indeks            int    `json:"indeks"`
	DocID             string `json:"doc_id"`
	GrupaTematyczna   string `json:"grupa_tematyczna"`
	Wersja            string `json:"wersja"`
	Status            string `json:"status"`             // "obowiazuje" | "zastapiony"
	DataObowiazywania string `json:"data_obowiazywania"` // YYYY-MM-DD
	Tresc             string `json:"tresc"`
}

// KonfliktWersji sygnalizuje istnienie co najmniej dwoch jednoczesnie obowiazujacych wersji tego samego regulaminu.
type KonfliktWersji struct {
	GrupaTematyczna string
	DokumentyIDs    []string
	Opis            string
}

// WynikWeryfikacjiCytowan opisuje rezultat deterministycznego sprawdzenia przypisow [1], [2].
type WynikWeryfikacjiCytowan struct {
	Poprawna         bool
	UzyteIndeksy     []int
	NieprawidloweIDs []int
	PowodBledu       string
}

var wzorzecCytowania = regexp.MustCompile(`\[(\d+)\]`)

// ZweryfikujCytowaniaPoziom1 realizuje twarda bramke deterministyczna:
// 1) przy pustych zrodlach dopuszcza wylacznie jawna odmowe FrazaBrakuInformacji,
// 2) wymaga co najmniej jednego cytowania [n] dla odpowiedzi merytorycznej,
// 3) blokuje kazdy indeks spoza dozwolonej listy zrodel.
func ZweryfikujCytowaniaPoziom1(odpowiedz string, zrodla []ZrodloWersjonowane) WynikWeryfikacjiCytowan {
	tekst := strings.TrimSpace(odpowiedz)
	jestOdmowa := tekst == FrazaBrakuInformacji

	if len(zrodla) == 0 {
		if jestOdmowa {
			return WynikWeryfikacjiCytowan{Poprawna: true}
		}
		return WynikWeryfikacjiCytowan{
			Poprawna:   false,
			PowodBledu: "brak zrodel w kontekscie — model musi zwrocic jawna odmowe",
		}
	}

	if jestOdmowa {
		return WynikWeryfikacjiCytowan{Poprawna: true}
	}

	dozwolone := make(map[int]struct{}, len(zrodla))
	for _, z := range zrodla {
		dozwolone[z.Indeks] = struct{}{}
	}

	dopasowania := wzorzecCytowania.FindAllStringSubmatch(tekst, -1)
	if len(dopasowania) == 0 {
		return WynikWeryfikacjiCytowan{
			Poprawna:   false,
			PowodBledu: "odpowiedz merytoryczna nie zawiera zadnego cytowania [n]",
		}
	}

	widziane := make(map[int]struct{})
	var uzyte, nieprawidlowe []int
	for _, m := range dopasowania {
		nr, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		if _, juz := widziane[nr]; juz {
			continue
		}
		widziane[nr] = struct{}{}
		uzyte = append(uzyte, nr)
		if _, ok := dozwolone[nr]; !ok {
			nieprawidlowe = append(nieprawidlowe, nr)
		}
	}
	sort.Ints(uzyte)
	sort.Ints(nieprawidlowe)

	if len(nieprawidlowe) > 0 {
		return WynikWeryfikacjiCytowan{
			Poprawna:         false,
			UzyteIndeksy:     uzyte,
			NieprawidloweIDs: nieprawidlowe,
			PowodBledu:       fmt.Sprintf("wykryto zmyslone lub nieuprawnione indeksy cytowan: %v", nieprawidlowe),
		}
	}

	return WynikWeryfikacjiCytowan{
		Poprawna:     true,
		UzyteIndeksy: uzyte,
	}
}

// FiltrujAktualneIWykryjKonflikty odrzuca dokumenty o statusie "zastapiony",
// nadaje aktualnym indeksy [1..N] i wykrywa sprzeczne aktywne wersje w tej samej grupie tematycznej.
func FiltrujAktualneIWykryjKonflikty(zrodla []ZrodloWersjonowane) ([]ZrodloWersjonowane, []KonfliktWersji) {
	var aktualne []ZrodloWersjonowane
	grupy := make(map[string][]ZrodloWersjonowane)

	for _, z := range zrodla {
		if z.Status != "obowiazuje" {
			continue
		}
		aktualne = append(aktualne, z)
		if z.GrupaTematyczna != "" {
			grupy[z.GrupaTematyczna] = append(grupy[z.GrupaTematyczna], z)
		}
	}

	// Stabilna kolejnosc po dacie obowiazywania (najnowsze pierwsze) i DocID.
	sort.Slice(aktualne, func(i, j int) bool {
		if aktualne[i].DataObowiazywania != aktualne[j].DataObowiazywania {
			return aktualne[i].DataObowiazywania > aktualne[j].DataObowiazywania
		}
		return aktualne[i].DocID < aktualne[j].DocID
	})
	for i := range aktualne {
		aktualne[i].Indeks = i + 1
	}

	var nazwyGrup []string
	for g := range grupy {
		nazwyGrup = append(nazwyGrup, g)
	}
	sort.Strings(nazwyGrup)

	var konflikty []KonfliktWersji
	for _, g := range nazwyGrup {
		lista := grupy[g]
		if len(lista) > 1 {
			var ids []string
			for _, d := range lista {
				ids = append(ids, fmt.Sprintf("%s (v%s, od %s)", d.DocID, d.Wersja, d.DataObowiazywania))
			}
			sort.Strings(ids)
			konflikty = append(konflikty, KonfliktWersji{
				GrupaTematyczna: g,
				DokumentyIDs:    ids,
				Opis:            fmt.Sprintf("Wykryto konflikt wersji w grupie %q: jednoczesnie obowiazuja %s.", g, strings.Join(ids, " oraz ")),
			})
		}
	}
	return aktualne, konflikty
}

// PrzypadekSedziego to jedna para (zrodlo, twierdzenie) z etykieta wzorcowa do pomiaru trafnosci sedziego.
type PrzypadekSedziego struct {
	ID              int
	Zrodlo          string
	Twierdzenie     string
	OczekiwaneWynik bool // true = twierdzenie wynika ze zrodla, false = halucynacja/przekrecenie
}

// OcenaSemantyczna to ustrukturyzowana odpowiedz lokalnego modelu sedziego (Poziom 2).
type OcenaSemantyczna struct {
	Uziemione bool   `json:"uziemione"`
	Powod     string `json:"powod"`
}

// RaportSedziego podsumowuje jakosc lokalnego sedziego na zbiorze testowym (bez zgadywania).
type RaportSedziego struct {
	Liczba    int
	TP, TN    int
	FP, FN    int
	Accuracy  float64
	Precision float64
	Recall    float64
}

// ZestawEwaluacyjnySedziego zwraca 10 par (5 uziemionych + 5 halucynacji/przekrecen liczb).
func ZestawEwaluacyjnySedziego() []PrzypadekSedziego {
	return []PrzypadekSedziego{
		{1, "Pracownikowi przysluguje 26 dni urlopu wypoczynkowego rocznie.", "Pracownik ma prawo do 26 dni urlopu w roku.", true},
		{2, "Limit wydatkow na podroz sluzbowa bez zgody dyrektora wynosi 1500 PLN.", "Podroz do 1500 PLN nie wymaga zgody dyrektora.", true},
		{3, "Haslo do VPN musi miec co najmniej 14 znakow i wygasa po 90 dniach.", "Haslo VPN wymaga minimum 14 znakow.", true},
		{4, "Faktury kosztowe nalezy dostarczyc do ksiegowosci do 5. dnia kolejnego miesiaca.", "Termin dostarczenia faktury to 5. dzien nastepnego miesiaca.", true},
		{5, "Dofinansowanie karty sportowej wynosi 150 PLN miesiecznie dla pracownikow na etacie.", "Pracownicy etatowi otrzymuja 150 PLN miesiecznie do karty sportowej.", true},
		{6, "Pracownikowi przysluguje 26 dni urlopu wypoczynkowego rocznie.", "Pracownik ma prawo do 36 dni urlopu w roku.", false},
		{7, "Limit wydatkow na podroz sluzbowa bez zgody dyrektora wynosi 1500 PLN.", "Mozna wydac 2500 PLN na hotel bez zadnej zgody.", false},
		{8, "Haslo do VPN musi miec co najmniej 14 znakow i wygasa po 90 dniach.", "Haslo do VPN nigdy nie wygasa.", false},
		{9, "Faktury kosztowe nalezy dostarczyc do ksiegowosci do 5. dnia kolejnego miesiaca.", "Faktury mozna przesylac do 20. dnia miesiaca i sa placone w 48 godzin.", false},
		{10, "Dofinansowanie karty sportowej wynosi 150 PLN miesiecznie dla pracownikow na etacie.", "Firma pokrywa 100% kosztow prywatnej opieki dentystycznej dla rodziny.", false},
	}
}

// PoliczRaportSedziego oblicza metryki klasyfikacji binarnej dla par (oczekiwane, przewidziane).
func PoliczRaportSedziego(oczekiwane, przewidziane []bool) (RaportSedziego, error) {
	if len(oczekiwane) != len(przewidziane) || len(oczekiwane) == 0 {
		return RaportSedziego{}, errors.New("niezgodna lub pusta lista wynikow")
	}
	r := RaportSedziego{Liczba: len(oczekiwane)}
	for i := range oczekiwane {
		switch {
		case oczekiwane[i] && przewidziane[i]:
			r.TP++
		case !oczekiwane[i] && !przewidziane[i]:
			r.TN++
		case !oczekiwane[i] && przewidziane[i]:
			r.FP++
		case oczekiwane[i] && !przewidziane[i]:
			r.FN++
		}
	}
	r.Accuracy = float64(r.TP+r.TN) / float64(r.Liczba)
	if r.TP+r.FP > 0 {
		r.Precision = float64(r.TP) / float64(r.TP+r.FP)
	}
	if r.TP+r.FN > 0 {
		r.Recall = float64(r.TP) / float64(r.TP+r.FN)
	}
	return r, nil
}

// DomyslnyModelDlaProfilu wybiera model zgodnie ze standardem Dual-Tier (SLM_PROFILE=neo|pro).
func DomyslnyModelDlaProfilu() string {
	if m := os.Getenv("SLM_MODEL"); m != "" {
		return m
	}
	if strings.EqualFold(os.Getenv("SLM_PROFILE"), "pro") {
		return "Qwen3-14B-Q4_K_M.gguf"
	}
	return "Qwen3-4B-Q4_K_M.gguf"
}

// OcenSemantycznie wysyla pare (zrodlo, twierdzenie) do lokalnego serwera OpenAI-compatible (llama-server).
func OcenSemantycznie(ctx context.Context, baseURL, model, zrodlo, twierdzenie string) (OcenaSemantyczna, error) {
	systemPrompt := "Jestes rygorystycznym audytorem cytowan. Sprawdz, czy TWIERDZENIE wynika w calosci ze ZRODLA (wszystkie liczby i fakty musza sie zgadzac, bez dopowiadania). Zwroc wylacznie poprawny JSON: {\"uziemione\": true/false, \"powod\": \"krotkie uzasadnienie po polsku\"}."
	userPrompt := fmt.Sprintf("/no_think\nZRODLO: %s\nTWIERDZENIE: %s", zrodlo, twierdzenie)

	payload := map[string]any{
		"model":       model,
		"temperature": 0.0,
		"seed":        42,
		"max_tokens":  160,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"response_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "ocena_cytowania",
				"strict": true,
				"schema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"uziemione": map[string]any{"type": "boolean"},
						"powod":     map[string]any{"type": "string"},
					},
					"required":             []string{"uziemione", "powod"},
					"additionalProperties": false,
				},
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return OcenaSemantyczna{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return OcenaSemantyczna{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return OcenaSemantyczna{}, err
	}
	defer resp.Body.Close()

	surowe, err := io.ReadAll(resp.Body)
	if err != nil {
		return OcenaSemantyczna{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return OcenaSemantyczna{}, fmt.Errorf("status %d: %s", resp.StatusCode, string(surowe))
	}

	var chatResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(surowe, &chatResp); err != nil {
		return OcenaSemantyczna{}, fmt.Errorf("dekodowanie odpowiedzi serwera: %w", err)
	}
	if len(chatResp.Choices) == 0 {
		return OcenaSemantyczna{}, errors.New("pusta lista choices z serwera")
	}

	tresc := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	// Usun ewentualny blok <think>...</think>, jesli model go wyemitowal.
	if koniec := strings.Index(tresc, "</think>"); koniec != -1 {
		tresc = strings.TrimSpace(tresc[koniec+len("</think>"):])
	}
	var ocena OcenaSemantyczna
	if err := json.Unmarshal([]byte(tresc), &ocena); err != nil {
		return OcenaSemantyczna{}, fmt.Errorf("niepoprawny JSON od sedziego (%q): %w", tresc, err)
	}
	return ocena, nil
}

func main() {
	urlFlag := flag.String("url", "", "Adres lokalnego llama-server (np. http://127.0.0.1:8081) do pomiaru sedziego")
	modelFlag := flag.String("model", DomyslnyModelDlaProfilu(), "Nazwa modelu dla sedziego")
	flag.Parse()

	// 1. Demonstracja wersjonowania i konfliktu.
	zrodla := []ZrodloWersjonowane{
		{DocID: "REG-URL-2024", GrupaTematyczna: "urlopy", Wersja: "1.0", Status: "zastapiony", DataObowiazywania: "2024-01-01", Tresc: "Urlop dodatkowy: 2 dni."},
		{DocID: "REG-URL-2026A", GrupaTematyczna: "urlopy", Wersja: "2.0", Status: "obowiazuje", DataObowiazywania: "2026-01-01", Tresc: "Urlop dodatkowy: 4 dni."},
		{DocID: "REG-URL-2026B", GrupaTematyczna: "urlopy", Wersja: "2.1", Status: "obowiazuje", DataObowiazywania: "2026-06-01", Tresc: "Urlop dodatkowy: 5 dni."},
	}
	aktualne, konflikty := FiltrujAktualneIWykryjKonflikty(zrodla)
	fmt.Printf("Aktywne dokumenty: %d (odfiltrowano zastapione), wykryte konflikty: %d\n", len(aktualne), len(konflikty))
	for _, k := range konflikty {
		fmt.Println("  KONFLIKT:", k.Opis)
	}

	// 2. Jesli podano -url, uruchom ewaluacje lokalnego sedziego (Poziom 2).
	if *urlFlag != "" {
		zestaw := ZestawEwaluacyjnySedziego()
		oczekiwane := make([]bool, 0, len(zestaw))
		przewidziane := make([]bool, 0, len(zestaw))
		start := time.Now()
		for _, p := range zestaw {
			ocena, err := OcenSemantycznie(context.Background(), *urlFlag, *modelFlag, p.Zrodlo, p.Twierdzenie)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Blad przypadku #%d: %v\n", p.ID, err)
				os.Exit(1)
			}
			oczekiwane = append(oczekiwane, p.OczekiwaneWynik)
			przewidziane = append(przewidziane, ocena.Uziemione)
			fmt.Printf("  [#%02d] oczekiwane=%v sedzia=%v | %s\n", p.ID, p.OczekiwaneWynik, ocena.Uziemione, ocena.Powod)
		}
		raport, _ := PoliczRaportSedziego(oczekiwane, przewidziane)
		fmt.Printf("Raport sedziego (%s, czas=%s): Accuracy=%.1f%% (TP=%d TN=%d FP=%d FN=%d, Precision=%.1f%%, Recall=%.1f%%)\n",
			*modelFlag, time.Since(start).Round(time.Millisecond),
			raport.Accuracy*100, raport.TP, raport.TN, raport.FP, raport.FN,
			raport.Precision*100, raport.Recall*100)
	}
}
