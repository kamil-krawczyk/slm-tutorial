---
id: slm-18-01
title: SLM + reguły deterministyczne (3-way match), integracje ERP i praca na brzegu (edge)
difficulty: Zaawansowany
section: Faza B2B — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - ../07-multimodalnosc-vision-audio/01-lokalny-vlm-ocr-do-json.md
  - ../15-day2-operations-on-premise/02-awarie-backup-monitoring-i-slo.md
---

# 1. SLM + reguły deterministyczne (*3-way match*), integracje ERP i praca na brzegu (*edge*)

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Moduł 7: VLM/OCR do JSON](../07-multimodalnosc-vision-audio/README.md) oraz [Moduł 15: Day-2 Operations](../15-day2-operations-on-premise/README.md). Nie musisz znać systemów księgowych (SAP, Comarch, Enova) — implementujemy czyste kontrakty integracyjne w Go.
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Rozdzielić odpowiedzialność między SLM (ekstrakcja i wyjaśnienie) a deterministyczny kod aplikacji (arytmetyka w groszach — np. `int64` w Go — oraz reguły *3-way match*: zamówienie PO – przyjęcie WZ – faktura FV).
  2. Zbudować kolejkę wyjściową do ERP z **ponowieniami (*retry*)**, **idempotencją** (`idempotency_key`) oraz eskalacją do człowieka (**HITL**).
  3. Zaprojektować synchronizację po odzyskaniu sieci na urządzeniach brzegowych (*edge*) z jawnym wykrywaniem konfliktów edycji offline.

---

Najdroższy błąd przy wdrażaniu SLM w księgowości i logistyce polega na proszeniu modelu językowego o sprawdzanie rachunków: *„Porównaj fakturę z zamówieniem i powiedz, czy kwota się zgadza”*. Mały model (4B–8B) świetnie wyekstrahuje pozycje tabeli z faktury PDF/OCR do JSON Schema, ale potrafi pomylić się przy dodawaniu pięciu kwot z groszami albo przeoczyć, że magazyn odebrał tylko 3 sztuki z 5 zamówionych.

W dojrzałej architekturze B2B model językowy **nigdy nie podejmuje decyzji arytmetycznej ani księgowej**. SLM zamienia nieustrukturyzowany dokument na strukturę `FakturaFV` i opcjonalnie tłumaczy człowiekowi wykryty błąd, podczas gdy deterministyczny kod aplikacji weryfikuje liczby, pilnuje idempotencji wysyłki do ERP i eskaluje niezgodności do kolejki HITL.

## 1. Wzorzec *3-way match* w Go (arytmetyka w groszach `int64`)

Trójstronne uzgadnianie (**3-way match**) porównuje trzy dokumenty:
1. **PO** (*Purchase Order*) — co i w jakiej cenie firma zamówiła,
2. **WZ** (*Goods Receipt*) — ile sztuk magazyn fizycznie odebrał,
3. **FV** (faktura dostawcy) — za ile sztuk i w jakiej cenie dostawca żąda zapłaty.

```mermaid
flowchart LR
    IN["PDF / Skan / E-mail"] --> VLM["Lokalny VLM/OCR + JSON Schema"]
    VLM -->|"FakturaFV (grosze int64)"| MATCH["WykonajThreeWayMatch()<br/>(PO + WZ + FV w kodzie aplikacji)"]
    MATCH -->|"Zgodne (tolerancja ≤ 1 PLN)"| ERP["Kolejka ERP (retry + idempotency_key)"]
    MATCH -->|"Niezgodność / brak WZ"| HITL["Kolejka zatwierdzeń człowieka (HITL)"]
```

Wszystkie kwoty przechowujemy w groszach jako `int64` (`1200000` = `12 000,00 PLN`), aby całkowicie wyeliminować błędy zaokrągleń `float64`. W księgowości nawet różnica `0,01 PLN` wynikająca z reprezentacji binarnej liczb zmiennoprzecinkowych potrafi odrzucić paczkę przelewów w systemie ERP. Funkcja `WykonajThreeWayMatch` sprawdza pięć twardych reguł w ściśle ustalonej kolejności:

