---
id: slm-15-02
title: Weryfikacja cytowań, lokalny sędzia i wersjonowanie dokumentów w RAG
difficulty: Zaawansowany
section: Faza B2B — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - 01-acl-rbac-prefiltering-i-middleware.md
  - ../11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md
---

# 2. Weryfikacja cytowań, lokalny sędzia i wersjonowanie dokumentów w RAG

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Lekcja 1: ACL i RBAC w lokalnym RAG](01-acl-rbac-prefiltering-i-middleware.md) oraz [Moduł 11: Ewaluacja i LLM-as-a-Judge](../11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md). Nie musisz znać zaawansowanych metryk NLP — policzymy klasyczne `Accuracy`, `Precision` i `Recall` na małym, jawnym zestawie 10 par w Go.
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Zbudować dwupoziomową bramkę weryfikacji cytowań: szybki, deterministyczny **Poziom 1** w Go (blokujący zmyślone indeksy `[2]` i odpowiedzi bez źródeł) oraz semantyczny **Poziom 2** z lokalnym sędzią na `llama-server`.
  2. Zmierzyć realną trafność lokalnego sędziego (TP, TN, FP, FN) na zestawie testowym zamiast zakładać, że większy model zawsze ocenia lepiej.
  3. Zaimplementować wersjonowanie dokumentów (`obowiazuje` / `zastapiony`, `data_obowiazywania`) i automatyczne wykrywanie sprzecznych regulaminów, zanim trafią do promptu.

---

W [Lekcji 1](01-acl-rbac-prefiltering-i-middleware.md) dopilnowaliśmy, żeby pracownik widział wyłącznie dokumenty, do których ma uprawnienia. Nawet przy szczelnym ACL lokalny system RAG może jednak wprowadzić pracownika w błąd na trzy sposoby. Po pierwsze, gdy baza zwróci zero pasujących dokumentów, model potrafi „pomocnie” odpowiedzieć z pamięci własnych wag. Po drugie, model może dopisać na końcu zdania zmyślony numer przypisu `[2]`, mimo że dostał tylko jeden dokument `[1]`, albo zacytować poprawny numer `[1]`, ale przekręcić liczbę z „26 dni urlopu” na „36 dni”. Po trzecie, w firmowej bazie niemal zawsze leżą obok siebie stara i nowa wersja tego samego regulaminu — jeśli obie trafią do kontekstu, model zaczyna zgadywać.

W tej lekcji zbudujemy w Go kompletny filtr (`code/02-cytowania-sedzia-wersje/`), który rozwiązuje wszystkie trzy problemy: deterministyczną bramkę cytowań, kalibrowanego lokalnego sędziego semantycznego oraz detektor wersji i konfliktów dokumentów.

## 1. Poziom 1 (deterministyczny): indeksy cytowań i twarda odmowa

Pierwsza warstwa obrony nie używa w ogóle modelu językowego, działa poniżej `0,1 ms` i kosztuje zero tokenów. Każdemu uprawnionemu dokumentowi przekazywanemu do promptu nadajemy numer porządkowy `[1]`, `[2]`, ..., `[N]`. Zanim odpowiedź wygenerowana przez SLM trafi do użytkownika, przepuszczamy ją przez funkcję `ZweryfikujCytowaniaPoziom1`:

1. **Pusty kontekst (`len(zrodla) == 0`):** jedyną dopuszczalną odpowiedzią jest dokładna stała `FrazaBrakuInformacji` (`"Brak informacji w dostepnych dokumentach."`). Każda próba wygenerowania tekstu z pamięci wag zostaje zablokowana.
2. **Wymóg przypisu dla odpowiedzi merytorycznej:** jeśli źródła istnieją, a odpowiedź nie jest odmową, musi zawierać co najmniej jeden znacznik `[n]` wyciągnięty wyrażeniem regularnym `\[(\d+)\]`.
3. **Kontrola zbioru dozwolonych indeksów:** każdy użyty numer `n` musi należeć do zbioru indeksów przekazanych źródeł. Jeśli model dostał tylko `[1]`, a w odpowiedzi napisał `"...premia 10% [2]"`, walidator natychmiast odrzuca odpowiedź i zwraca listę `NieprawidloweIDs = [2]`.

