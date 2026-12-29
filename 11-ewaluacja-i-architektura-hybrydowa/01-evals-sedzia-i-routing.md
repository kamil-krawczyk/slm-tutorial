---
id: 11-01-evals-sedzia-i-routing
title: "Jakość, Evals, LLM-as-a-Judge i Router Hybrydowy (NEO → PRO)"
difficulty: zaawansowany
section: "Moduł 11: Jakość, Ewaluacja (Evals) i Architektura Hybrydowa"
prerequisites:
  - "Moduł 4 (Structured Outputs i JSON Schema)"
  - "Moduł 9 (Go i komunikacja HTTP z llama-server)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Zbudować powtarzalny system automatycznej ewaluacji (**Golden Dataset** z 50 polskich przypadków biznesowych), uruchomić lokalnego sędziego **LLM-as-a-Judge** (`Qwen3-32B` oceniający błędy `Qwen3-4B`), zaimplementować **router hybrydowy** oparty na `logprobs` pierwszego tokenu oraz **obserwowalność Privacy-first** (metryki bez wycieku PII).
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** pełna obsługa ewaluacji kandydata (`Qwen3-4B` lub `Qwen3-1.7B`), logowania *Privacy-first* i klienta routera hybrydowego (który eskaluje trudne przypadki do firmowego serwera PRO po LAN-ie lub do API chmurowego).
  - **PRO (48 GB):** jednoczesne uruchomienie na jednej maszynie dwóch serwerów `llama-server` — małego modelu kandydata (`Qwen3-4B` na porcie `8080`, ~2,8 GiB) oraz dużego modelu sędziego / routera (`Qwen3-32B` na porcie `8085`, ~19,6 GiB) bez żadnej chmury.
- **Czas realizacji:** ~45–60 minut.

## Dlaczego ocena „na oko” niszczy produkcyjne systemy SLM

Kiedy pracujesz nad produktem opartym na małym modelu językowym, co tydzień stajesz przed pokusą ulepszenia systemu: skrócenia promptu systemowego o 30%, zejścia z kwantyzacji `Q8_0` na `Q4_K_M` (żeby zwolnić 1,5 GiB RAM na laptopach 8 GB), przesiadki z `Qwen3-4B` na nowy model z Hugging Face albo wyłączenia trybu `<think>`. Jeśli testujesz taką zmianę, wpisując ręcznie trzy przykładowe zdania w czacie — tak zwany *vibe check* — wcześniej czy później wdrożysz regresję na produkcję. Poprawisz jeden przypadek graniczny z fakturami, ale cicho zepsujesz 12% reklamacji albo sprawisz, że model zacznie zwracać etykietę z kropką na końcu.

W inżynierii oprogramowania nie wypuszczasz refaktoryzacji bez testów jednostkowych i regresyjnych. W inżynierii SLM odpowiednikiem testów regresyjnych jest **zautomatyzowana ewaluacja (Evals)** oparta na zamrożonym zbiorze referencyjnym — **Golden Dataset**. Każda zmiana promptu, modelu, kwantyzacji czy temperatury musi przejść przez ten sam deterministyczny zestaw testów (z `temperature: 0` i stałym `seed`), zanim trafi do użytkowników. Dopiero twarde liczby — trafność (*accuracy*), średnia latencja, odsetek eskalacji i raport rozbieżności — mówią ci, czy zmiana faktycznie coś poprawiła.

W tej lekcji połączysz w jednym narzędziu w Go cztery filary produkcyjnej jakości SLM:

1. **Golden Dataset (50 przypadków)** — zbalansowany polski zbiór zgłoszeń B2B (4 klasy: `FAKTURA`, `AWARIA`, `REKLAMACJA`, `INNE`), zawierający zarówno przypadki oczywiste, jak i celowo trudne przypadki graniczne (np. wniosek o bonifikatę z tytułu SLA po awarii albo pytanie o płatność faktury w euro).
2. **Router hybrydowy (NEO → PRO)** oparty na **pewności tokenów (`logprobs`)** — lekki model `Qwen3-4B` odpowiada natychmiast i za darmo na większość zapytań, a gdy jego pewność pierwszego tokenu spada poniżej progu (np. `0,90`) lub zwróci niepoprawną etykietę, kod w Go automatycznie eskaluje samo trudne zgłoszenie do modelu `Qwen3-32B`.
3. **Lokalny LLM-as-a-Judge (`Qwen3-32B`)** — automatyczny audytor uruchomiony na Profilu PRO, który ze ścisłym schematem JSON (`response_format: json_schema`) ocenia każdą rozbieżność między małym modelem a etykietą referencyjną w skali `1–5` i generuje konkretne polskie uzasadnienie. Dzięki temu natychmiast odróżnisz prawdziwy błąd modelu od niejednoznacznej etykiety w własnym zbiorze testowym!
4. **Privacy-first Observability** — rejestrowanie metryk operacyjnych (skrót SHA-256 zapytania, model, czas odpowiedzi w ms, pewność, eskalacja, trafienie) bez zapisywania w logach jakichkolwiek danych osobowych ani treści zgłoszeń klientów.

