// plik: 01-vlm-ocr-faktura/main_test.go
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestZakodujObrazDataURL(t *testing.T) {
	sciezka := filepath.Join(t.TempDir(), "test.png")
	if err := os.WriteFile(sciezka, []byte{0x89, 'P', 'N', 'G'}, 0o644); err != nil {
		t.Fatal(err)
	}
	url, err := ZakodujObrazDataURL(sciezka)
	if err != nil {
		t.Fatalf("nieoczekiwany błąd: %v", err)
	}
	if !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Errorf("nieoczekiwany prefiks data URL: %s", url)
	}
}

func TestWalidujFaktureOCR(t *testing.T) {
	okF := FakturaOCR{
		Numer:     "FV/2026/07/01",
		NettoPLN:  1000.00,
		VatPLN:    230.00,
		BruttoPLN: 1230.00,
		Pozycje: []PozycjaFaktury{
			{Nazwa: "Klawiatura", Ilosc: 1, BruttoPL: 492.00},
			{Nazwa: "Monitor", Ilosc: 1, BruttoPL: 738.00},
		},
	}
	if b := WalidujFaktureOCR(okF); len(b) != 0 {
		t.Errorf("poprawna faktura zwróciła błędy: %v", b)
	}

	zlaSumaPoz := okF
	zlaSumaPoz.Pozycje = []PozycjaFaktury{{Nazwa: "Klawiatura", Ilosc: 1, BruttoPL: 100.00}}
	if b := WalidujFaktureOCR(zlaSumaPoz); len(b) == 0 || !strings.Contains(b[0], "suma pozycji") {
		t.Errorf("oczekiwano błędu sumy pozycji, otrzymano: %v", b)
	}
}