```mermaid
flowchart LR
    DOCS["Dokumenty po ACL"] --> VER["Filtr wersji (obowiazuje / konflikty)"]
    VER --> SLM["Lokalny SLM generuje odpowiedź z [1], [2]"]
    SLM --> P1["Poziom 1: Walidator indeksów (< 0,1 ms)"]
    P1 -->|"Błąd / brak źródeł"| BLOCK["Odmowa lub ponowienie"]
    P1 -->|"OK"| P2["Poziom 2: Lokalny sędzia semantyczny (opcjonalny / audyt)"]
```

## 2. Poziom 2 (semantyczny): lokalny sędzia i prawdziwy pomiar trafności

Walidacja z Poziomu 1 ma jedną oczywistą granicę: potwierdza, że przypis `[1]` **istnieje**, ale nie sprawdzi, czy zdanie stojące przed `[1]` zgadza się co do liczb i faktów z treścią dokumentu nr 1. Jeśli dokument mówi *„26 dni urlopu”*, a model napisze *„36 dni urlopu [1]”*, Poziom 1 przepuści taką odpowiedź.

Do wyłapania takich przekręceń używamy **lokalnego sędziego semantycznego** (wzorzec *LLM-as-a-Judge* z [Modułu 11](../11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md)), wymuszając sztywny schemat JSON (`{"uziemione": true/false, "powod": "..."}`) przez `response_format: json_schema`, przy `temperature: 0` i `seed: 42`.

Nigdy jednak nie zakładaj „na słowo”, że sędzia działa dobrze — a już szczególnie nie zakładaj, że większy model automatycznie pokona mniejszy na tym samym prompcie. W naszym pakiecie zbudowaliśmy 10-elementowy zestaw testowy (`ZestawEwaluacyjnySedziego()`: 5 par uziemionych + 5 halucynacji i przekręceń liczb) i uruchomiliśmy go na prawdziwym `llama-server` na obu profilach (Apple M4 Pro, 48 GiB RAM, `llama-server 1.1.1`, ten sam prompt z `/no_think`):

| Profil i model (Apache 2.0) | Czas (10 par) | TP | TN | FP (przepuszczone halucynacje) | FN (fałszywe odrzucenia) | Accuracy | Precision | Recall |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| **NEO:** `Qwen3-4B-Q4_K_M.gguf` | `12,13 s` | `5` | `5` | `0` | `0` | **`100,0%`** | `100,0%` | `100,0%` |
| **PRO:** `Qwen3-14B-Q4_K_M.gguf` | `32,14 s` | `2` | `5` | `0` | `3` | **`70,0%`** | `100,0%` | `40,0%` |

Zwróć uwagę na ten wynik, bo obala popularny mit! Oba modele osiągnęły **`FP = 0` (`Precision = 100,0%`)**, czyli żaden nie przepuścił ani jednej halucynacji. Natomiast większy `Qwen3-14B` przy tym samym prompcie ze słowem „rygorystycznym” i wyłączonym myśleniem (`/no_think`) okazał się **zbyt surowy**: odrzucił 3 poprawne parafrazy (`FN = 3`, w tym jedną przez drobną różnicę sformułowania „do 5. dnia” vs „5. dzień”, a w przypadku `#05` pomylił nawet słowo „źródło” ze „zdjęciem”). Mniejszy `Qwen3-4B` był nie tylko **2,6× szybszy** (`1,21 s` vs `3,21 s` na parę), ale na tym konkretnym prompcie i zestawie uzyskał `100,0%`. Wniosek produkcyjny: **każdego sędziego kalibruj na jawnym zbiorze testowym po każdej zmianie modelu lub promptu**.

> **W produkcji:** Ponieważ sędzia semantyczny dodaje ponad `1,2 s` na pojedyncze twierdzenie (na NEO), w aplikacjach czasu rzeczywistego uruchamiaj **Poziom 1 synchronicznie** dla każdej odpowiedzi, a **Poziom 2** albo wyłącznie dla zapytań wysokiego ryzyka (prawo, finanse, HR), albo asynchronicznie w tle do raportów jakości.

