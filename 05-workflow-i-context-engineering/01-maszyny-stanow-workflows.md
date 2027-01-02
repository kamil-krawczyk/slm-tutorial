---
id: "01"
title: "Maszyny stanów (Workflows) zamiast wolnych agentów i pętle samonaprawcze"
difficulty: "intermediate"
section: "05-workflow-i-context-engineering"
prerequisites:
  - "04-inzynieria-wyjscia-i-bezpieczenstwo/04-bezpieczenstwo-guardrails-pii.md"
---

# 1. Maszyny stanów (Workflows) zamiast wolnych agentów i pętle samonaprawcze

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [Moduł 4: Inżynieria wyjścia, Tool Use i Bezpieczeństwo](../04-inzynieria-wyjscia-i-bezpieczenstwo/README.md) oraz pobrany model `Qwen/Qwen3-4B-GGUF:Q4_K_M` (2,32 GiB).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Zrozumieć, dlaczego otwarte, autonomiczne „wolne agenty” (pętla *ReAct* z pełną swobodą planowania) zawodzą na małych modelach `1B–8B`.
  2. Zaprojektować i zaimplementować w Go deterministyczną **maszynę stanów (Workflow)**: **`Router → Ekstraktor → Walidator → Generator`** z bezpieczną eskalacją do człowieka.
  3. Zbudować **pętlę samonaprawczą (*retry with error feedback*)**, która automatycznie odsyła konkretny komunikat błędu walidacji do modelu, oraz zaobserwować prawdziwą samonaprawę na żywym `Qwen3-4B-Q4_K_M`.

---

## Problem: „dałem modelowi 4B pętlę agenta i kręcił się w kółko przez minutę”

W mediach branżowych dominuje wizja „autonomicznego agenta AI”: dajesz modelowi opis celu, dziesięć narzędzi i pętlę `while !done`, licząc na to, że sam ułoży plan, poprawi błędy i dowiezie wynik. Na gigantycznych modelach chmurowych to podejście czasem działa — choć nawet tam bywa nieprzewidywalne i drogie. Na lokalnych SLM (`1.5B–8B`) otwarta autonomia **prawie zawsze kończy się katastrofą produkcyjną**.

W praktyce możesz jednak osiągnąć na `Qwen3-4B` niezawodność bliską 100% — pod warunkiem, że **odwrócisz kontrolę**: to nie model steruje przebiegiem programu, lecz **deterministyczny kod aplikacji prowadzi maszynę stanów**, a mały model pełni w niej rolę wyspecjalizowanych, krótkich mikro-funkcji na pojedynczych krokach.

## 1. Dlaczego wolne agenty zawodzą na modelach `1B–8B`?

Powodów porażki otwartych pętli agentowych (*ReAct: Thought → Action → Observation*) na małych modelach jest cztery i wszystkie wynikają bezpośrednio z mechanizmów poznanych w Modułach 1–4:

1. **Błędy kumulują się wykładniczo.** Jeśli pojedyncza decyzja małego modelu w otwartym planowaniu ma 85% skuteczności, to po 5 niezależnych krokach agenta prawdopodobieństwo bezbłędnego ukończenia całej sekwencji spada do $0{,}85^5 \approx 0{,}44$ (`44%`). Przy 10 krokach to już poniżej 20%!
2. **Pętle powtórzeń i gubienie celu.** Gdy narzędzie zwróci błąd lub nieoczekiwany wynik, mały model często wywołuje dokładnie to samo narzędzie z dokładnie tymi samymi błędnymi argumentami trzy razy z rzędu, aż wyczerpie kontekst.
3. **Zapychanie ciasnego okna kontekstowego.** Każdy krok agenta dokłada kolejne bloki przemyśleń, zapytań i surowych JSON-ów do historii. Po kilku iteracjach na profilu `neo` (8 GB, kontekst `4k`) kończy się okno i model traci początkowe instrukcje.
4. **Brak testowalności.** Trudno napisać deterministyczny test jednostkowy dla „agenta, który sam wymyśla plan”. Natomiast dla jawnej maszyny stanów z interfejsem `KlientLLM` przetestujesz każdą ścieżkę — w tym samonaprawę i eskalację — w milisekundach!

## 2. Wzorzec produkcyjny: `Router → Ekstraktor → Walidator → Generator`

Zamiast otwartej pętli budujemy **jawną maszynę stanów** z ograniczoną liczbą przejść i twardym stanem awaryjnym `ESKALACJA_DO_CZLOWIEKA`:

