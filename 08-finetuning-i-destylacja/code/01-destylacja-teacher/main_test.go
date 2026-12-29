// plik: 01-destylacja-teacher/main_test.go
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWalidujPrzyklad(t *testing.T) {
	ok := KlasyfikacjaKlauzuli{
		Ryzyko:     "WYSOKIE",
		Kategoria:  "ODPOWIEDZIALNOSC",
		Uzasadnien: "Nieograniczona odpowiedzialność naraża wykonawcę na nadmierne straty.",
	}
	if err := WalidujPrzyklad(ok); err != nil {
		t.Errorf("poprawny przykład zwrócił błąd: %v", err)
	}

	zleRyzyko := ok
	zleRyzyko.Ryzyko = "KRYTYCZNE"
	if err := WalidujPrzyklad(zleRyzyko); err == nil {
		t.Errorf("niedozwolone ryzyko KRYTYCZNE powinno zostać odrzucone")
	}

	zaKrotkie := ok
	zaKrotkie.Uzasadnien = "Złe."
	if err := WalidujPrzyklad(zaKrotkie); err == nil {
		t.Errorf("zbyt krótkie uzasadnienie powinno zostać odrzucone")
	}
}

func TestZapiszJSONL(t *testing.T) {
	sciezka := filepath.Join(t.TempDir(), "train.jsonl")
	dane := []PrzykladChatML{
		{Messages: []Wiadomosc{{Role: "user", Content: "A"}, {Role: "assistant", Content: "B"}}},
		{Messages: []Wiadomosc{{Role: "user", Content: "C"}, {Role: "assistant", Content: "D"}}},
	}
	if err := ZapiszJSONL(sciezka, dane); err != nil {
		t.Fatalf("ZapiszJSONL zwróciło błąd: %v", err)
	}
	b, err := os.ReadFile(sciezka)
	if err != nil {
		t.Fatal(err)
	}
	linie := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(linie) != 2 {
		t.Errorf("oczekiwano 2 linii JSONL, otrzymano %d", len(linie))
	}
}
