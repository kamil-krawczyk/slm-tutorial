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