## 3. Wersjonowanie dokumentów i jawne zgłaszanie sprzeczności

W firmowych bazach wiedzy regularnie pojawiają się dwie sytuacje:
1. **Dokument nieaktualny:** regulamin z 2024 roku został zastąpiony wersją z 2026 roku, ale oba pliki leżą w katalogu. Jeśli oba trafią do indeksu bez metadanych `status` (`obowiazuje` / `zastapiony`) i `data_obowiazywania`, model widzi dwie sprzeczne liczby i losowo wybiera jedną z nich.
2. **Dwa jednocześnie obowiązujące regulaminy w tej samej grupie tematycznej:** np. dział HR opublikował wersję `2.1`, ale zapomniał oznaczyć wersję `2.0` jako `zastapiony`.

Nasza funkcja `FiltrujAktualneIWykryjKonflikty` rozwiązuje oba przypadki deterministycznie przed wywołaniem SLM: najpierw odrzuca wszystkie fragmenty o statusie innym niż `obowiazuje`, sortuje aktywne od najnowszej daty obowiązywania i nadaje im indeksy `[1..N]`, a następnie grupuje je po `GrupaTematyczna`. Jeśli w jednej grupie znajdują się co najmniej dwa obowiązujące dokumenty, zwraca jawny obiekt `KonfliktWersji` — aplikacja może wtedy poinformować użytkownika o konflikcie wersji i wskazać oba dokumenty zamiast pozwalać modelowi zgadywać.

## 4. Kompletny kod w Go i weryfikacja

<details>
<summary>Pełny kod: <code>02-cytowania-sedzia-wersje/go.mod</code>, <code>main.go</code> i <code>main_test.go</code></summary>

```go
// plik: 02-cytowania-sedzia-wersje/go.mod
module cytowania_sedzia_wersje

go 1.24
```

```go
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
```

```go
// plik: 02-cytowania-sedzia-wersje/main_test.go
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWeryfikacjaCytowanPusteZrodlaWymuszaOdmowe(t *testing.T) {
	if w := ZweryfikujCytowaniaPoziom1(FrazaBrakuInformacji, nil); !w.Poprawna {
		t.Fatalf("jawna odmowa przy pustych zrodlach powinna byc poprawna: %+v", w)
	}
	if w := ZweryfikujCytowaniaPoziom1("Pracownik ma 26 dni urlopu [1].", nil); w.Poprawna {
		t.Fatal("odpowiedz merytoryczna przy pustych zrodlach musi zostac odrzucona")
	}
}

func TestWeryfikacjaCytowanWykrywaZmysloneIndeksyIBrakPrzypisu(t *testing.T) {
	zrodla := []ZrodloWersjonowane{
		{Indeks: 1, DocID: "REG-1", Status: "obowiazuje"},
	}

	if w := ZweryfikujCytowaniaPoziom1("Urlop wynosi 26 dni [1].", zrodla); !w.Poprawna {
		t.Fatalf("poprawne cytowanie [1] powinno przejsc: %+v", w)
	}
	if w := ZweryfikujCytowaniaPoziom1("Urlop wynosi 26 dni.", zrodla); w.Poprawna {
		t.Fatal("brak jakiegokolwiek cytowania powinien zostac odrzucony")
	}
	w := ZweryfikujCytowaniaPoziom1("Urlop wynosi 26 dni [1], a premia 10% [2].", zrodla)
	if w.Poprawna || len(w.NieprawidloweIDs) != 1 || w.NieprawidloweIDs[0] != 2 {
		t.Fatalf("zmyslone cytowanie [2] musi zostac wykryte, otrzymano: %+v", w)
	}
}

func TestWersjonowanieOdrzucaZastapioneIWykrywaKonflikt(t *testing.T) {
	wejscie := []ZrodloWersjonowane{
		{DocID: "DEL-2023", GrupaTematyczna: "delegacje", Wersja: "1.0", Status: "zastapiony", DataObowiazywania: "2023-01-01"},
		{DocID: "DEL-2025", GrupaTematyczna: "delegacje", Wersja: "2.0", Status: "obowiazuje", DataObowiazywania: "2025-01-01"},
		{DocID: "DEL-2026", GrupaTematyczna: "delegacje", Wersja: "2.1", Status: "obowiazuje", DataObowiazywania: "2026-03-01"},
		{DocID: "VPN-2026", GrupaTematyczna: "vpn", Wersja: "1.0", Status: "obowiazuje", DataObowiazywania: "2026-01-01"},
	}

	aktualne, konflikty := FiltrujAktualneIWykryjKonflikty(wejscie)
	if len(aktualne) != 3 {
		t.Fatalf("oczekiwano 3 aktywnych dokumentow (bez zastapionego), otrzymano %d", len(aktualne))
	}
	for _, d := range aktualne {
		if d.DocID == "DEL-2023" {
			t.Fatal("dokument zastapiony nie powinien trafic do kontekstu")
		}
	}
	if len(konflikty) != 1 || konflikty[0].GrupaTematyczna != "delegacje" {
		t.Fatalf("oczekiwano dokladnie 1 konfliktu w grupie delegacje, otrzymano: %+v", konflikty)
	}
}

func TestPoliczRaportSedziego(t *testing.T) {
	oczekiwane := []bool{true, true, false, false}
	przewidziane := []bool{true, false, false, true}
	r, err := PoliczRaportSedziego(oczekiwane, przewidziane)
	if err != nil {
		t.Fatalf("PoliczRaportSedziego: %v", err)
	}
	if r.TP != 1 || r.TN != 1 || r.FP != 1 || r.FN != 1 || r.Accuracy != 0.5 {
		t.Fatalf("bledne metryki raportu: %+v", r)
	}
}

func TestOcenSemantyczniePrzezSerwerHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{
					"content": `<think>sprawdzam liczby</think>{"uziemione":false,"powod":"Zrodlo podaje 26 dni, nie 36."}`,
				}},
			},
		})
	}))
	defer srv.Close()

	ocena, err := OcenSemantycznie(context.Background(), srv.URL, "test-model", "26 dni urlopu", "36 dni urlopu")
	if err != nil {
		t.Fatalf("OcenSemantycznie: %v", err)
	}
	if ocena.Uziemione || !strings.Contains(ocena.Powod, "26") {
		t.Fatalf("nieoczekiwana ocena sedziego: %+v", ocena)
	}
}
```

