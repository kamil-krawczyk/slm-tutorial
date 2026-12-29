// plik: 03-optymalizacja-latencji/main_test.go
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestZbudujDokument(t *testing.T) {
	d := ZbudujDokument(5)
	if !strings.Contains(d, "Paragraf 5:") || !strings.Contains(d, "§99") {
		t.Errorf("brak oczekiwanych paragrafów w dokumencie")
	}
	if len(ZbudujDokument(20)) <= len(d) {
		t.Errorf("większa liczba powtórzeń powinna wydłużyć dokument")
	}
}

func TestWyslijStream(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		linie := []string{
			`data: {"choices":[{"delta":{"content":"Pięć "}}]}`,
			`data: {"choices":[{"delta":{"content":"lat."}}],"timings":{"predicted_per_second":84.5}}`,
			`data: [DONE]`,
		}
		for _, l := range linie {
			if _, err := fmt.Fprintln(w, l); err != nil {
				t.Errorf("błąd zapisu: %v", err)
			}
		}
	}))
	defer serwer.Close()

	w, err := wyslijStream(context.Background(), serwer.Client(), serwer.URL, zadanieStream{
		Model:  "test",
		Stream: true,
	})
	if err != nil {
		t.Fatalf("wyslijStream zwróciło błąd: %v", err)
	}
	if w.Tekst != "Pięć lat." || w.Fragmenty != 2 || w.TokNaS != 84.5 {
		t.Errorf("nieoczekiwany wynik: %+v", w)
	}
}
