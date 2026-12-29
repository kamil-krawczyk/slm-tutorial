// plik: 02-porownanie-silnikow/main_test.go
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParsujLinieSSE(t *testing.T) {
	txt, koniec, err := ParsujLinieSSE(`data: {"choices":[{"delta":{"content":"Cześć"}}]}`)
	if err != nil || koniec || txt != "Cześć" {
		t.Errorf("oczekiwano (\"Cześć\", false, nil), otrzymano (%q, %v, %v)", txt, koniec, err)
	}

	_, koniec, err = ParsujLinieSSE("data: [DONE]")
	if err != nil || !koniec {
		t.Errorf("oczekiwano końca strumienia dla [DONE], otrzymano (koniec=%v, err=%v)", koniec, err)
	}

	if _, _, err := ParsujLinieSSE("data: {uszkodzony"); err == nil {
		t.Errorf("oczekiwano błędu parsowania dla uszkodzonego JSON")
	}
}

func TestZmierzStrumien(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		linie := []string{
			`data: {"choices":[{"delta":{"content":"Lokalne "}}]}`,
			`data: {"choices":[{"delta":{"content":"AI"}}]}`,
			`data: [DONE]`,
		}
		for _, l := range linie {
			if _, err := fmt.Fprintln(w, l); err != nil {
				t.Errorf("błąd zapisu SSE: %v", err)
			}
		}
	}))
	defer serwer.Close()

	p, err := ZmierzStrumien(context.Background(), serwer.Client(), serwer.URL, "test", "hej", 16)
	if err != nil {
		t.Fatalf("ZmierzStrumien zwróciło błąd: %v", err)
	}
	if p.Fragmenty != 2 || p.Poczatek != "Lokalne AI" {
		t.Errorf("nieoczekiwany pomiar: %+v", p)
	}
}
