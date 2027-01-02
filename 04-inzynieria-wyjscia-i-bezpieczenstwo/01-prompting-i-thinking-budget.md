---
id: "01"
title: "Prompt engineering dla SLM i kontrola budżetu myślenia (Thinking Budget)"
difficulty: "beginner"
section: "04-inzynieria-wyjscia-i-bezpieczenstwo"
prerequisites:
  - "03-ekosystem-i-optymalizacja/03-prefix-caching-i-speculative-decoding.md"
---

# 1. Prompt engineering dla SLM i kontrola budżetu myślenia (*Thinking Budget*)

## Informacje o module

- **Poziom trudności:** beginner
- **Wymagania wstępne:** [Moduł 3, Lekcja 3: Prefix Caching i Speculative Decoding](../03-ekosystem-i-optymalizacja/03-prefix-caching-i-speculative-decoding.md) oraz model `Qwen/Qwen3-4B-GGUF:Q4_K_M` (2,32 GiB).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Zrozumieć, dlaczego długie, wielozadaniowe prompty pisane pod wielkie modele chmurowe zawodzą na małych modelach `1.5B–8B`.
  2. Zastosować **dekompozycję zadań** oraz konkretne przykłady ***few-shot*** — mierząc na żywo skok czystego formatu z `0/6` do `5/6` i 6-krotne przyspieszenie.
  3. Świadomie sterować **budżetem myślenia (*Thinking Budget*)** w modelach hybrydowych (`enable_thinking`, `--reasoning-budget`), unikając pułapki 35-krotnego spowolnienia i pustego `content` przy uciętym `<think>`.

---

## Problem: „skopiowałem świetny prompt z dużego modelu i mój 4B kompletnie się pogubił”

To najczęstszy moment rozczarowania przy pierwszym kontakcie z lokalnymi SLM. Programista bierze rozbudowany prompt systemowy napisany pod model chmurowy klasy frontier (trzy strony zasad, siedem wyjątków, prośba o jednoczesną klasyfikację, streszczenie, ocenę sentymentu i wygenerowanie odpowiedzi w określonym stylu), wkleja go do lokalnego `Qwen3-4B` albo `Bielika-1.5B` — i dostaje chaos: rozgadane akapity zamiast jednej etykiety, pominięte warunki z połowy instrukcji albo nieskończony monolog w `<think>`.

Powód nie leży w tym, że mały model „jest głupi”, lecz w tym, **jak pracuje jego ograniczona pojemność uwagi i pamięci wag**. Mały model potrafi wykonać pojedyncze, jasno zdefiniowane zadanie z niemal 100% powtarzalnością i w ułamku sekundy — pod warunkiem, że piszesz prompty **pod SLM**, a nie pod kolosa o setkach miliardów parametrów.

## 1. Dlaczego prompty pisane pod wielkie modele zawodzą na SLM?

Różnica między modelem frontier a lokalnym SLM `1.5B–8B` sprowadza się do czterech praktycznych praw inżynierii promptów:

1. **Jedno zadanie na jedno wywołanie (dekompozycja).** Wielki model potrafi w jednym przebiegu przeczytać maila, zaklasyfikować go, sprawdzić poprawność NIP-u i napisać odpowiedź. Model 4B przy takim łączonym poleceniu zaczyna gubić trzeci i czwarty wymóg. Zamiast jednego wielkiego promptu rozbij proces na **3–4 krótkie, wyspecjalizowane wywołania** połączone kodem aplikacji (pełną architekturę takich maszyn stanów zbudujemy w Module 5).
2. **Konkretne przykłady *few-shot* biją długi opis reguł na głowę.** Zamiast tłumaczyć w 150 słowach, jak ma wyglądać wyjście (*„Nie dodawaj kropek, nie używaj pełnych zdań, zachowaj wielkie litery...”*), pokaż modelowi **3–5 konkretnych par `Wejście -> Wyjście`**. Mechanizm uwagi w Transformerze naśladuje wzorzec z przykładów znacznie celniej niż abstrakcyjne zakazy (zjawisko *in-context learning*).
3. **Unikaj zaprzeczeń („nie pisz...”).** Małe modele słabiej przetwarzają wielokrotne przeczenia (*„Nie zwracaj wyjaśnień, nie używaj markdownu, nie pisz po angielsku”*). Znacznie skuteczniej działa pozytywna dyrektywa: *„Zwróć wyłącznie jedno słowo z listy: FAKTURA, AWARIA, REKLAMACJA, INNE”* poparta czterema przykładami.
4. **Długie instrukcje rozmywają uwagę (*Lost in the Middle*).** W małych modelach najlepiej pamiętany jest sam początek promptu systemowego oraz sam koniec wiadomości użytkownika. Najważniejszy format wyjścia powtarzaj krótko na samym końcu instrukcji.

