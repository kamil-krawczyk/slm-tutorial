// plik: 01-workflow-maszyna-stanow/main_test.go
package main

import (
	"context"
	"strings"
	"testing"
)

type atrapaLLM struct {
	odpowiedzi []string
	krok       int
	ostatniUsr string
}

func (a *atrapaLLM) Wykonaj(ctx context.Context, system, user string, responseFormat map[string]any, maxTok int) (string, error) {
	a.ostatniUsr = user
	odp := a.odpowiedzi[a.krok]
	a.krok++
	return odp, nil
}

func TestWorkflowSamonaprawa(t *testing.T) {
	// Krok 1 (router): REKLAMACJA
	// Krok 2 (ekstrakcja 1): błędny priorytet NISKI przy kwocie 7800 PLN (> 5000)
	// Krok 3 (ekstrakcja 2 — po error feedback): poprawiony priorytet WYSOKI
	// Krok 4 (generator): szkic odpowiedzi
	mock := &atrapaLLM{
		odpowiedzi: []string{
			`{"kategoria":"REKLAMACJA"}`,
			`{"kategoria":"REKLAMACJA","nr_zamowienia":"ZAM-2026-412","kwota_pln":7800,"priorytet":"NISKI","streszczenie":"Uszkodzony zasilacz serwera."}`,
			`{"kategoria":"REKLAMACJA","nr_zamowienia":"ZAM-2026-412","kwota_pln":7800,"priorytet":"WYSOKI","streszczenie":"Uszkodzony zasilacz serwera."}`,
			`Potwierdzamy przyjęcie reklamacji dla ZAM-2026-412 z priorytetem WYSOKI.`,
		},
	}

	w, err := PrzetworzZgloszenie(context.Background(), mock, "zgłoszenie testowe", 3)
	if err != nil {
		t.Fatalf("nieoczekiwany błąd: %v", err)
	}
	if w.StanKoncowy != StanGotowe {
		t.Errorf("oczekiwano stanu %s, otrzymano %s", StanGotowe, w.StanKoncowy)
	}
	if w.ProbyNaprawy != 1 {
		t.Errorf("oczekiwano dokładnie 1 próby naprawy, otrzymano %d", w.ProbyNaprawy)
	}
	if w.Dane.Priorytet != "WYSOKI" {
		t.Errorf("oczekiwano poprawionego priorytetu WYSOKI, otrzymano %q", w.Dane.Priorytet)
	}
}

func TestWorkflowEskalacjaPoLimicie(t *testing.T) {
	mock := &atrapaLLM{
		odpowiedzi: []string{
			`{"kategoria":"FAKTURA"}`,
			`{"kategoria":"FAKTURA","nr_zamowienia":"BRAK","kwota_pln":100,"priorytet":"NISKI","streszczenie":"Prośba o fakturę."}`,
			`{"kategoria":"FAKTURA","nr_zamowienia":"BRAK","kwota_pln":100,"priorytet":"NISKI","streszczenie":"Prośba o fakturę."}`,
		},
	}
	w, err := PrzetworzZgloszenie(context.Background(), mock, "zgłoszenie bez numeru", 2)
	if err != nil {
		t.Fatalf("nieoczekiwany błąd: %v", err)
	}
	if w.StanKoncowy != StanEskalacja {
		t.Errorf("po wyczerpaniu prób oczekiwano %s, otrzymano %s", StanEskalacja, w.StanKoncowy)
	}
	if len(w.PowodBledow) == 0 || !strings.Contains(w.PowodBledow[0], "ZAM-RRRR-NNN") {
		t.Errorf("oczekiwano powodu błędu wzorca numeru zamówienia, otrzymano: %v", w.PowodBledow)
	}
}