</details>

Uruchomienie testów jednostkowych i ewaluacji lokalnego sędziego (w terminalu 1 startujesz `llama-server` na modelu z cache, np. `Qwen3-4B-Q4_K_M.gguf` ~2,5 GiB RAM; w terminalu 2 uruchamiasz Go z katalogu `13-bezpieczenstwo-wiedzy-firmowej/code/02-cytowania-sedzia-wersje/`):

```console
go vet ./... && go test -v ./... && go run . -url http://127.0.0.1:18081 -model Qwen3-4B-Q4_K_M.gguf
```

```text
# Przykładowe wyjście (profil NEO, Qwen3-4B-Q4_K_M.gguf, llama-server 1.1.1, Apple M4 Pro)
Aktywne dokumenty: 2 (odfiltrowano zastapione), wykryte konflikty: 1
  KONFLIKT: Wykryto konflikt wersji w grupie "urlopy": jednoczesnie obowiazuja REG-URL-2026A (v2.0, od 2026-01-01) oraz REG-URL-2026B (v2.1, od 2026-06-01).
  [#01] oczekiwane=true sedzia=true | Twierdzenie jest prawdziwe, ponieważ zgodnie ze źródłem pracownik ma prawo do 26 dni urlopu wypoczynkowego rocznie.
  ...
  [#06] oczekiwane=false sedzia=false | Twierdzenie nie wynika z źródła. Źródło podaje, że pracownik ma 26 dni urlopu wypoczynkowego rocznie, a twierdzenie mówi, że ma 36 dni, co nie zgadza się z danymi z źródła.
  ...
Raport sedziego (Qwen3-4B-Q4_K_M.gguf, czas=12.13s): Accuracy=100.0% (TP=5 TN=5 FP=0 FN=0, Precision=100.0%, Recall=100.0%)
```