## 2. Kontrola trybu myślenia (*Thinking Budget*)

Nowoczesne rodziny SLM — m.in. **Qwen3 / Qwen3.5**, **SmolLM3** oraz **Bielik v3.2** — to modele hybrydowe: potrafią pracować w trybie natychmiastowym (*non-thinking*) albo generować wewnętrzny brudnopis rozumowania w bloku `<think>...</think>` (*thinking mode*).

To potężne narzędzie, ale nieumiejętnie użyte potrafi zniszczyć latencję i poprawność aplikacji:
- **Kiedy WYŁĄCZAĆ myślenie (`enable_thinking: false`):** przy klasyfikacji zgłoszeń, ekstrakcji danych do JSON, tagowaniu, tłumaczeniu krótkich fraz, anonimizacji PII i prostych routerach. W tych zadaniach model nie potrzebuje wielostronicowego monologu — włączenie `<think>` spowalnia odpowiedź **5–35×**, zjada pamięć kontekstu, a czasem wręcz **pogarsza trafność** przez nadmierne „przekombinowanie” lub ucięcie przed końcem bloku `</think>`.
- **Kiedy WŁĄCZAĆ myślenie i jak je limitować:** przy zadaniach wieloetapowych (analiza logiki kodu, wyszukiwanie sprzeczności w umowie, planowanie). Nawet wtedy **nigdy nie zostawiaj nieograniczonego myślenia w produkcji**:
  1. W `llama-server 1.1.1` używaj flagi **`--reasoning-budget N`** (np. `--reasoning-budget 256`), która po `N` tokenach rozumowania automatycznie domyka fazę myślenia i przełącza model na generowanie właściwej odpowiedzi `content`.
  2. Zgodnie z kartą `Qwen3` przy włączonym trybie myślenia **nie używaj `temperature = 0` (greedy)** — zachłanny wybór w `<think>` sprzyja zapętlaniu się w kółko (*„Wait, let me double check...”*); stosuj `temperature = 0.6` i zawsze pilnuj, by `max_tokens` było wyraźnie większe niż budżet samego myślenia.
  3. Zawsze sprawdzaj w kodzie aplikacji, czy `finish_reason != "length"` oraz czy pole `content` nie jest puste (co oznacza, że cały limit poszedł w `reasoning_content`).

## 3. Eksperyment w Go: Zero-shot vs Few-shot i Thinking Budget

Napiszmy program `01-prompting-i-thinking`, który uruchamia na lokalnym `llama-server` dwa konkretne eksperymenty:
1. **Klasyfikacja 6 polskich zgłoszeń klientów** w trzech wariantach:
   - `Zero-shot (thinking=false)` — ogólny opis bez przykładów,
   - `Few-shot (thinking=false)` — zwięzła instrukcja + 4 przykłady wejście → etykieta,
   - `Few-shot (thinking=true, max=512)` — ten sam prompt z włączonym trybem myślenia.
2. **Zadanie wieloetapowe (budżet myślenia):** 3 serwery po 120 zapytań/min, w nocy 1 wyłączony, pozostałe 2 zwalniają o 25% → `2 × 90 × 10 = 1 800` zapytań w 10 minut. Porównujemy `thinking=false`, `thinking=true` ze zbyt małym `max_tokens=192` oraz `max_tokens=1024`.