```mermaid
flowchart LR
    S[START] --> R[KLASYFIKACJA<br/>Router JSON]
    R --> E[EKSTRAKCJA<br/>JSON Schema]
    E --> V{WALIDACJA<br/>Reguły w kodzie}
    V -- "błędy & próba < max" --> E
    V -- "błędy & limit wyczerpany" --> X[ESKALACJA_DO_CZLOWIEKA]
    V -- "OK" --> G[GENERACJA<br/>Szkic odpowiedzi]
    G --> D[GOTOWE]
```

Przyjrzyj się odpowiedzialności każdego stanu — zauważ, jak mało musi umieć model w pojedynczym kroku:
- **`KLASYFIKACJA` (Router):** jedno proste zadanie ze sztywnym JSON Schema (`REKLAMACJA | FAKTURA | AWARIA`), maks. `32` tokeny. Model nie musi rozumieć jeszcze ani kwot, ani formatu numeru zamówienia.
- **`EKSTRAKCJA`:** wydobywa pola `nr_zamowienia`, `kwota_pln`, `priorytet` i `streszczenie` zgodnie z JSON Schema.
- **`WALIDACJA` (czysty kod aplikacji — ZERO AI!):** sprawdza reguły biznesowe firmy, których model nie musi pamiętać na pamięć, np. format numeru `^ZAM-\d{4}-\d{3,}$`, dodatnią kwotę przy reklamacji oraz **regułę polityki firmy**: *każda sprawa powyżej `5 000 PLN` musi dostać priorytet `WYSOKI` — nawet jeśli sam klient w mailu napisał „sprawa nie jest pilna”!*
- **Pętla samonaprawcza (*retry with error feedback*):** jeśli walidator zwróci błędy, maszyna **nie poddaje się i nie zgaduje w ciemno** — dopisuje konkretny, precyzyjny komunikat błędu walidacji do promptu kolejnej próby ekstrakcji (np. *„dla kwoty 7800.00 PLN (> 5000 PLN) priorytet musi wynosić WYSOKI (otrzymano NISKI)”*). Małe modele `4B` są zaskakująco dobre w poprawianiu **konkretnego, wskazanego palcem błędu**!
- **`ESKALACJA_DO_CZLOWIEKA`:** jeśli po `maksProb` (np. `3`) rekord nadal nie spełnia reguł (bo w mailu w ogóle zabrakło numeru zamówienia), maszyna kończy deterministycznie w stanie eskalacji, zamiast zmyślać dane i wysyłać błędną odpowiedź klientowi.
- **`GENERACJA`:** dostaje na wejście **wyłącznie zweryfikowany JSON** (nie surowy, chaotyczny mail!) i w 3 zdaniach układa uprzejmy szkic odpowiedzi.

## 3. Implementacja maszyny stanów w Go (`01-workflow-maszyna-stanow`)

Zwróć uwagę na architekturę kodu poniżej: dzięki małemu interfejsowi `KlientLLM` cała logika przejść, pętla samonaprawcza i eskalacja po przekroczeniu limitu są w 100% pokryte szybkimi testami jednostkowymi w [main_test.go](code/01-workflow-maszyna-stanow/main_test.go) bez uruchamiania modelu, a w `main()` podpinamy prawdziwy `klientHTTP` rozmawiający z `llama-server`.

```go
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
```

## 4. Uruchomienie na żywym `Qwen3-4B` i obserwacja samonaprawy

Uruchom `llama-server` na `Qwen/Qwen3-4B-GGUF:Q4_K_M` (port `8080`), a następnie z katalogu `05-workflow-i-context-engineering/code/01-workflow-maszyna-stanow/` uruchom testy i program:

```console
go test -v ./... && go run . -url http://127.0.0.1:8080 -model Qwen/Qwen3-4B-GGUF:Q4_K_M
```

Rzeczywiste wyjście na Apple M4 Pro:

