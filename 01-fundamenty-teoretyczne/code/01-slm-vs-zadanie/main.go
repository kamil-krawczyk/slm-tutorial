// plik: 01-slm-vs-zadanie/main.go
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
	"slices"
	"strings"
	"time"
)

// Konfiguracja określa profil sprzętowy, adres serwera i nazwę modelu.
type Konfiguracja struct {
	Profil string
	URL    string
	Model  string
}

var domyslneModele = map[string]string{
	"neo": "Qwen/Qwen3-4B-GGUF:Q4_K_M",
	"pro": "Qwen/Qwen3-14B-GGUF:Q4_K_M",
}

// WczytajKonfiguracje odczytuje SLM_PROFILE (domyślnie "neo"), SLM_URL i SLM_MODEL.
func WczytajKonfiguracje(pobierz func(string) string) (Konfiguracja, error) {
	profil := strings.ToLower(strings.TrimSpace(pobierz("SLM_PROFILE")))
	if profil == "" {
		profil = "neo"
	}
	modelDomyslny, ok := domyslneModele[profil]
	if !ok {
		return Konfiguracja{}, fmt.Errorf("nieznany SLM_PROFILE=%q (dozwolone: neo, pro)", profil)
	}
	url := strings.TrimRight(strings.TrimSpace(pobierz("SLM_URL")), "/")
	if url == "" {
		url = "http://127.0.0.1:8080"
	}
	model := strings.TrimSpace(pobierz("SLM_MODEL"))
	if model == "" {
		model = modelDomyslny
	}
	return Konfiguracja{Profil: profil, URL: url, Model: model}, nil
}

// WynikEkstrakcji to struktura zwracana przez model dla Zestawu A.
type WynikEkstrakcji struct {
	Kategoria string `json:"kategoria"`
	KwotaPLN  int    `json:"kwota_pln"`
	Pilne     bool   `json:"pilne"`
}

// PrzypadekEkstrakcji opisuje polskie zgłoszenie i oczekiwaną klasyfikację.
type PrzypadekEkstrakcji struct {
	ID         string
	Tekst      string
	Oczekiwany WynikEkstrakcji
}

// PrzypadekFaktu opisuje pytanie z otwartej wiedzy (bez podpowiedzi w tekście).
type PrzypadekFaktu struct {
	ID            string
	Pytanie       string
	Dopuszczalne  []string
}

var zestawEkstrakcji = []PrzypadekEkstrakcji{
	{
		ID:         "E1",
		Tekst:      "Dzień dobry, proszę o korektę faktury FV/2026/104 na kwotę 1450 zł — zły NIP nabywcy. Sprawa nie jest pilna, wystarczy w przyszłym tygodniu.",
		Oczekiwany: WynikEkstrakcji{Kategoria: "faktura", KwotaPLN: 1450, Pilne: false},
	},
	{
		ID:         "E2",
		Tekst:      "PILNE! System płatności w sklepie leży od 9:15, klienci nie mogą sfinalizować zamówień. Proszę o natychmiastową interwencję!",
		Oczekiwany: WynikEkstrakcji{Kategoria: "awaria", KwotaPLN: 0, Pilne: true},
	},
	{
		ID:         "E3",
		Tekst:      "Zwracam uszkodzony zasilacz z zamówienia nr 8821, kosztował 299 PLN. Proszę o zwrot środków na konto w zwykłym terminie.",
		Oczekiwany: WynikEkstrakcji{Kategoria: "zwrot", KwotaPLN: 299, Pilne: false},
	},
	{
		ID:         "E4",
		Tekst:      "Do dziś do 16:00 musimy zaksięgować duplikat faktury za serwer na 3200 zł, inaczej przelew przepadnie!",
		Oczekiwany: WynikEkstrakcji{Kategoria: "faktura", KwotaPLN: 3200, Pilne: true},
	},
	{
		ID:         "E5",
		Tekst:      "Od rana serwer pocztowy odrzuca wszystkie maile z załącznikami. Zespół sprzedaży stoi, potrzebujemy pomocy od zaraz.",
		Oczekiwany: WynikEkstrakcji{Kategoria: "awaria", KwotaPLN: 0, Pilne: true},
	},
	{
		ID:         "E6",
		Tekst:      "Rezygnuję z zakupu klawiatury za 520 złotych, paczka jest nieotwarta. Proszę o zwrot pieniędzy, nie spieszy mi się.",
		Oczekiwany: WynikEkstrakcji{Kategoria: "zwrot", KwotaPLN: 520, Pilne: false},
	},
	{
		ID:         "E7",
		Tekst:      "Nie dostałem jeszcze faktury za abonament 89 zł za listopad. Jak będzie chwila w tym miesiącu, podeślijcie PDF.",
		Oczekiwany: WynikEkstrakcji{Kategoria: "faktura", KwotaPLN: 89, Pilne: false},
	},
	{
		ID:         "E8",
		Tekst:      "Błędnie naliczono mi 640 zł za anulowaną rezerwację, pieniądze są mi potrzebne jeszcze dzisiaj — proszę o pilny zwrot!",
		Oczekiwany: WynikEkstrakcji{Kategoria: "zwrot", KwotaPLN: 640, Pilne: true},
	},
}