```go
// plik: 01-prompting-i-thinking/main.go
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
	"strings"
	"time"
)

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
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// WynikWywolania zbiera treść odpowiedzi, reasoning oraz metryki czasu i tokenów.
type WynikWywolania struct {
	Tresc        string
	Reasoning    string
	FinishReason string
	TokWejscia   int
	TokWyjscia   int
	Czas         time.Duration
}

// PrzypadekKlasyfikacji to pojedyncze zgłoszenie testowe z oczekiwaną etykietą.
type PrzypadekKlasyfikacji struct {
	Tekst      string
	Oczekiwana string
}

// WyciagnijEtykiete normalizuje odpowiedź modelu do jednej z dozwolonych klas.
func WyciagnijEtykiete(odp string) string {
	g := strings.ToUpper(strings.TrimSpace(odp))
	dozwolone := []string{"FAKTURA", "AWARIA", "REKLAMACJA", "INNE"}
	for _, klasa := range dozwolone {
		if g == klasa {
			return klasa
		}
	}
	for _, klasa := range dozwolone {
		if strings.Contains(g, klasa) {
			return klasa
		}
	}
	return "NIEPOPRAWNY_FORMAT"
}

// WyslijChat wysyła pojedyncze żądanie do /v1/chat/completions z kontrolą trybu myślenia.
func WyslijChat(ctx context.Context, klient *http.Client, url, model string, wiadomosci []wiadomosc, maxTok int, thinking bool) (WynikWywolania, error) {
	// Dla trybu thinking w Qwen3 temperatura 0 (greedy) sprzyja zapętlaniu <think>;
	// zgodnie z kartą modelu przy włączonym myśleniu stosujemy temperature=0.6.
	temp := 0.0
	if thinking {
		temp = 0.6
	}
	cialo, err := json.Marshal(zadanieChat{
		Model:              model,
		Messages:           wiadomosci,
		Temperature:        temp,
		Seed:               42,
		MaxTokens:          maxTok,
		ChatTemplateKwargs: map[string]any{"enable_thinking": thinking},
	})
	if err != nil {
		return WynikWywolania{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return WynikWywolania{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := klient.Do(req)
	if err != nil {
		return WynikWywolania{}, fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return WynikWywolania{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return WynikWywolania{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var odp odpowiedzChat
	if err := json.Unmarshal(dane, &odp); err != nil {
		return WynikWywolania{}, fmt.Errorf("błąd dekodowania JSON: %w", err)
	}
	if len(odp.Choices) == 0 {
		return WynikWywolania{}, fmt.Errorf("pusta lista choices w odpowiedzi")
	}

	c := odp.Choices[0]
	return WynikWywolania{
		Tresc:        strings.TrimSpace(c.Message.Content),
		Reasoning:    strings.TrimSpace(c.Message.ReasoningContent),
		FinishReason: c.FinishReason,
		TokWejscia:   odp.Usage.PromptTokens,
		TokWyjscia:   odp.Usage.CompletionTokens,
		Czas:         time.Since(start),
	}, nil
}

func testKlasyfikacji(ctx context.Context, klient *http.Client, url, model string) error {
	przypadki := []PrzypadekKlasyfikacji{
		{Tekst: "Proszę o korektę danych nabywcy na FV/2026/118, błędny NIP.", Oczekiwana: "FAKTURA"},
		{Tekst: "Od 9:00 nie działa logowanie przez SSO, zwraca błąd 502.", Oczekiwana: "AWARIA"},
		{Tekst: "Przesyłka dotarła z pękniętą obudową, żądam wymiany towaru.", Oczekiwana: "REKLAMACJA"},
		{Tekst: "Kiedy planujecie otwarcie biura w Gdańsku?", Oczekiwana: "INNE"},
		{Tekst: "Nie mogę pobrać duplikatu dokumentu księgowego za marzec.", Oczekiwana: "FAKTURA"},
		{Tekst: "Usługa działa, ale naliczono podwójną opłatę i proszę o zwrot.", Oczekiwana: "REKLAMACJA"},
	}

	// 1. Prompt opisowy zero-shot (często rozwlekły w małych modelach).
	systemZeroShot := "Jesteś pomocnym konsultantem obsługi klienta. Przeczytaj zgłoszenie i przypisz je do właściwej kategorii: FAKTURA, AWARIA, REKLAMACJA albo INNE."

	// 2. Prompt skondensowany z przykładami few-shot (konkretny wzorzec dla SLM).
	systemFewShot := strings.Join([]string{
		"Klasyfikujesz zgłoszenia do dokładnie jednej etykiety: FAKTURA, AWARIA, REKLAMACJA, INNE.",
		"Zwróć wyłącznie samo słowo etykiety bez kropki ani komentarza.",
		"Przykłady:",
		"Zgłoszenie: Brakuje pozycji VAT na dokumencie nr 44. -> FAKTURA",
		"Zgłoszenie: Aplikacja zawiesza się przy eksporcie PDF. -> AWARIA",
		"Zgłoszenie: Produkt jest porysowany, chcę zwrot pieniędzy. -> REKLAMACJA",
		"Zgłoszenie: Jakie są godziny pracy infolinii? -> INNE",
	}, "\n")

	uruchomWariant := func(nazwa, system string, thinking bool, maxTok int) error {
		trafienia := 0
		dokladnyFormat := 0
		var sumaCzas time.Duration
		sumaTok := 0
		for _, p := range przypadki {
			w, err := WyslijChat(ctx, klient, url, model, []wiadomosc{
				{Role: "system", Content: system},
				{Role: "user", Content: "Zgłoszenie: " + p.Tekst},
			}, maxTok, thinking)
			if err != nil {
				return err
			}
			sumaCzas += w.Czas
			sumaTok += w.TokWyjscia
			etykieta := WyciagnijEtykiete(w.Tresc)
			if etykieta == p.Oczekiwana {
				trafienia++
			}
			if strings.TrimSpace(w.Tresc) == p.Oczekiwana {
				dokladnyFormat++
			}
		}
		fmt.Printf("%-34s | trafność %d/%d | czysty format %d/%d | tok_wyj=%4d | czas=%v\n",
			nazwa, trafienia, len(przypadki), dokladnyFormat, len(przypadki), sumaTok, sumaCzas.Round(time.Millisecond))
		return nil
	}

	fmt.Printf("=== Eksperyment 1: Klasyfikacja 6 zgłoszeń (model: %s) ===\n", model)
	if err := uruchomWariant("Zero-shot (thinking=false)", systemZeroShot, false, 64); err != nil {
		return err
	}
	if err := uruchomWariant("Few-shot  (thinking=false)", systemFewShot, false, 16); err != nil {
		return err
	}
	if err := uruchomWariant("Few-shot  (thinking=true, 512)", systemFewShot, true, 512); err != nil {
		return err
	}
	return nil
}

func testBudzetuMyslenia(ctx context.Context, klient *http.Client, url, model string) error {
	// Zadanie wieloetapowe z pułapką arytmetyczno-logiczną.
	pytanie := "Firma ma 3 serwery. Każdy przetwarza 120 zapytań na minutę. W nocy jeden serwer jest wyłączany, a pozostałe zwalniają o 25% przez kopie zapasowe. Ile zapytań obsłuży cały system w 10 minut w nocy? Podaj na końcu samą liczbę całkowitą."

	fmt.Printf("\n=== Eksperyment 2: Thinking Budget na zadaniu wieloetapowym (oczekiwane: 1800) ===\n")
	warianty := []struct {
		nazwa    string
		thinking bool
		maxTok   int
	}{
		{"thinking=false (max=256)", false, 256},
		{"thinking=true  (max=192 — za mały budżet)", true, 192},
		{"thinking=true  (max=1024 — pełny budżet)", true, 1024},
	}

	for _, war := range warianty {
		w, err := WyslijChat(ctx, klient, url, model, []wiadomosc{
			{Role: "user", Content: pytanie},
		}, war.maxTok, war.thinking)
		if err != nil {
			return err
		}
		trescSkrot := strings.ReplaceAll(w.Tresc, "\n", " ")
		if len([]rune(trescSkrot)) > 75 {
			trescSkrot = string([]rune(trescSkrot)[:75]) + "..."
		}
		if trescSkrot == "" {
			trescSkrot = "(PUSTE content — ucięto w fazie <think>!)"
		}
		fmt.Printf("%-42s | finish=%-6s | tok=%4d | %6v | %s\n",
			war.nazwa, w.FinishReason, w.TokWyjscia, w.Czas.Round(time.Millisecond), trescSkrot)
	}
	return nil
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

	klient := &http.Client{Timeout: 120 * time.Second}
	ctx := context.Background()

	if err := testKlasyfikacji(ctx, klient, url, model); err != nil {
		fmt.Fprintf(os.Stderr, "błąd eksperymentu 1: %v\n", err)
		os.Exit(1)
	}
	if err := testBudzetuMyslenia(ctx, klient, url, model); err != nil {
		fmt.Fprintf(os.Stderr, "błąd eksperymentu 2: %v\n", err)
		os.Exit(1)
	}
}
```

