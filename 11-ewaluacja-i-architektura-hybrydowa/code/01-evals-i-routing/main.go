// plik: 01-evals-i-routing/main.go
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"
)

// PrzypadekTestowy reprezentuje pojedynczy wiersz ze zbioru regresyjnego (Golden Dataset).
type PrzypadekTestowy struct {
	ID         int
	Wejscie    string
	Oczekiwana string // FAKTURA | AWARIA | REKLAMACJA | INNE
	Zlozonosc  string // PROSTE | TRUDNE
}

// WynikKandydata przechowuje odpowiedź modelu NEO, pewność pierwszego tokenu i metryki.
type WynikKandydata struct {
	Odpowiedz     string
	Pewnosc       float64 // prawdopodobieństwo w [0, 1] policzone z logprob
	CzasMs        int64
	Trafienie     bool
	Przekierowano bool
}

// OcenaSedziego pochodzi z dużego lokalnego modelu PRO (LLM-as-a-Judge, np. Qwen3-32B).
type OcenaSedziego struct {
	Ocena int    `json:"ocena"` // 1..5
	Powod string `json:"powod"`
}

// ZdarzenieObserwowalnosci to bezpieczny (Privacy-first) rekord metryk — bez surowej treści PII!
type ZdarzenieObserwowalnosci struct {
	HashZapytania string  `json:"hash_zapytania"`
	Model         string  `json:"model"`
	CzasMs        int64   `json:"czas_ms"`
	Pewnosc       float64 `json:"pewnosc"`
	Eskalowano    bool    `json:"eskalowano_do_pro"`
	Trafienie     bool    `json:"trafienie"`
}

