// plik: 02-test-kwantyzacji/main_test.go
package main

import (
	"testing"
)

func TestKwantyzujBlok(t *testing.T) {
	wagi := []float64{0.12, -0.45, 0.31, -0.08, 0.22, -0.19, 0.05, 0.38}

	w8, err := KwantyzujBlok(wagi, 8)
	if err != nil {
		t.Fatalf("błąd dla 8 bitów: %v", err)
	}
	w4, err := KwantyzujBlok(wagi, 4)
	if err != nil {
		t.Fatalf("błąd dla 4 bitów: %v", err)
	}
	w2, err := KwantyzujBlok(wagi, 2)
	if err != nil {
		t.Fatalf("błąd dla 2 bitów: %v", err)
	}

	if !(w8.RMSE < w4.RMSE && w4.RMSE < w2.RMSE) {
		t.Errorf("błąd RMSE powinien rosnąć przy mniejszej liczbie bitów: 8b=%.5f, 4b=%.5f, 2b=%.5f",
			w8.RMSE, w4.RMSE, w2.RMSE)
	}

	// Outlier 2.40 musi zwiększyć błąd kwantyzacji 4-bitowej wobec bloku jednorodnego.
	zOutlierem := []float64{0.12, -0.45, 0.31, -0.08, 0.22, -0.19, 0.05, 2.40}
	w4Out, err := KwantyzujBlok(zOutlierem, 4)
	if err != nil {
		t.Fatalf("błąd dla outliera: %v", err)
	}
	if w4Out.MAE <= w4.MAE*3 {
		t.Errorf("outlier powinien wielokrotnie podnieść MAE (zwykły=%.5f, outlier=%.5f)", w4.MAE, w4Out.MAE)
	}

	if _, err := KwantyzujBlok(wagi, 1); err == nil {
		t.Errorf("oczekiwano błędu dla 1 bitu")
	}
}

func TestWalidatoryZadan(t *testing.T) {
	zadania := zbudujZestawZadan()
	if len(zadania) != 12 {
		t.Fatalf("oczekiwano 12 zadań, jest %d", len(zadania))
	}

	// K1: poprawny i błędny JSON
	ok, bJSON := zadania[4].Sprawdz(`{"numer":"FV/9/2026","pozycje":[{"nazwa":"hosting","kwota":120},{"nazwa":"domena","kwota":80}],"suma":200}`)
	if !ok || bJSON {
		t.Errorf("K1 powinno przejść dla poprawnego JSON (ok=%v, bJSON=%v)", ok, bJSON)
	}
	ok, bJSON = zadania[4].Sprawdz(`to nie jest json`)
	if ok || !bJSON {
		t.Errorf("K1 powinno zgłosić błąd JSON (ok=%v, bJSON=%v)", ok, bJSON)
	}

	// L1: kwota z przecinkiem i kropką
	if ok, _ := zadania[0].Sprawdz("1476,00"); !ok {
		t.Errorf("L1 powinno zaakceptować 1476,00")
	}
	if ok, _ := zadania[0].Sprawdz("1400"); ok {
		t.Errorf("L1 powinno odrzucić błędną kwotę")
	}
}
