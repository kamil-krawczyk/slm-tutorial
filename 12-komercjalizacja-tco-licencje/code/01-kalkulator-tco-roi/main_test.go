// plik: 01-kalkulator-tco-roi/main_test.go
package main

import (
	"math"
	"testing"
)

func TestPoliczTCO(t *testing.T) {
	p := ParametryScenariusza{
		ZapytaniaMiesiecznie:   100_000,
		SrTokWejscia:           1_000, // 100M tok wej. -> 1200 PLN
		SrTokWyjscia:           500,   // 50M tok wyj.  -> 2000 PLN (razem 3200 PLN/mies)
		CenaApiWejPLNZa1M:      12.0,
		CenaApiWyjPLNZa1M:      40.0,
		KosztSprzetuPLN:        18_000,
		AmortyzacjaMiesiecy:    36, // 500 PLN/mies
		PoborMocyWat:           100,
		GodzinyPracyMiesieczne: 200, // 20 kWh -> 20 PLN/mies
		CenaPraduPLNZakWh:      1.0,
		UtrzymanieMiesPLN:      180, // OPEX = 200 PLN/mies, oszczędność OPEX = 3000 PLN/mies -> zwrot = 6.0 mies
	}
	w := PoliczTCO(p)
	if math.Abs(w.KosztChmuraMiesPLN-3200.0) > 1e-6 {
		t.Errorf("oczekiwano kosztu chmury 3200 PLN, otrzymano %.2f", w.KosztChmuraMiesPLN)
	}
	if math.Abs(w.KosztLokalnyMiesPLN-700.0) > 1e-6 {
		t.Errorf("oczekiwano kosztu lokalnego 700 PLN, otrzymano %.2f", w.KosztLokalnyMiesPLN)
	}
	if math.Abs(w.MiesiaceZwrotu-6.0) > 1e-6 {
		t.Errorf("oczekiwano zwrotu w 6.0 mies, otrzymano %.2f", w.MiesiaceZwrotu)
	}
}