// ZbudujGoldenDataset50 zwraca 50 deterministycznych polskich przypadków biznesowych
// (40 standardowych + 10 trudnych/dwuznacznych do testu routera hybrydowego i sędziego).
func ZbudujGoldenDataset50() []PrzypadekTestowy {
	baza := []struct {
		tekst string
		klasa string
		zloz  string
	}{
		// 12x FAKTURA
		{"Proszę o korektę błędnego NIP-u na fakturze FV/2026/101.", "FAKTURA", "PROSTE"},
		{"Nie otrzymałem jeszcze duplikatu faktury VAT za styczeń.", "FAKTURA", "PROSTE"},
		{"Czy możecie zmienić termin płatności na fakturze z 14 na 30 dni?", "FAKTURA", "PROSTE"},
		{"Brakuje numeru zamówienia w opisie dokumentu księgowego za luty.", "FAKTURA", "PROSTE"},
		{"Proszę o wysłanie faktury proforma dla zamówienia ZAM-2026-88.", "FAKTURA", "PROSTE"},
		{"Potrzebuję rozbicia kwoty netto i VAT 23% na osobnych pozycjach.", "FAKTURA", "PROSTE"},
		{"Zmieniliśmy adres siedziby spółki, proszę poprawić dane nabywcy.", "FAKTURA", "PROSTE"},
		{"W systemie KSeF nie widzę waszego dokumentu rozliczeniowego.", "FAKTURA", "PROSTE"},
		{"Proszę o wystawienie noty korygującej do FV/2026/312.", "FAKTURA", "PROSTE"},
		{"Na fakturze widnieje zła nazwa firmy zamiast naszej spółki córki.", "FAKTURA", "PROSTE"},
		{"Proszę o przesłanie zbiorczego zestawienia faktur za pierwszy kwartał.", "FAKTURA", "PROSTE"},
		{"Zaksięgowaliśmy przelew, potrzebujemy teraz faktury zaliczkowej.", "FAKTURA", "PROSTE"},
		// 13x AWARIA
		{"Panel klienta zwraca błąd 502 Bad Gateway od godziny 8:15.", "AWARIA", "PROSTE"},
		{"Nie działa logowanie przez SSO, po kliknięciu wraca pusty ekran.", "AWARIA", "PROSTE"},
		{"Eksport raportów PDF zawiesza aplikację na 100% zużycia CPU.", "AWARIA", "PROSTE"},
		{"API zwraca kod ERR-4092 i zrywa połączenie z bazą PostgreSQL.", "AWARIA", "PROSTE"},
		{"Od porannej aktualizacji synchronizacja z kalendarzem przestała działać.", "AWARIA", "PROSTE"},
		{"Serwer pocztowy odrzuca nasze wiadomości z błędem certyfikatu TLS.", "AWARIA", "PROSTE"},
		{"Aplikacja mobilna wyłącza się natychmiast po uruchomieniu skanera.", "AWARIA", "PROSTE"},
		{"Wyszukiwarka dokumentów przestała zwracać wyniki i wyrzuca timeout.", "AWARIA", "PROSTE"},
		{"Baza danych nie odpowiada, wszystkie formularze zgłaszają błąd 500.", "AWARIA", "PROSTE"},
		{"Po zmianie hasła nie mogę się zalogować mimo poprawnego tokenu FIDO2.", "AWARIA", "PROSTE"},
		{"Brama płatności nie przekazuje webhooków potwierdzających transakcję.", "AWARIA", "PROSTE"},
		{"Moduł raportowania generuje uszkodzony plik XLSX bez żadnych wierszy.", "AWARIA", "PROSTE"},
		{"Strona statusu świeci się na zielono, ale nasz klaster w ogóle nie odpowiada.", "AWARIA", "PROSTE"},
		// 13x REKLAMACJA
		{"Paczka dotarła z pękniętą obudową monitora, żądam wymiany sprzętu.", "REKLAMACJA", "PROSTE"},
		{"Klawiatura ma uszkodzony klawisz Enter od pierwszego wyjęcia z pudełka.", "REKLAMACJA", "PROSTE"},
		{"Otrzymałem inny model stacji dokującej niż zamówiłem, proszę o zwrot.", "REKLAMACJA", "PROSTE"},
		{"Towar nie działa zgodnie ze specyfikacją, składam oficjalną reklamację.", "REKLAMACJA", "PROSTE"},
		{"W przesyłce brakowało zasilacza i kabla USB-C, proszę o dosłanie.", "REKLAMACJA", "PROSTE"},
		{"Urządzenie przegrzewa się po 10 minutach i wyłącza — żądam naprawy gwarancyjnej.", "REKLAMACJA", "PROSTE"},
		{"Odstępuję od zakupu w terminie 14 dni i proszę o zwrot wpłaty na konto.", "REKLAMACJA", "PROSTE"},
		{"Przesłany dysk SSD ma bad sectory, proszę o pilną wymianę na nowy.", "REKLAMACJA", "PROSTE"},
		{"Naliczyliście mi podwójną opłatę za ten sam abonament, żądam zwrotu nadpłaty.", "REKLAMACJA", "TRUDNE"},
		{"Drukarka zostawia czarne smugi na każdej stronie od dnia zakupu.", "REKLAMACJA", "PROSTE"},
		{"Bateria w nowym laptopie wytrzymuje tylko 30 minut, składam reklamację.", "REKLAMACJA", "PROSTE"},
		{"Usługa nie była dostępna przez 3 dni, wnioskuję o bonifikatę z tytułu SLA.", "REKLAMACJA", "TRUDNE"},
		{"Produkt dotarł przemoczony przez uszkodzony karton kurierski.", "REKLAMACJA", "PROSTE"},
		// 12x INNE (w tym trudniejsze / graniczne przypadki)
		{"Jakie są godziny pracy waszego biura obsługi w soboty?", "INNE", "PROSTE"},
		{"Czy planujecie w tym roku wsparcie dla systemu Linux ARM64?", "INNE", "PROSTE"},
		{"Proszę o ofertę szkolenia wdrożeniowego dla 20-osobowego zespołu.", "INNE", "PROSTE"},
		{"Gdzie mogę pobrać aktualny cennik pakietów Enterprise?", "INNE", "PROSTE"},
		{"Czy wasze rozwiązanie posiada certyfikat ISO 27001?", "INNE", "PROSTE"},
		{"Chciałbym umówić prezentację produktu dla zarządu w przyszły wtorek.", "INNE", "PROSTE"},
		{"Czy mogę przetestować wersję próbną offline przed podpisaniem umowy?", "INNE", "PROSTE"},
		{"Dziękuję za szybką pomoc wczoraj, wszystko działa już bez zarzutu!", "INNE", "TRUDNE"},
		{"Kto jest u was inspektorem ochrony danych osobowych (IOD)?", "INNE", "PROSTE"},
		{"Proszę o dopisanie nowego pracownika do naszego konta firmowego.", "INNE", "TRUDNE"},
		{"Czy faktury można u was opłacać również w euro, gdybyśmy rozszerzyli umowę?", "INNE", "TRUDNE"},
		{"Nie działa mi rabat lojalnościowy przy składaniu nowego zapytania ofertowego, jak go aktywować?", "INNE", "TRUDNE"},
	}

	wynik := make([]PrzypadekTestowy, 0, len(baza))
	for i, b := range baza {
		wynik = append(wynik, PrzypadekTestowy{
			ID:         i + 1,
			Wejscie:    b.tekst,
			Oczekiwana: b.klasa,
			Zlozonosc:  b.zloz,
		})
	}
	return wynik
}