## 4. Rzeczywiste wyniki pomiarów (`Qwen3-4B-Q4_K_M`)

Uruchomienie w `04-inzynieria-wyjscia-i-bezpieczenstwo/code/01-prompting-i-thinking/` (przy działającym `llama-server` na `:8080`):

```console
go test -v ./... && go run . -url http://127.0.0.1:8080 -model Qwen/Qwen3-4B-GGUF:Q4_K_M
```

Rzeczywiste wyjście na Apple M4 Pro:

```text
=== Eksperyment 1: Klasyfikacja 6 zgłoszeń (model: Qwen/Qwen3-4B-GGUF:Q4_K_M) ===
Zero-shot (thinking=false)         | trafność 3/6 | czysty format 0/6 | tok_wyj= 384 | czas=5.384s
Few-shot  (thinking=false)         | trafność 5/6 | czysty format 5/6 | tok_wyj=  26 | czas=890ms
Few-shot  (thinking=true, 512)     | trafność 4/6 | czysty format 4/6 | tok_wyj=2486 | czas=32.47s

=== Eksperyment 2: Thinking Budget na zadaniu wieloetapowym (oczekiwane: 1800) ===
thinking=false (max=256)                   | finish=length | tok= 256 | 3.425s | Rozważmy sytuację w nocy:  - **3 serwery**. - **Każdy serwer przetwarza 120...
thinking=true  (max=192 — za mały budżet)  | finish=length | tok= 192 | 2.456s | (PUSTE content — ucięto w fazie <think>!)
thinking=true  (max=1024 — pełny budżet)   | finish=length | tok=1024 | 13.368s | (PUSTE content — ucięto w fazie <think>!)
```