var zestawFaktow = []PrzypadekFaktu{
	{ID: "F1", Pytanie: "Podaj wyłącznie 4-cyfrowy numer RFC definiującego protokół TLS 1.3.", Dopuszczalne: []string{"8446"}},
	{ID: "F2", Pytanie: "Podaj wyłącznie 4-cyfrowy numer RFC definiującego transport QUIC.", Dopuszczalne: []string{"9000"}},
	{ID: "F3", Pytanie: "Podaj wyłącznie 4-cyfrowy numer RFC definiującego protokół HTTP/3.", Dopuszczalne: []string{"9114"}},
	{ID: "F4", Pytanie: "Podaj wyłącznie 4-cyfrowy numer RFC definiującego JSON Web Token (JWT).", Dopuszczalne: []string{"7519"}},
	{ID: "F5", Pytanie: "Podaj wyłącznie 4-cyfrowy numer RFC definiującego DNS over HTTPS (DoH).", Dopuszczalne: []string{"8484"}},
	{ID: "F6", Pytanie: "Podaj wyłącznie 4-cyfrowy numer RFC definiującego format CBOR.", Dopuszczalne: []string{"8949", "7049"}},
	{ID: "F7", Pytanie: "Podaj wyłącznie 4-cyfrowy numer RFC definiującego protokół WebSocket.", Dopuszczalne: []string{"6455"}},
	{ID: "F8", Pytanie: "Podaj wyłącznie 4-cyfrowy numer RFC definiującego OAuth 2.0.", Dopuszczalne: []string{"6749"}},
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
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Timings struct {
		PredictedPerSecond float64 `json:"predicted_per_second"`
	} `json:"timings"`
}

var wzorzecThink = regexp.MustCompile(`(?s)<think>.*?</think>`)
var wzorzecLiczba4 = regexp.MustCompile(`\b\d{4}\b`)

// OczyscOdpowiedz usuwa ewentualny blok <think> oraz ogrodzenie Markdown.
func OczyscOdpowiedz(tekst string) string {
	bezThink := wzorzecThink.ReplaceAllString(tekst, "")
	s := strings.TrimSpace(bezThink)
	if strings.HasPrefix(s, "```") {
		linie := strings.Split(s, "\n")
		if len(linie) >= 3 && strings.TrimSpace(linie[len(linie)-1]) == "```" {
			s = strings.Join(linie[1:len(linie)-1], "\n")
		}
	}
	return strings.TrimSpace(s)
}

// ParsujEkstrakcje dekoduje JSON z odpowiedzi modelu i waliduje dopuszczalne kategorie.
func ParsujEkstrakcje(surowy string) (WynikEkstrakcji, error) {
	czysty := OczyscOdpowiedz(surowy)
	start := strings.IndexByte(czysty, '{')
	koniec := strings.LastIndexByte(czysty, '}')
	if start == -1 || koniec == -1 || koniec < start {
		return WynikEkstrakcji{}, fmt.Errorf("brak obiektu JSON w odpowiedzi: %q", czysty)
	}
	var w WynikEkstrakcji
	if err := json.Unmarshal([]byte(czysty[start:koniec+1]), &w); err != nil {
		return WynikEkstrakcji{}, fmt.Errorf("błąd parsowania JSON (%v): %q", err, czysty)
	}
	w.Kategoria = strings.ToLower(strings.TrimSpace(w.Kategoria))
	if w.Kategoria != "faktura" && w.Kategoria != "awaria" && w.Kategoria != "zwrot" {
		return WynikEkstrakcji{}, fmt.Errorf("nieznana kategoria %q", w.Kategoria)
	}
	return w, nil
}

// SprawdzFakt wyciąga pierwszy 4-cyfrowy numer i porównuje go z listą poprawnych odpowiedzi.
func SprawdzFakt(surowy string, dopuszczalne []string) (string, bool) {
	czysty := OczyscOdpowiedz(surowy)
	znaleziony := wzorzecLiczba4.FindString(czysty)
	if znaleziony == "" {
		return czysty, false
	}
	return znaleziony, slices.Contains(dopuszczalne, znaleziony)
}