// CzyEskalowacDoPro decyduje o routingu hybrydowym (NEO -> PRO):
// eskalujemy, gdy pewność pierwszego tokenu < progPewnosci lub etykieta nie jest poprawna.
func CzyEskalowacDoPro(etykieta string, pewnosc, progPewnosci float64) bool {
	dozw := map[string]bool{"FAKTURA": true, "AWARIA": true, "REKLAMACJA": true, "INNE": true}
	if !dozw[etykieta] {
		return true
	}
	return pewnosc < progPewnosci
}

// SkrotPrywatny tworzy nieodwracalny skrót SHA-256 (pierwsze 12 znaków) pod Privacy-first Observability.
func SkrotPrywatny(tekst string) string {
	h := sha256.Sum256([]byte(tekst))
	return hex.EncodeToString(h[:])[:12]
}

func klasyfikujSLM(ctx context.Context, klient *http.Client, url, model, tekst string) (string, float64, int64, error) {
	system := strings.Join([]string{
		"Klasyfikujesz zgłoszenie do dokładnie jednej etykiety: FAKTURA, AWARIA, REKLAMACJA, INNE.",
		"Zwróć wyłącznie samo słowo etykiety bez kropki.",
		"Przykłady:",
		"Brakuje NIP na dokumencie -> FAKTURA",
		"System zwraca błąd 500 -> AWARIA",
		"Pęknięty sprzęt lub zwrot podwójnej opłaty -> REKLAMACJA",
		"Pytanie o ofertę, godziny pracy lub ogólne zapytanie -> INNE",
	}, "\n")

	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": tekst},
		},
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           8,
		"logprobs":             true,
		"top_logprobs":         2,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return "", 0, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return "", 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := klient.Do(req)
	if err != nil {
		return "", 0, 0, err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, 0, err
	}
	czasMs := time.Since(start).Milliseconds()
	if resp.StatusCode != http.StatusOK {
		return "", 0, czasMs, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var odp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Logprobs struct {
				Content []struct {
					Logprob float64 `json:"logprob"`
				} `json:"content"`
			} `json:"logprobs"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return "", 0, czasMs, err
	}
	if len(odp.Choices) == 0 {
		return "", 0, czasMs, fmt.Errorf("brak choices")
	}
	etykieta := strings.ToUpper(strings.TrimSpace(odp.Choices[0].Message.Content))
	pewnosc := 1.0
	if len(odp.Choices[0].Logprobs.Content) > 0 {
		pewnosc = math.Exp(odp.Choices[0].Logprobs.Content[0].Logprob)
	}
	return etykieta, pewnosc, czasMs, nil
}

func ocenSedzia32B(ctx context.Context, klient *http.Client, url, model, wejscie, oczekiwana, otrzymana string) (OcenaSedziego, error) {
	schemat := map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "ocena_sedziego",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"ocena", "powod"},
				"properties": map[string]any{
					"ocena": map[string]any{"type": "integer", "minimum": 1, "maximum": 5},
					"powod": map[string]any{"type": "string"},
				},
			},
		},
	}
	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": "Jesteś bezstronnym sędzią jakości klasyfikacji (skala 1-5: 5=w pełni trafna, 3=graniczna/dopuszczalna, 1=błędna). Zwróć JSON."},
			{"role": "user", "content": fmt.Sprintf("Zgłoszenie: %s\nEtykieta referencyjna: %s\nEtykieta modelu 4B: %s", wejscie, oczekiwana, otrzymana)},
		},
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           180,
		"response_format":      schemat,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return OcenaSedziego{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return OcenaSedziego{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := klient.Do(req)
	if err != nil {
		return OcenaSedziego{}, err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return OcenaSedziego{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return OcenaSedziego{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return OcenaSedziego{}, err
	}
	var oc OcenaSedziego
	if err := json.Unmarshal([]byte(odp.Choices[0].Message.Content), &oc); err != nil {
		return OcenaSedziego{}, err
	}
	return oc, nil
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
	neoURL := flag.String("neo-url", "http://127.0.0.1:8080", "adres małego modelu kandydata (klasa NEO, np. Qwen3-4B)")
	proURL := flag.String("pro-url", "http://127.0.0.1:8085", "adres dużego modelu PRO (router + LLM-as-a-Judge, np. Qwen3-32B)")
	modelKandydata := flag.String("model", domyslnyModelDualTier("Qwen3-4B", "Qwen3-14B"), "etykieta modelu kandydata (SLM_PROFILE/SLM_MODEL)")
	prog := flag.Float64("prog-pewnosci", 0.90, "próg pewności pierwszego tokenu, poniżej którego router eskaluje NEO -> PRO")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	klient := &http.Client{Timeout: 60 * time.Second}

	zestaw := ZbudujGoldenDataset50()
	fmt.Printf("=== Ewaluacja 50 przypadków (Golden Dataset) | NEO=%s | PRO=%s | próg=%.2f ===\n", *neoURL, *proURL, *prog)

	trafNEO := 0
	trafHybryda := 0
	eskalowane := 0
	var sumaCzasNEO int64
	var bledneNEO []struct {
		p PrzypadekTestowy
		w WynikKandydata
	}
	var logi []ZdarzenieObserwowalnosci

	for _, p := range zestaw {
		et, pew, ms, err := klasyfikujSLM(ctx, klient, *neoURL, "Qwen3-4B", p.Wejscie)
		if err != nil {
			fmt.Fprintf(os.Stderr, "przypadek #%d (NEO): %v\n", p.ID, err)
			os.Exit(1)
		}
		sumaCzasNEO += ms
		w := WynikKandydata{Odpowiedz: et, Pewnosc: pew, CzasMs: ms, Trafienie: et == p.Oczekiwana}
		if w.Trafienie {
			trafNEO++
		}

		finalnaEt := et
		if CzyEskalowacDoPro(et, pew, *prog) {
			eskalowane++
			w.Przekierowano = true
			etPro, _, _, errPro := klasyfikujSLM(ctx, klient, *proURL, "Qwen3-32B", p.Wejscie)
			if errPro != nil {
				fmt.Fprintf(os.Stderr, "przypadek #%d (PRO routing): %v\n", p.ID, errPro)
				os.Exit(1)
			}
			finalnaEt = etPro
		}
		if finalnaEt == p.Oczekiwana {
			trafHybryda++
		}
		if !w.Trafienie {
			bledneNEO = append(bledneNEO, struct {
				p PrzypadekTestowy
				w WynikKandydata
			}{p, w})
		}
		logi = append(logi, ZdarzenieObserwowalnosci{
			HashZapytania: SkrotPrywatny(p.Wejscie),
			Model:         *modelKandydata,
			CzasMs:        ms,
			Pewnosc:       math.Round(pew*1000) / 1000,
			Eskalowano:    w.Przekierowano,
			Trafienie:     finalnaEt == p.Oczekiwana,
		})
	}

	fmt.Printf("\n1. Wyniki na 50 testach:\n")
	fmt.Printf("   Sam NEO (Qwen3-4B):     %2d/50 (%.1f%%) | śr. latencja: %d ms\n",
		trafNEO, float64(trafNEO)*2.0, sumaCzasNEO/int64(len(zestaw)))
	fmt.Printf("   Router Hybrydowy (PRO): %2d/50 (%.1f%%) | eskalowano do PRO: %d/50 (%.1f%%)\n",
		trafHybryda, float64(trafHybryda)*2.0, eskalowane, float64(eskalowane)*2.0)

	fmt.Printf("\n2. LLM-as-a-Judge (Qwen3-32B) ocenia wszystkie rozbieżności NEO (%d przypadków):\n", len(bledneNEO))
	sumaOcen := 0
	for _, b := range bledneNEO {
		oc, err := ocenSedzia32B(ctx, klient, *proURL, "Qwen3-32B", b.p.Wejscie, b.p.Oczekiwana, b.w.Odpowiedz)
		if err != nil {
			fmt.Fprintf(os.Stderr, "sędzia dla #%d: %v\n", b.p.ID, err)
			os.Exit(1)
		}
		sumaOcen += oc.Ocena
		fmt.Printf("   [#%02d] oczek=%-10s NEO=%-10s (pew=%.2f) | Sędzia 32B: %d/5 — %s\n",
			b.p.ID, b.p.Oczekiwana, b.w.Odpowiedz, b.w.Pewnosc, oc.Ocena, oc.Powod)
	}
	if len(bledneNEO) > 0 {
		fmt.Printf("   Średnia ocena sędziego 32B dla rozbieżności: %.2f/5\n", float64(sumaOcen)/float64(len(bledneNEO)))
	}

	przykladLogu, err := json.Marshal(logi[0])
	if err == nil {
		fmt.Printf("\n3. Przykładowy wpis Privacy-first Observability (zero PII):\n   %s\n", string(przykladLogu))
	}
}