1. **Kompletność dokumentów źródłowych:** brak zamówienia `PO` lub dokumentu przyjęcia magazynowego `WZ` natychmiast kieruje sprawę do kolejki `ESKALACJA_HITL`. Model językowy nie może „domyślić się”, że towar dotarł do magazynu.
2. **Spójność referencji PO:** pole `NumerPO` na fakturze musi zgadzać się z numerem na zamówieniu i przyjęciu magazynowym.
3. **Kontrola sumy pozycji faktury:** kod aplikacji sam przelicza $\sum (\text{Ilosc}_i \times \text{CenaNettoGrosze}_i)$ i porównuje wynik z polem `SumaNettoGrosze` wyekstrahowanym z nagłówka faktury. Jeśli OCR źle odczytał jedną cyfrę w tabeli (np. `8` zamiast `3`), ta reguła natychmiast wyłapie błąd arytmetyczny przed księgowaniem.
4. **Kontrola ilości (`FV <= WZ` oraz `FV <= PO`):** dostawca nie może zafakturować więcej sztuk, niż fizycznie przyjął magazyn na `WZ` ani więcej niż zamówiono na `PO`. Przykładowo: zamówiono 10 sztuk, magazyn odebrał 8, a faktura opiewa na 10 — kod aplikacji zatrzymuje płatność i wpisuje dokładny komunikat o nadwyżce `2` sztuk do `Niezgodnosci`.
5. **Kontrola ceny z jawną tolerancją (`tolerancjaGrosze`):** jeśli cena jednostkowa na fakturze różni się od ceny z zamówienia o więcej niż dopuszczalny próg (np. `100` groszy = `1,00 PLN` dla drobnych różnic zaokrągleń lub przeliczeń), faktura nie zostaje zatwierdzona automatycznie.

> **Pułapka:** Nie proś małego modelu o zwrócenie pola `"czy_zgodna": true` w JSON-ie. W naszych testach modele 4B często zgadzają się z sugestywnym opisem na fakturze mimo różnicy o kilka procent w tabeli. Od modelu wymagaj wyłącznie surowych liczb i identyfikatorów SKU, a całą logikę porównawczą trzymaj w deterministycznym kodzie aplikacji pokrytym testami jednostkowymi.

## 2. Kolejka ERP (idempotencja + ponowienia), HITL i synchronizacja *edge*

Systemy ERP bywają chwilowo niedostępne w godzinach zamknięcia miesiąca lub podczas nocnych okien serwisowych. Jeśli integracja wyśle żądanie księgowania, połączenie zostanie zerwane po stronie sieci tuż po zapisaniu rekordu w ERP, a klient bezmyślnie ponowi żądanie, ta sama faktura zostanie zaksięgowana dwukrotnie.

Rozwiązaniem jest **idempotencja po stronie nadawcy i odbiorcy**. Nasza `KolejkaERP.EksportujIdempotentnie` wyznacza stały klucz `idempotency_key` (np. numer faktury + skrót zawartości), zapamiętuje klucze już potwierdzone i przy przejściowych błędach sieciowych ponawia wysyłkę maksymalnie `maksProb` razy. Drugie wywołanie z tym samym kluczem zwraca sukces bez ponownego wykonania przelewu. Z kolei sprawy ze statusem `ESKALACJA_HITL` nigdy nie trafiają bezpośrednio do kolejki ERP — trafiają do kolejki zatwierdzeń człowieka, gdzie księgowy widzi listę konkretnych rozbieżności wygenerowaną przez kod walidujący (a opcjonalnie także zwięzłe podsumowanie słowne przygotowane przez SLM).

