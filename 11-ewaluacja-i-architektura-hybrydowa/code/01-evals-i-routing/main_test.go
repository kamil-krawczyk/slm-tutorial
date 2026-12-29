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