## Jak działa pewność z `logprobs` i gdzie kryje się pułapka nadmiernej pewności

Serwer `llama-server` (kompatybilny z API OpenAI) potrafi zwrócić nie tylko sam wygenerowany tekst, ale również **logarytm naturalny prawdopodobieństwa** (*log-probability*, `logprob`) wybranego tokenu, gdy w żądaniu przekażesz `"logprobs": true` i `"top_logprobs": 2`. Ponieważ `logprob` leży w przedziale $(-\infty, 0]$, zamieniasz go na intuicyjne prawdopodobieństwo $p \in (0, 1]$ jednym wywołaniem funkcji wykładniczej:

$$p = e^{\text{logprob}}$$

Jeśli model klasyfikuje zgłoszenie do jednego słowa (`FAKTURA`, `AWARIA`, `REKLAMACJA`, `INNE`), to `logprob = -0.02` oznacza $p = e^{-0.02} \approx 0.98$ (98% pewności pierwszego tokenu), natomiast `logprob = -0.15` oznacza $p \approx 0.86$ — model „wahał się” między dwiema klasami. Router hybrydowy wykorzystuje ten sygnał bez dodatkowego zapytania do modelu:

```
Zgłoszenie klienta
      │
      ▼
 [NEO: Qwen3-4B]  ──(pewność >= 0.90 i poprawna klasa)──► Natychmiastowa odpowiedź (~123 ms)
      │
      │ (pewność < 0.90 lub zły format)
      ▼
 [PRO: Qwen3-32B] ──► Eskalacja tylko dla trudnych/niepewnych przypadków
```

> **Tryb 100% Air-Gapped / Sovereign (wojsko, służby, bankowość DORA — zero chmury):** W projektach niejawnych lub krytycznych **nie istnieje żaden fallback do zewnętrznego API chmurowego**. Ten sam mechanizm routingu działa tam wyłącznie w obrębie fizycznie odciętej enklawy jako **trzystopniowy routing lokalny**:
> 1. **Warstwa 1 (Tactical Edge / stacja robocza — 4B Q4):** szybka klasyfikacja i ekstrakcja w czasie < 200 ms.
> 2. **Warstwa 2 (Lokalny klaster GPU — `vLLM` 14B–32B / 70B FP8 w sieci LAN):** eskalacja zapytań o niskim `logprob` lub złożonym rozumowaniu (szczegóły w [Module 16](../16-infrastruktura-linux-gpu-k3s-edge/README.md)).
> 3. **Warstwa 3 (Operator HITL):** gdy nawet lokalny model serwerowy nie przekracza progu pewności lub brakuje dowodów w RAG, system **nigdy** nie „wypada do internetu”, lecz wstrzymuje sprawę w kolejce operatora.

Jest tu jednak bardzo ważna pułapka inżynierska, którą za chwilę zobaczysz czarno na białym w naszych realnych wynikach: **małe modele bywają błędnie, ale w 100% pewne siebie (*overconfident errors*)**. Gdy `Qwen3-4B` ma nieostry prompt lub pomyli kategorię systematycznie (np. traktuje zmianę terminu płatności na fakturze jako ogólne zapytanie `INNE`), jego `logprob` może wynosić `0.00` ($p = 1.00$). Router pewności wyłapie przypadki, w których model się waha (`pew = 0.86` czy `0.89`), ale **nie zastąpi** dobrego Golden Datasetu i poprawy promptu / przykładów *few-shot* dla błędów systematycznych!

## Kiedy warto uruchomić lokalnego LLM-as-a-Judge

