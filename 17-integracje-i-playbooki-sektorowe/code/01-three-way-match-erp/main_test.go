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
