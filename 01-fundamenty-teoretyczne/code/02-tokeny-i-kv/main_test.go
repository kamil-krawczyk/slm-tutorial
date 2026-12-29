// plik: 02-tokeny-i-kv/main_test.go
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestObliczKVCacheBajty(t *testing.T) {
	const MiB = 1024 * 1024
	testy := []struct {
		indeks     int
		kontekst   int
		bajtyElem  int
		oczekMiB   int64
		oczekGQA   float64
	}{
		// Liczby zweryfikowane z logami llama-server (MTL0 KV buffer size) dla ctx=2048, FP16:
		{indeks: 0, kontekst: 2048, bajtyElem: 2, oczekMiB: 64, oczekGQA: 6},  // Bielik-1.5B-v3.0
		{indeks: 1, kontekst: 2048, bajtyElem: 2, oczekMiB: 288, oczekGQA: 4}, // Qwen3-4B
		{indeks: 2, kontekst: 2048, bajtyElem: 2, oczekMiB: 320, oczekGQA: 5}, // Qwen3-14B
		// Kwantyzacja KV Cache do 1 bajta (Q8_0) zmniejsza bufor dwukrotnie:
		{indeks: 1, kontekst: 8192, bajtyElem: 1, oczekMiB: 576, oczekGQA: 4},
	}

	for _, tc := range testy {
		a := znaneArchitektury[tc.indeks]
		bajty, err := ObliczKVCacheBajty(a, tc.kontekst, tc.bajtyElem)
		if err != nil {
			t.Fatalf("%s: nieoczekiwany błąd: %v", a.Nazwa, err)
		}
		if bajty != tc.oczekMiB*MiB {
			t.Errorf("%s (ctx=%d, B=%d): otrzymano %d B (%.2f MiB), oczekiwano %d MiB",
				a.Nazwa, tc.kontekst, tc.bajtyElem, bajty, float64(bajty)/MiB, tc.oczekMiB)
		}
		if gqa := WspolczynnikGQA(a); gqa != tc.oczekGQA {
			t.Errorf("%s: GQA = %.1f, oczekiwano %.1f", a.Nazwa, gqa, tc.oczekGQA)
		}
	}

	if _, err := ObliczKVCacheBajty(znaneArchitektury[0], 0, 2); err == nil {
		t.Errorf("oczekiwano błędu dla kontekstu 0")
	}
}

func TestTokenizuj(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tokenize" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"tokens":[{"id":607,"piece":" Za"},{"id":27792,"piece":"żół"},{"id":229,"piece":[226,128]}]}`))
		if err != nil {
			t.Errorf("błąd zapisu odpowiedzi testowej: %v", err)
		}
	}))
	defer serwer.Close()

	toks, err := Tokenizuj(context.Background(), serwer.Client(), serwer.URL, "Zażół—")
	if err != nil {
		t.Fatalf("Tokenizuj zwróciło błąd: %v", err)
	}
	if len(toks) != 3 || toks[1].Piece != "żół" || toks[2].Piece != "<bajty:E2 80>" {
		t.Errorf("nieoczekiwane tokeny: %+v", toks)
	}
}