Osobnym wyzwaniem w branżach terenowych (serwis przemysłowy, energetyka, logistyka) jest **praca na brzegu (*edge*)**. Tablet lub laptop klasy **NEO (8 GB RAM)** działa przez wiele godzin bez zasięgu sieci, korzystając z lokalnego modelu 1.5B–4B do streszczania raportów serwisowych i ekstrakcji numerów części. Kiedy urządzenie wraca do zasięgu Wi-Fi, musi zsynchronizować lokalne rekordy z serwerem firmowym. Zwykłe nadpisanie („ostatni wygrywa po zegarze”) jest niebezpieczne, bo zegary urządzeń offline potrafią się rozjeżdżać, a dwa różne zespoły mogły zedytować ten sam obiekt. Dlatego funkcja `ScalOfflineLWW` używa **wersjonowania logicznego** (`Wersja`):
- gdy wersja lokalna jest ściśle większa od serwerowej, zmiana przechodzi czysto;
- gdy obie strony mają tę samą wersję bazową (`Wersja == 2`), ale różne wartości, funkcja zwraca flagę `konflikt = true`, wymuszając zapis w audycie i rozstrzygnięcie przez człowieka zamiast cichej utraty danych.

> **W produkcji:** W strefach *air-gapped* i na urządzeniach terenowych traktuj lokalną bazę SQLite na tablecie jako bufor tymczasowy szyfrowany dyskowo (FileVault / BitLocker / szyfrowanie kluczem sprzętowym). Po udanej synchronizacji i potwierdzeniu zapisu na serwerze centralnym czyść wrażliwe załączniki lokalne zgodnie z polityką retencji.

## 3. Kompletny kod i weryfikacja

<details>
<summary>Pełny kod: <code>01-three-way-match-erp/go.mod</code>, <code>main.go</code> i <code>main_test.go</code></summary>

```go
// plik: 01-three-way-match-erp/go.mod
module three_way_match_erp

go 1.24
```