W zadaniach zamkniętych (klasyfikacja 4 klas) wystarczyłoby samo porównanie `otrzymana == oczekiwana`, ale w realnych aplikacjach (streszczenia notatek, odpowiedzi RAG, szkice maili do klientów, a także audyt rozbieżności w zbiorze etykiet) dokładne porównanie napisów (*exact match*) zawodzi. Dwa zupełnie poprawne streszczenia nigdy nie są identyczne co do znaku.

Tutaj wchodzi wzorzec **LLM-as-a-Judge**: duży model klasy PRO (`Qwen3-32B`) ocenia wyjście małego modelu klasy NEO (`Qwen3-4B`) według jawnej rubryki (np. `5 = w pełni trafna`, `3 = graniczna/dopuszczalna`, `1 = błędna`) i zwraca strukturę JSON z polem `ocena` oraz zwięzłym `powod`. Zwróć uwagę na trzy praktyczne zasady, bez których lokalny sędzia daje zafałszowane wyniki:

- **Sędzia musi być znacznie silniejszy niż model oceniany** (np. `32B` ocenia `4B`, nigdy `4B` nie ocenia samo siebie — to prowadzi do *self-preference bias*).
- **Ustaw `temperature: 0`, stały `seed` i ścisły `json_schema`**, żeby oceny sędziego były powtarzalne i parsowalne bez błędów.
- **Daj sędziemu rozsądny `max_tokens` na polskie uzasadnienie** (u nas początkowe `80` tokenów ucięło polskie zdanie na przypadku `#32` i wywołało błąd `unexpected end of JSON input` — zwiększenie limitu do `180` rozwiązało problem w 100% przypadków!).

## Privacy-first Observability: metryki bez wycieku danych

Gdy aplikacja SLM działa na komputerze klienta (Moduł 10) albo na serwerze w kancelarii czy szpitalu (Moduł 9), nie wolno ci wysyłać ani nawet zapisywać w otwartych logach diagnostycznych surowych treści zapytań (`"Proszę o korektę NIP 525-..."`, nazwisk pacjentów, numerów kont). Mimo to w produkcji musisz wiedzieć:

- czy wzrósł odsetek eskalacji NEO → PRO (sygnał dryfu danych albo złego promptu),
- jaka jest latencja p50/p95 małego modelu na sprzęcie użytkownika,
- czy spada średnia pewność `logprobs`,
- ile zapytań z tą samą (zanonimizowaną) sygnaturą powtarza się w kolejce.

Wzorzec **Privacy-first Observability** rozwiązuje to prosto: zamiast treści zgłoszenia logujesz jedynie skrócony, nieodwracalny skrót kryptograficzny **SHA-256** (pierwsze 12 znaków heksadecymalnych — wystarczające do korelacji zdarzeń bez możliwości odtworzenia tekstu), nazwę modelu, czas w milisekundach, zaokrągloną pewność i flagi logiczne (`eskalowano_do_pro`, `trafienie`).

## Implementacja w Go: 50-przypadkowy Evals, Router i Sędzia 32B

Przejdźmy do pełnego, produkcyjnego narzędzia w Go z katalogu `11-ewaluacja-i-architektura-hybrydowa/code/01-evals-i-routing/`. Zawiera ono zamrożony zbiór 50 polskich zgłoszeń biznesowych, klienta `llama-server` z odczytem `logprobs`, funkcję decyzyjną routera `CzyEskalowacDoPro`, lokalnego sędziego `ocenSedzia32B` ze schematem JSON oraz generator logów *Privacy-first*.

```go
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
```

Do programu dokładamy testy jednostkowe weryfikujące zbalansowanie 50-przypadkowego zbioru, granice decyzyjne routera oraz deterministyczność skrótu prywatnego:

```go
// plik: 01-evals-i-routing/main_test.go
package main

import (
	"testing"
)

func TestGoldenDataset50(t *testing.T) {
	ds := ZbudujGoldenDataset50()
	if len(ds) != 50 {
		t.Fatalf("oczekiwano dokładnie 50 przypadków testowych, otrzymano %d", len(ds))
	}
	klasy := map[string]int{}
	for _, p := range ds {
		klasy[p.Oczekiwana]++
	}
	for _, k := range []string{"FAKTURA", "AWARIA", "REKLAMACJA", "INNE"} {
		if klasy[k] < 10 {
			t.Errorf("klasa %s ma za mało przykładów: %d", k, klasy[k])
		}
	}
}

func TestRouterHybrydowyIObserwowalnosc(t *testing.T) {
	if CzyEskalowacDoPro("FAKTURA", 0.96, 0.90) {
		t.Errorf("wysoka pewność 0.96 >= 0.90 powinna zostać na NEO")
	}
	if !CzyEskalowacDoPro("FAKTURA", 0.72, 0.90) {
		t.Errorf("niska pewność 0.72 < 0.90 powinna eskalować do PRO")
	}
	if !CzyEskalowacDoPro("NIEZNANA", 0.99, 0.90) {
		t.Errorf("niepoprawna etykieta zawsze musi eskalować do PRO")
	}

	h1 := SkrotPrywatny("Poufny tekst klienta Jan Kowalski")
	h2 := SkrotPrywatny("Poufny tekst klienta Jan Kowalski")
	if len(h1) != 12 || h1 != h2 {
		t.Errorf("niepoprawny skrót prywatny: %q vs %q", h1, h2)
	}
}
```

