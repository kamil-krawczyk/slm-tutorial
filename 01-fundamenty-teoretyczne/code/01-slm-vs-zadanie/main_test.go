// plik: 01-slm-vs-zadanie/main_test.go
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWczytajKonfiguracje(t *testing.T) {
	konf, err := WczytajKonfiguracje(func(string) string { return "" })
	if err != nil {
		t.Fatalf("domyślna konfiguracja zwróciła błąd: %v", err)
	}
	if konf.Profil != "neo" || konf.URL != "http://127.0.0.1:8080" {
		t.Errorf("otrzymano %+v, oczekiwano profilu neo i domyślnego URL", konf)
	}

	if _, err := WczytajKonfiguracje(func(k string) string {
		if k == "SLM_PROFILE" {
			return "nieznany"
		}
		return ""
	}); err == nil {
		t.Fatalf("oczekiwano błędu dla nieznanego profilu")
	}
}

func TestParsujEkstrakcje(t *testing.T) {
	poprawny := `<think>analiza</think>
` + "```json\n" + `{"kategoria":"Faktura","kwota_pln":1450,"pilne":false}` + "\n```"
	w, err := ParsujEkstrakcje(poprawny)
	if err != nil {
		t.Fatalf("nieoczekiwany błąd: %v", err)
	}
	oczekiwany := WynikEkstrakcji{Kategoria: "faktura", KwotaPLN: 1450, Pilne: false}
	if w != oczekiwany {
		t.Errorf("otrzymano %+v, oczekiwano %+v", w, oczekiwany)
	}

	if _, err := ParsujEkstrakcje(`{"kategoria":"reklamacja","kwota_pln":10,"pilne":false}`); err == nil {
		t.Errorf("oczekiwano błędu dla nieznanej kategorii")
	}
	if _, err := ParsujEkstrakcje("to nie jest json"); err == nil {
		t.Errorf("oczekiwano błędu dla braku JSON")
	}
}

func TestSprawdzFakt(t *testing.T) {
	nr, ok := SprawdzFakt("RFC 8446.", []string{"8446"})
	if !ok || nr != "8446" {
		t.Errorf("oczekiwano dopasowania 8446, otrzymano (%q, %v)", nr, ok)
	}
	if _, ok := SprawdzFakt("8445", []string{"8446"}); ok {
		t.Errorf("błędny numer nie powinien przejść")
	}
}

func TestUruchomProbeZSerweremTestowym(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req zadanieChat
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var odpowiedz string
		userMsg := req.Messages[len(req.Messages)-1].Content
		if strings.Contains(userMsg, "RFC") {
			odpowiedz = "8446" // poprawna tylko dla F1
		} else {
			odpowiedz = `{"kategoria":"faktura","kwota_pln":1450,"pilne":false}` // poprawna tylko dla E1
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": odpowiedz}},
			},
			"timings": map[string]any{"predicted_per_second": 50.0},
		}); err != nil {
			t.Errorf("błąd zapisu odpowiedzi testowej: %v", err)
		}
	}))
	defer serwer.Close()

	klient := &klientSLM{http: serwer.Client(), url: serwer.URL, model: "test"}
	wynik, err := uruchomProbe(context.Background(), klient, false)
	if err != nil {
		t.Fatalf("uruchomProbe zwróciło błąd: %v", err)
	}
	if wynik.TrafioneA != 1 || wynik.TrafioneB != 1 || wynik.BledyJSON != 0 {
		t.Errorf("nieoczekiwany wynik: %+v", wynik)
	}
	if len(wynik.BledyA) != len(zestawEkstrakcji)-1 {
		t.Errorf("oczekiwano %d wpisów w BledyA, otrzymano %d", len(zestawEkstrakcji)-1, len(wynik.BledyA))
	}
}
