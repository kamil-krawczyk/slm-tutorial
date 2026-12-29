// plik: 02-cytowania-sedzia-wersje/main_test.go
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWeryfikacjaCytowanPusteZrodlaWymuszaOdmowe(t *testing.T) {
	if w := ZweryfikujCytowaniaPoziom1(FrazaBrakuInformacji, nil); !w.Poprawna {
		t.Fatalf("jawna odmowa przy pustych zrodlach powinna byc poprawna: %+v", w)
	}
	if w := ZweryfikujCytowaniaPoziom1("Pracownik ma 26 dni urlopu [1].", nil); w.Poprawna {
		t.Fatal("odpowiedz merytoryczna przy pustych zrodlach musi zostac odrzucona")
	}
}

func TestWeryfikacjaCytowanWykrywaZmysloneIndeksyIBrakPrzypisu(t *testing.T) {
	zrodla := []ZrodloWersjonowane{
		{Indeks: 1, DocID: "REG-1", Status: "obowiazuje"},
	}

	if w := ZweryfikujCytowaniaPoziom1("Urlop wynosi 26 dni [1].", zrodla); !w.Poprawna {
		t.Fatalf("poprawne cytowanie [1] powinno przejsc: %+v", w)
	}
	if w := ZweryfikujCytowaniaPoziom1("Urlop wynosi 26 dni.", zrodla); w.Poprawna {
		t.Fatal("brak jakiegokolwiek cytowania powinien zostac odrzucony")
	}
	w := ZweryfikujCytowaniaPoziom1("Urlop wynosi 26 dni [1], a premia 10% [2].", zrodla)
	if w.Poprawna || len(w.NieprawidloweIDs) != 1 || w.NieprawidloweIDs[0] != 2 {
		t.Fatalf("zmyslone cytowanie [2] musi zostac wykryte, otrzymano: %+v", w)
	}
}

func TestWersjonowanieOdrzucaZastapioneIWykrywaKonflikt(t *testing.T) {
	wejscie := []ZrodloWersjonowane{
		{DocID: "DEL-2023", GrupaTematyczna: "delegacje", Wersja: "1.0", Status: "zastapiony", DataObowiazywania: "2023-01-01"},
		{DocID: "DEL-2025", GrupaTematyczna: "delegacje", Wersja: "2.0", Status: "obowiazuje", DataObowiazywania: "2025-01-01"},
		{DocID: "DEL-2026", GrupaTematyczna: "delegacje", Wersja: "2.1", Status: "obowiazuje", DataObowiazywania: "2026-03-01"},
		{DocID: "VPN-2026", GrupaTematyczna: "vpn", Wersja: "1.0", Status: "obowiazuje", DataObowiazywania: "2026-01-01"},
	}

	aktualne, konflikty := FiltrujAktualneIWykryjKonflikty(wejscie)
	if len(aktualne) != 3 {
		t.Fatalf("oczekiwano 3 aktywnych dokumentow (bez zastapionego), otrzymano %d", len(aktualne))
	}
	for _, d := range aktualne {
		if d.DocID == "DEL-2023" {
			t.Fatal("dokument zastapiony nie powinien trafic do kontekstu")
		}
	}
	if len(konflikty) != 1 || konflikty[0].GrupaTematyczna != "delegacje" {
		t.Fatalf("oczekiwano dokladnie 1 konfliktu w grupie delegacje, otrzymano: %+v", konflikty)
	}
}

func TestPoliczRaportSedziego(t *testing.T) {
	oczekiwane := []bool{true, true, false, false}
	przewidziane := []bool{true, false, false, true}
	r, err := PoliczRaportSedziego(oczekiwane, przewidziane)
	if err != nil {
		t.Fatalf("PoliczRaportSedziego: %v", err)
	}
	if r.TP != 1 || r.TN != 1 || r.FP != 1 || r.FN != 1 || r.Accuracy != 0.5 {
		t.Fatalf("bledne metryki raportu: %+v", r)
	}
}

func TestOcenSemantyczniePrzezSerwerHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{
					"content": `<think>sprawdzam liczby</think>{"uziemione":false,"powod":"Zrodlo podaje 26 dni, nie 36."}`,
				}},
			},
		})
	}))
	defer srv.Close()

	ocena, err := OcenSemantycznie(context.Background(), srv.URL, "test-model", "26 dni urlopu", "36 dni urlopu")
	if err != nil {
		t.Fatalf("OcenSemantycznie: %v", err)
	}
	if ocena.Uziemione || !strings.Contains(ocena.Powod, "26") {
		t.Fatalf("nieoczekiwana ocena sedziego: %+v", ocena)
	}
}