## Uruchomienie na żywo (NEO `Qwen3-4B` + PRO `Qwen3-32B`) i analiza wyników

Najpierw uruchamiamy dwa równoległe serwery `llama-server` na MacBooku Pro (48 GiB RAM): na porcie `8080` małego kandydata klasy NEO (`Qwen3-4B-Q4_K_M`, Apache 2.0), a na porcie `8085` dużego sędziego i cel eskalacji klasy PRO (`Qwen3-32B-Q4_K_M`, Apache 2.0):

```console
# terminal 1: kandydat NEO (Qwen3-4B)
llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 -c 4096

# terminal 2: router PRO i LLM-as-a-Judge (Qwen3-32B)
llama-server -hf Qwen/Qwen3-32B-GGUF:Q4_K_M --host 127.0.0.1 --port 8085 -c 4096
```

*(Jeśli pracujesz na laptopie klasy NEO 8 GB, uruchom wyłącznie pierwszy serwer na porcie `8080`, a flagę `-pro-url` skieruj na firmowy serwer LAN z `Qwen3-32B` lub na testy jednostkowe `go test`.)*

Następnie odpalamy testy jednostkowe oraz pełną ewaluację 50 przypadków z katalogu `11-ewaluacja-i-architektura-hybrydowa/code/01-evals-i-routing/`:

```console
# katalog: 11-ewaluacja-i-architektura-hybrydowa/code/01-evals-i-routing
go test -v ./... && go run . -prog-pewnosci 0.90
```

Oto **rzeczywisty, nieedytowany wynik** na sprzęcie Apple M4 Pro (48 GiB RAM, `llama-cpp 1.1.1`, `Qwen3-4B-Q4_K_M` + `Qwen3-32B-Q4_K_M`):

```text
ok  	evals_i_routing	0.295s
=== Ewaluacja 50 przypadków (Golden Dataset) | NEO=http://127.0.0.1:8080 | PRO=http://127.0.0.1:8085 | próg=0.90 ===

1. Wyniki na 50 testach:
   Sam NEO (Qwen3-4B):     44/50 (88.0%) | śr. latencja: 123 ms
   Router Hybrydowy (PRO): 46/50 (92.0%) | eskalowano do PRO: 2/50 (4.0%)

2. LLM-as-a-Judge (Qwen3-32B) ocenia wszystkie rozbieżności NEO (6 przypadków):
   [#03] oczek=FAKTURA    NEO=INNE       (pew=1.00) | Sędzia 32B: 1/5 — Zgłoszenie dotyczy zmiany terminu płatności na fakturze, co wyraźnie wskazuje na tematykę faktury. Etykieta modelu 'INNE' jest błędna, powinna być 'FAKTURA'.
   [#06] oczek=FAKTURA    NEO=INNE       (pew=1.00) | Sędzia 32B: 1/5 — Model błędnie zaklasyfikował zgłoszenie. Zgłoszenie dotyczy faktury (FAKTURA), natomiast model przyporządkował etykietę 'INNE', co jest nieprawidłowe.
   [#08] oczek=FAKTURA    NEO=INNE       (pew=0.99) | Sędzia 32B: 1/5 — Model błędnie zaklasyfikował dokument, który dotyczy faktuury (FAKTURA), jako 'INNE'.
   [#32] oczek=REKLAMACJA NEO=INNE       (pew=0.86) | Sędzia 32B: 1/5 — Zgłoszenie dotyczy odstąpienia od zakupu w terminie 14 dni, co zgodnie z prawem konsumenta jest związane z reklamacją. Etykieta modelu 'INNE' jest błędna, powinna być 'REKLAMACJA'.
   [#37] oczek=REKLAMACJA NEO=AWARIA     (pew=0.89) | Sędzia 32B: 1/5 — Etykieta modelu 'AWARIA' jest nieprawidłowa w kontekście zgłoszenia. Zgłoszenie dotyczy braku dostępu do usługi i wniosku o bonifikatę z tytułu SLA, co wskazuje na reklamację, a nie samą awarię. Poprawna etykieta to 'REKLAMACJA'.
   [#50] oczek=INNE       NEO=REKLAMACJA (pew=1.00) | Sędzia 32B: 1/5 — Etykieta 'REKLAMACJA' jest nieprawidłowa w kontekście zgłoszenia, które dotyczy problemu z rabatem lojalnościowym przy składaniu zapytania ofertowego. Zgłoszenie nie zawiera elementów charakterystycznych dla reklamacji (np. skargi na jakość usługi, produktu lub opóźnienia). Poprawna etykieta to 'INNE', jak wskazano w referencji.
   Średnia ocena sędziego 32B dla rozbieżności: 1.00/5

3. Przykładowy wpis Privacy-first Observability (zero PII):
   {"hash_zapytania":"b4a65066eaed","model":"Qwen3-4B","czas_ms":328,"pewnosc":1,"eskalowano_do_pro":false,"trafienie":true}
```