type klientSLM struct {
	http  *http.Client
	url   string
	model string
}

type wynikZapytania struct {
	Tekst  string
	Czas   time.Duration
	TokNaS float64
}

func (k *klientSLM) zapytaj(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (wynikZapytania, error) {
	cialo, err := json.Marshal(zadanieChat{
		Model: k.model,
		Messages: []wiadomosc{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature:        0,
		Seed:               42,
		MaxTokens:          maxTokens,
		ChatTemplateKwargs: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return wynikZapytania{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, k.url+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return wynikZapytania{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := k.http.Do(req)
	if err != nil {
		return wynikZapytania{}, fmt.Errorf("połączenie z %s nie powiodło się: %w", k.url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return wynikZapytania{}, err
	}
	czas := time.Since(start)

	if resp.StatusCode != http.StatusOK {
		return wynikZapytania{}, fmt.Errorf("serwer zwrócił status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var odp odpowiedzChat
	if err := json.Unmarshal(dane, &odp); err != nil {
		return wynikZapytania{}, fmt.Errorf("niepoprawny JSON z serwera: %w", err)
	}
	if len(odp.Choices) == 0 {
		return wynikZapytania{}, fmt.Errorf("pusta lista choices w odpowiedzi serwera")
	}

	tokNaS := odp.Timings.PredictedPerSecond
	if tokNaS == 0 && odp.Usage.CompletionTokens > 0 && czas > 0 {
		tokNaS = float64(odp.Usage.CompletionTokens) / czas.Seconds()
	}

	return wynikZapytania{
		Tekst:  odp.Choices[0].Message.Content,
		Czas:   czas,
		TokNaS: tokNaS,
	}, nil
}

const promptSystemEkstrakcja = `Jesteś ekstraktorem zgłoszeń. Zwróć WYŁĄCZNIE poprawny obiekt JSON bez żadnego dodatkowego tekstu, dokładnie w formacie:
{"kategoria":"faktura|awaria|zwrot","kwota_pln":0,"pilne":false}
Zasady:
- kategoria: jedno ze słów "faktura", "awaria" albo "zwrot"
- kwota_pln: liczba całkowita w złotych z tekstu albo 0, gdy brak kwoty
- pilne: true tylko gdy sprawa wymaga natychmiastowej reakcji lub dotyczy dzisiejszego dnia, inaczej false.`

const promptSystemFakty = `Odpowiadaj wyłącznie jednym 4-cyfrowym numerem RFC, bez prefiksu "RFC" i bez dodatkowego tekstu.`

const promptSystemFaktyZKontekstem = `Odpowiadaj wyłącznie jednym 4-cyfrowym numerem RFC na podstawie poniższej tabeli, bez dodatkowego tekstu:
- TLS 1.3: RFC 8446
- QUIC: RFC 9000
- HTTP/3: RFC 9114
- JSON Web Token (JWT): RFC 7519
- DNS over HTTPS (DoH): RFC 8484
- CBOR: RFC 8949
- WebSocket: RFC 6455
- OAuth 2.0: RFC 6749`

type podsumowanieProby struct {
	TrafioneA  int
	BledyJSON  int
	TrafioneB  int
	SredniCzas time.Duration
	SrednieTPS float64
	BledyA     []string
	SzczegolyB []string
}

func uruchomProbe(ctx context.Context, k *klientSLM, faktyZKontekstem bool) (podsumowanieProby, error) {
	var p podsumowanieProby
	var sumaCzasu time.Duration
	var sumaTPS float64
	var licznikTPS int

	for _, c := range zestawEkstrakcji {
		odp, err := k.zapytaj(ctx, promptSystemEkstrakcja, c.Tekst, 96)
		if err != nil {
			return p, fmt.Errorf("przypadek %s: %w", c.ID, err)
		}
		sumaCzasu += odp.Czas
		if odp.TokNaS > 0 {
			sumaTPS += odp.TokNaS
			licznikTPS++
		}
		wynik, err := ParsujEkstrakcje(odp.Tekst)
		if err != nil {
			p.BledyJSON++
			p.BledyA = append(p.BledyA, fmt.Sprintf("%s: błąd JSON (%v)", c.ID, err))
			continue
		}
		if wynik == c.Oczekiwany {
			p.TrafioneA++
		} else {
			p.BledyA = append(p.BledyA, fmt.Sprintf("%s: otrzymano %+v, oczekiwano %+v", c.ID, wynik, c.Oczekiwany))
		}
	}

	promptFakty := promptSystemFakty
	if faktyZKontekstem {
		promptFakty = promptSystemFaktyZKontekstem
	}

	for _, f := range zestawFaktow {
		odp, err := k.zapytaj(ctx, promptFakty, f.Pytanie, 32)
		if err != nil {
			return p, fmt.Errorf("przypadek %s: %w", f.ID, err)
		}
		sumaCzasu += odp.Czas
		if odp.TokNaS > 0 {
			sumaTPS += odp.TokNaS
			licznikTPS++
		}
		znaleziony, ok := SprawdzFakt(odp.Tekst, f.Dopuszczalne)
		status := "BŁĄD"
		if ok {
			p.TrafioneB++
			status = "OK"
		}
		p.SzczegolyB = append(p.SzczegolyB, fmt.Sprintf("%s=%s(%s)", f.ID, znaleziony, status))
	}

	wszystkie := len(zestawEkstrakcji) + len(zestawFaktow)
	p.SredniCzas = sumaCzasu / time.Duration(wszystkie)
	if licznikTPS > 0 {
		p.SrednieTPS = sumaTPS / float64(licznikTPS)
	}
	return p, nil
}

func main() {
	proby := flag.Int("proby", 3, "liczba pełnych prób pomiarowych po rozgrzewce")
	pokazSzczegoly := flag.Bool("szczegoly", false, "wypisz pomyłki Zestawu A i odpowiedzi Zestawu B")
	faktyZKontekstem := flag.Bool("kontekst-fakty", false, "dołącz tabelę RFC do promptu w Zestawie B (symulacja RAG)")
	flag.Parse()

	if *proby < 1 {
		fmt.Fprintln(os.Stderr, "parametr -proby musi wynosić co najmniej 1")
		os.Exit(1)
	}

	konf, err := WczytajKonfiguracje(os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd konfiguracji: %v\n", err)
		os.Exit(1)
	}

	klient := &klientSLM{
		http:  &http.Client{Timeout: 60 * time.Second},
		url:   konf.URL,
		model: konf.Model,
	}

	ctx := context.Background()
	fmt.Printf("Profil: %s | Model: %s | Serwer: %s | Kontekst RFC: %v\n",
		konf.Profil, konf.Model, konf.URL, *faktyZKontekstem)

	// Rozgrzewka: pierwsze zapytanie ładuje bufory GPU i inicjalizuje potok.
	if _, err := klient.zapytaj(ctx, promptSystemFakty, "Odpowiedz jedną liczbą: 2+2.", 16); err != nil {
		fmt.Fprintf(os.Stderr, "rozgrzewka nie powiodła się: %v\n", err)
		os.Exit(1)
	}

	var czasy []time.Duration
	var tpsLista []float64
	var ostatnieBledyA []string
	var ostatnieB []string

	for i := 1; i <= *proby; i++ {
		wynik, err := uruchomProbe(ctx, klient, *faktyZKontekstem)
		if err != nil {
			fmt.Fprintf(os.Stderr, "próba %d nie powiodła się: %v\n", i, err)
			os.Exit(1)
		}
		czasy = append(czasy, wynik.SredniCzas)
		tpsLista = append(tpsLista, wynik.SrednieTPS)
		ostatnieBledyA = wynik.BledyA
		ostatnieB = wynik.SzczegolyB
		fmt.Printf("Próba %d: Zestaw A (ekstrakcja) %d/%d (błędy JSON: %d) | Zestaw B (RFC) %d/%d | śr. %v | %.1f tok/s\n",
			i,
			wynik.TrafioneA, len(zestawEkstrakcji), wynik.BledyJSON,
			wynik.TrafioneB, len(zestawFaktow),
			wynik.SredniCzas.Round(time.Millisecond),
			wynik.SrednieTPS,
		)
	}

	slices.Sort(czasy)
	slices.Sort(tpsLista)
	fmt.Printf("Zakres (%d próby): czas/zapytanie %v–%v | szybkość %.1f–%.1f tok/s\n",
		*proby,
		czasy[0].Round(time.Millisecond),
		czasy[len(czasy)-1].Round(time.Millisecond),
		tpsLista[0],
		tpsLista[len(tpsLista)-1],
	)
	if *pokazSzczegoly {
		if len(ostatnieBledyA) == 0 {
			fmt.Println("Pomyłki Zestawu A: brak")
		} else {
			fmt.Println("Pomyłki Zestawu A:")
			for _, b := range ostatnieBledyA {
				fmt.Println(" ", b)
			}
		}
		fmt.Println("Szczegóły Zestawu B:", strings.Join(ostatnieB, ", "))
	}
}