```text
=== Reklamacja wysokiej wartości (wyzwala regułę priorytetu > 5000 PLN) ===
  Ścieżka stanów: [START KLASYFIKACJA EKSTRAKCJA WALIDACJA EKSTRAKCJA WALIDACJA GENERACJA GOTOWE]
  Stan końcowy:   GOTOWE (próby naprawy: 1)
  Zweryfikowane:  {Kategoria:REKLAMACJA NrZamowienia:ZAM-2026-412 KwotaPLN:7800 Priorytet:WYSOKI Streszczenie:Zgłoszenie reklamacyjne dotyczące uszkodzonego serwera rackowego o wartości 7800 PLN. Sprawa nie jest pilna, ale z powodu kwoty powyżej 5000 PLN priorytet został ustawiony na WYSOKI.}
  Szkic odp.:     Potwierdzam numer zamówienia ZAM-2026-412 oraz priorytet WYSOKI na podstawie zweryfikowanego rekordu JSON. Reklamacja dotycząca uszkodzonego serwera rackowego o wartości 7800 PLN została przyjęta do rozpatrzenia. Dalsze kroki będą prowadzone zgodnie z zasadami reklamacji.

=== Faktura ze źle zapisanym numerem w tekście ===
  Ścieżka stanów: [START KLASYFIKACJA EKSTRAKCJA WALIDACJA GENERACJA GOTOWE]
  Stan końcowy:   GOTOWE (próby naprawy: 0)
  Zweryfikowane:  {Kategoria:FAKTURA NrZamowienia:ZAM-2026-889 KwotaPLN:450 Priorytet:NISKI Streszczenie:Prośba o duplikat faktury do zamówienia 2026/889 (kwota 450 PLN, nic pilnego).}
  Szkic odp.:     Potwierdzam numer zamówienia ZAM-2026-889. Priorytet zamówienia jest niski. Faktura będzie wydawana na podstawie zweryfikowanego rekordu JSON.
```

Spójrz na pierwszą ścieżkę stanów:
`[START KLASYFIKACJA EKSTRAKCJA WALIDACJA EKSTRAKCJA WALIDACJA GENERACJA GOTOWE]` (`próby naprawy: 1`)!
Dokładnie tak działa produkcyjna maszyna stanów na małym modelu:
1. W pierwszej próbie ekstrakcji `Qwen3-4B` zasugerował się słowami klienta *„Sprawa nie jest pilna”* i ustawił niższy priorytet.
2. Deterministyczny walidator `WalidujZgloszenie` w Go odrzucił rekord z jasnym powodem (`dla kwoty 7800.00 PLN (> 5000 PLN) priorytet musi wynosić WYSOKI`).
3. Pętla samonaprawcza wysłała ten komunikat z powrotem do kroku `EKSTRAKCJA` — w drugiej próbie model poprawił priorytet na `WYSOKI` i dopisał zwięzłe uzasadnienie w streszczeniu, dzięki czemu cały pipeline domknął się czysto w stanie `GOTOWE`!

> **W produkcji:** pamiętaj o dwóch regułach higieny pętli samonaprawczej. Po pierwsze, **nie doklejaj nieskończonej historii wszystkich nieudanych prób** — przekazuj wyłącznie oryginalne wejście i błędy z ostatniej próby, żeby nie zaśmiecać kontekstu. Po drugie, **ustal sztywny limit `maksProb` (`2–3`)** i loguj liczbę prób naprawy oraz ścieżkę przejść `SciezkaStanow` jako metrykę obserwowalności (Moduł 11): jeśli odsetek napraw przekracza 15–20%, to znak, że warto doprecyzować prompt ekstrakcji albo przenieść prostą regułę (jak podbicie priorytetu powyżej 5 000 PLN) bezpośrednio do deterministycznej funkcji normalizującej w kodzie aplikacji! Dzięki zapisywaniu dokładnej listy stanów w logach diagnostycznych możesz po wdrożeniu w sekundę policzyć, który krok najczęściej wymaga poprawki, ile kosztuje średnio jedno zgłoszenie w tokenach i które przypadki kończą się eskalacją do pracownika.

## Ćwiczenia

1. **Test ścieżki `ESKALACJA_DO_CZLOWIEKA` na żywym modelu.** Dodaj w `main.go` trzecie zgłoszenie bez żadnego numeru zamówienia (np. `"Dzień dobry, coś nie działa mi w panelu od rana, proszę o pomoc."`) i uruchom program. Czy maszyna kończy bezpiecznie w stanie `ESKALACJA_DO_CZLOWIEKA` po 3 próbach, czy model próbuje zmyślić fikcyjny numer `ZAM-2026-001`? *(Jeśli model zmyśli numer — dodaj w walidatorze sprawdzenie, czy cyfry numeru zamówienia faktycznie występują w oryginalnym tekście zgłoszenia!)*
2. **Dodanie kroku audytu PII przed `GENERACJA`.** Połącz wiedzę z Modułu 4: wstaw pomiędzy `START` a `KLASYFIKACJA` stan `GUARDRAIL`, który odrzuca zgłoszenia z wykrytym wzorcem Prompt Injection jeszcze przed pierwszym wywołaniem LLM.
3. **Analiza rachunku niezawodności.** Porównaj dwa podejścia dla 4-krokowego procesu na modelu 4B: *(a)* wolny agent bez walidacji (skuteczność kroku `85%`), *(b)* maszyna stanów z deterministycznym walidatorem i 1 automatyczną próbą naprawy (skuteczność 1. próby `85%`, skuteczność naprawy przy czytelnym błędzie `90%`). Policz prawdopodobieństwo sukcesu całego kroku ekstrakcji po dodaniu jednej pętli samonaprawczej.