### Co mówią nam te liczby (wnioski prosto z produkcji)

Zatrzymaj się na chwilę nad tym raportem, bo zawiera **trzy bezcenne lekcje inżynierskie**, których nigdy nie odkryłbyś bez prawdziwego uruchomienia:

| Wariant | Trafność na 50 testach | Eskalacje do PRO (32B) | Średnia latencja NEO | Koszt API chmurowego |
|---|---:|---:|---:|---:|
| Sam NEO (`Qwen3-4B`) | **44/50 (88,0%)** | 0/50 (0%) | **123 ms** | 0 zł |
| Router Hybrydowy (`próg=0.90`) | **46/50 (92,0%)** | **2/50 (4,0%)** | ~123 ms (96% zapytań) | 0 zł (lokalny PRO) |

1. **Router pewności działa chirurgicznie na wahania modelu:** na 50 zgłoszeń tylko **2 przypadki (4%)** miały pewność poniżej `0,90` — `#32` (`pew=0.86`, odstąpienie w terminie 14 dni) oraz `#37` (`pew=0.89`, bonifikata SLA po 3-dniowej awarii). Oba były błędne w `Qwen3-4B` i oba `Qwen3-32B` sklasyfikował bezbłędnie, podnosząc wynik z **88% na 92%** przy niemal zerowym obciążeniu serwera PRO!
2. **Nadmierna pewność (*overconfidence*) ujawnia dziurę w prompcie:** przypadki `#03`, `#06` i `#08` dotyczyły faktur (termin płatności, rozbicie netto/VAT, KSeF), ale `Qwen3-4B` odpowiedział `INNE` z pewnością `0,99–1,00`! Żaden próg `logprobs` tego nie naprawi — to sygnał, że w prompcie *few-shot* brakuje przykładów z KSeF i warunkami płatności (albo że warto wytrenować mikro-adapter LoRA z Modułu 8).
3. **Sędzia 32B daje ci gotową checklistę poprawek:** w minutę przejrzał wszystkie 6 rozbieżności i potwierdził (`1/5` na każdym), że to realne błędy klasyfikatora, a nie krzywdzące etykiety w Golden Datasetcie.

## Ćwiczenia

1. **Poprawa błędów systematycznych (*overconfident errors*) i ponowny eval.** Dopisz do promptu w `klasyfikujSLM` dwa krótkie przykłady *few-shot* obejmujące KSeF i zmianę terminu płatności / rozbicie VAT (`FAKTURA`), a następnie uruchom `go run .` ponownie. Zapisz wynik przed i po zmianie — sprawdź, czy trafność NEO wzrośnie z `44/50` do `47/50+` bez pogorszenia pozostałych klas.
2. **Kalibracja progu routera (`-prog-pewnosci`).** Uruchom program kolejno z progami `0.80`, `0.90`, `0.95` oraz `0.99`. Zrób tabelę pokazującą zależność między odsetkiem eskalacji do PRO a końcową trafnością systemu hybrydowego.
3. **Zapis logów Privacy-first do pliku NDJSON.** Rozszerz `main()` tak, aby wszystkie 50 obiektów `ZdarzenieObserwowalnosci` zapisywały się do pliku `metryki.ndjson` (jeden JSON na linię) i dodaj test jednostkowy gwarantujący, że w zserializowanym NDJSON nie występuje ani jedno słowo z surowych zgłoszeń (np. `NIP`, `KSeF`, `Jan Kowalski`).