Te liczby mówią więcej niż sto stron teorii — przeanalizuj obie tabele:

1. **Siła *few-shot* przy wyłączonym `<think>`:**
   - Wariant `Zero-shot` rozgadał się na `384` tokeny (`5,38 s`), **ani razu (`0/6`) nie zwrócił czystej etykiety** i trafił tylko `3/6` zgłoszeń.
   - Dodanie czterech prostych przykładów **`Few-shot (thinking=false)`** skróciło czas **6-krotnie (`890 ms` na 6 zapytań, czyli `148 ms` na zgłoszenie!)**, obcięło wyjście do **`26` tokenów**, podniosło czysty format z `0/6` do **`5/6`** i trafność do **`5/6`**.
   - Włączenie myślenia (`Few-shot, thinking=true`) na tej samej klasyfikacji było **36,5× wolniejsze (`32,47 s`, `2 486` tokenów)** i jednocześnie **obniżyło trafność do `4/6`**, bo przy dwóch zgłoszeniach model rozważał zbyt długo i uciął odpowiedź!
2. **Co pokazał Eksperyment 2 (oraz dodatkowy test `--reasoning-budget 256`)?**
   - W domyślnym trybie bez twardego limitu budżetu myślenia `Qwen3-4B` potrafił wpaść w nadmierne sprawdzanie samego siebie i spalić nawet `1 024` tokeny w bloku `<think>` (zwracając puste `content: ""` i `finish_reason: "length"`).
   - Kiedy uruchomiliśmy `llama-server` z flagą **`--reasoning-budget 256`**, serwer po `256` tokenach myślenia (`1 003` znaków w `reasoning_content`) automatycznie zamknął fazę myślenia i przełączył model na `content`, w którym model poprawnie policzył `180 * 10 = 1800` (choć mały 4B w swoim monologu zaczął ponownie weryfikować wynik).
   - Wniosek dla inżyniera: **małe modele `4B` nie służą do 1000-tokenowego filozofowania nad arytmetyką**. Albo wyłączaj `<think>` i stosuj twardy schemat (Lekcja 2), albo oddawaj obliczenia deterministycznemu narzędziu po stronie aplikacji (Lekcja 3), a gdy naprawdę potrzebujesz `<think>` na złożonej analizie — sięgaj po profil PRO (`14B–32B`) i **zawsze ustawiaj `--reasoning-budget`**.

## Ćwiczenia