```go
// plik: 01-three-way-match-erp/main.go
package main

import (
	"errors"
	"fmt"
	"math"
	"sync"
)

// PozycjaDokumentu przechowuje kwoty w groszach (int64), aby uniknac bledow zaokraglen float64.
type PozycjaDokumentu struct {
	SKU             string `json:"sku"`
	Ilosc           int    `json:"ilosc"`
	CenaNettoGrosze int64  `json:"cena_netto_grosze"`
}

// ZamowieniePO reprezentuje zamowienie zakupu (Purchase Order).
type ZamowieniePO struct {
	NumerPO string
	Pozycje []PozycjaDokumentu
}

// PrzyjecieWZ reprezentuje dokument magazynowy potwierdzajacy fizyczny odbior towaru.
type PrzyjecieWZ struct {
	NumerWZ   string
	NumerPO   string
	Odebrane  map[string]int // SKU -> odebrana ilosc
}

// FakturaFV reprezentuje fakture wyekstrahowana przez lokalny SLM/VLM do JSON Schema.
type FakturaFV struct {
	NumerFV         string
	NumerPO         string
	Pozycje         []PozycjaDokumentu
	SumaNettoGrosze int64
}

// DecyzjaMatch opisuje wynik deterministycznego 3-way match.
type DecyzjaMatch struct {
	Status       string   // "ZATWIERDZONA_AUTO" | "ESKALACJA_HITL" | "ODRZUCONA"
	Niezgodnosci []string
}

// WykonajThreeWayMatch realizuje twarde reguly ksiegowe w Go (SLM nigdy nie liczy sum ani odchylen!).
// Tolerancja cenowa w groszach pozwala obsluzyc drobne roznice zaokraglen (np. 100 gr = 1 PLN).
func WykonajThreeWayMatch(po *ZamowieniePO, wz *PrzyjecieWZ, fv *FakturaFV, tolerancjaGrosze int64) DecyzjaMatch {
	var bledy []string
	if po == nil {
		return DecyzjaMatch{Status: "ESKALACJA_HITL", Niezgodnosci: []string{"brak zamowienia PO"}}
	}
	if wz == nil {
		return DecyzjaMatch{Status: "ESKALACJA_HITL", Niezgodnosci: []string{"brak dokumentu przyjecia WZ"}}
	}
	if fv == nil {
		return DecyzjaMatch{Status: "ODRZUCONA", Niezgodnosci: []string{"brak faktury FV"}}
	}
	if fv.NumerPO != po.NumerPO || wz.NumerPO != po.NumerPO {
		bledy = append(bledy, "niezgodny numer PO miedzy dokumentami")
	}

	// 1. Weryfikacja arytmetyki samej faktury (czy suma pozycji zgadza sie z SumaNettoGrosze).
	var policzonaSuma int64
	poMapa := make(map[string]PozycjaDokumentu, len(po.Pozycje))
	for _, p := range po.Pozycje {
		poMapa[p.SKU] = p
	}

	for _, pozFV := range fv.Pozycje {
		policzonaSuma += int64(pozFV.Ilosc) * pozFV.CenaNettoGrosze

		pozPO, ok := poMapa[pozFV.SKU]
		if !ok {
			bledy = append(bledy, fmt.Sprintf("pozycja %s na fakturze nie istnieje w PO", pozFV.SKU))
			continue
		}
		// 2. Sprawdzenie ilosci: faktura nie moze przekraczac ilosci fizycznie odebranej na WZ ani zamowionej w PO.
		odebrano := wz.Odebrane[pozFV.SKU]
		if pozFV.Ilosc > odebrano {
			bledy = append(bledy, fmt.Sprintf("SKU %s: zafakturowano %d szt., a na WZ odebrano %d szt.", pozFV.SKU, pozFV.Ilosc, odebrano))
		}
		if pozFV.Ilosc > pozPO.Ilosc {
			bledy = append(bledy, fmt.Sprintf("SKU %s: zafakturowano %d szt., a zamowiono %d szt.", pozFV.SKU, pozFV.Ilosc, pozPO.Ilosc))
		}
		// 3. Sprawdzenie ceny jednostkowej z uwzglednieniem tolerancji.
		roznica := int64(math.Abs(float64(pozFV.CenaNettoGrosze - pozPO.CenaNettoGrosze)))
		if roznica > tolerancjaGrosze {
			bledy = append(bledy, fmt.Sprintf("SKU %s: cena FV=%d gr rozni sie od PO=%d gr o %d gr", pozFV.SKU, pozFV.CenaNettoGrosze, pozPO.CenaNettoGrosze, roznica))
		}
	}

	if policzonaSuma != fv.SumaNettoGrosze {
		bledy = append(bledy, fmt.Sprintf("blad sumy na fakturze: policzono %d gr, na FV widnieje %d gr", policzonaSuma, fv.SumaNettoGrosze))
	}

	if len(bledy) > 0 {
		return DecyzjaMatch{Status: "ESKALACJA_HITL", Niezgodnosci: bledy}
	}
	return DecyzjaMatch{Status: "ZATWIERDZONA_AUTO"}
}

// KolejkaERP gwarantuje idempotentny eksport zatwierdzonych faktur oraz kolejke zatwierdzen HITL.
type KolejkaERP struct {
	mu           sync.Mutex
	wyeksportow  map[string]bool // idempotency_key -> true
	kolejkaHITL  []string
	liczbaWyslan int
}

// NowaKolejkaERP tworzy kolejke integracyjna z pamiecia kluczy idempotencji.
func NowaKolejkaERP() *KolejkaERP {
	return &KolejkaERP{wyeksportow: make(map[string]bool)}
}

// EksportujIdempotentnie wysyla zatwierdzona fakture do ERP dokladnie raz dla danego klucza.
func (k *KolejkaERP) EksportujIdempotentnie(klucz string, wyslij func() error, maksProb int) error {
	k.mu.Lock()
	if k.wyeksportow[klucz] {
		k.mu.Unlock()
		return nil // idempotentne pominiecie duplikatu
	}
	k.mu.Unlock()

	var ostatniErr error
	for proba := 1; proba <= maksProb; proba++ {
		if err := wyslij(); err == nil {
			k.mu.Lock()
			k.wyeksportow[klucz] = true
			k.liczbaWyslan++
			k.mu.Unlock()
			return nil
		} else {
			ostatniErr = err
		}
	}
	return fmt.Errorf("eksport %s nie powiodl sie po %d probach: %w", klucz, maksProb, ostatniErr)
}

// EskalujDoHITL umieszcza sprawe w kolejce czlowieka do recznej decyzji.
func (k *KolejkaERP) EskalujDoHITL(numerFV string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kolejkaHITL = append(k.kolejkaHITL, numerFV)
}

// RekordEdge reprezentuje wpis edytowany offline na urzadzeniu terenowym (np. tablet serwisanta).
type RekordEdge struct {
	ID       string
	Wersja   int
	Wartosc  string
	CzasUnix int64
}

// ScalOfflineLWW rozwiazuje konflikt synchronizacji po odzyskaniu sieci:
// wygrywa wyzsza wersja logiczna, a przy remisie pozniejszy znacznik czasu (lub zwraca konflikt).
func ScalOfflineLWW(lokalny, serwer RekordEdge) (RekordEdge, bool, error) {
	if lokalny.ID != serwer.ID {
		return RekordEdge{}, false, errors.New("rozne ID rekordow")
	}
	if lokalny.Wersja > serwer.Wersja {
		return lokalny, false, nil
	}
	if serwer.Wersja > lokalny.Wersja {
		return serwer, false, nil
	}
	// Ta sama wersja bazowa, ale rozne tresci = realny konflikt edycji offline!
	if lokalny.Wartosc != serwer.Wartosc {
		if lokalny.CzasUnix >= serwer.CzasUnix {
			return lokalny, true, nil
		}
		return serwer, true, nil
	}
	return serwer, false, nil
}

func main() {
	po := &ZamowieniePO{NumerPO: "PO-2026-100", Pozycje: []PozycjaDokumentu{{SKU: "SERWER-M4", Ilosc: 2, CenaNettoGrosze: 1200000}}}
	wz := &PrzyjecieWZ{NumerWZ: "WZ-2026-100", NumerPO: "PO-2026-100", Odebrane: map[string]int{"SERWER-M4": 2}}
	fv := &FakturaFV{NumerFV: "FV/2026/100", NumerPO: "PO-2026-100", Pozycje: []PozycjaDokumentu{{SKU: "SERWER-M4", Ilosc: 2, CenaNettoGrosze: 1200000}}, SumaNettoGrosze: 2400000}

	dec := WykonajThreeWayMatch(po, wz, fv, 100)
	fmt.Printf("3-way match dla %s: %s (niezgodnosci=%d)\n", fv.NumerFV, dec.Status, len(dec.Niezgodnosci))
}
```

