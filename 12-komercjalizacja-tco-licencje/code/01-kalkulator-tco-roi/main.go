// plik: 01-kalkulator-tco-roi/main.go
package main

import (
	"fmt"
	"math"
)

// ParametryScenariusza opisują miesięczne obciążenie tokenami oraz koszty API i sprzętu lokalnego.
type ParametryScenariusza struct {
	Nazwa                  string
	ZapytaniaMiesiecznie   int64
	SrTokWejscia           int64
	SrTokWyjscia           int64
	CenaApiWejPLNZa1M      float64 // PLN za 1 mln tokenów wejściowych (chmura)
	CenaApiWyjPLNZa1M      float64 // PLN za 1 mln tokenów wyjściowych (chmura)
	KosztSprzetuPLN        float64 // jednorazowy zakup (np. Mac Studio / serwer GPU)
	AmortyzacjaMiesiecy    int
	PoborMocyWat           float64 // średni pobór podczas pracy
	GodzinyPracyMiesieczne float64
	CenaPraduPLNZakWh      float64
	UtrzymanieMiesPLN      float64 // opieka admina / backup / aktualizacje
}

// WynikTCO podsumowuje miesięczne koszty, próg zwrotu (break-even) i 3-letni ROI.
type WynikTCO struct {
	KosztChmuraMiesPLN  float64
	KosztLokalnyMiesPLN float64 // z amortyzacją + prąd + utrzymanie
	KosztPraduMiesPLN   float64
	MiesiaceZwrotu      float64 // kiedy zakup sprzętu spłaca się względem API (CAPEX / oszczędność OPEX)
	Oszczednosc3LataPLN float64
}

// PoliczTCO oblicza pełne porównanie ekonomiczne API chmurowego kontra lokalnego serwera SLM.
func PoliczTCO(p ParametryScenariusza) WynikTCO {
	mlnWej := float64(p.ZapytaniaMiesiecznie*p.SrTokWejscia) / 1_000_000.0
	mlnWyj := float64(p.ZapytaniaMiesiecznie*p.SrTokWyjscia) / 1_000_000.0
	chmuraMies := mlnWej*p.CenaApiWejPLNZa1M + mlnWyj*p.CenaApiWyjPLNZa1M

	kwhMies := (p.PoborMocyWat / 1000.0) * p.GodzinyPracyMiesieczne
	pradMies := kwhMies * p.CenaPraduPLNZakWh

	amortMies := 0.0
	if p.AmortyzacjaMiesiecy > 0 {
		amortMies = p.KosztSprzetuPLN / float64(p.AmortyzacjaMiesiecy)
	}
	lokalnyMies := amortMies + pradMies + p.UtrzymanieMiesPLN

	oszczednoscOpex := chmuraMies - (pradMies + p.UtrzymanieMiesPLN)
	zwrot := math.Inf(1)
	if oszczednoscOpex > 0 {
		zwrot = p.KosztSprzetuPLN / oszczednoscOpex
	}

	oszcz3Lata := (chmuraMies - lokalnyMies) * 36.0
	return WynikTCO{
		KosztChmuraMiesPLN:  chmuraMies,
		KosztLokalnyMiesPLN: lokalnyMies,
		KosztPraduMiesPLN:   pradMies,
		MiesiaceZwrotu:      zwrot,
		Oszczednosc3LataPLN: oszcz3Lata,
	}
}

func main() {
	// Ceny orientacyjne na podstawie publicznych cenników API (1 USD ≈ 4,00 PLN; model średniej klasy:
	// ok. 12 PLN / 1M tok wej., 40 PLN / 1M tok wyj.) oraz prądu firmowego 1,10 PLN/kWh.
	scenariusze := []ParametryScenariusza{
		{
			Nazwa:                  "1. Małe biuro (50 tys. zapytań/mies. — lekkie wsparcie)",
			ZapytaniaMiesiecznie:   50_000,
			SrTokWejscia:           1_200,
			SrTokWyjscia:           250,
			CenaApiWejPLNZa1M:      12.0,
			CenaApiWyjPLNZa1M:      40.0,
			KosztSprzetuPLN:        16_000, // np. Mac Studio / MacBook Pro 48-64 GB
			AmortyzacjaMiesiecy:    36,
			PoborMocyWat:           65,
			GodzinyPracyMiesieczne: 200,
			CenaPraduPLNZakWh:      1.10,
			UtrzymanieMiesPLN:      300,
		},
		{
			Nazwa:                  "2. Biuro 30-os. RAG + OCR (300 tys. zapytań/mies.)",
			ZapytaniaMiesiecznie:   300_000,
			SrTokWejscia:           2_000,
			SrTokWyjscia:           300,
			CenaApiWejPLNZa1M:      12.0,
			CenaApiWyjPLNZa1M:      40.0,
			KosztSprzetuPLN:        24_000, // mocny Mac Studio 64-128 GB
			AmortyzacjaMiesiecy:    36,
			PoborMocyWat:           110,
			GodzinyPracyMiesieczne: 240,
			CenaPraduPLNZakWh:      1.10,
			UtrzymanieMiesPLN:      500,
		},
		{
			Nazwa:                  "3. Masowy pipeline faktur/logów (1,5 mln zapytań/mies.)",
			ZapytaniaMiesiecznie:   1_500_000,
			SrTokWejscia:           1_500,
			SrTokWyjscia:           200,
			CenaApiWejPLNZa1M:      12.0,
			CenaApiWyjPLNZa1M:      40.0,
			KosztSprzetuPLN:        48_000, // serwer Linux + GPU 48 GB (vLLM)
			AmortyzacjaMiesiecy:    36,
			PoborMocyWat:           420,
			GodzinyPracyMiesieczne: 720, // praca 24/7
			CenaPraduPLNZakWh:      1.10,
			UtrzymanieMiesPLN:      1_200,
		},
	}

	fmt.Printf("%-56s | %10s | %10s | %8s | %12s\n",
		"Scenariusz", "Chmura/m", "Lokal/m", "Zwrot", "Zysk 3 lata")
	fmt.Println("----------------------------------------------------------------------------------------------------------------")
	for _, s := range scenariusze {
		w := PoliczTCO(s)
		zwrotStr := "nigdy"
		if !math.IsInf(w.MiesiaceZwrotu, 1) {
			zwrotStr = fmt.Sprintf("%.1f mies", w.MiesiaceZwrotu)
		}
		fmt.Printf("%-56s | %8.0f zł | %8.0f zł | %8s | %+10.0f zł\n",
			s.Nazwa, w.KosztChmuraMiesPLN, w.KosztLokalnyMiesPLN, zwrotStr, w.Oszczednosc3LataPLN)
	}
}