1. **Znalezienie brakującego 6/6 przypadku w Eksperymencie 1.** W `testKlasyfikacji` wypisz dla każdego z 6 zgłoszeń parę `(oczekiwana, otrzymana)` w wariancie `Few-shot (thinking=false)`. Które zgłoszenie zostało pomylone (np. podwójna opłata sklasyfikowana jako `FAKTURA` zamiast `REKLAMACJA`) i jak jeden dodatkowy przykład *few-shot* naprawia trafność do `6/6`?
2. **Test flagi `--reasoning-budget`.** Uruchom `llama-server` z `--reasoning-budget 180`, wyślij zadanie z Eksperymentu 2 przez `curl` i sprawdź, ile znaków trafiło do `reasoning_content` i czy `content` jest już niepuste.
3. **Porównanie budżetu czasu w skali firmy.** Twoja aplikacja klasyfikuje `5 000` zgłoszeń dziennie na jednym lokalnym serwerze z `Qwen3-4B`. Policz na podstawie naszych zmierzonych czasów (`890 ms / 6` dla `thinking=false` vs `32,47 s / 6` dla `thinking=true`), ile minut zajmie przetworzenie dziennej kolejki w obu trybach.

<details><summary>Rozwiązania referencyjne</summary>

1. **Diagnoza 5/6:** niejednoznaczne zgłoszenie nr 6 (*„naliczono podwójną opłatę i proszę o zwrot”*) leży na granicy pojęć `FAKTURA` i `REKLAMACJA`. Dopisanie jednego przykładu brzegowego (`"Zgłoszenie: Pobraliście opłatę dwa razy, żądam zwrotu nadpłaty. -> REKLAMACJA"`) rozwiązuje dwuznaczność i podnosi trafność do `6/6` bez zmiany modelu!
2. **Działanie `--reasoning-budget`:** po osiągnięciu `180` tokenów w fazie myślenia `llama-server` wymusza zakończenie bloku `<think>` i przenosi dalsze generowanie do `message.content` (zamiast zostawić `content: ""`).
3. **Rachunek czasu dla 5 000 zgłoszeń:**
   - `Few-shot (thinking=false)`: `0,148 s × 5 000 = 740 s` ≈ **12,3 minuty** (z powodzeniem w czasie rzeczywistym).
   - `Few-shot (thinking=true)`: `5,41 s × 5 000 = 27 050 s` ≈ **7,5 godziny** ciągłego obciążenia GPU na tym samym sprzęcie!

</details>

## Ściągawka

| Zadanie | Tryb myślenia | Technika promptowania |
|---|---|---|
| Klasyfikacja, routing, tagowanie, PII | **`enable_thinking: false`** | Krótki prompt + 3–5 przykładów *few-shot* (albo GBNF/JSON Schema) |
| Ekstrakcja danych z faktur i maili | **`enable_thinking: false`** | JSON Schema + konkretne opisy kategorii (Lekcja 2) |
| Złożona analiza / logika (profil PRO 14B–32B) | **`enable_thinking: true`** | `--reasoning-budget N` + `temperature: 0.6` + kontrola `finish_reason` |
| Arytmetyka i dane z baz | **`enable_thinking: false`** | Wywołanie deterministycznego narzędzia MCP (Lekcja 3) |

## Podsumowanie

1. Na lokalnym `Qwen3-4B` przejście z opisowego *zero-shot* na 4 przykłady ***few-shot*** przy `enable_thinking: false` skróciło czas **6-krotnie (`5,38 s → 890 ms`)**, zmniejszyło liczbę tokenów z `384` do `26` i podniosło czysty format odpowiedzi z `0/6` do `5/6`.
2. Zostawienie włączonego trybu `<think>` w prostej klasyfikacji spowolniło model **36,5-krotnie (`32,47 s`)** i pogorszyło trafność z `5/6` do `4/6`.
3. Gdy korzystasz z trybu myślenia w zadaniach złożonych, ograniczaj go twardo przez **`--reasoning-budget N`** w `llama-server`, używaj `temperature: 0.6` zamiast greedy i zawsze sprawdzaj `finish_reason != "length"`.
4. Nawet świetny *few-shot* nie daje jednak 100% gwarancji składni — w **Lekcji 2** wymusimy strukturę na poziomie samplera przez **JSON Schema i gramatyki GBNF**.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 3, Lekcja 3: Prefix Caching i Speculative Decoding](../03-ekosystem-i-optymalizacja/03-prefix-caching-i-speculative-decoding.md) · **Następna lekcja:** [2. Structured Outputs: JSON Schema, gramatyki GBNF i walidacja biznesowa](02-structured-outputs-gbnf.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