```go
// plik: 01-three-way-match-erp/main_test.go
package main

import (
	"errors"
	"testing"
)

func TestZestawPrzypadkowThreeWayMatch(t *testing.T) {
	po := &ZamowieniePO{
		NumerPO: "PO-2026-1",
		Pozycje: []PozycjaDokumentu{
			{SKU: "KARTA-GPU", Ilosc: 5, CenaNettoGrosze: 500000},
		},
	}
	wzPelne := &PrzyjecieWZ{NumerWZ: "WZ-1", NumerPO: "PO-2026-1", Odebrane: map[string]int{"KARTA-GPU": 5}}
	wzCzesciowe := &PrzyjecieWZ{NumerWZ: "WZ-2", NumerPO: "PO-2026-1", Odebrane: map[string]int{"KARTA-GPU": 3}}

	przypadki := []struct {
		nazwa      string
		po         *ZamowieniePO
		wz         *PrzyjecieWZ
		fv         *FakturaFV
		oczekiwany string
	}{
		{
			nazwa:      "zgodna_faktura",
			po:         po,
			wz:         wzPelne,
			fv:         &FakturaFV{NumerFV: "FV-1", NumerPO: "PO-2026-1", Pozycje: []PozycjaDokumentu{{SKU: "KARTA-GPU", Ilosc: 5, CenaNettoGrosze: 500000}}, SumaNettoGrosze: 2500000},
			oczekiwany: "ZATWIERDZONA_AUTO",
		},
		{
			nazwa:      "niezgodna_cena_ponad_tolerancje",
			po:         po,
			wz:         wzPelne,
			fv:         &FakturaFV{NumerFV: "FV-2", NumerPO: "PO-2026-1", Pozycje: []PozycjaDokumentu{{SKU: "KARTA-GPU", Ilosc: 5, CenaNettoGrosze: 550000}}, SumaNettoGrosze: 2750000},
			oczekiwany: "ESKALACJA_HITL",
		},
		{
			nazwa:      "zafakturowano_wiecej_niz_odebrano_na_WZ",
			po:         po,
			wz:         wzCzesciowe,
			fv:         &FakturaFV{NumerFV: "FV-3", NumerPO: "PO-2026-1", Pozycje: []PozycjaDokumentu{{SKU: "KARTA-GPU", Ilosc: 5, CenaNettoGrosze: 500000}}, SumaNettoGrosze: 2500000},
			oczekiwany: "ESKALACJA_HITL",
		},
		{
			nazwa:      "brak_dokumentu_WZ",
			po:         po,
			wz:         nil,
			fv:         &FakturaFV{NumerFV: "FV-4", NumerPO: "PO-2026-1", Pozycje: []PozycjaDokumentu{{SKU: "KARTA-GPU", Ilosc: 5, CenaNettoGrosze: 500000}}, SumaNettoGrosze: 2500000},
			oczekiwany: "ESKALACJA_HITL",
		},
		{
			nazwa:      "bledna_suma_arytmetyczna_na_fakturze",
			po:         po,
			wz:         wzPelne,
			fv:         &FakturaFV{NumerFV: "FV-5", NumerPO: "PO-2026-1", Pozycje: []PozycjaDokumentu{{SKU: "KARTA-GPU", Ilosc: 5, CenaNettoGrosze: 500000}}, SumaNettoGrosze: 2999999},
			oczekiwany: "ESKALACJA_HITL",
		},
	}

	trafione := 0
	for _, tc := range przypadki {
		dec := WykonajThreeWayMatch(tc.po, tc.wz, tc.fv, 100)
		if dec.Status != tc.oczekiwany {
			t.Errorf("%s: oczekiwano %s, otrzymano %s (bledy=%v)", tc.nazwa, tc.oczekiwany, dec.Status, dec.Niezgodnosci)
		} else {
			trafione++
		}
	}
	if trafione != len(przypadki) {
		t.Fatalf("trafnosc=%d/%d", trafione, len(przypadki))
	}
}

func TestKolejkaERPIdempotencjaIPonowienia(t *testing.T) {
	k := NowaKolejkaERP()
	proby := 0
	err := k.EksportujIdempotentnie("FV-2026-1", func() error {
		proby++
		if proby == 1 {
			return errors.New("chwilowy timeout ERP")
		}
		return nil
	}, 3)
	if err != nil {
		t.Fatalf("eksport powinien sie powiesc przy 2. probie: %v", err)
	}

	// Ponowne wywolanie z tym samym kluczem nie moze wyslac duplikatu!
	err = k.EksportujIdempotentnie("FV-2026-1", func() error {
		proby++
		return nil
	}, 3)
	if err != nil || k.liczbaWyslan != 1 || proby != 2 {
		t.Fatalf("naruszona idempotencja: err=%v, wyslan=%d, proby=%d", err, k.liczbaWyslan, proby)
	}
}

func TestSynchronizacjaEdgeWykrywaKonflikt(t *testing.T) {
	lokalny := RekordEdge{ID: "ZLEC-1", Wersja: 2, Wartosc: "Wymieniono filtr", CzasUnix: 200}
	serwer := RekordEdge{ID: "ZLEC-1", Wersja: 2, Wartosc: "Wymieniono pompe", CzasUnix: 150}

	wynik, konflikt, err := ScalOfflineLWW(lokalny, serwer)
	if err != nil || !konflikt || wynik.Wartosc != "Wymieniono filtr" {
		t.Fatalf("niepoprawne scalenie konfliktu edge: wynik=%+v konflikt=%v err=%v", wynik, konflikt, err)
	}
}
```