Pełne wyjście wszystkich 10 par dla NEO i PRO oraz wynik testu mutacyjnego (wyłączenie blokady zmyślonych indeksów w `ZweryfikujCytowaniaPoziom1`) znajdziesz w [dzienniku weryfikacji](weryfikacja/02-weryfikacja-cytowan-sedzia-i-wersje.md).

## Ćwiczenia

1. **Test mutacyjny Poziomu 1:** W `code/02-cytowania-sedzia-wersje/main.go` zmień warunek `if len(nieprawidlowe) > 0` na `if false && len(nieprawidlowe) > 0` i uruchom `go test -v ./...`. Upewnij się, że `TestWeryfikacjaCytowanWykrywaZmysloneIndeksyIBrakPrzypisu` pada, a potem cofnij zmianę.
2. **Kalibracja promptu sędziego PRO:** Jeśli masz dostęp do profilu PRO (`Qwen3-14B-Q4_K_M.gguf`), uruchom `go run . -url ...` najpierw z obecnym promptem, a następnie dopisz w `systemPrompt` jedno zdanie: *„Akceptuj poprawne parafrazy zachowujące te same liczby i znaczenie.”* Porównaj `Accuracy`, `FP` i `FN` przed i po zmianie.

<details>
<summary>Rozwiązania referencyjne</summary>

1. Po wyłączeniu warunku `len(nieprawidlowe) > 0` test `TestWeryfikacjaCytowanWykrywaZmysloneIndeksyIBrakPrzypisu` pada z komunikatem `zmyslone cytowanie [2] musi zostac wykryte`, ponieważ funkcja zwraca `Poprawna: true` mimo indeksu `[2]` spoza jedynego źródła `[1]`.
2. Złagodzenie instrukcji (wyraźne dopuszczenie parafraz o tych samych liczbach i znaczeniu) redukuje nadmierną surowość (`FN`) modelu `14B` w trybie `/no_think`. Kluczowa zasada: po każdej zmianie promptu musisz sprawdzić, czy `FP` nadal wynosi `0` — bo zbyt łagodny sędzia zacznie przepuszczać halucynacje.

</details>

## Ściągawka

| Warstwa | Co sprawdza | Czas / koszt | Czego nie wykryje |
|---|---|---|---|
| **Poziom 1** (deterministyczny) | Istnienie `[n]`, zbiór dozwolonych indeksów, odmowa przy pustym kontekście | `< 0,1 ms`, bez modelu | Przekręcenia liczby w zdaniu z poprawnym `[1]` |
| **Poziom 2** (lokalny sędzia) | Czy twierdzenie semantycznie wynika ze źródła | `~1,2 s` (4B) – `3,2 s` (14B) | Błędów samego promptu sędziego bez kalibracji |
| **Filtr wersji** | Status `obowiazuje/zastapiony` + konflikty w `GrupaTematyczna` | `< 0,1 ms` | Sprzeczności między dokumentami bez metadanych wersji |

## Podsumowanie

1. Deterministyczny Poziom 1 jest tani (`< 0,1 ms`) i całkowicie eliminuje odpowiedzi bez źródeł oraz zmyślone indeksy cytowań `[2]`.
2. Semantyczny Poziom 2 wyłapuje subtelne przekręcenia liczb i dopowiedzenia spoza źródła, ale jego trafność trzeba **mierzyć** (`Accuracy / Precision / Recall`) — w naszym pomiarze na tym samym prompcie `Qwen3-4B` osiągnął `100%` (`12,13 s`), podczas gdy `Qwen3-14B` odrzucał poprawne parafrazy (`70%`, `32,14 s`).
3. Wersjonowanie dokumentów (`status`, `data_obowiazywania`, `grupa_tematyczna`) musi działać deterministycznie przed wywołaniem SLM, a konflikty między dwiema obowiązującymi wersjami trzeba zgłaszać jawnie.

---

**Poprzednia lekcja:** [1. ACL i RBAC w lokalnym RAG — pre-filtering, izolacja najemców i middleware w Go](01-acl-rbac-prefiltering-i-middleware.md) · **Następna lekcja:** [3. PII Vault, niezmienny log audytowy i prawo do usunięcia w lokalnym RAG](03-pii-vault-audyt-i-prawo-do-usuniecia.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
