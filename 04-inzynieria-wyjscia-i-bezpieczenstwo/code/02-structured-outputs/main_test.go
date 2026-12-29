// plik: 02-structured-outputs/main_test.go
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWalidujFakture(t *testing.T) {
	poprawna := Faktura{
		Numer:      "FV/2026/01",
		Data:       "2026-04-14",
		Sprzedawca: "Test Sp. z o.o.",
		NIP:        "5213049812",
		NettoPLN:   1000.00,
		VatPLN:     230.00,
		BruttoPLN:  1230.00,
		Kategoria:  "IT",
	}
	if bledy := WalidujFakture(poprawna); len(bledy) != 0 {
		t.Errorf("poprawna faktura zwróciła błędy: %v", bledy)
	}

	zlaSuma := poprawna
	zlaSuma.BruttoPLN = 1300.00
	if bledy := WalidujFakture(zlaSuma); len(bledy) == 0 || !strings.Contains(bledy[0], "niespójna suma") {
		t.Errorf("oczekiwano błędu niespójnej sumy, otrzymano: %v", bledy)
	}

	zlyNIP := poprawna
	zlyNIP.NIP = "123"
	if bledy := WalidujFakture(zlyNIP); len(bledy) == 0 {
		t.Errorf("oczekiwano błędu krótkiego NIP")
	}
}

func TestWyodrebnijFaktureUciecie(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"choices":[{"finish_reason":"length","message":{"content":"{\"numer\":\"FV/1\",\"data\":\"2026-"}}]}`))
		if err != nil {
			t.Errorf("błąd zapisu: %v", err)
		}
	}))
	defer serwer.Close()

	_, _, finish, err := WyodrebnijFakture(context.Background(), serwer.Client(), serwer.URL, "test", "tekst", 24)
	if err == nil || finish != "length" || !strings.Contains(err.Error(), "finish_reason=length") {
		t.Errorf("oczekiwano błędu ucięcia przy finish_reason=length, otrzymano finish=%q err=%v", finish, err)
	}
}