</details>

Uruchomienie (z `17-integracje-i-playbooki-sektorowe/code/01-three-way-match-erp/`): `go vet ./... && go test -v ./... && go run .` — wszystkie 5 przypadków *3-way match* (`trafność 5/5`), idempotencja ERP oraz scalanie *edge* przechodzą, a test mutacyjny (wyłączenie reguły `pozFV.Ilosc > odebrano`) natychmiast wykrywa usterkę (`trafnosc=4/5`).

## Ćwiczenia

1. **Test mutacyjny reguły WZ:** W `code/01-three-way-match-erp/main.go` wyłącz warunek `if pozFV.Ilosc > odebrano` i uruchom `go test -v ./...`. Sprawdź, jaki przypadek przepuściłby niezgodną fakturę do automatycznej zapłaty, i cofnij zmianę.
2. **Rozszerzenie tolerancji:** Zmień `tolerancjaGrosze` na `0` i dodaj przypadek testowy z różnicą 1 grosza na zaokrągleniu VAT. Zastanów się, jak ustawiać tolerancję w porozumieniu z księgowością.

<details>
<summary>Rozwiązania referencyjne</summary>

1. Wyłączenie reguły WZ powoduje porażkę przypadku `zafakturowano_wiecej_niz_odebrano_na_WZ` (`oczekiwano ESKALACJA_HITL, otrzymano ZATWIERDZONA_AUTO`, `trafnosc=4/5`).
2. W praktyce księgowej tolerancja 1–5 PLN (100–500 gr) pozwala uniknąć zalewu kolejki HITL drobnymi różnicami zaokrągleń, podczas gdy każda różnica ilościowa na WZ zawsze wymaga eskalacji.