<details><summary>Rozwiązania referencyjne</summary>

1. **Poprawa promptu *few-shot*:** dopisz w tablicy `system` w `klasyfikujSLM`:
   ```go
   "Zmiana terminu płatności, rozbicie netto/VAT lub dokument w KSeF -> FAKTURA",
   "Odstąpienie od zakupu lub bonifikata SLA za niedostępność -> REKLAMACJA",
   ```
   Po zmianie odpal ponownie `go run .` — dzięki zamrożonemu Golden Datasetowi 50 przypadków natychmiast zobaczysz obiektywny przyrost trafności bez ryzyka ukrytej regresji.
2. **Kalibracja progu:** wywołaj kolejno:
   ```console
   go run . -prog-pewnosci 0.80
   go run . -prog-pewnosci 0.90
   go run . -prog-pewnosci 0.95
   go run . -prog-pewnosci 0.99
   ```
   Próg `0.80` wyłączy eskalację na `#32` (`0.86`) i `#37` (`0.89`), cofając wynik do `88%`; próg `0.99` zwiększy liczbę eskalacji, wyłapując dodatkowo `#08` (`0.99`), kosztem większego obciążenia serwera PRO.
3. **NDJSON + test braku PII:** użyj `os.Create("metryki.ndjson")` oraz `enc := json.NewEncoder(plik)` w pętli po `logi` (`enc.Encode(wpis)`). W teście jednostkowym zserializuj `ZdarzenieObserwowalnosci` do `string` i sprawdź `!strings.Contains(out, "Kowalski")` oraz `!strings.Contains(out, "FV/2026")`.

</details>

## Ściągawka

| Element systemu jakości | Jak to robisz w praktyce | Na co uważać |
|---|---|---|
| **Golden Dataset** | Min. 50 zamrożonych przypadków z prawdziwej domeny (proste + graniczne), `temperature: 0`, stały `seed` | Nie zmieniaj etykiet po cichu — każda edycja zestawu zmienia punkt odniesienia |
| **Router NEO → PRO** | Czytaj `logprobs: true`, policz `math.Exp(logprob)`, eskaluj poniżej progu (np. `0.90`) lub przy złym formacie | Nie wyłapuje błędów z nadmierną pewnością (`pew=1.00`) — te lecz promptem lub LoRA |
| **LLM-as-a-Judge** | Silniejszy lokalny model (`Qwen3-32B`) + `response_format: json_schema` + jasna skala `1–5` | Daj wystarczający `max_tokens` (np. `180`), żeby polskie uzasadnienie nie ucięło JSON-a |
| **Privacy-first Observability** | Loguj `SHA-256[:12]`, model, czas ms, pewność, flagę eskalacji i trafienie | Zero surowego tekstu, zero PII, zero treści dokumentów w logach diagnostycznych |

## Podsumowanie

1. Zbudowałeś w Go kompletne narzędzie ewaluacyjne z **50-przypadkowym polskim Golden Datasetem**, **routerem hybrydowym NEO → PRO** opartym na `logprobs` oraz lokalnym sędzią **LLM-as-a-Judge (`Qwen3-32B`)** bez wysyłania bajtu danych do chmury.
2. Na realnym teście sam `Qwen3-4B` uzyskał **88,0% (44/50)** w średnio **123 ms**, a eskalacja zaledwie **4,0% zapytań (2/50)** o niskiej pewności do `Qwen3-32B` podniosła jakość systemu do **92,0% (46/50)**.
3. W **Module 12 (Komercjalizacja, TCO i Licencje)** przełożysz techniczne liczby z całego kursu na decyzje biznesowe i prawne: audyt licencji (Apache 2.0 / MIT vs Llama / Gemma), RODO i AI Act oraz kalkulator TCO/ROI w Go.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 10, Lekcja 2: Prywatny Notatnik AI (Flutter)](../10-praktyka-dart-flutter/02-projekt-prywatny-notatnik-flutter.md) · **Następny moduł:** [Moduł 12: Komercjalizacja, Licencje, TCO i Strategia Produktowa](../12-komercjalizacja-tco-licencje/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