<details><summary>Rozwiązania referencyjne</summary>

1. **Ochrona przed halucynacją brakującego numeru:** małe modele naciskane błędem walidacji `musi pasować do wzorca ZAM-RRRR-NNN` potrafią w drugiej próbie wymyślić fikcyjny numer `ZAM-2026-001`! Dodanie w `WalidujZgloszenie` sprawdzenia *groundingu* (czy ciąg cyfr po `ZAM-RRRR-` istnieje w oryginalnym `trescZgloszenia`) całkowicie blokuje zmyślanie i kieruje niekompletne zgłoszenie do `ESKALACJA_DO_CZLOWIEKA`.
2. **Stan `GUARDRAIL`:** dodaj stałą `StanGuardrail StanWorkflow = "GUARDRAIL"`, wywołaj funkcję filtrującą przed `StanKlasyfikacja`, a przy wykryciu ataku zapisz powód w `wynik.PowodBledow` i zakończ natychmiast ze stanem `StanEskalacja` (0 wywołań LLM!).
3. **Matematyka pętli samonaprawczej:** jeśli szansa błędu w pierwszej próbie wynosi `15%` (`0,15`), a pętla *error feedback* naprawia `90%` tych błędów, to szansa końcowej porażki spada do $0{,}15 \times 0{,}10 = 0{,}015$ (`1,5%`), czyli skuteczność kroku rośnie z **`85%` do `98,5%`** — a dla czterech takich kroków łączna niezawodność rośnie z $0{,}85^4 \approx 0{,}52$ (`52%`) do $0{,}985^4 \approx 0{,}94$ (**`94%`**)!

</details>

## Ściągawka

| Element architektury | Wolny agent (*ReAct*) na SLM | Maszyna stanów (*Workflow*) |
|---|---|---|
| Kto decyduje o kolejnym kroku? | Model (niedeterministycznie) | **Kod aplikacji** (jawny `switch` / graf stanów) |
| Koszt błędu pojedynczego kroku | Pętla lub cichy zły wynik | **Deterministyczny walidator + pętla *error feedback*** (`maksProb=2–3`) |
| Testowalność w CI/CD | Bardzo trudna | **100% testów jednostkowych** przez interfejs `KlientLLM` |
| Brak danych w wejściu | Częsta halucynacja | Jawny stan końcowy **`ESKALACJA_DO_CZLOWIEKA`** |

## Podsumowanie

1. Na małych modelach `1B–8B` otwarte agenty gubią cel i wpadają w pętle; niezawodność daje dopiero **maszyna stanów sterowana kodem aplikacji** (`Router → Ekstraktor → Walidator → Generator`).
2. **Pętla samonaprawcza (*retry with error feedback*)** wykryła w naszym teście na `Qwen3-4B` zbyt niski priorytet przy reklamacji na `7 800 PLN` i w jednej iteracji poprawiła rekord do stanu `GOTOWE`.
3. Zawsze dodawaj twardy stan **`ESKALACJA_DO_CZLOWIEKA`** po wyczerpaniu limitu prób oraz weryfikuj, czy model nie zmyślił brakujących danych pod presją walidatora.
4. Kiedy maszyna stanów i rozmowa działają dłużej na profilu `neo` (8 GB), pojawia się problem ciasnego okna kontekstowego `4k–8k` — rozwiążemy go w **Lekcji 2** za pomocą **Context Engineeringu** i lokalnego magazynu faktów w SQLite.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 4, Lekcja 4: Bezpieczeństwo SLM, Guardrails i Privacy Proxy](../04-inzynieria-wyjscia-i-bezpieczenstwo/04-bezpieczenstwo-guardrails-pii.md) · **Następna lekcja:** [2. Context Engineering w ciasnym oknie `4k–8k`](02-context-engineering.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