</details>

## Ściągawka

| Warstwa | Narzędzie | Zakres odpowiedzialności |
|---|---|---|
| Ekstrakcja dokumentu | Lokalny VLM/OCR + JSON Schema | Odczyt tabeli do `FakturaFV` |
| Reguły i arytmetyka | Deterministyczny kod aplikacji (np. `int64` w groszach) | *3-way match*, sumy, tolerancje |
| Eksport do ERP | `KolejkaERP` | Ponowienia (*retry*) + `idempotency_key` + HITL |
| Praca *edge* | `ScalOfflineLWW` | Praca offline + wykrywanie konfliktów po powrocie sieci |

## Podsumowanie

1. SLM służy do ekstrakcji i wyjaśnień; arytmetyka księgowa i reguły *3-way match* należą wyłącznie do deterministycznego kodu aplikacji operującego na jednostkach całkowitych (groszach, np. `int64`).
2. Kolejka z `idempotency_key` chroni ERP przed podwójnym księgowaniem przy ponowieniach sieciowych, a kolejka HITL przechwytuje każdą anomalię.
3. W pracy *edge* konflikty edycji offline muszą być jawnie wykrywane przy synchronizacji.

---

**Poprzednia lekcja:** [Moduł 16, Lekcja 2: Taktyczny Edge — SWaP-C, DIL i routing 100% lokalny](../16-infrastruktura-linux-gpu-k3s-edge/02-taktyczny-edge-swap-c-dil-i-routing-lokalny.md) · **Następna lekcja:** [2. Voice B2B (contact center) i playbooki sektorowe](02-voice-b2b-i-playbooki-sektorowe.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
