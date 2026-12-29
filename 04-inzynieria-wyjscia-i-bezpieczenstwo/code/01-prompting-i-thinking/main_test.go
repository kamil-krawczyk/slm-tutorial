// plik: 01-prompting-i-thinking/main_test.go
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWyciagnijEtykiete(t *testing.T) {
	przypadki := []struct {
		wejscie string
		wynik   string
	}{
		{"FAKTURA", "FAKTURA"},
		{"  awaria  ", "AWARIA"},
		{"Kategoria tego zgłoszenia to REKLAMACJA.", "REKLAMACJA"},
		{"Brak dopasowania", "NIEPOPRAWNY_FORMAT"},
	}
	for _, p := range przypadki {
		if got := WyciagnijEtykiete(p.wejscie); got != p.wynik {
			t.Errorf("WyciagnijEtykiete(%q) = %q, oczekiwano %q", p.wejscie, got, p.wynik)
		}
	}
}

func TestWyslijChat(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"1800","reasoning_content":"2 * 120 * 0.75 * 10 = 1800"}}],"usage":{"prompt_tokens":40,"completion_tokens":25}}`))
		if err != nil {
			t.Errorf("błąd zapisu: %v", err)
		}
	}))
	defer serwer.Close()

	w, err := WyslijChat(context.Background(), serwer.Client(), serwer.URL, "test", []wiadomosc{{Role: "user", Content: "test"}}, 64, true)
	if err != nil {
		t.Fatalf("WyslijChat zwróciło błąd: %v", err)
	}
	if w.Tresc != "1800" || w.FinishReason != "stop" || w.TokWyjscia != 25 || w.Reasoning == "" {
		t.Errorf("nieoczekiwany wynik: %+v", w)
	}
}
